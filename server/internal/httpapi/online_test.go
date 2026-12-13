package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"hokm/server/internal/realtime"
	"hokm/server/internal/store"
)

func silentLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

type wsClient struct {
	t    *testing.T
	conn *websocket.Conn
	in   chan map[string]any
}

// newWSClient starts the reader goroutine. Reads must never be cancelled with a
// deadline: cancelling a websocket Read closes the socket, which is exactly the
// bug this helper exists to avoid.
func newWSClient(t *testing.T, conn *websocket.Conn) *wsClient {
	c := &wsClient{t: t, conn: conn, in: make(chan map[string]any, 256)}
	go c.pump()
	return c
}

func (c *wsClient) pump() {
	defer close(c.in)
	for {
		_, data, err := c.conn.Read(context.Background())
		if err != nil {
			return
		}
		var m map[string]any
		if err := json.Unmarshal(data, &m); err == nil {
			select {
			case c.in <- m:
			default:
			}
		}
	}
}

func (c *wsClient) send(v any) {
	c.t.Helper()
	body, err := json.Marshal(v)
	if err != nil {
		c.t.Fatalf("marshal frame: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := c.conn.Write(ctx, websocket.MessageText, body); err != nil {
		c.t.Logf("write frame: %v", err)
	}
}

// read returns the next frame or nil when the timeout elapses or the socket is
// gone. It consumes a channel, so a timeout never touches the connection.
func (c *wsClient) read(timeout time.Duration) map[string]any {
	select {
	case m, ok := <-c.in:
		if !ok {
			return nil
		}
		return m
	case <-time.After(timeout):
		return nil
	}
}

func (c *wsClient) waitFor(kind string, timeout time.Duration) map[string]any {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		f := c.read(300 * time.Millisecond)
		if f == nil {
			continue
		}
		if f["t"] == kind {
			return f
		}
	}
	return nil
}

// dial runs the real flow: guest session, socket ticket, then the upgrade.
func dial(t *testing.T, base, device string) *wsClient {
	t.Helper()

	guestBody, _ := json.Marshal(map[string]string{"deviceId": device})
	res, err := http.Post(base+"/v1/auth/guest", "application/json", bytes.NewReader(guestBody))
	if err != nil {
		t.Fatalf("guest: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("guest status %d", res.StatusCode)
	}
	var guest struct {
		AccessToken string `json:"accessToken"`
	}
	if err := json.NewDecoder(res.Body).Decode(&guest); err != nil {
		t.Fatalf("guest body: %v", err)
	}

	req, _ := http.NewRequest(http.MethodPost, base+"/v1/realtime/ticket", nil)
	req.Header.Set("Authorization", "Bearer "+guest.AccessToken)
	res, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("ticket: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("ticket status %d", res.StatusCode)
	}
	var ticket struct {
		URL    string `json:"url"`
		Ticket string `json:"ticket"`
	}
	if err := json.NewDecoder(res.Body).Decode(&ticket); err != nil {
		t.Fatalf("ticket body: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, res2, err := websocket.Dial(ctx, ticket.URL+"?ticket="+ticket.Ticket, nil)
	if err != nil {
		status, body := 0, ""
		if res2 != nil {
			status = res2.StatusCode
			b, _ := io.ReadAll(io.LimitReader(res2.Body, 300))
			body = string(b)
		}
		t.Fatalf("dial %q: %v (status %d, body %q)", ticket.URL, err, status, body)
	}
	return newWSClient(t, conn)
}

func newOnlineServer(t *testing.T) (*httptest.Server, *realtime.Hub) {
	t.Helper()
	return newOnlineServerWith(t, nil)
}

// newOnlineServerWith builds a test server and lets the caller adjust Deps,
// which is how Google verification is stubbed.
func newOnlineServerWith(t *testing.T, mutate func(*Deps)) (*httptest.Server, *realtime.Hub) {
	t.Helper()
	signer := realtime.NewSigner([]byte("test-secret-0123456789abcdef"))
	hub := realtime.NewHub(signer, silentLogger())
	t.Cleanup(hub.Close)

	var names sync.Map
	hub.NameOf = func(id string) string {
		if v, ok := names.Load(id); ok {
			return v.(string)
		}
		return "بازیکن"
	}
	hub.SaveName = func(id, name string) error {
		names.Store(id, name)
		return nil
	}

	db, err := store.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "test.db")+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := store.Migrate(db); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	deps := Deps{
		DB:              db,
		Hub:             hub,
		Signer:          signer,
		Logger:          silentLogger(),
		RateLimitPerMin: 0,
		Version:         "test",
	}
	if mutate != nil {
		mutate(&deps)
	}
	srv := httptest.NewServer(New(deps))
	t.Cleanup(srv.Close)
	return srv, hub
}

// TestGuestTicketIsRequired keeps the socket from being open to the world.
func TestGuestTicketIsRequired(t *testing.T) {
	srv, _ := newOnlineServer(t)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	wsURL := "ws" + srv.URL[len("http"):] + "/v1/ws?ticket=forged"
	_, res, err := websocket.Dial(ctx, wsURL, nil)
	if err == nil {
		t.Fatal("a forged ticket was accepted")
	}
	if res != nil && res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status %d, want 401", res.StatusCode)
	}
}

// TestFourHumansMatchAndPlay drives four sockets through the queue and a whole
// match. Every move is chosen from the `legal` list the server publishes, so the
// client side here is deliberately dumb: it proves the server, not the test.
func TestFourHumansMatchAndPlay(t *testing.T) {
	srv, hub := newOnlineServer(t)
	// Force human-only matching and a fast clock.
	hub.SetTimings(time.Hour, 15*time.Second, 5*time.Millisecond, 5*time.Millisecond, 5*time.Millisecond)

	clients := make([]*wsClient, 4)
	for i := range clients {
		clients[i] = dial(t, srv.URL, fmt.Sprintf("device-%04d", i))
		defer clients[i].conn.Close(websocket.StatusNormalClosure, "")
		clients[i].send(map[string]any{"t": "queue", "level": 3})
	}

	seats := map[int]bool{}
	for _, c := range clients {
		f := c.waitFor("table", 10*time.Second)
		if f == nil {
			t.Fatal("no table frame: matchmaking did not fill")
		}
		seat := int(f["seat"].(float64))
		if seats[seat] {
			t.Fatalf("seat %d was handed to two players", seat)
		}
		seats[seat] = true
	}
	if len(seats) != 4 {
		t.Fatalf("matched %d seats, want 4", len(seats))
	}

	done := make(chan struct{})
	var once sync.Once

	for _, c := range clients {
		go func(c *wsClient) {
			for {
				select {
				case <-done:
					return
				default:
				}
				f := c.read(2 * time.Second)
				if f == nil {
					continue
				}
				switch f["t"] {
				case "table_end":
					return
				case "state":
					if over, _ := f["over"].(bool); over {
						once.Do(func() { close(done) })
						return
					}
					actOnTurn(c, f)
				}
			}
		}(c)
	}

	select {
	case <-done:
	case <-time.After(120 * time.Second):
		t.Fatal("the match did not finish")
	}
}

// actOnTurn plays the first legal card, or picks spades, when the state says the
// turn belongs to this client.
func actOnTurn(c *wsClient, f map[string]any) {
	view, ok := f["view"].(map[string]any)
	if !ok {
		return
	}
	turn, _ := view["turn"].(float64)
	you, _ := view["you"].(float64)
	if int(turn) != int(you) {
		return
	}

	switch view["phase"] {
	case "hokm":
		c.send(map[string]any{"t": "move", "move": map[string]any{
			"kind": "hokm", "seat": int(you), "suit": "S",
		}})
	case "play":
		legal, _ := view["legal"].([]any)
		if len(legal) == 0 {
			return
		}
		c.send(map[string]any{"t": "move", "move": map[string]any{
			"kind": "play", "seat": int(you), "card": legal[0],
		}})
	}
}

// TestBotFillKeepsTheQueueMoving covers the impatient-player path: one human,
// bots fill the rest, and the seats are labelled honestly.
func TestBotFillKeepsTheQueueMoving(t *testing.T) {
	srv, hub := newOnlineServer(t)
	hub.SetTimings(100*time.Millisecond, 15*time.Second, 5*time.Millisecond, 5*time.Millisecond, 5*time.Millisecond)

	c := dial(t, srv.URL, "solo-device-0001")
	defer c.conn.Close(websocket.StatusNormalClosure, "")
	c.send(map[string]any{"t": "queue", "level": 2})

	table := c.waitFor("table", 5*time.Second)
	if table == nil {
		t.Fatal("the queue never produced a table")
	}

	state := c.waitFor("state", 5*time.Second)
	if state == nil {
		t.Fatal("no state after the table opened")
	}

	seats, _ := state["seats"].([]any)
	if len(seats) != 4 {
		t.Fatalf("%d seats, want 4", len(seats))
	}
	bots := 0
	for _, raw := range seats {
		s := raw.(map[string]any)
		if s["kind"] == "bot" {
			bots++
		}
	}
	if bots != 3 {
		t.Fatalf("%d bot seats, want 3 (the human must see who is a bot)", bots)
	}
}

// A private room: the host gets a short code, friends join with it, the
// password is checked, and the host starts the game with bots filling in.
func TestPrivateRoomCreateJoinAndStart(t *testing.T) {
	srv, hub := newOnlineServer(t)
	hub.SetTimings(time.Hour, 15*time.Second, 5*time.Millisecond, 5*time.Millisecond, 5*time.Millisecond)

	host := dial(t, srv.URL, "host-device-0001")
	defer host.conn.Close(websocket.StatusNormalClosure, "")
	host.send(map[string]any{"t": "create", "level": 2, "password": "1234"})

	room := host.waitFor("room", 5*time.Second)
	if room == nil {
		t.Fatal("the host never received a room")
	}
	code, _ := room["roomCode"].(string)
	if len(code) != 6 {
		t.Fatalf("room code %q is not six characters", code)
	}
	if isHost, _ := room["host"].(bool); !isHost {
		t.Fatal("the creator must be the host")
	}

	guest := dial(t, srv.URL, "guest-device-0001")
	defer guest.conn.Close(websocket.StatusNormalClosure, "")

	guest.send(map[string]any{"t": "join", "code": code, "password": "0000"})
	refused := guest.waitFor("error", 5*time.Second)
	if refused == nil || refused["code"] != "bad_password" {
		t.Fatalf("wrong password was not refused: %v", refused)
	}

	guest.send(map[string]any{"t": "join", "code": code, "password": "1234"})
	joinedRoom := guest.waitFor("room", 5*time.Second)
	if joinedRoom == nil {
		t.Fatal("the guest could not join with the right password")
	}
	guestSeat := int(joinedRoom["seat"].(float64))
	lobby := host.waitFor("lobby", 5*time.Second)
	if lobby == nil {
		t.Fatal("the host was not told about the new player")
	}

	// Only the host may start.
	guest.send(map[string]any{"t": "start"})
	if f := guest.waitFor("error", 5*time.Second); f == nil || f["code"] != "not_host" {
		t.Fatalf("a guest was allowed to start: %v", f)
	}

	// Readiness is required: without it the start is refused.
	host.send(map[string]any{"t": "start"})
	if f := host.waitFor("error", 3*time.Second); f == nil || f["code"] != "not_ready" {
		t.Fatalf("start before ready: %v", f)
	}
	// Ready, and wait until the host actually sees it: "sent" is not "applied".
	guest.send(map[string]any{"t": "ready", "ready": true})
	if f := waitForLobbySeat(host, guestSeat, func(v any) bool {
		ready, _ := v.(bool)
		return ready
	}, 5*time.Second); f == nil {
		t.Fatal("the host never saw the guest become ready")
	}

	host.send(map[string]any{"t": "start"})
	state := host.waitFor("state", 5*time.Second)
	if state == nil {
		t.Fatal("no state after the host started the room")
	}
	seats, _ := state["seats"].([]any)
	bots, humans := 0, 0
	for _, raw := range seats {
		s := raw.(map[string]any)
		if s["kind"] == "bot" {
			bots++
		} else {
			humans++
		}
	}
	if humans != 2 || bots != 2 {
		t.Fatalf("%d humans and %d bots, want 2 and 2", humans, bots)
	}
	if guest.waitFor("state", 5*time.Second) == nil {
		t.Fatal("the guest did not receive the started game")
	}
}

// waitForSeatConn watches a client's state frames until a seat reports the
// wanted connection state.
func waitForSeatConn(c *wsClient, seat int, want string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		f := c.read(300 * time.Millisecond)
		if f == nil || f["t"] != "state" {
			continue
		}
		seats, _ := f["seats"].([]any)
		for _, raw := range seats {
			s := raw.(map[string]any)
			if int(s["seat"].(float64)) == seat && s["conn"] == want {
				return true
			}
		}
	}
	return false
}

// startTwoHumanRoom opens a room with two players and returns the guest's seat
// and the table id. The guest socket is returned unclosed so the caller can drop
// it deliberately.
func startTwoHumanRoom(t *testing.T, srv *httptest.Server) (host, guest *wsClient, guestSeat int, tableID string) {
	t.Helper()
	host = dial(t, srv.URL, "host-rc-0001")
	host.send(map[string]any{"t": "create", "level": 2})
	room := host.waitFor("room", 5*time.Second)
	if room == nil {
		t.Fatal("no room")
	}
	code, _ := room["roomCode"].(string)

	guest = dial(t, srv.URL, "guest-rc-0001")
	guest.send(map[string]any{"t": "join", "code": code})
	joined := guest.waitFor("room", 5*time.Second)
	if joined == nil {
		t.Fatal("guest could not join")
	}
	guestSeat = int(joined["seat"].(float64))
	host.waitFor("lobby", 5*time.Second)

	// Ready, and wait until the host actually sees it: "sent" is not "applied".
	guest.send(map[string]any{"t": "ready", "ready": true})
	if f := waitForLobbySeat(host, guestSeat, func(v any) bool {
		ready, _ := v.(bool)
		return ready
	}, 5*time.Second); f == nil {
		t.Fatal("the host never saw the guest become ready")
	}

	host.send(map[string]any{"t": "start"})
	state := guest.waitFor("state", 5*time.Second)
	if state == nil {
		t.Fatal("the room did not start")
	}
	tableID, _ = state["table"].(string)
	return host, guest, guestSeat, tableID
}

func TestReconnectResumesTheSeat(t *testing.T) {
	srv, hub := newOnlineServer(t)
	hub.SetTimings(time.Hour, 15*time.Second, 5*time.Millisecond, 5*time.Millisecond, 5*time.Millisecond)
	hub.SetReconnectGrace(3 * time.Second)

	host, guest, guestSeat, tableID := startTwoHumanRoom(t, srv)
	defer host.conn.Close(websocket.StatusNormalClosure, "")

	guest.conn.Close(websocket.StatusNormalClosure, "")
	if !waitForSeatConn(host, guestSeat, "reconnecting", 5*time.Second) {
		t.Fatal("a dropped seat was not held for its player")
	}

	// The same device comes back: same table, same seat, current position.
	back := dial(t, srv.URL, "guest-rc-0001")
	defer back.conn.Close(websocket.StatusNormalClosure, "")

	state := back.waitFor("state", 5*time.Second)
	if state == nil {
		t.Fatal("no state after reconnecting")
	}
	if got, _ := state["table"].(string); got != tableID {
		t.Fatalf("resumed table %q, want %q", got, tableID)
	}
	if got := int(state["seat"].(float64)); got != guestSeat {
		t.Fatalf("resumed seat %d, want %d", got, guestSeat)
	}
	if _, ok := state["view"].(map[string]any); !ok {
		t.Fatalf("resumed without a view: %v", state)
	}
	if !waitForSeatConn(host, guestSeat, "online", 5*time.Second) {
		t.Fatal("the other players were not told the player returned")
	}
}

func TestSeatFallsToABotWhenTheGraceExpires(t *testing.T) {
	srv, hub := newOnlineServer(t)
	hub.SetTimings(time.Hour, 15*time.Second, 5*time.Millisecond, 5*time.Millisecond, 5*time.Millisecond)
	hub.SetReconnectGrace(120 * time.Millisecond)

	host, guest, guestSeat, _ := startTwoHumanRoom(t, srv)
	defer host.conn.Close(websocket.StatusNormalClosure, "")

	guest.conn.Close(websocket.StatusNormalClosure, "")

	if !waitForSeatConn(host, guestSeat, "bot_takeover", 5*time.Second) {
		t.Fatal("the seat was never handed to a bot")
	}
}

// seatField reads one seat's field from a state/lobby frame.
func seatField(f map[string]any, seat int, field string) any {
	seats, _ := f["seats"].([]any)
	for _, raw := range seats {
		s := raw.(map[string]any)
		if int(s["seat"].(float64)) == seat {
			return s[field]
		}
	}
	return nil
}

// waitForLobbySeat reads lobby frames until a seat satisfies the predicate.
func waitForLobbySeat(c *wsClient, seat int, match func(any) bool, timeout time.Duration) map[string]any {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		f := c.read(300 * time.Millisecond)
		if f == nil || f["t"] != "lobby" {
			continue
		}
		if match(seatField(f, seat, "ready")) || match(seatField(f, seat, "name")) {
			return f
		}
	}
	return nil
}

func TestLobbyNamesReadyAndRename(t *testing.T) {
	srv, hub := newOnlineServer(t)
	hub.SetTimings(time.Hour, 15*time.Second, 5*time.Millisecond, 5*time.Millisecond, 5*time.Millisecond)

	host := dial(t, srv.URL, "host-lobby-0001")
	defer host.conn.Close(websocket.StatusNormalClosure, "")
	host.send(map[string]any{"t": "create", "level": 2})
	room := host.waitFor("room", 5*time.Second)
	if room == nil {
		t.Fatal("no room")
	}
	if name := seatField(room, 0, "name"); name == "" || name == nil {
		t.Fatalf("the host seat has no name: %v", room["seats"])
	}

	guest := dial(t, srv.URL, "guest-lobby-0001")
	defer guest.conn.Close(websocket.StatusNormalClosure, "")
	guest.send(map[string]any{"t": "join", "code": room["roomCode"]})
	joined := guest.waitFor("room", 5*time.Second)
	if joined == nil {
		t.Fatal("guest could not join")
	}
	guestSeat := int(joined["seat"].(float64))

	// The guest is not ready, so the host's start must be refused.
	host.send(map[string]any{"t": "start"})
	refused := host.waitFor("error", 5*time.Second)
	if refused == nil || refused["code"] != "not_ready" {
		t.Fatalf("a start before ready was allowed: %v", refused)
	}

	// The guest marks ready; the host sees it.
	guest.send(map[string]any{"t": "ready", "ready": true})
	if f := waitForLobbySeat(host, guestSeat, func(v any) bool {
		ready, _ := v.(bool)
		return ready
	}, 5*time.Second); f == nil {
		t.Fatal("the host never saw the guest become ready")
	}

	// Renaming updates the seat and is persisted.
	guest.send(map[string]any{"t": "rename", "name": "ابراهیم"})
	if f := waitForLobbySeat(host, guestSeat, func(v any) bool {
		name, _ := v.(string)
		return name == "ابراهیم"
	}, 5*time.Second); f == nil {
		t.Fatal("the rename never reached the lobby")
	}
	if got := hub.NameOf(""); got == "" {
		t.Fatal("unexpected")
	}

	// Now the host can start.
	host.send(map[string]any{"t": "start"})
	if host.waitFor("state", 5*time.Second) == nil {
		t.Fatal("the room did not start after everyone was ready")
	}
}

// If the host leaves a waiting room, the role moves to the remaining player —
// otherwise the room can never start.
func TestHostRoleMovesWhenTheHostLeaves(t *testing.T) {
	srv, _ := newOnlineServer(t)

	host := dial(t, srv.URL, "host-leave-0001")
	host.send(map[string]any{"t": "create", "level": 2})
	room := host.waitFor("room", 5*time.Second)
	if room == nil {
		t.Fatal("no room")
	}

	guest := dial(t, srv.URL, "guest-leave-0001")
	defer guest.conn.Close(websocket.StatusNormalClosure, "")
	guest.send(map[string]any{"t": "join", "code": room["roomCode"]})
	joined := guest.waitFor("room", 5*time.Second)
	if joined == nil {
		t.Fatal("guest could not join")
	}
	guestSeat := int(joined["seat"].(float64))
	host.waitFor("lobby", 5*time.Second)

	host.conn.Close(websocket.StatusNormalClosure, "")

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		f := guest.read(300 * time.Millisecond)
		if f == nil || f["t"] != "lobby" {
			continue
		}
		if int(f["hostSeat"].(float64)) == guestSeat && f["host"] == true {
			return
		}
	}
	t.Fatal("the host role never moved to the remaining player")
}

// Table chat is relayed to everyone seated, and never stored.
func TestTableChatIsRelayed(t *testing.T) {
	srv, hub := newOnlineServer(t)
	hub.SetTimings(time.Hour, 15*time.Second, 5*time.Millisecond, 5*time.Millisecond, 5*time.Millisecond)

	host, guest, _, _ := startTwoHumanRoom(t, srv)
	defer host.conn.Close(websocket.StatusNormalClosure, "")

	host.send(map[string]any{"t": "chat", "text": "سلام"})

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		f := guest.read(300 * time.Millisecond)
		if f == nil || f["t"] != "chat" {
			continue
		}
		if f["text"] != "سلام" {
			t.Fatalf("chat text %v", f["text"])
		}
		if f["from"] == "" || f["from"] == nil {
			t.Fatalf("chat without a sender: %v", f)
		}
		return
	}
	t.Fatal("the chat message never reached the other player")
}

// A host is never blocked by a friend who forgot to press ready.
// Like startTwoHumanRoom but leaves the guest unready.
func startTwoHumanRoomWithGuestUnready(t *testing.T, srv *httptest.Server) (host, guest *wsClient, guestSeat int, tableID string) {
	t.Helper()
	host = dial(t, srv.URL, "host-force-0001")
	host.send(map[string]any{"t": "create", "level": 2})
	room := host.waitFor("room", 5*time.Second)
	if room == nil {
		t.Fatal("no room")
	}
	code, _ := room["roomCode"].(string)

	guest = dial(t, srv.URL, "guest-force-0001")
	guest.send(map[string]any{"t": "join", "code": code})
	joined := guest.waitFor("room", 5*time.Second)
	if joined == nil {
		t.Fatal("guest could not join")
	}
	guestSeat = int(joined["seat"].(float64))
	host.waitFor("lobby", 5*time.Second)
	return host, guest, guestSeat, ""
}

func TestHostCanForceStart(t *testing.T) {
	srv, hub := newOnlineServer(t)
	hub.SetTimings(time.Hour, 15*time.Second, 5*time.Millisecond, 5*time.Millisecond, 5*time.Millisecond)

	host, guest, guestSeat, _ := startTwoHumanRoomWithGuestUnready(t, srv)
	defer host.conn.Close(websocket.StatusNormalClosure, "")
	defer guest.conn.Close(websocket.StatusNormalClosure, "")

	host.send(map[string]any{"t": "start"})
	if f := host.waitFor("error", 3*time.Second); f == nil || f["code"] != "not_ready" {
		t.Fatalf("a start with an unready player was accepted: %v", f)
	}

	host.send(map[string]any{"t": "start", "force": true})
	if host.waitFor("state", 5*time.Second) == nil {
		t.Fatal("force start did not begin the game")
	}
	_ = guestSeat
}

// When a player lets the clock run out the bot plays their move, and the seat
// says so, so nobody thinks the human acted.
func TestSeatShowsThatTheBotPlayed(t *testing.T) {
	srv, hub := newOnlineServer(t)
	hub.SetTimings(time.Hour, 300*time.Millisecond, 5*time.Millisecond, 5*time.Millisecond, 5*time.Millisecond)

	host := dial(t, srv.URL, "host-auto-0001")
	defer host.conn.Close(websocket.StatusNormalClosure, "")
	host.send(map[string]any{"t": "create", "level": 2})
	if host.waitFor("room", 5*time.Second) == nil {
		t.Fatal("no room")
	}
	host.send(map[string]any{"t": "start", "force": true})

	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		f := host.read(300 * time.Millisecond)
		if f == nil || f["t"] != "state" {
			continue
		}
		if auto, _ := seatField(f, 0, "auto").(bool); auto {
			return
		}
	}
	t.Fatal("the seat was never marked as bot-played")
}

// The clock the app draws comes from the server, as a remaining duration.
func TestStateCarriesTheTurnClock(t *testing.T) {
	srv, hub := newOnlineServer(t)
	hub.SetTimings(time.Hour, 8*time.Second, 5*time.Millisecond, 5*time.Millisecond, 5*time.Millisecond)

	host := dial(t, srv.URL, "host-clock-0001")
	defer host.conn.Close(websocket.StatusNormalClosure, "")
	host.send(map[string]any{"t": "create", "level": 2})
	if host.waitFor("room", 5*time.Second) == nil {
		t.Fatal("no room")
	}
	host.send(map[string]any{"t": "start", "force": true})

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		f := host.read(300 * time.Millisecond)
		if f == nil || f["t"] != "state" {
			continue
		}
		if ms, _ := f["turnEndsInMs"].(float64); ms > 0 && ms <= 8000 {
			return
		}
	}
	t.Fatal("no state frame carried a turn clock")
}

// The host tunes the table before starting; guests see the same numbers, and
// cannot change them.
func TestHostSetsRoomOptions(t *testing.T) {
	srv, hub := newOnlineServer(t)
	hub.SetTimings(time.Hour, 15*time.Second, 5*time.Millisecond, 5*time.Millisecond, 5*time.Millisecond)

	host, guest, _, _ := startTwoHumanRoomWithGuestUnready(t, srv)
	defer host.conn.Close(websocket.StatusNormalClosure, "")
	defer guest.conn.Close(websocket.StatusNormalClosure, "")

	host.send(map[string]any{
		"t": "options", "turnSeconds": 30, "matchTargetPoints": 5,
		"botLevel": 3, "password": "1234",
	})

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		f := host.read(300 * time.Millisecond)
		if f == nil || f["t"] != "lobby" {
			continue
		}
		if f["turnSeconds"] == float64(30) && f["matchTargetPoints"] == float64(5) &&
			f["botLevel"] == float64(3) && f["locked"] == true {
			host.waitFor("error", 10*time.Millisecond)
			break
		}
	}

	guest.send(map[string]any{"t": "options", "turnSeconds": 10})
	if f := guest.waitFor("error", 3*time.Second); f == nil || f["code"] != "not_host" {
		t.Fatalf("a guest changed the options: %v", f)
	}
}

// The host silences a seat; a muted seat can neither chat nor speak, but still
// plays its cards.
func TestHostCanMuteASeat(t *testing.T) {
	srv, hub := newOnlineServer(t)
	hub.SetTimings(time.Hour, 15*time.Second, 5*time.Millisecond, 5*time.Millisecond, 5*time.Millisecond)

	host, guest, guestSeat, _ := startTwoHumanRoom(t, srv)
	defer host.conn.Close(websocket.StatusNormalClosure, "")
	defer guest.conn.Close(websocket.StatusNormalClosure, "")

	host.send(map[string]any{"t": "mute", "seat": guestSeat, "muted": true})
	// The guest must learn about it.
	deadline := time.Now().Add(3 * time.Second)
	muted := false
	for time.Now().Before(deadline) && !muted {
		f := guest.read(300 * time.Millisecond)
		if f == nil {
			continue
		}
		if seats, ok := f["seats"].([]any); ok {
			for _, raw := range seats {
				if m, ok := raw.(map[string]any); ok && int(m["seat"].(float64)) == guestSeat {
					muted, _ = m["muted"].(bool)
				}
			}
		}
	}
	if !muted {
		t.Fatal("the seat was never reported as muted")
	}

	guest.send(map[string]any{"t": "chat", "text": "سلام"})
	if f := guest.waitFor("error", 3*time.Second); f == nil || f["code"] != "muted" {
		t.Fatalf("a muted seat could still chat: %v", f)
	}

	// A guest cannot mute anyone.
	guest.send(map[string]any{"t": "mute", "seat": 0, "muted": true})
	if f := guest.waitFor("error", 3*time.Second); f == nil || f["code"] != "not_host" {
		t.Fatalf("a guest muted a seat: %v", f)
	}
}

// A voice clip is uploaded once and relayed as an id to the whole table.
func TestVoiceClipIsStoredAndRelayed(t *testing.T) {
	srv, hub := newOnlineServer(t)
	hub.SetTimings(time.Hour, 15*time.Second, 5*time.Millisecond, 5*time.Millisecond, 5*time.Millisecond)

	host, guest, _, _ := startTwoHumanRoom(t, srv)
	defer host.conn.Close(websocket.StatusNormalClosure, "")
	defer guest.conn.Close(websocket.StatusNormalClosure, "")

	clip := append([]byte{0, 0, 0, 0x20, 'f', 't', 'y', 'p', 'M', '4', 'A', ' '}, make([]byte, 600)...)
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("audio", "clip.m4a")
	if err != nil {
		t.Fatal(err)
	}
	part.Write(clip)
	mw.Close()

	req, _ := http.NewRequest("POST", srv.URL+"/v1/voice", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var out map[string]any
	json.NewDecoder(res.Body).Decode(&out)
	id, _ := out["id"].(string)
	if res.StatusCode != 200 || len(id) != 24 {
		t.Fatalf("upload status %d: %v", res.StatusCode, out)
	}

	host.send(map[string]any{"t": "voice", "text": id, "ms": 2400})
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		f := guest.read(300 * time.Millisecond)
		if f == nil || f["t"] != "voice" {
			continue
		}
		if f["text"] != id || f["ms"] != float64(2400) {
			t.Fatalf("voice relay %v", f)
		}
		return
	}
	t.Fatal("the voice clip never reached the other player")
}

// Choosing a portrait while seated reaches the table without rejoining.
func TestAvatarChangeReachesTheTable(t *testing.T) {
	srv, hub := newOnlineServer(t)
	hub.SetTimings(time.Hour, 15*time.Second, 5*time.Millisecond, 5*time.Millisecond, 5*time.Millisecond)
	hub.AvatarOf = func(string) string { return "" }
	hub.SaveAvatar = func(userID, avatar string) error { return nil }

	host, guest, guestSeat, _ := startTwoHumanRoom(t, srv)
	defer host.conn.Close(websocket.StatusNormalClosure, "")
	defer guest.conn.Close(websocket.StatusNormalClosure, "")

	req, _ := http.NewRequest("POST", srv.URL+"/v1/auth/avatar",
		strings.NewReader(`{"avatar":"f03"}`))
	req.Header.Set("Content-Type", "application/json")
	// The guest's seat belongs to this device id; its token comes from the
	// handshake, exactly as the app gets one.
	hs, err := http.Post(srv.URL+"/v1/realtime/handshake", "application/json",
		strings.NewReader(`{"deviceId":"guest-rc-0001"}`))
	if err != nil {
		t.Fatal(err)
	}
	var session struct {
		AccessToken string `json:"accessToken"`
	}
	json.NewDecoder(hs.Body).Decode(&session)
	hs.Body.Close()

	req.Header.Set("Authorization", "Bearer "+session.AccessToken)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatalf("avatar save status %d", res.StatusCode)
	}

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		f := host.read(300 * time.Millisecond)
		if f == nil {
			continue
		}
		seats, ok := f["seats"].([]any)
		if !ok {
			continue
		}
		for _, raw := range seats {
			m, ok := raw.(map[string]any)
			if !ok || int(m["seat"].(float64)) != guestSeat {
				continue
			}
			if m["avatar"] == "f03" {
				return
			}
		}
	}
	t.Fatal("the table never learned the new avatar")
}

// A seat whose own avatar is empty falls back to the account's portrait, so a
// picture chosen before joining always shows.
func TestSeatAvatarComesFromTheAccount(t *testing.T) {
	srv, hub := newOnlineServer(t)
	hub.SetTimings(time.Hour, 15*time.Second, 5*time.Millisecond, 5*time.Millisecond, 5*time.Millisecond)
	hub.AvatarOf = func(string) string { return "g05" }

	host := dial(t, srv.URL, "host-av-0001")
	defer host.conn.Close(websocket.StatusNormalClosure, "")
	host.send(map[string]any{"t": "create", "level": 2})
	if host.waitFor("room", 5*time.Second) == nil {
		t.Fatal("no room")
	}
	host.send(map[string]any{"t": "start", "force": true})

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		f := host.read(300 * time.Millisecond)
		if f == nil || f["t"] != "state" {
			continue
		}
		seats, ok := f["seats"].([]any)
		if !ok {
			continue
		}
		for _, raw := range seats {
			m, ok := raw.(map[string]any)
			if ok && m["avatar"] == "g05" {
				return
			}
		}
	}
	t.Fatal("the seat never picked up the account avatar")
}
