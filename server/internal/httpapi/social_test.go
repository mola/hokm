package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

type apiSession struct {
	userID     string
	friendCode string
	token      string
}

func guestSession(t *testing.T, base, device string) apiSession {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"deviceId": device})
	res, err := http.Post(base+"/v1/auth/guest", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("guest: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("guest status %d", res.StatusCode)
	}
	var out struct {
		UserID      string `json:"userId"`
		FriendCode  string `json:"friendCode"`
		AccessToken string `json:"accessToken"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		t.Fatalf("guest body: %v", err)
	}
	if out.FriendCode == "" {
		t.Fatal("guest account has no friend code")
	}
	return apiSession{userID: out.UserID, friendCode: out.FriendCode, token: out.AccessToken}
}

func call(t *testing.T, base, method, path, token string, payload any) (int, map[string]any) {
	t.Helper()
	var reader *bytes.Reader
	if payload != nil {
		raw, _ := json.Marshal(payload)
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	req, err := http.NewRequest(method, base+path, reader)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer res.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

func TestFriendsAddAcceptAndRemove(t *testing.T) {
	srv, _ := newOnlineServer(t)

	ali := guestSession(t, srv.URL, "device-ali-0001")
	sara := guestSession(t, srv.URL, "device-sara-0001")

	// Ali adds Sara by her code.
	code, out := call(t, srv.URL, "POST", "/v1/friends/requests", ali.token,
		map[string]string{"code": sara.friendCode})
	if code != http.StatusOK {
		t.Fatalf("request status %d: %v", code, out)
	}

	// Sara sees an incoming request.
	code, out = call(t, srv.URL, "GET", "/v1/friends", sara.token, nil)
	if code != http.StatusOK {
		t.Fatalf("list status %d", code)
	}
	friends, _ := out["friends"].([]any)
	if len(friends) != 1 {
		t.Fatalf("Sara sees %d entries, want 1: %v", len(friends), out)
	}
	entry := friends[0].(map[string]any)
	if entry["state"] != "pending" || entry["incoming"] != true {
		t.Fatalf("Sara's entry is %v, want a pending incoming request", entry)
	}
	requestID, _ := entry["requestId"].(string)

	// Accepting is one-way: only the addressee may do it.
	code, _ = call(t, srv.URL, "POST", "/v1/friends/requests/"+requestID+"/accept", ali.token, nil)
	if code != http.StatusForbidden {
		t.Fatalf("the requester accepted their own request: %d", code)
	}
	code, out = call(t, srv.URL, "POST", "/v1/friends/requests/"+requestID+"/accept", sara.token, nil)
	if code != http.StatusOK {
		t.Fatalf("accept status %d: %v", code, out)
	}

	// Both sides now list each other as friends.
	for _, s := range []apiSession{ali, sara} {
		_, out = call(t, srv.URL, "GET", "/v1/friends", s.token, nil)
		friends, _ = out["friends"].([]any)
		if len(friends) != 1 || friends[0].(map[string]any)["state"] != "accepted" {
			t.Fatalf("friends for %s: %v", s.userID, out)
		}
	}

	// Adding the same person again is refused, not duplicated.
	code, _ = call(t, srv.URL, "POST", "/v1/friends/requests", ali.token,
		map[string]string{"code": sara.friendCode})
	if code != http.StatusConflict {
		t.Fatalf("duplicate request status %d, want 409", code)
	}

	// Removing is mutual.
	code, _ = call(t, srv.URL, "DELETE", "/v1/friends/"+sara.userID, ali.token, nil)
	if code != http.StatusOK {
		t.Fatalf("remove status %d", code)
	}
	_, out = call(t, srv.URL, "GET", "/v1/friends", sara.token, nil)
	if friends, _ := out["friends"].([]any); len(friends) != 0 {
		t.Fatalf("friends after removal: %v", out)
	}
}

func TestTournamentCreateRegisterAndLimits(t *testing.T) {
	srv, _ := newOnlineServer(t)
	organiser := guestSession(t, srv.URL, "device-organiser-01")
	player := guestSession(t, srv.URL, "device-player-0001")

	starts := time.Now().UTC().Add(2 * time.Hour).Format(time.RFC3339)
	code, out := call(t, srv.URL, "POST", "/v1/tournaments", organiser.token, map[string]any{
		"name":       "جام حکم هفتگی",
		"startsAt":   starts,
		"maxPlayers": 8,
	})
	if code != http.StatusOK {
		t.Fatalf("create status %d: %v", code, out)
	}
	list, _ := out["tournaments"].([]any)
	if len(list) != 1 {
		t.Fatalf("create returned %v", out)
	}
	id := list[0].(map[string]any)["id"].(string)

	// A start time in the past is rejected.
	code, _ = call(t, srv.URL, "POST", "/v1/tournaments", organiser.token, map[string]any{
		"name": "گذشته", "startsAt": time.Now().Add(-time.Hour).Format(time.RFC3339),
	})
	if code != http.StatusUnprocessableEntity {
		t.Fatalf("past start accepted: %d", code)
	}

	// Entry fees are not wired to the wallet yet, and say so.
	code, _ = call(t, srv.URL, "POST", "/v1/tournaments", organiser.token, map[string]any{
		"name": "با ورودی", "startsAt": starts, "entryFeeCoins": 500,
	})
	if code != http.StatusUnprocessableEntity {
		t.Fatalf("entry fee accepted without a wallet: %d", code)
	}

	code, out = call(t, srv.URL, "POST", "/v1/tournaments/"+id+"/register", player.token, nil)
	if code != http.StatusOK {
		t.Fatalf("register status %d: %v", code, out)
	}
	t1 := out["tournaments"].([]any)[0].(map[string]any)
	if t1["players"].(float64) != 1 || t1["registered"] != true {
		t.Fatalf("after registering: %v", t1)
	}

	code, _ = call(t, srv.URL, "POST", "/v1/tournaments/"+id+"/register", player.token, nil)
	if code != http.StatusConflict {
		t.Fatalf("double registration status %d, want 409", code)
	}
}
