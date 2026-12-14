package realtime

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Seat kinds, shown to every player: bots are never disguised as humans.
const (
	KindHuman = "human"
	KindBot   = "bot"

	ConnOnline       = "online"
	ConnReconnecting = "reconnecting"
	ConnBotTakeover  = "bot_takeover"
)

// Hub owns the queue and the live tables.
type Hub struct {
	signer *Signer
	log    *slog.Logger

	mu      sync.Mutex
	clients map[*Client]struct{}
	tables  map[string]*Table
	rooms   map[string]*Table // by join code
	waiting []*Client

	// Tunables. Tests shrink them; production uses the defaults.
	BotFillAfter time.Duration
	TurnTime     time.Duration
	BotDelay     time.Duration
	RoundDelay   time.Duration
	// TrickDelay keeps a completed trick on screen before the next card is
	// asked for. Without it the fourth card resolves invisibly.
	TrickDelay time.Duration
	// ReconnectGrace is how long a dropped seat is held for its owner.
	ReconnectGrace time.Duration

	// NameOf and SaveName bridge to the account store. Both are optional: a hub
	// without them still plays, seats just show a generic name.
	NameOf     func(userID string) string
	SaveName   func(userID, name string) error
	AvatarOf   func(userID string) string
	SaveAvatar func(userID, avatar string) error

	stopOnce sync.Once
	closed   chan struct{}
}

// NewHub starts the queue pump. It must be created once per process.
func NewHub(signer *Signer, logger *slog.Logger) *Hub {
	if logger == nil {
		logger = slog.Default()
	}
	h := &Hub{
		signer:         signer,
		log:            logger,
		clients:        make(map[*Client]struct{}),
		tables:         make(map[string]*Table),
		rooms:          make(map[string]*Table),
		BotFillAfter:   15 * time.Second,
		TurnTime:       25 * time.Second,
		BotDelay:       900 * time.Millisecond,
		RoundDelay:     3 * time.Second,
		TrickDelay:     1100 * time.Millisecond,
		ReconnectGrace: 45 * time.Second,
		closed:         make(chan struct{}),
	}
	go h.fillLoop()
	return h
}

// SetTimings adjusts the queue and turn clocks. It takes the hub lock, which is
// the one thing the pump reads them under, so calling it while traffic flows is
// safe. Values are copied into a table when it is created.
func (h *Hub) SetTimings(botFillAfter, turnTime, botDelay, roundDelay, trickDelay time.Duration) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.BotFillAfter = botFillAfter
	h.TurnTime = turnTime
	h.BotDelay = botDelay
	h.RoundDelay = roundDelay
	h.TrickDelay = trickDelay
}

// SetReconnectGrace changes how long a seat waits for its player to return.
func (h *Hub) SetReconnectGrace(d time.Duration) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.ReconnectGrace = d
}

// Close stops the queue pump.
func (h *Hub) Close() {
	h.stopOnce.Do(func() { close(h.closed) })
}

// enqueue adds a player to matchmaking and matches immediately if a table can
// be filled.
func (h *Hub) enqueue(c *Client, level int) {
	if level < 1 || level > 3 {
		level = 2
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	if c.isQueued() {
		return
	}
	c.setQueue(level, time.Now())
	// A player who is already at a table leaves it before queueing again.
	if t := c.currentTable(); t != nil {
		t.push(tcmd{kind: "leave", client: c})
		c.detach()
	}
	h.waiting = append(h.waiting, c)
	c.sendJSON(frame{T: "queued", Level: level})
	h.tryMatchLocked()
}

// dequeue removes a player from the queue, if present.
func (h *Hub) dequeue(c *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.removeLocked(c)
}

func (h *Hub) removeLocked(c *Client) {
	for i, w := range h.waiting {
		if w == c {
			h.waiting = append(h.waiting[:i], h.waiting[i+1:]...)
			c.clearQueue()
			return
		}
	}
}

// tryMatchLocked fills a table whenever four players are waiting.
func (h *Hub) tryMatchLocked() {
	for len(h.waiting) >= 4 {
		group := append([]*Client(nil), h.waiting[:4]...)
		h.waiting = h.waiting[4:]
		h.startTableLocked(group)
	}
}

func (h *Hub) humanSeat(c *Client) *seat {
	return &seat{
		kind: KindHuman, client: c, conn: ConnOnline,
		name: h.displayName(c.id), userID: c.id, avatar: h.avatarOf(c.id),
	}
}

// startTableLocked opens a table for the given humans and fills the rest with
// bots. Callers hold h.mu.
func (h *Hub) startTableLocked(clients []*Client) {
	if len(clients) == 0 {
		return
	}
	level := clients[0].queueLevel()
	t := newTable(h, newTableID(), h.TurnTime, h.BotDelay, h.RoundDelay, h.TrickDelay, level)
	for i, c := range clients {
		c.clearQueue()
		t.assignSeat(i, h.humanSeat(c))
		c.attach(t, i)
	}
	for i := len(clients); i < 4; i++ {
		t.assignSeat(i, &seat{kind: KindBot, level: level, conn: ConnOnline})
	}

	h.tables[t.id] = t
	for i, c := range clients {
		c.sendJSON(frame{T: "table", Table: t.id, Seat: i, You: i, Seats: t.seatInfo()})
	}
	h.log.Info("table created", "table", t.id, "humans", len(clients), "level", level)
	t.start()
}

// fillLoop turns impatient queueers into bot tables, so nobody waits forever.
func (h *Hub) fillLoop() {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-h.closed:
			return
		case <-ticker.C:
			h.mu.Lock()
			now := time.Now()
			for len(h.waiting) > 0 {
				c := h.waiting[0]
				if now.Sub(c.queuedSince()) < h.BotFillAfter {
					break
				}
				h.waiting = h.waiting[1:]
				h.startTableLocked([]*Client{c})
			}
			h.mu.Unlock()
		}
	}
}

// dropTable forgets a finished table.
func (h *Hub) dropTable(id string) {
	h.mu.Lock()
	delete(h.tables, id)
	h.mu.Unlock()
}

// onClose cleans up after a socket dies: leave the queue and hand the seat to a
// bot so the other players are not stranded.
// resumeOnConnect offers a new socket to every table, so a player who dropped
// gets their seat back without the client having to know the table id.
func (h *Hub) resumeOnConnect(c *Client) {
	h.mu.Lock()
	h.clients[c] = struct{}{}
	tables := make([]*Table, 0, len(h.tables))
	for _, t := range h.tables {
		tables = append(tables, t)
	}
	h.mu.Unlock()
	for _, t := range tables {
		t.push(tcmd{kind: "resume", client: c})
	}
}

func (h *Hub) relay(cmd tcmd) {
	h.mu.Lock()
	t := cmd.client.currentTable()
	if t == nil {
		h.mu.Unlock()
		cmd.client.sendJSON(frame{T: "error", Code: "no_table", Msg: "join a table first"})
		return
	}
	if cmd.kind == "live_audio" && (!t.started || !t.locks.LiveAudio) {
		h.mu.Unlock()
		return
	}
	if !t.waiting {
		h.mu.Unlock()
		t.push(cmd)
		return
	}
	defer h.mu.Unlock()
	if cmd.kind == "chat" {
		t.onChat(cmd)
	} else {
		t.onVoice(cmd)
	}
}

func (h *Hub) CanUploadVoice(userID string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	seated := false
	for c := range h.clients {
		if c.id != userID {
			continue
		}
		if t := c.currentTable(); t != nil {
			if t.locks.VoiceLocked {
				return false
			}
			seated = true
		}
	}
	return seated
}

func (h *Hub) onClose(c *Client) {
	h.mu.Lock()
	delete(h.clients, c)
	h.mu.Unlock()
	h.dequeue(c)

	t := c.currentTable()
	if t != nil {
		h.mu.Lock()
		waiting := t.waiting
		h.mu.Unlock()

		if waiting {
			// A room that has not started has no actor to hand the seat to a
			// bot, so the seat is simply freed and the host role moves on.
			h.mu.Lock()
			seat := t.seatOf(c)
			if seat >= 0 {
				t.seats[seat] = nil
				c.detach()
				if seat == t.hostSeat {
					t.hostSeat = t.firstHuman()
				}
				if t.humansLeft() == 0 {
					delete(h.rooms, t.code)
					delete(h.tables, t.id)
					t.stop()
				} else {
					t.broadcastLobby()
				}
			}
			h.mu.Unlock()
		} else {
			// Reserve the seat: the player may be on a dying network, not gone.
			t.push(tcmd{kind: "detach", client: c})
		}
	}
	c.markClosed()
}

// roomAlphabet avoids characters that are read wrong aloud: no I, O, 0 or 1.
const roomAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

func newRoomCode() string {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("realtime: no entropy for a room code")
	}
	out := make([]byte, len(b))
	for i, v := range b {
		out[i] = roomAlphabet[int(v)%len(roomAlphabet)]
	}
	return string(out)
}

// hashRoomPassword keeps the room password out of memory dumps and logs. It is
// a door code, not an account credential.
func hashRoomPassword(pw string) string {
	if pw == "" {
		return ""
	}
	sum := sha256.Sum256([]byte("hokm-room:" + pw))
	return hex.EncodeToString(sum[:])
}

// createRoom opens a private table that waits for friends. The host is seat 0.
// displayName is the name to show on a seat.
func (h *Hub) displayName(userID string) string {
	if h.NameOf != nil {
		if n := strings.TrimSpace(h.NameOf(userID)); n != "" {
			return n
		}
	}
	return "بازیکن"
}

// setReady marks a player ready for the lobby and tells the room.
func (h *Hub) setReady(c *Client, ready bool) {
	t := c.currentTable()
	if t == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if !t.waiting {
		return
	}
	if seat := t.seatOf(c); seat >= 0 {
		t.seats[seat].ready = ready
		t.broadcastLobby()
	}
}

// rename changes the player's seat name and persists it. Only a waiting room
// accepts a rename; mid-game labels stay put.
func (h *Hub) rename(c *Client, raw string) {
	name := strings.TrimSpace(raw)
	if runes := []rune(name); len(runes) < 2 || len(runes) > 24 {
		c.sendJSON(frame{T: "error", Code: "bad_name", Msg: "نام باید بین ۲ تا ۲۴ حرف باشد"})
		return
	}
	if h.SaveName != nil {
		if err := h.SaveName(c.id, name); err != nil {
			c.sendJSON(frame{T: "error", Code: "internal", Msg: "ذخیره نام ممکن نشد"})
			return
		}
	}

	t := c.currentTable()
	if t == nil {
		c.sendJSON(frame{T: "renamed", Msg: name})
		return
	}
	h.mu.Lock()
	if t.waiting {
		if seat := t.seatOf(c); seat >= 0 {
			t.seats[seat].name = name
			t.broadcastLobby()
		}
	}
	h.mu.Unlock()
	c.sendJSON(frame{T: "renamed", Msg: name})
}

// avatarOf returns the account's avatar token, empty when none is chosen.
func (h *Hub) avatarOf(userID string) string {
	if h.AvatarOf == nil {
		return ""
	}
	return h.AvatarOf(userID)
}

// avatarTokens is the whole set; anything else is refused so a client cannot
// smuggle arbitrary text into everyone's seat list.
// The emoji set plus the two portrait sheets the app ships (f01…f12, g01…g12).
// ValidAvatar reports whether a token is one the app can draw.
func ValidAvatar(token string) bool { return avatarPattern.MatchString(token) }

var avatarPattern = regexp.MustCompile(`^(fox|wolf|lion|tiger|panda|owl|frog|eagle|octopus|dragon|crown|bolt|[fg]\d{2}|u[a-z0-9]{12})$`)

// setAvatar stores a choice and shows it at every seat the player holds.
func (h *Hub) setAvatar(c *Client, token string) {
	if !avatarPattern.MatchString(token) {
		c.sendJSON(frame{T: "error", Code: "bad_avatar", Msg: "این تصویر پشتیبانی نمی‌شود"})
		return
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	if h.SaveAvatar != nil {
		if err := h.SaveAvatar(c.id, token); err != nil {
			h.log.Warn("save avatar", "user", c.id, "err", err)
		}
	}
	if t := c.currentTable(); t != nil {
		if seat := t.seatOf(c); seat >= 0 {
			t.seats[seat].avatar = token
			if t.waiting {
				t.broadcastLobby()
			} else {
				t.broadcast(nil)
			}
		}
	}
	c.sendJSON(frame{T: "avatar", Avatar: token})
}

// swapSeats exchanges two seats in a waiting room, which is how the host picks
// partners: seats a and a+2 are one team, so swapping 1 with 2 pairs the two
// people differently.
func (h *Hub) swapSeats(c *Client, a, b int) {
	t := c.currentTable()
	if t == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()

	if !t.waiting {
		c.sendJSON(frame{T: "error", Code: "already_started", Msg: "بازی شروع شده است"})
		return
	}
	if t.seatOf(c) != t.hostSeat {
		c.sendJSON(frame{T: "error", Code: "not_host", Msg: "فقط میزبان چیدمان را تغییر می‌دهد"})
		return
	}
	if a < 0 || a > 3 || b < 0 || b > 3 || a == b {
		return
	}
	t.seats[a], t.seats[b] = t.seats[b], t.seats[a]
	t.hostSeat = t.seatOf(c)
	t.broadcastLobby()
	h.log.Info("seats swapped", "table", t.id, "a", a, "b", b)
}

// shuffleSeats randomises which seat each human holds, so partners are drawn.
func (h *Hub) shuffleSeats(c *Client) {
	t := c.currentTable()
	if t == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()

	if !t.waiting || t.seatOf(c) != t.hostSeat {
		return
	}
	humans := make([]*seat, 0, 4)
	for _, s := range t.seats {
		if s != nil && s.kind == KindHuman {
			humans = append(humans, s)
		}
	}
	if len(humans) < 2 {
		return
	}
	// A little Fisher-Yates; crypto randomness is not needed for seat order.
	for i := len(humans) - 1; i > 0; i-- {
		j := int(time.Now().UnixNano()+int64(i)) % (i + 1)
		humans[i], humans[j] = humans[j], humans[i]
		time.Sleep(time.Nanosecond)
	}
	next := 0
	for i := range t.seats {
		if t.seats[i] != nil && t.seats[i].kind == KindHuman {
			t.seats[i] = humans[next]
			next++
		}
	}
	t.hostSeat = t.seatOf(c)
	t.broadcastLobby()
}

// ApplyAvatar updates every seat this account holds and tells those tables. The
// profile page saves over HTTP, so without this a portrait chosen in the lobby
// would not appear until the next join.
func (h *Hub) ApplyAvatar(userID, avatar string) {
	h.mu.Lock()
	defer h.mu.Unlock()

	for _, t := range h.tables {
		changed := false
		for _, s := range t.seats {
			if s != nil && s.userID == userID && s.avatar != avatar {
				s.avatar = avatar
				changed = true
			}
		}
		if !changed {
			continue
		}
		if t.waiting {
			t.broadcastLobby()
		} else {
			t.broadcast(nil)
		}
	}
}

// setMute lets the host silence a seat. A muted seat keeps playing; only the
// chat and voice channels are closed to it.
func (h *Hub) setMute(c *Client, seat int, muted bool) {
	t := c.currentTable()
	if t == nil {
		return
	}

	h.mu.Lock()
	if !t.waiting {
		h.mu.Unlock()
		t.push(tcmd{kind: "mute", client: c, seat: seat, muted: muted})
		return
	}
	defer h.mu.Unlock()
	t.setMute(c, seat, muted)
}

func (t *Table) setMute(c *Client, seat int, muted bool) {
	if t.seatOf(c) != t.hostSeat {
		c.sendJSON(frame{T: "error", Code: "not_host", Msg: "فقط میزبان صدا را می‌بندد"})
		return
	}
	if seat < 0 || seat > 3 || t.seats[seat] == nil {
		return
	}
	t.seats[seat].muted = muted
	if t.waiting {
		t.broadcastLobby()
	} else {
		t.broadcast(nil)
	}
	t.log.Info("mute", "table", t.id, "seat", seat, "muted", muted)
}

type roomLockOptions struct {
	ChatLocked  *bool `json:"chat_locked"`
	VoiceLocked *bool `json:"voice_locked"`
	LiveAudio   *bool `json:"live_audio"`
}

func (locks *roomLocks) apply(options roomLockOptions) {
	if options.ChatLocked != nil {
		locks.ChatLocked = *options.ChatLocked
	}
	if options.VoiceLocked != nil {
		locks.VoiceLocked = *options.VoiceLocked
	}
	if options.LiveAudio != nil {
		locks.LiveAudio = *options.LiveAudio
	}
}

// setOptions lets the host change the table while it waits: the thinking clock,
// the password, where the match ends, and how strong the bots are.
func (h *Hub) setOptions(c *Client, turnSeconds, targets, botLevel int, password *string, locks roomLockOptions) {
	t := c.currentTable()
	if t == nil {
		return
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	if !t.waiting {
		c.sendJSON(frame{T: "error", Code: "already_started", Msg: "بازی شروع شده است"})
		return
	}
	if t.seatOf(c) != t.hostSeat {
		c.sendJSON(frame{T: "error", Code: "not_host", Msg: "فقط میزبان تنظیمات را تغییر می‌دهد"})
		return
	}

	if turnSeconds >= 5 && turnSeconds <= 120 {
		t.turnTime = time.Duration(turnSeconds) * time.Second
	}
	if targets >= 3 && targets <= 15 {
		t.matchTargets = targets
	}
	if botLevel >= 1 && botLevel <= 3 {
		t.botLevel = botLevel
	}
	// Absent password means "leave it as it is"; present and empty clears it.
	if password != nil {
		pw := strings.TrimSpace(*password)
		if runes := []rune(pw); len(runes) == 0 || (len(runes) >= 4 && len(runes) <= 16) {
			t.password = hashRoomPassword(pw)
		}
	}
	t.locks.apply(locks)
	t.broadcastLobby()
	h.log.Info("room options", "table", t.id, "turn", t.turnTime,
		"targets", t.matchTargets, "botLevel", t.botLevel, "locked", t.password != "")
}

// allOthersReady reports whether every human seat except the host is ready.
func (t *Table) allOthersReady() bool {
	for i, s := range t.seats {
		if s == nil || s.client == nil || i == t.hostSeat {
			continue
		}
		if !s.ready {
			return false
		}
	}
	return true
}

func (h *Hub) createRoom(c *Client, level int, password string, locks roomLockOptions) {
	if level < 1 || level > 3 {
		level = 2
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	if t := c.currentTable(); t != nil {
		t.push(tcmd{kind: "leave", client: c})
		c.detach()
	}
	h.removeLocked(c)

	code := newRoomCode()
	for h.rooms[code] != nil {
		code = newRoomCode()
	}

	t := newTable(h, newTableID(), h.TurnTime, h.BotDelay, h.RoundDelay, h.TrickDelay, level)
	t.code = code
	t.locks.apply(locks)
	t.password = hashRoomPassword(strings.TrimSpace(password))
	t.waiting = true
	t.hostSeat = 0
	t.assignSeat(0, h.humanSeat(c))
	c.attach(t, 0)

	h.tables[t.id] = t
	h.rooms[code] = t

	c.sendJSON(frame{
		roomLocks: &t.locks,
		T:         "room", Table: t.id, RoomCode: code, Seat: 0, You: 0,
		Host: true, HostSeat: t.hostSeat, Seats: t.seatInfo(),
	})
	t.broadcastLobby()
	h.log.Info("room created", "table", t.id, "code", code, "locked", t.password != "")
}

// joinRoom seats a player in an existing room by code, checking the password.
func (h *Hub) joinRoom(c *Client, code, password string) {
	h.mu.Lock()
	defer h.mu.Unlock()

	code = strings.ToUpper(strings.TrimSpace(code))
	t := h.rooms[code]
	if t == nil {
		c.sendJSON(frame{T: "error", Code: "bad_code", Msg: "اتاقی با این کد پیدا نشد"})
		return
	}
	if t.started {
		c.sendJSON(frame{T: "error", Code: "already_started", Msg: "این بازی شروع شده است"})
		return
	}
	if t.password != "" && t.password != hashRoomPassword(strings.TrimSpace(password)) {
		c.sendJSON(frame{T: "error", Code: "bad_password", Msg: "رمز اتاق درست نیست"})
		return
	}

	seatIdx := t.freeSeat()
	if seatIdx < 0 {
		c.sendJSON(frame{T: "error", Code: "room_full", Msg: "اتاق پر است"})
		return
	}

	if t2 := c.currentTable(); t2 != nil {
		t2.push(tcmd{kind: "leave", client: c})
		c.detach()
	}
	h.removeLocked(c)

	human := h.humanSeat(c)
	t.assignSeat(seatIdx, human)
	c.attach(t, seatIdx)
	h.log.Info("seat assigned", "table", t.id, "seat", seatIdx,
		"user", c.id, "name", human.name)

	c.sendJSON(frame{
		roomLocks: &t.locks,
		T:         "room", Table: t.id, RoomCode: t.code, Seat: seatIdx, You: seatIdx,
		Host: seatIdx == t.hostSeat, HostSeat: t.hostSeat, Seats: t.seatInfo(),
	})
	t.broadcastLobby()

	// A full room starts itself once everybody is ready; otherwise it waits for
	// the host.
	if t.humansLeft() == 4 && t.allOthersReady() {
		t.waiting = false
		t.started = true
		delete(h.rooms, t.code)
		t.start()
	}
}

// startRoom lets the host begin with bots filling the empty seats. With
// force=true the readiness gate is skipped, so a host is never stuck because a
// friend forgot to press ready.
func (h *Hub) startRoom(c *Client, force bool) {
	h.mu.Lock()
	defer h.mu.Unlock()

	t := c.currentTable()
	if t == nil {
		return
	}
	if t.seatOf(c) != t.hostSeat {
		c.sendJSON(frame{T: "error", Code: "not_host", Msg: "فقط میزبان میتواند بازی را شروع کند"})
		return
	}
	if !t.waiting {
		return
	}
	if !force && !t.allOthersReady() {
		c.sendJSON(frame{
			T:    "error",
			Code: "not_ready",
			Msg:  "هنوز همه آماده نیستند؛ با «شروع با ربات» می‌توانی همین حالا شروع کنی",
		})
		return
	}

	level := c.queueLevel()
	if level == 0 {
		level = 2
	}
	delete(h.rooms, t.code)
	// startWithBots owns the waiting/started transition; setting those flags
	// here made it believe the room had already begun.
	t.startWithBots(level)
	h.log.Info("room started", "table", t.id, "code", t.code, "humans", t.humansLeft())
}

func newTableID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("realtime: no entropy for table id")
	}
	return hex.EncodeToString(b[:])
}
