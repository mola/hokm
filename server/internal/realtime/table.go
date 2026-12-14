package realtime

import (
	"encoding/json"
	"log/slog"
	"strings"
	"sync"
	"time"

	"hokm/engine"
	"hokm/engine/proto"
)

type roomLocks struct {
	ChatLocked  bool `json:"chat_locked"`
	VoiceLocked bool `json:"voice_locked"`
	LiveAudio   bool `json:"live_audio"`
}

// frame is every message the server sends. One shape keeps the client simple.
type frame struct {
	T     string `json:"t"`
	Rev   uint64 `json:"rev,omitempty"`
	Table string `json:"table,omitempty"`
	// Seat and You are always present: seat 0 is a real seat, and an
	// omitted field there would silently break the client.
	You    int           `json:"you"`
	Seat   int           `json:"seat"`
	Phase  string        `json:"phase,omitempty"`
	View   any           `json:"view,omitempty"`
	Evs    []proto.Event `json:"evs,omitempty"`
	Seats  []seatInfo    `json:"seats,omitempty"`
	Code   string        `json:"code,omitempty"`
	Msg    string        `json:"msg,omitempty"`
	Level  int           `json:"level,omitempty"`
	Avatar string        `json:"avatar,omitempty"`
	// Ms is a voice clip's length, sent with the relay.
	Ms int `json:"ms,omitempty"`
	// TurnEndsInMs is how long the acting player has left. Sent as a duration
	// so a client clock that is wrong still counts down correctly.
	TurnEndsInMs int64  `json:"turnEndsInMs,omitempty"`
	From         string `json:"from,omitempty"`
	Text         string `json:"text,omitempty"`
	Over         bool   `json:"over,omitempty"`
	// Room fields: a private table is created first and started later.
	// The join code is roomCode: "code" already carries the error code.
	RoomCode string `json:"roomCode,omitempty"`
	Host     bool   `json:"host,omitempty"`
	HostSeat int    `json:"hostSeat"`
	Started  bool   `json:"started,omitempty"`
	// Room options, echoed in the lobby so every guest sees the host's choices.
	TurnSeconds       int  `json:"turnSeconds,omitempty"`
	MatchTargetPoints int  `json:"matchTargetPoints,omitempty"`
	BotLevel          int  `json:"botLevel,omitempty"`
	Locked            bool `json:"locked"`
	*roomLocks
}

type seatInfo struct {
	Seat  int    `json:"seat"`
	Kind  string `json:"kind"`
	Conn  string `json:"conn,omitempty"`
	Name  string `json:"name,omitempty"`
	Ready bool   `json:"ready"`
	// UserID lets a client recognise its own seat by account rather than by an
	// index, so a stale or crossed frame cannot show another device's name on it.
	UserID string `json:"userId,omitempty"`
	Avatar string `json:"avatar,omitempty"`
	Muted  bool   `json:"muted,omitempty"`
	// Auto marks a human seat whose turn the bot just played (they ran out of
	// time). It clears the moment they act themselves.
	Auto bool `json:"auto,omitempty"`
}

// tcmd is one input to the table actor.
type tcmd struct {
	kind   string // move | auto | leave | detach | resume | expire
	move   proto.Move
	client *Client
	seat   int
	text   string
	ms     int
	muted  bool
}

type seat struct {
	kind   string
	client *Client
	level  int
	conn   string
	// userID is who owns the seat, kept while the socket is away so the same
	// player can come back.
	userID string
	name   string
	avatar string
	muted  bool
	ready  bool
	auto   bool
}

// Table is one live game. Its state is owned by a single goroutine; nothing
// outside the actor reads or writes the engine.
type Table struct {
	id       string
	game     engine.Game
	hub      *Hub
	log      *slog.Logger
	seats    [4]*seat
	botLevel int
	rev      uint64
	inbox    chan tcmd
	timer    *time.Timer
	done     chan struct{}
	stopOnce sync.Once

	turnTime   time.Duration
	botDelay   time.Duration
	roundDelay time.Duration
	trickDelay time.Duration

	// Room state. A waiting room holds humans only; bots are added when the
	// host starts it.
	locks    roomLocks
	code     string
	password string // sha256 hex, empty means open
	// matchTargets is the engine's matchTargetPoints, applied when the engine is
	// rebuilt at start.
	matchTargets int
	hostSeat     int
	waiting      bool
	started      bool

	graceDur time.Duration
	grace    [4]*time.Timer
	lastChat [4]time.Time
	nextLive [4]time.Time

	// turnDeadline is the moment the acting human is auto-played. Zero when a
	// bot is thinking, since nobody needs a clock for that.
	turnDeadline time.Time

	// AvatarFn resolves an account's portrait. It is consulted whenever a seat
	// has none of its own, so the table never shows a stale empty face.
	AvatarFn func(userID string) string
}

func newTable(h *Hub, id string, turn, botDelay, roundDelay, trickDelay time.Duration, level int) *Table {
	g, err := engine.New("hokm", nil, "")
	if err != nil {
		// The registry is static; a failure here is a programming error.
		panic("realtime: cannot create a hokm game: " + err.Error())
	}
	return &Table{
		id:           id,
		game:         g,
		hub:          h,
		log:          h.log,
		botLevel:     level,
		matchTargets: 7,
		inbox:        make(chan tcmd, 64),
		done:         make(chan struct{}),
		turnTime:     turn,
		botDelay:     botDelay,
		roundDelay:   roundDelay,
		trickDelay:   trickDelay,
		graceDur:     h.ReconnectGrace,
		AvatarFn:     h.AvatarOf,
	}
}

// firstHuman returns the lowest seat still held by a person, or 0.
func (t *Table) firstHuman() int {
	for i, s := range t.seats {
		if s != nil && s.client != nil {
			return i
		}
	}
	return 0
}

// freeSeat returns the lowest unoccupied seat, or -1.
func (t *Table) freeSeat() int {
	for i := range t.seats {
		if t.seats[i] == nil {
			return i
		}
	}
	return -1
}

// broadcastLobby tells everyone in a waiting room who has arrived.
func (t *Table) broadcastLobby() {
	info := t.seatInfo()
	for i, s := range t.seats {
		if s == nil || s.client == nil {
			continue
		}
		s.client.sendJSON(frame{
			T:                 "lobby",
			Table:             t.id,
			RoomCode:          t.code,
			Seat:              i,
			You:               i,
			Seats:             info,
			Host:              i == t.hostSeat,
			HostSeat:          t.hostSeat,
			Started:           false,
			TurnSeconds:       int(t.turnTime.Seconds()),
			MatchTargetPoints: t.matchTargets,
			BotLevel:          t.botLevel,
			Locked:            t.password != "",
			roomLocks:         &t.locks,
		})
	}
}

// rebuildGame recreates the engine with the room's chosen rules. Only legal
// before the first move, which is exactly when a room starts.
func (t *Table) rebuildGame() {
	cfg, err := json.Marshal(map[string]any{"matchTargetPoints": t.matchTargets})
	if err != nil {
		return
	}
	if g, err := engine.New("hokm", cfg, ""); err == nil {
		t.game = g
	}
}

// startWithBots fills the empty seats and begins play. Called when the host
// presses start, that is what keeps a two-player room playable.
func (t *Table) startWithBots(level int) {
	if t.started {
		return
	}
	t.rebuildGame()
	for i := range t.seats {
		if t.seats[i] == nil {
			t.assignSeat(i, &seat{kind: KindBot, level: level, conn: ConnOnline})
		}
	}
	t.waiting = false
	t.started = true
	t.start()
}

func (t *Table) assignSeat(i int, s *seat) {
	if i < 0 || i > 3 {
		return
	}
	t.seats[i] = s
}

// start launches the actor, sends everyone the opening position and arms the
// clock.
func (t *Table) start() {
	go t.run()
	// The turn clock has to exist before the opening frame is built.
	t.advance()
	t.broadcast(nil)
}

func (t *Table) run() {
	for {
		select {
		case <-t.done:
			return
		case c := <-t.inbox:
			switch c.kind {
			case "move":
				t.onMove(c)
			case "auto":
				t.onAuto()
			case "leave":
				t.onLeave(c.client)
			case "detach":
				t.onDetach(c.client)
			case "resume":
				t.onResume(c.client)
			case "expire":
				t.onGraceExpired(c.seat)
			case "mute":
				t.setMute(c.client, c.seat, c.muted)
			case "live_audio":
				t.onLiveAudio(c)
			case "chat":
				t.onChat(c)
			case "voice":
				t.onVoice(c)
			}
		}
	}
}

// push delivers a command without ever blocking a closed table.
func (t *Table) push(c tcmd) {
	select {
	case t.inbox <- c:
	case <-t.done:
	}
}

func (t *Table) stop() {
	t.stopOnce.Do(func() {
		close(t.done)
		if t.timer != nil {
			t.timer.Stop()
		}
	})
}

// onMove applies a client move. The seat is taken from the connection, never
// from the payload, so a player cannot act for someone else.
func (t *Table) onMove(c tcmd) {
	seat := t.seatOf(c.client)
	if seat < 0 {
		return
	}
	m := c.move
	m.Seat = seat
	if t.seats[seat] != nil {
		t.seats[seat].auto = false
	}
	t.apply(m, c.client)
}

// onAuto advances the table on its own: a bot is thinking, a human ran out of
// time, or a scored round is waiting to roll over.
func (t *Table) onAuto() {
	if t.game.IsOver() {
		return
	}
	if t.game.Stage() == "round_end" {
		t.apply(proto.Move{Kind: proto.KindNext}, nil)
		return
	}
	seat := t.game.SeatToAct()
	if seat < 0 || t.seats[seat] == nil {
		return
	}
	// A person who let the clock run out is played for by the bot: say so.
	if t.seats[seat].kind == KindHuman {
		t.seats[seat].auto = true
	}
	level := t.seats[seat].level
	if level == 0 {
		level = t.botLevel
	}
	m, err := t.game.Bot(seat, level, time.Now().UnixNano())
	if err != nil {
		t.log.Warn("bot move failed", "table", t.id, "seat", seat, "err", err)
		return
	}
	t.apply(m, nil)
}

// onLeave hands an abandoned seat to a bot so the remaining humans can finish.
func (t *Table) onLeave(c *Client) {
	seat := t.seatOf(c)
	if seat < 0 {
		return
	}
	t.seats[seat].client = nil
	t.seats[seat].conn = ConnBotTakeover
	t.log.Info("seat handed to a bot", "table", t.id, "seat", seat)
	t.broadcast(nil)

	if t.humansLeft() == 0 {
		t.log.Info("table abandoned", "table", t.id)
		t.stop()
		t.hub.dropTable(t.id)
	}
}

// onDetach reserves a seat while its socket is gone, so the player can come
// back to the same hand instead of losing it to a bot at once.
func (t *Table) onDetach(c *Client) {
	seat := t.seatOf(c)
	if seat < 0 {
		return
	}
	s := t.seats[seat]
	s.userID = c.id
	s.client = nil
	s.conn = ConnReconnecting
	t.log.Info("seat reserved for reconnect", "table", t.id, "seat", seat, "grace", t.graceDur)
	t.broadcast(nil)

	if t.grace[seat] != nil {
		t.grace[seat].Stop()
	}
	index := seat
	t.grace[seat] = time.AfterFunc(t.graceDur, func() {
		t.push(tcmd{kind: "expire", seat: index})
	})
}

// onResume puts a returning player back in their seat and sends the position.
func (t *Table) onResume(c *Client) {
	if c == nil {
		return
	}
	for i, s := range t.seats {
		if s == nil || s.client != nil || s.userID != c.id {
			continue
		}
		if s.conn != ConnReconnecting {
			continue
		}
		s.client = c
		s.conn = ConnOnline
		c.attach(t, i)
		if t.grace[i] != nil {
			t.grace[i].Stop()
			t.grace[i] = nil
		}
		t.log.Info("player resumed", "table", t.id, "seat", i)
		t.sendState(c, i)
		t.broadcast(nil)
		return
	}
}

// onGraceExpired gives a seat up to a bot once the reconnect window closes.
func (t *Table) onGraceExpired(seat int) {
	if seat < 0 || seat > 3 || t.seats[seat] == nil {
		return
	}
	s := t.seats[seat]
	if s.client != nil || s.conn != ConnReconnecting {
		return
	}
	s.conn = ConnBotTakeover
	t.log.Info("reconnect window closed, a bot takes the seat", "table", t.id, "seat", seat)
	t.broadcast(nil)
}

func (t *Table) humansLeft() int {
	n := 0
	for _, s := range t.seats {
		if s != nil && s.client != nil {
			n++
		}
	}
	return n
}

func (t *Table) seatOf(c *Client) int {
	if c == nil {
		return -1
	}
	for i, s := range t.seats {
		if s != nil && s.client == c {
			return i
		}
	}
	return -1
}

func (t *Table) apply(m proto.Move, from *Client) {
	t.stopTimer()
	events, err := t.game.Apply(m)
	if err != nil {
		if from != nil {
			from.sendJSON(frame{T: "error", Code: proto.Code(err), Msg: err.Error()})
		}
		t.advance()
		return
	}

	t.rev++

	if t.game.IsOver() {
		t.broadcast(events)
		t.finish()
		return
	}

	// A completed trick is held on screen before the next player is asked to
	// act; otherwise the fourth card resolves before anyone sees it.
	settle := time.Duration(0)
	for _, ev := range events {
		if ev.Type == "trick_won" {
			settle = t.trickDelay
			break
		}
	}
	// Arm the next turn first: the frame below carries the clock the app draws,
	// so broadcasting before this sent a zero.
	t.advanceAfter(settle)
	t.broadcast(events)
}

// advance decides who owes the next action: a bot, a human clock, or the round
// roll-over delay.
func (t *Table) advance() { t.advanceAfter(0) }

// advanceAfter arms the next action, optionally after a pause that lets clients
// finish drawing the trick that just ended.
func (t *Table) advanceAfter(extra time.Duration) {
	if t.game.IsOver() {
		return
	}
	if t.game.Stage() == "round_end" {
		t.timer = time.AfterFunc(t.roundDelay, func() { t.push(tcmd{kind: "auto"}) })
		return
	}
	seat := t.game.SeatToAct()
	if seat < 0 || t.seats[seat] == nil {
		return
	}
	s := t.seats[seat]
	t.turnDeadline = time.Time{}
	if s.kind == KindBot || s.conn == ConnBotTakeover {
		t.timer = time.AfterFunc(extra+t.botDelay, func() { t.push(tcmd{kind: "auto"}) })
		return
	}
	t.turnDeadline = time.Now().Add(extra + t.turnTime)
	t.timer = time.AfterFunc(extra+t.turnTime, func() { t.push(tcmd{kind: "auto"}) })
}

func (t *Table) stopTimer() {
	if t.timer != nil {
		t.timer.Stop()
		t.timer = nil
	}
	t.turnDeadline = time.Time{}
}

// stateFrame is one seat's authoritative position.
func (t *Table) stateFrame(seat int, events []proto.Event) frame {
	f := frame{
		T:         "state",
		Host:      t.code != "" && seat == t.hostSeat,
		HostSeat:  t.hostSeat,
		roomLocks: &t.locks,
		Rev:       t.rev,
		Table:     t.id,
		You:       seat,
		Seat:      seat,
		Phase:     t.game.Stage(),
		View:      t.game.View(seat),
		Evs:       events,
		Seats:     t.seatInfo(),
		Over:      t.game.IsOver(),
	}
	if !t.turnDeadline.IsZero() {
		if left := time.Until(t.turnDeadline).Milliseconds(); left > 0 {
			f.TurnEndsInMs = left
		}
	}
	return f
}

// sendState pushes the current position to one socket, used when a player
// resumes and must catch up immediately.
func (t *Table) sendState(c *Client, seat int) {
	if c != nil {
		c.sendJSON(t.stateFrame(seat, nil))
	}
}

// onChat relays a message to everyone at the table. It is deliberately small:
// no history, one message per seat every 700ms, 120 characters.
func (t *Table) onChat(c tcmd) {
	if t.locks.ChatLocked {
		c.client.sendJSON(frame{T: "error", Code: "chat_locked", Msg: "گفتگوی متنی در این اتاق بسته است"})
		return
	}
	seat := t.seatOf(c.client)
	if seat < 0 {
		return
	}
	if t.seats[seat].muted {
		c.client.sendJSON(frame{T: "error", Code: "muted", Msg: "میزبان صدای تو را بسته است"})
		return
	}
	text := strings.TrimSpace(c.text)
	if text == "" {
		return
	}
	if runes := []rune(text); len(runes) > 120 {
		text = string(runes[:120])
	}
	if time.Since(t.lastChat[seat]) < 700*time.Millisecond {
		return
	}
	t.lastChat[seat] = time.Now()

	from := t.seats[seat].name
	if from == "" {
		from = "بازیکن"
	}
	for i, s := range t.seats {
		if s == nil || s.client == nil {
			continue
		}
		s.client.sendJSON(frame{T: "chat", Seat: seat, From: from, Text: text})
		_ = i
	}
}

func (t *Table) onLiveAudio(c tcmd) {
	seat := t.seatOf(c.client)
	if seat < 0 || c.client.currentTable() != t || t.game.IsOver() {
		return
	}
	sender := t.seats[seat]
	if sender.kind != KindHuman || sender.conn != ConnOnline || sender.muted {
		return
	}
	now := time.Now()
	next := t.nextLive[seat]
	const interval = 100 * time.Millisecond
	const burst = 3
	if now.Add((burst - 1) * interval).Before(next) {
		return
	}
	if now.After(next) {
		next = now
	}
	t.nextLive[seat] = next.Add(interval)
	msg := map[string]any{"t": "live_audio", "seat": seat, "text": c.text}
	for i, s := range t.seats {
		if i != seat && s != nil && s.kind == KindHuman && s.conn == ConnOnline && s.client != nil && s.client.currentTable() == t {
			s.client.sendJSON(msg)
		}
	}
}

// onVoice relays a recorded clip's reference. The audio itself goes through the
// HTTP upload; the table only carries who spoke and how long.
func (t *Table) onVoice(c tcmd) {
	if t.locks.VoiceLocked {
		c.client.sendJSON(frame{T: "error", Code: "voice_locked", Msg: "پیام صوتی در این اتاق بسته است"})
		return
	}
	seat := t.seatOf(c.client)
	if seat < 0 {
		return
	}
	if t.seats[seat].muted {
		c.client.sendJSON(frame{T: "error", Code: "muted", Msg: "میزبان صدای تو را بسته است"})
		return
	}
	if c.ms < 0 || c.ms > 30000 || !validVoiceID(c.text) {
		return
	}
	if time.Since(t.lastChat[seat]) < 400*time.Millisecond {
		return
	}
	t.lastChat[seat] = time.Now()

	from := t.seats[seat].name
	if from == "" {
		from = "بازیکن"
	}
	for _, s := range t.seats {
		if s == nil || s.client == nil {
			continue
		}
		s.client.sendJSON(frame{
			T: "voice", Seat: seat, From: from, Text: c.text, Ms: c.ms,
		})
	}
}

// validVoiceID keeps the relay to ids the upload endpoint could have produced.
func validVoiceID(id string) bool {
	if len(id) != 24 {
		return false
	}
	for _, r := range id {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') {
			return false
		}
	}
	return true
}

// broadcast sends each human their own redacted view. Bots have no socket.
func (t *Table) broadcast(events []proto.Event) {
	for i, s := range t.seats {
		if s == nil || s.client == nil {
			continue
		}
		s.client.sendJSON(t.stateFrame(i, events))
	}
}

func (t *Table) seatInfo() []seatInfo {
	out := make([]seatInfo, 0, 4)
	for i, s := range t.seats {
		if s == nil {
			continue
		}
		avatar := s.avatar
		if avatar == "" && s.userID != "" && t.AvatarFn != nil {
			avatar = t.AvatarFn(s.userID)
			if avatar != "" {
				s.avatar = avatar
			}
		}
		out = append(out, seatInfo{
			Seat: i, Kind: s.kind, Conn: s.conn, Name: s.name,
			Ready: s.ready, UserID: s.userID, Auto: s.auto, Avatar: avatar,
			Muted: s.muted,
		})
	}
	return out
}

func (t *Table) finish() {
	t.broadcast(nil)
	for _, s := range t.seats {
		if s == nil || s.client == nil {
			continue
		}
		s.client.sendJSON(frame{T: "table_end", Table: t.id})
		s.client.detach()
	}
	t.hub.dropTable(t.id)
	time.AfterFunc(30*time.Second, t.stop)
}
