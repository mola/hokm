package httpapi

import (
	"testing"
	"time"

	"hokm/server/internal/store"
)

func TestProfileNamesOnSeats(t *testing.T) {
	srv, hub := newOnlineServerWith(t, func(d *Deps) {
		d.Hub.NameOf = func(id string) string {
			var user store.User
			if err := d.DB.First(&user, "id = ?", id).Error; err != nil {
				t.Error(err)
			}
			return user.DisplayName
		}
	})
	hub.SetTimings(100*time.Millisecond, 15*time.Second, time.Second, time.Second, time.Second)
	player := func(device, name string) *wsClient {
		c := dial(t, srv.URL, device)
		t.Cleanup(func() { c.conn.CloseNow() })
		status, body := call(t, srv.URL, "POST", "/v1/auth/name", c.token, map[string]string{"name": name})
		if status != 200 || body["displayName"] != name {
			t.Fatalf("profile save: %d %v", status, body)
		}
		return c
	}
	check := func(frame map[string]any, seat int, name string) {
		t.Helper()
		if seatField(frame, seat, "name") != name || seatField(frame, seat, "userId") == nil {
			t.Fatalf("want %q at seat %d, got %v", name, seat, frame["seats"])
		}
	}
	host := player("profile-host", "لیلا")
	host.send(map[string]any{"t": "create"})
	room := host.waitFor("room", 5*time.Second)
	check(room, 0, "لیلا")
	guest := player("profile-guest", "سینا")
	guest.send(map[string]any{"t": "join", "code": room["roomCode"]})
	joined := guest.waitFor("room", 5*time.Second)
	check(joined, 0, "لیلا")
	check(joined, 1, "سینا")
	quick := player("profile-queue", "بهار")
	quick.send(map[string]any{"t": "queue"})
	check(quick.waitFor("table", 5*time.Second), 0, "بهار")
	check(quick.waitFor("state", 5*time.Second), 0, "بهار")
}
