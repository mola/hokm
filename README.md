# Hokm platform

Persian card-game platform: Hokm today, Shelem and Pasur behind the same rules
contract. Go server, Flutter client (Android + web), no ads.

## Status

| Area | State |
|---|---|
| `engine/` Hokm rules | **done** — pure, deterministic, provably fair deal |
| Bots (easy / normal / hard) | **done** — hard bot searches sampled worlds |
| Engine JSON bridge (gomobile / WASM) | **done** — string-in/string-out |
| Server skeleton (REST, health, migrations, ORM) | **done** — Phase 0 |
| Flutter app, offline vs bots | **done** — verified playing on an API 36 emulator, see `docs/app.md` |
| Go engine bound into the APK | **done** — gomobile AAR, one implementation |
| Online play: queue, private rooms by code, WebSocket tables | **done** — 4-human match and room flow tested |
| Table UI, card themes, shop, card animation | **done** — 5 themes, local wallet (billing later) |
| Guest accounts, friends, tournaments | **done** — codes, requests, scheduling |
| Phone OTP login (Asanak), guest upgrade | **done** — test number verified on device |
| Google sign-in (server) | **done** — needs an OAuth client id to enable |
| Reconnect to a live table | **done** — 45 s seat reservation |
| Phone OTP / Google login, brackets, billing | not started |
| Billing (Google / Myket / Bazaar) | not started — see `docs/reference-apk.md` |

`go test ./...` is green; `go vet ./...` is clean.

## Layout

```
engine/cards   card primitives: deck, deterministic shuffle, trick comparison
engine/proto   wire types shared by rules, server and client (Move, Event, errors)
engine/hokm    Hokm rules, views, bots, simulation harness
engine         registry (Game interface) + JSON bridge for mobile and web
server/cmd/api the HTTP binary
server/internal/{config,httpx,httpapi,store}
docs/          rules, protocol, reference APK notes
```

## Quick start

```bash
source ~/android/hokm/scripts/env.sh   # Flutter, SDK, adb on PATH

cd ~/android/hokm
go test ./...                 # engine invariants, bots, HTTP
go run ./server/cmd/api       # listens on :8080, migrates a SQLite file

cd app
flutter test                  # widget + parsing tests
flutter run                   # on a device or emulator
flutter build apk --debug     # artifacts under app/build/app/outputs
```

The app talks to the Go engine through a method channel; the binding is rebuilt
with `scripts/build-engine.sh` (needs the NDK, already installed). Flutter setup
details, including why the AUR package is unusable, are in `docs/setup.md`.

## Distribution

```bash
./scripts/build-dist.sh          # server + web
./scripts/build-dist.sh --apk    # plus a release APK (split per ABI)
make dist ARGS=--apk
```

Produces `dist/`:

| Path | What |
|---|---|
| `dist/server/hokm-api` | static linux/amd64 binary, no runtime dependencies |
| `dist/web/` | Flutter web client, CanvasKit bundled locally (no CDN) |
| `dist/run.sh` | launcher: one process serves API + web on :8080 |
| `dist/VERSION` | commit, build time, toolchain versions |

The server serves the web bundle from `HOKM_WEB_DIR` with SPA fallback, and the
browser reaches the rules engine at `POST /v1/engine` — the same JSON bridge the
Android build calls over its method channel.

Environment (all optional):

| Variable | Default | Notes |
|---|---|---|
| `HOKM_HTTP_ADDR` | `:8080` | listen address |
| `HOKM_DB_DRIVER` | `sqlite` | `sqlite` or `postgres` |
| `HOKM_DB_DSN` | `file:hokm.db?...` | for Postgres: `postgres://user:pass@host/db` |
| `HOKM_AUTO_MIGRATE` | `true` | set false in production; run `server/migrations` |
| `HOKM_CORS_ORIGINS` | empty | comma-separated, `*` allows all |
| `HOKM_RATE_LIMIT_PER_MIN` | `600` | per client IP, 0 disables |
| `HOKM_ENV` | `dev` | `prod` tightens logging assumptions |
| `HOKM_ASANAK_USERNAME` / `_PASSWORD` / `_SOURCE` | empty | SMS login codes; empty means codes are returned by the API |
| `HOKM_GOOGLE_CLIENT_ID` | empty | enables `POST /v1/auth/google` |

Endpoints that exist:

| Route | Purpose |
|---|---|
| `GET /healthz`, `GET /readyz` | liveness, database readiness |
| `GET /v1/games`, `GET /v1/version` | registry and build info |
| `POST /v1/engine` | the rules bridge, used by the web client |
| `POST /v1/auth/guest` | signed guest session from a device id |
| `POST /v1/auth/otp/request` | send a login code (Asanak SMS) |
| `POST /v1/auth/otp/verify` | exchange the code for a session, upgrading a guest |
| `POST /v1/auth/google` | exchange a Google ID token for a session |
| `GET /v1/auth/providers` | which login methods this server supports |
| `POST /v1/realtime/ticket` | 30-second socket ticket (bearer session) |
| `GET /v1/ws?ticket=` | queue, tables and moves over one socket |
| `GET /v1/me` | your account and friend code |
| `GET/POST /v1/friends…` | list, request by code, accept, decline, remove |
| `GET/POST /v1/tournaments…` | list upcoming (Jalali in the app), create, register | Errors are `application/problem+json` with a stable `code`
and a `requestId` that matches the access log line.

## Adding a second game (Shelem)

The rules are the only thing that changes:

1. Create `engine/shelem` importing `engine/cards` and `engine/proto`.
2. Implement the `engine.Game` methods on your state type: `ID`, `Stage`,
   `SeatToAct`, `IsOver`, `LegalMoves`, `Apply`, `View`, `Snapshot`, `Bot`.
3. Register it in `engine/builtin.go` with a `New` and a `Load`.
4. Nothing else changes: the table actor, the bridge, the app and the web
   client are all generic over `engine.Game`, and `GET /v1/games` advertises it.

Shelem needs one extra move kind (`proto.KindBid`, already defined) and a
bidding stage; the scoring table is configuration, the same way Hokm's kوت bonus
is.

## Assumptions to confirm

The rules engine encodes defaults that vary by region; each is a config field,
not a code change (see `docs/rules.md`):

- first hakem decided by dealing for the ace (تک), not by lot from the seed
- shut-out (کوت) bonus 2 points, match target 7 round points
- strict follow-suit: void in the led suit forces a trump
- losing hakem passes the role one seat counter-clockwise
- 25 s turn clock (enforced by the server, not the engine)

## Reference material

`docs/reference-apk.md` records what `work/_سلطان_حکم_پاسور_بازی_myket.apk`
actually contained — it is the Myket store client, not a Hokm game — and the
Myket billing contract extracted from it, which the payment phase builds on.
