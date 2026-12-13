#!/usr/bin/env bash
# Builds a self-contained distribution in dist/:
#
#   dist/server/hokm-api   static Linux binary (no runtime dependencies)
#   dist/web/              the Flutter web client, served by that binary
#   dist/run.sh            launcher with sane defaults
#   dist/VERSION           what was built, when, from which commit
#
# Usage:
#   scripts/build-dist.sh            server + web
#   scripts/build-dist.sh --apk      also a release APK (split per ABI)
#
# Google's CDNs are blocked from Iran, so CanvasKit is loaded from the bundle
# itself and the web client calls the engine on its own origin.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DIST="$ROOT/dist"
VERSION="$(git -C "$ROOT" describe --tags --always --dirty 2>/dev/null || echo "0.0.0-$(date -u +%Y%m%d%H%M)")"
BUILD_TIME="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
WITH_APK=0

for arg in "$@"; do
  case "$arg" in
    --apk) WITH_APK=1 ;;
    -h|--help) sed -n '2,16p' "$0"; exit 0 ;;
    *) echo "build-dist: unknown option $arg" >&2; exit 2 ;;
  esac
done

# shellcheck source=/dev/null
source "$ROOT/scripts/env.sh"

step() { printf '\n==> %s\n' "$1"; }

step "cleaning dist/"
# Keep what the operator owns: the config, and the DATA — the sqlite database,
# the signing secret, uploaded voice clips and avatars. Losing the database on a
# rebuild looks exactly like "my account disappeared".
KEEP="$(mktemp -d)"
if [ -f "$DIST/hokm.json" ]; then cp "$DIST/hokm.json" "$KEEP/hokm.json"; fi
if [ -d "$DIST/data" ]; then cp -a "$DIST/data" "$KEEP/data"; fi
rm -rf "$DIST"
mkdir -p "$DIST/server" "$DIST/web" "$DIST/data"

step "building the API (linux/amd64, static)"
(
  cd "$ROOT"
  CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build \
    -trimpath \
    -ldflags "-s -w -X main.version=$VERSION -X main.buildTime=$BUILD_TIME" \
    -o "$DIST/server/hokm-api" \
    ./server/cmd/api
)

step "building the web client"
(
  cd "$ROOT/app"
  flutter pub get >/dev/null
  # No service worker: it caches the app shell so aggressively that a rebuilt
  # bundle is never seen ("I changed the UI and nothing happened"). The web
  # client is served by the binary it ships with, so it does not need to work
  # offline from a cache.
  flutter build web --release \
    --pwa-strategy=none \
    --dart-define=HOKM_API= \
    --dart-define=FLUTTER_WEB_CANVASKIT_URL=/canvaskit/
)
cp -a "$ROOT/app/build/web/." "$DIST/web/"
# Defensive: an older build may have left one behind.
rm -f "$DIST/web/flutter_service_worker.js"

if [ -f "$KEEP/hokm.json" ]; then cp "$KEEP/hokm.json" "$DIST/hokm.json"; fi
if [ -d "$KEEP/data" ]; then cp -a "$KEEP/data" "$DIST/data"; fi
rm -rf "$KEEP"

cat > "$DIST/run.sh" <<'LAUNCHER'
#!/usr/bin/env bash
# Runs the Hokm platform: API, WebSocket gateway and the web client in one
# process. Override anything with the environment; the defaults are a working
# single-machine install.
set -euo pipefail
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

export HOKM_ENV="${HOKM_ENV:-prod}"
export HOKM_HTTP_ADDR="${HOKM_HTTP_ADDR:-0.0.0.0:8080}"
export HOKM_DB_DRIVER="${HOKM_DB_DRIVER:-sqlite}"
export HOKM_DB_DSN="${HOKM_DB_DSN:-file:$HERE/data/hokm.db?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)}"
export HOKM_WEB_DIR="${HOKM_WEB_DIR:-$HERE/web}"
export HOKM_RATE_LIMIT_PER_MIN="${HOKM_RATE_LIMIT_PER_MIN:-600}"

mkdir -p "$HERE/data"

# A second instance on the same port silently keeps serving the old build, which
# looks exactly like "my changes did nothing". Say so instead.
PORT="${HOKM_HTTP_ADDR##*:}"
if (exec 3<>"/dev/tcp/127.0.0.1/$PORT") 2>/dev/null; then
  exec 3>&-
  echo "hokm: port $PORT is already in use — another server is answering there." >&2
  echo "      Stop it, or run: HOKM_HTTP_ADDR=0.0.0.0:8090 $HERE/run.sh" >&2
  exit 1
fi

if [ -f "$HERE/VERSION" ]; then
  echo "hokm: $(grep '^version:' "$HERE/VERSION" | cut -d' ' -f2-)"
  echo "hokm: built $(grep '^built:' "$HERE/VERSION" | cut -d' ' -f2-)"
fi
mkdir -p "$HERE/data"
# hokm.json beside this script holds the port, the database, the SMS account
# and the rest; it is created on first run when it is missing.
echo "hokm: http://${HOKM_HTTP_ADDR}  (config $HERE/hokm.json)"
cd "$HERE"
exec "$HERE/server/hokm-api" -config "$HERE/hokm.json" "$@"
LAUNCHER
chmod +x "$DIST/run.sh"

if [ "$WITH_APK" = "1" ]; then
  step "building the release APK"
  (
    cd "$ROOT/app"
    flutter build apk --release --split-per-abi
  )
  mkdir -p "$DIST/android"
  cp "$ROOT"/app/build/app/outputs/flutter-apk/*-release.apk "$DIST/android/" 2>/dev/null || \
    cp "$ROOT"/app/build/app/outputs/flutter-apk/app-release.apk "$DIST/android/"
fi

cat > "$DIST/VERSION" <<META
version:    $VERSION
built:      $BUILD_TIME
engine:     $(cd "$ROOT" && go version)
flutter:    $(flutter --version 2>/dev/null | head -1 | awk '{print $1, $2}')
components: server, web$( [ "$WITH_APK" = "1" ] && printf ', android' )
META

if [ ! -d "$DIST/web/canvaskit" ]; then
  echo "warning: dist/web/canvaskit is missing; the browser will fetch CanvasKit" >&2
  echo "         from a Google CDN, which is blocked in Iran." >&2
fi

step "done"
du -sh "$DIST/server" "$DIST/web" 2>/dev/null | sed 's/^/    /'
[ "$WITH_APK" = "1" ] && du -sh "$DIST/android" | sed 's/^/    /'

# A server already running on the port keeps the OLD binary in memory: the web
# files on disk change, the API behind them does not. That looks exactly like
# "the new build is broken", so say which process to restart.
PORT="$(printf '%s' "${HOKM_HTTP_ADDR:-0.0.0.0:8080}" | sed 's/.*://')"
RUNNING="$(pgrep -af 'hokm-api' 2>/dev/null | grep -v "$DIST/run.sh" || true)"
if [ -n "$RUNNING" ]; then
  echo
  echo "note: a server is already running — restart it to load this build:"
  echo "$RUNNING" | sed 's/^/    /'
  echo "    pkill -f hokm-api && $DIST/run.sh"
fi
if (exec 3<>"/dev/tcp/127.0.0.1/$PORT") 2>/dev/null; then
  exec 3>&-
  echo
  echo "note: port $PORT is busy; until it is restarted the browser talks to the"
  echo "      old process, not to $DIST/server/hokm-api."
fi

cat <<RUN

Run it:
    $DIST/run.sh
    # then open http://localhost:8080
    # config: $DIST/hokm.json (port, database, SMS account, timings)

Override the port or database with HOKM_HTTP_ADDR / HOKM_DB_DSN.
RUN
