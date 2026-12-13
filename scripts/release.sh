#!/usr/bin/env bash
# Builds the release artefacts into release/:
#
#   release/hokm-server-<os>-<arch>[.exe]   static server (linux amd64/arm64, windows amd64)
#   release/hokm-web-<version>.tar.gz       web client + server + launcher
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
      -o "$OUT/$name$ext" ./server/cmd/api
done

step "web client"
# build-dist.sh writes dist/ (server + web + launcher); the server binary is
# rebuilt per target above, so only the web half is reused from there.
if [ -n "${http_proxy:-}" ] || [ -n "${HTTPS_PROXY:-}" ]; then
  "$ROOT/scripts/build-dist.sh"
else
  echo "  (no proxy set; set http_proxy if pub or Google hosts are blocked)"
  "$ROOT/scripts/build-dist.sh"
fi

step "web bundle"
BUNDLE="$OUT/hokm-web-$VERSION"
mkdir -p "$BUNDLE"
cp -r "$ROOT/dist/web" "$BUNDLE/web"
cp "$ROOT/dist/run.sh" "$BUNDLE/run.sh" 2>/dev/null || true
cp "$ROOT/dist/VERSION" "$BUNDLE/VERSION" 2>/dev/null || true
# run.sh launches server/hokm-api, so the bundle keeps that layout.
mkdir -p "$BUNDLE/server"
cp "$OUT/hokm-server-linux-amd64" "$BUNDLE/server/hokm-api"
chmod +x "$BUNDLE/server/hokm-api" "$BUNDLE/run.sh" 2>/dev/null || true
cp "$ROOT/README.md" "$BUNDLE/README.md"
tar -C "$OUT" -czf "$OUT/hokm-web-$VERSION.tar.gz" "hokm-web-$VERSION"
rm -rf "$BUNDLE"

step "windows bundle"
WIN="$OUT/hokm-win-$VERSION"
mkdir -p "$WIN/web"
cp -r "$ROOT/dist/web" "$WIN/web"
cp "$OUT/hokm-server-windows-amd64.exe" "$WIN/hokm-server.exe"
cp "$ROOT/README.md" "$WIN/README.md"
cat > "$WIN/run.bat" <<'BAT'
@echo off
setlocal
set HOKM_WEB_DIR=%~dp0web
set HOKM_HTTP_ADDR=0.0.0.0:8080
set HOKM_DB_DSN=file:%~dp0data\hokm.db
if not exist "%~dp0data" mkdir "%~dp0data"
start "" http://localhost:8080
"%~dp0hokm-server.exe"
BAT
(cd "$OUT" && zip -qr "hokm-win-$VERSION.zip" "hokm-win-$VERSION")
rm -rf "$WIN"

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
