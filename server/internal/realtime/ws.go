package realtime

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"

	"hokm/engine/proto"
)

// Client is one socket. Its table and queue fields are guarded by mu because the
// HTTP layer, the read loop and the table actor all touch them.
type Client struct {
	hub  *Hub
	conn *websocket.Conn
	id   string
	send chan []byte

	mu       sync.Mutex
	table    *Table
	seat     int
	level    int
	queued   bool
	since    time.Time
	isClosed bool
}

// ServeWS authenticates with a one-shot ticket and takes over the connection.
func (h *Hub) ServeWS(w http.ResponseWriter, r *http.Request) {
	ticket := r.URL.Query().Get("ticket")
	claims, err := h.signer.Verify(ticket, TokenTicket)
	if err != nil {
		http.Error(w, "unauthorized: "+err.Error(), http.StatusUnauthorized)
		return
	}

	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		OriginPatterns:  []string{"*"},
		CompressionMode: websocket.CompressionDisabled,
	})
	if err != nil {
		return
	}
	conn.SetReadLimit(64 << 10)

	c := &Client{hub: h, conn: conn, id: claims.Sub, send: make(chan []byte, 64)}

	// A socket that belongs to a seat inside its reconnect window gets it back.
	h.resumeOnConnect(c)

	ctx := r.Context()
	go c.writeLoop(ctx)
	c.readLoop(ctx)
}

func (c *Client) readLoop(ctx context.Context) {
	defer c.hub.onClose(c)

	for {
		typ, data, err := c.conn.Read(ctx)
		if err != nil {
			return
		}
		if typ != websocket.MessageText {
			continue
		}

		var in struct {
			roomLockOptions
			T             string          `json:"t"`
			Level         int             `json:"level"`
			Code          string          `json:"code"`
			Password      string          `json:"password"`
			Name          string          `json:"name"`
			Text          string          `json:"text"`
			Ready         bool            `json:"ready"`
			Force         bool            `json:"force"`
			TurnSeconds   int             `json:"turnSeconds"`
			Targets       int             `json:"matchTargetPoints"`
			BotLevel      int             `json:"botLevel"`
			ClearPassword bool            `json:"clearPassword"`
			Avatar        string          `json:"avatar"`
			Seat          int             `json:"seat"`
			Muted         bool            `json:"muted"`
			B             int             `json:"b"`
			Ms            int             `json:"ms"`
			Move          json.RawMessage `json:"move"`
		}
		if err := json.Unmarshal(data, &in); err != nil {
			c.sendJSON(frame{T: "error", Code: "bad_frame", Msg: "invalid JSON"})
			continue
		}

		switch in.T {
		case "queue":
			c.hub.enqueue(c, in.Level)
		case "leave_queue":
			c.hub.dequeue(c)
			c.sendJSON(frame{T: "queue_left"})
		case "create":
			c.hub.createRoom(c, in.Level, in.Password, in.roomLockOptions)
		case "join":
			c.hub.joinRoom(c, in.Code, in.Password)
		case "start":
			c.hub.startRoom(c, in.Force)
		case "ready":
			c.hub.setReady(c, in.Ready)
		case "rename":
			c.hub.rename(c, in.Name)
		case "swap":
			c.hub.swapSeats(c, in.Seat, in.B)
		case "shuffle":
			c.hub.shuffleSeats(c)
		case "mute":
			c.hub.setMute(c, in.Seat, in.Muted)
		case "live_audio":
			const chunkBytes = 16000 * 2 / 10
			if len(in.Text) != base64.StdEncoding.EncodedLen(chunkBytes) {
				continue
			}
			pcm, err := base64.StdEncoding.Strict().DecodeString(in.Text)
			if err != nil || len(pcm) != chunkBytes {
				continue
			}
			c.hub.relay(tcmd{kind: in.T, client: c, text: in.Text})
		case "chat", "voice":
			c.hub.relay(tcmd{kind: in.T, client: c, text: in.Text, ms: in.Ms})
		case "avatar":
			c.hub.setAvatar(c, in.Avatar)
		case "options":
			// Password is shared with "join", so its absence is signalled by an
			// explicit clear flag rather than by an empty string.
			var pw *string
			if in.Password != "" {
				value := in.Password
				pw = &value
			} else if in.ClearPassword {
				empty := ""
				pw = &empty
			}
			c.hub.setOptions(c, in.TurnSeconds, in.Targets, in.BotLevel, pw, in.roomLockOptions)
		case "move":
			var m proto.Move
			if err := json.Unmarshal(in.Move, &m); err != nil {
				c.sendJSON(frame{T: "error", Code: "bad_frame", Msg: "invalid move"})
				continue
			}
			t := c.currentTable()
			if t == nil {
				c.sendJSON(frame{T: "error", Code: "no_table", Msg: "join a table first"})
				continue
			}
			t.push(tcmd{kind: "move", move: m, client: c})
		case "ping":
			c.sendJSON(frame{T: "pong"})
		}
	}
}

func (c *Client) writeLoop(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case msg := <-c.send:
			wctx, cancel := context.WithTimeout(ctx, 5*time.Second)
			err := c.conn.Write(wctx, websocket.MessageText, msg)
			cancel()
			if err != nil {
				return
			}
		}
	}
}

// sendJSON never blocks: a slow phone must not stall a table.
func (c *Client) sendJSON(v any) {
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	c.mu.Lock()
	closed := c.isClosed
	c.mu.Unlock()
	if closed {
		return
	}
	select {
	case c.send <- b:
	default:
		c.hub.log.Warn("dropping frame for a slow client", "client", c.id)
	}
}

func (c *Client) attach(t *Table, seat int) {
	c.mu.Lock()
	c.table, c.seat = t, seat
	c.mu.Unlock()
}

func (c *Client) detach() {
	c.mu.Lock()
	c.table = nil
	c.seat = -1
	c.mu.Unlock()
}

func (c *Client) currentTable() *Table {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.table
}

func (c *Client) isQueued() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.queued
}

func (c *Client) setQueue(level int, at time.Time) {
	c.mu.Lock()
	c.queued, c.level, c.since = true, level, at
	c.mu.Unlock()
}

func (c *Client) clearQueue() {
	c.mu.Lock()
	c.queued = false
	c.mu.Unlock()
}

func (c *Client) queueLevel() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.level
}

func (c *Client) queuedSince() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.since
}

func (c *Client) markClosed() {
	c.mu.Lock()
	c.isClosed = true
	c.mu.Unlock()
}
