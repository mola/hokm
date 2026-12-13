# Protocol

Two surfaces exist: the **bridge** (implemented, used by the app for offline play
and by the server in-process) and the **network protocol** (planned).

## Bridge

Every call takes and returns JSON text so the same package binds through
gomobile to Android and compiles to WASM for the web client. A document is
`{"game":"hokm","state":{...}}`; the client treats `state` as opaque.

### `GamesJSON()`

```json
{"ok": true, "games": ["hokm"]}
```

### `OpenJSON(req)`

```json
{"game": "hokm", "config": {"matchTargetPoints": 7}, "seed": "<64 hex chars>"}
```

Seed may be omitted to get a random match; pass it to replay a match. Response:

```json
{"ok": true, "doc": {"game": "hokm", "state": {}}, "view": {...}}
```

### `BotJSON(req)`

```json
{"doc": {...}, "seat": 2, "level": 3, "seed": 7}
```

Returns the move, not applied: `{"ok": true, "move": {"kind": "play", "seat": 2,
"card": "ST"}}`. `level` is 1 easy, 2 normal, 3 hard. Bots never see hidden
cards: they are given the same view a human seat gets.

### `ApplyJSON(req)`

```json
{"doc": {...}, "move": {"kind": "play", "seat": 2, "card": "ST"}}
```

Returns the new document, the events produced and the mover's view:

```json
{"ok": true, "doc": {...}, "events": [{"type": "card_played", "seat": 2, "card": "ST"}], "view": {...}}
```

Rejection:

```json
{"ok": false, "code": "illegal_move", "error": "H5 is not legal here"}
```

Stable codes: `wrong_phase`, `not_your_turn`, `card_not_in_hand`,
`illegal_move`, `match_over`, `bad_card`, `bad_suit`, `bad_move`, `bad_state`.

### `ViewJSON`, `LegalJSON`, `CommitmentJSON`, `RevealJSON`

`ViewJSON` returns the redacted view for one seat. `LegalJSON` returns card codes
the seat may play. `CommitmentJSON` returns the pre-play deck hash;
`RevealJSON` returns the round seed once the round is scored, and stays empty
during play.

### Move kinds

| Kind | Used by | Payload |
|---|---|---|
| `hokm` | Hokm | `suit` |
| `play` | all card games | `card` |
| `next` | all | — (advance past a scored round) |
| `bid`, `pass` | Shelem (reserved) | `number` |

## Network protocol (implemented)

Sockets authenticate with a one-shot ticket, never with the session token in a
URL:

```
POST /v1/auth/guest       {"deviceId": "..."}      -> {"userId", "accessToken", "expiresIn"}
POST /v1/realtime/ticket  Authorization: Bearer …  -> {"url": "ws://…/v1/ws", "ticket", "expiresIn": 30}
GET  /v1/ws?ticket=…                               -> upgrade
```

Both tokens are HMAC-SHA256 signed (`v1.<payload>.<mac>`), carry an expiry, and
are separated by kind so a ticket cannot be replayed against the REST API. The
subject is a guest identity derived from the device; the account system will
replace the subject, not the mechanism.

### Client → server

| Frame | Meaning |
|---|---|
| `{"t":"queue","level":2}` | join matchmaking (level is the bot difficulty used if the queue fills with bots) |
| `{"t":"create","level":2,"password":"1234"}` | open a private room; the reply carries a 6-character code |
| `{"t":"join","code":"AB12CD","password":"1234"}` | join a room by code |
| `{"t":"start"}` | host only: fill the empty seats with bots and begin; refused with `not_ready` while another player is not ready |
| `{"t":"ready","ready":true}` | mark yourself ready in the lobby |
| `{"t":"mute","seat":2,"muted":true}` | host only: closes a seat's chat and voice |
| `{"t":"voice","text":"<clip id>","ms":2400}` | relay a recorded clip to the table |
| `{"t":"rename","name":"ابراهیم"}` | change your seat name; the server persists it on the account |
| `{"t":"leave_queue"}` | leave matchmaking |
| `{"t":"move","move":{"kind":"play","card":"H7"}}` | play a card |
| `{"t":"move","move":{"kind":"hokm","suit":"S"}}` | choose trump |
| `{"t":"ping"}` | keepalive |

The **seat is taken from the connection, never from the payload**: a client
cannot act for another player even if it sends `"seat":3`.

### Server → client

| Frame | Meaning |
|---|---|
| `{"t":"queued","level":2}` | in the queue |
| `{"t":"room","roomCode":"U8CXDX","seat":0,"host":true,"seats":[…]}` | you are in a room; `roomCode` is the join code |
| `{"t":"lobby","roomCode":"U8CXDX","seats":[…],"host":false}` | someone joined or left a waiting room |
| `{"t":"table","table":"…","seat":0,"seats":[…]}` | matched; `seat` is always present, including 0 |
| `{"t":"state","rev":7,"you":0,"phase":"play","view":{…},"seats":[…],"evs":[…]}` | authoritative position for that seat, plus the events since the last frame |
| `{"t":"table_end"}` | the match finished |
| `{"t":"error","code":"illegal_move","msg":"…"}` | move rejected, same codes as the bridge |
| `{"t":"pong"}` | keepalive |

`seats` labels every participant as `human` or `bot`, with a connection state
(`online`, `bot_takeover`). The UI is required to show it: opponents are never
disguised as people.

### Rooms

A room is a table that exists before play. Its code is six characters from an
alphabet without I/O/0/1 (so it survives being read aloud), the password is
stored as a SHA-256 digest and is optional, and the host is whoever created it.
Seats fill as people join. Each human can rename themselves and mark ready; the
host cannot start until every other human is ready (`not_ready` otherwise), and a
full room of four ready humans starts itself. Bots take the seats still empty
when the host starts. A room that empties is discarded, and the host role moves
to the next human if the host leaves — the remaining player then sees the start
button. Seat frames carry `name`, `ready`, `hostSeat` and per-recipient `host`, so
a guest knows who is hosting without guessing.

### Rules of the live table

- One goroutine owns each table and its engine. Input arrives on a channel, so
  there is no lock around the rules and no half-applied state to observe.
- Bots act on the server with a short delay; a human who runs out of the turn
  clock is played for by the same policy.
- Rounds roll over server-side after a short pause; clients do not send `next`.
- A dropped socket **reserves the seat for 45 seconds**. The seat reports
  `conn: "reconnecting"`, a bot plays its turns meanwhile, and a new socket for
  the same account is handed the seat back with a fresh `state` (no table id is
  needed: every connection offers itself to every table). When the window
  closes the seat reports `bot_takeover`.
- A queue that cannot fill within the bot-fill window (15 s by default) gets
  bots, and the table says so.
- The bridge pins the view to one seat (`"seat"` on open, `"viewSeat"` on apply).
  Without it the returned view follows whoever moved last, and a client that
  trusts `you` starts playing the wrong hand and runs the game on its own.

## Accounts, friends, tournaments

### Voice messages

`POST /v1/voice` takes one `multipart/form-data` field `audio` (up to 512 KB,
sniffed as m4a/ogg/webm/mp3; anything else is `415`) and answers
`{"id","url"}`. The file lands in `HOKM_VOICE_DIR` (default `data/voice`) under a
24-character id, and `GET /v1/voice/{id}` serves it back. The table itself only
relays the id and the duration (`{"t":"voice","seat","from","text","ms"}`), so
the socket stays small and each listener fetches the clip once.

The host may silence a seat with `{"t":"mute"}`; a muted seat gets `muted` on
chat and voice but keeps playing its cards, and every client sees the flag.

### Phone and Google login

`POST /v1/auth/otp/request {"phone":"09123456789"}` normalises the number
(`+98…`, Persian digits and separators all work), throttles to one code every
45 seconds, stores a **sha256 hash** of a six-digit code with a ten-minute
expiry, and sends it through Asanak (`HOKM_ASANAK_USERNAME/PASSWORD/SOURCE`).
With no SMS configured it returns `devCode` in the response instead, which is how
the app is testable on a dev machine.

`POST /v1/auth/otp/verify {"challengeId","code"}` allows five wrong attempts,
makes the code single-use, and then opens the account. If the request carries a
**guest** bearer token, the phone identity is attached to that same account, so a
player keeps their name and friends instead of getting a second account.

`POST /v1/auth/google {"idToken"}` verifies the token against
`HOKM_GOOGLE_CLIENT_ID` and does the same find-or-upgrade. Without that variable
the endpoint answers `503 google_unconfigured` rather than failing mysteriously.

Guest login creates a real account: `POST /v1/auth/guest` returns a user id, a
display name and an eight-character friend code, and the access token carries
that user id.

| Route | Meaning |
|---|---|
| `GET /v1/me` | your id, name and friend code |
| `GET /v1/friends` | accepted friends plus pending requests with their direction |
| `POST /v1/friends/requests` `{"code":"LCKMJNEQ"}` | request by code; a pending request from the other side is accepted instead |
| `POST /v1/friends/requests/{id}/accept|decline` | answer a request (addressee only) |
| `DELETE /v1/friends/{id}` | remove, mutually |
| `GET /v1/tournaments` | everything starting in the next window, with status and your registration |
| `POST /v1/tournaments` | create; starts must be in the future |
| `POST|DELETE /v1/tournaments/{id}/register` | join or leave; capacity and duplicates are refused |

Tournament status is derived from the clock (`upcoming`, `closed`, `running`,
`finished`), so no job has to flip it. Entry fees are refused until the wallet
ledger is wired to purchases, rather than silently taking coins.

## REST conventions (implemented in `server/internal/httpx`)

- `v1` in the path; versioned separately from the app build.
- Errors: `application/problem+json`, `status`, `code`, `detail`, `requestId`.
- `X-Request-Id` accepted from upstream or minted, echoed on every response and
  present in the access log line.
- Pagination: `?cursor=&limit=` returning `nextCursor`.
- Money mutations require `Idempotency-Key`; the ledger has a unique index on it,
  so a retry cannot double-credit.
