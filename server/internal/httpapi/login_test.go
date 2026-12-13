package httpapi

import (
	"context"
	"errors"
	"net/http"
	"testing"
)

func TestPhoneOtpLogin(t *testing.T) {
	srv, _ := newOnlineServer(t)

	// Accepts a loosely formatted number.
	code, out := call(t, srv.URL, "POST", "/v1/auth/otp/request", "",
		map[string]any{"phone": "0912 345 6789"})
	if code != http.StatusOK {
		t.Fatalf("request status %d: %v", code, out)
	}
	devCode, _ := out["devCode"].(string)
	if len(devCode) != 6 {
		t.Fatalf("dev code %q (the test server has no SMS provider)", devCode)
	}
	challenge, _ := out["challengeId"].(string)

	// A second request straight away is throttled.
	code, _ = call(t, srv.URL, "POST", "/v1/auth/otp/request", "",
		map[string]any{"phone": "09123456789"})
	if code != http.StatusTooManyRequests {
		t.Fatalf("second request status %d, want 429", code)
	}

	// A wrong code is rejected.
	code, _ = call(t, srv.URL, "POST", "/v1/auth/otp/verify", "",
		map[string]any{"challengeId": challenge, "code": "000000"})
	if code != http.StatusUnprocessableEntity {
		t.Fatalf("wrong code status %d", code)
	}

	// The right code opens an account.
	code, out = call(t, srv.URL, "POST", "/v1/auth/otp/verify", "",
		map[string]any{"challengeId": challenge, "code": devCode})
	if code != http.StatusOK {
		t.Fatalf("verify status %d: %v", code, out)
	}
	if out["accessToken"] == "" || out["accessToken"] == nil {
		t.Fatalf("no access token: %v", out)
	}
	if out["isGuest"] != false {
		t.Fatalf("a phone account must not be a guest: %v", out)
	}

	// Codes are single-use.
	code, _ = call(t, srv.URL, "POST", "/v1/auth/otp/verify", "",
		map[string]any{"challengeId": challenge, "code": devCode})
	if code != http.StatusUnprocessableEntity {
		t.Fatalf("reused code status %d", code)
	}
}

// A guest who logs in keeps the same account, so their name and friends survive.
func TestPhoneLoginUpgradesTheGuestAccount(t *testing.T) {
	srv, _ := newOnlineServer(t)
	guest := guestSession(t, srv.URL, "device-upgrade-0001")

	code, out := call(t, srv.URL, "POST", "/v1/auth/otp/request", guest.token,
		map[string]any{"phone": "09351112233"})
	if code != http.StatusOK {
		t.Fatalf("request status %d", code)
	}
	devCode := out["devCode"].(string)
	challenge := out["challengeId"].(string)

	code, out = call(t, srv.URL, "POST", "/v1/auth/otp/verify", guest.token,
		map[string]any{"challengeId": challenge, "code": devCode})
	if code != http.StatusOK {
		t.Fatalf("verify status %d: %v", code, out)
	}
	if out["userId"] != guest.userID {
		t.Fatalf("login created a different account (%v vs %s)", out["userId"], guest.userID)
	}
	if out["isGuest"] != false {
		t.Fatalf("the account should no longer be a guest: %v", out)
	}
}

func TestGoogleLoginUsesTheVerifier(t *testing.T) {
	srv, _ := newOnlineServerWith(t, func(d *Deps) {
		d.GoogleClientID = "test-client"
		d.VerifyGoogle = func(ctx context.Context, token, audience string) (string, string, error) {
			if token != "good-token" {
				return "", "", errors.New("bad token")
			}
			return "google-subject-1", "sara@example.com", nil
		}
	})

	code, _ := call(t, srv.URL, "POST", "/v1/auth/google", "",
		map[string]any{"idToken": "bad-token"})
	if code != http.StatusUnauthorized {
		t.Fatalf("bad token status %d, want 401", code)
	}

	code, out := call(t, srv.URL, "POST", "/v1/auth/google", "",
		map[string]any{"idToken": "good-token"})
	if code != http.StatusOK {
		t.Fatalf("good token status %d: %v", code, out)
	}
	if out["displayName"] != "sara" {
		t.Fatalf("display name %v, want sara", out["displayName"])
	}
	if out["accessToken"] == nil {
		t.Fatalf("no session: %v", out)
	}
}

// With no client id the endpoint says so instead of pretending.
func TestGoogleLoginIsDisabledWithoutAConfiguration(t *testing.T) {
	srv, _ := newOnlineServer(t)
	code, out := call(t, srv.URL, "POST", "/v1/auth/google", "",
		map[string]any{"idToken": "whatever"})
	if code != http.StatusServiceUnavailable || out["code"] != "google_unconfigured" {
		t.Fatalf("status %d / %v, want 503 google_unconfigured", code, out)
	}
}
