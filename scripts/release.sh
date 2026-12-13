#!/usr/bin/env bash
# Builds the release artefacts into release/:
#
#   release/hokm-server-<version>-<os>-<arch>.tar.gz/.zip
#                                           binary + web client + launcher
#   release/hokm-android-<version>-<abi>.apk  sideloadable APK, per ABI
#   release/SHA256SUMS                      checksums for all of the above
#
# Nothing here needs a toolchain on the target: the server is pure Go (the
# sqlite driver is CGO-free), and the APK carries the engine as an AAR.
#
# Usage:
#   scripts/release.sh              server + web + apk
#   scripts/release.sh --no-apk     skip the Android build
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
OUT="$ROOT/release"
VERSION="$(git -C "$ROOT" describe --tags --always --dirty 2>/dev/null || echo "0.0.0")"
BUILD_TIME="$(date -u +%Y-%m-%dT%H:%M:%SZ)"

WITH_APK=1
for arg in "$@"; do
  case "$arg" in
    --no-apk) WITH_APK=0 ;;
    *) echo "unknown option: $arg" >&2; exit 2 ;;
  esac
done

step() { printf '\n\033[1m== %s\033[0m\n' "$1"; }

rm -rf "$OUT"
mkdir -p "$OUT"
STAGE="$OUT/.stage"
mkdir -p "$STAGE"

step "server binaries ($VERSION)"
for target in linux/amd64 linux/arm64 windows/amd64; do
  os="${target%%/*}"
  arch="${target##*/}"
  name="hokm-server-$os-$arch"
  ext=""
  [ "$os" = "windows" ] && ext=".exe"
  echo "  $name$ext"
  CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" \
    go build -trimpath -ldflags "-s -w -X main.version=$VERSION" \
      -o "$STAGE/$name$ext" ./server/cmd/api
done

step "web client"
if [ -n "${http_proxy:-}" ] || [ -n "${HTTPS_PROXY:-}" ]; then
  "$ROOT/scripts/build-dist.sh"
else
  echo "  (no proxy set; set http_proxy if pub or Google hosts are blocked)"
  "$ROOT/scripts/build-dist.sh"
fi

step "server packages"
# Every download is self-contained: the binary, the web client beside it and a
# launcher, so "download, run, open the browser" is the whole install.
cat > "$STAGE/run.sh" <<'SH'
#!/usr/bin/env bash
# Runs the Hokm server and web client from this folder.
set -euo pipefail
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
export HOKM_ENV="${HOKM_ENV:-prod}"
export HOKM_HTTP_ADDR="${HOKM_HTTP_ADDR:-0.0.0.0:8080}"
export HOKM_DB_DRIVER="${HOKM_DB_DRIVER:-sqlite}"
export HOKM_DB_DSN="${HOKM_DB_DSN:-file:$HERE/data/hokm.db?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)}"
export HOKM_WEB_DIR="${HOKM_WEB_DIR:-$HERE/web}"
mkdir -p "$HERE/data"
echo "Hokm on http://localhost:${HOKM_HTTP_ADDR##*:}"
exec "$HERE/server/hokm-api" "$@"
SH
chmod +x "$STAGE/run.sh"

cat > "$STAGE/run.bat" <<'BAT'
@echo off
setlocal
set HOKM_ENV=prod
set HOKM_WEB_DIR=%~dp0web
set HOKM_HTTP_ADDR=0.0.0.0:8080
set HOKM_DB_DSN=file:%~dp0data\hokm.db
if not exist "%~dp0data" mkdir "%~dp0data"
echo Hokm on http://localhost:8080
start "" http://localhost:8080
"%~dp0hokm-server.exe"
BAT

for target in linux/amd64 linux/arm64 windows/amd64; do
  os="${target%%/*}"
  arch="${target##*/}"
  name="hokm-server-$VERSION-$os-$arch"
  pkg="$STAGE/$name"
  mkdir -p "$pkg/web"
  cp -r "$ROOT/dist/web" "$pkg/web"
  cp "$ROOT/README.md" "$pkg/README.md"
  cp "$ROOT/dist/VERSION" "$pkg/VERSION" 2>/dev/null || true

  if [ "$os" = "windows" ]; then
    cp "$STAGE/hokm-server-windows-amd64.exe" "$pkg/hokm-server.exe"
    cp "$STAGE/run.bat" "$pkg/run.bat"
    ( cd "$STAGE" && zip -qr "$OUT/$name.zip" "$name" )
  else
    mkdir -p "$pkg/server"
    cp "$STAGE/hokm-server-$os-$arch" "$pkg/server/hokm-api"
    chmod +x "$pkg/server/hokm-api"
    cp "$STAGE/run.sh" "$pkg/run.sh"
    chmod +x "$pkg/run.sh"
    ( cd "$STAGE" && tar -cf - "$name" | gzip -9 > "$OUT/$name.tar.gz" )
  fi
done
rm -rf "$STAGE"

if [ "$WITH_APK" = "1" ]; then
  step "android apk"
  pushd "$ROOT/app" >/dev/null
  # Split per ABI: a universal APK is 63 MB, each split is a third of that.
  flutter build apk --release --split-per-abi
  popd >/dev/null
  for abi in arm64-v8a armeabi-v7a; do
    src="$ROOT/app/build/app/outputs/flutter-apk/app-$abi-release.apk"
    [ -f "$src" ] && cp "$src" "$OUT/hokm-android-$VERSION-$abi.apk"
  done
fi

step "checksums"
( cd "$OUT" && sha256sum * > SHA256SUMS && cat SHA256SUMS )

step "summary ($BUILD_TIME)"
ls -lh "$OUT" | tail -n +2 | awk '{printf "  %-40s %s\n", $9, $5}'
echo
echo "Upload these as a GitHub release: git tag v$VERSION && git push --tags"
