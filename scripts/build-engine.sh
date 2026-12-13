#!/usr/bin/env bash
# Rebuild the Android binding of the Go rules engine.
#
# The AAR is a build artifact: it is regenerated whenever anything under
# engine/ changes, by this script only. That keeps one implementation of the
# rules shared by the server, the app and (via WASM) the web client.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
export ANDROID_HOME="${ANDROID_HOME:-$HOME/Android/Sdk}"
export ANDROID_NDK_HOME="${ANDROID_NDK_HOME:-$ANDROID_HOME/ndk/30.0.16248370}"
export PATH="$HOME/go/bin:$ANDROID_HOME/cmdline-tools/latest/bin:$PATH"

OUT="$ROOT/app/android/app/libs/hokmengine.aar"
mkdir -p "$(dirname "$OUT")"

cd "$ROOT"
go test ./engine/...
gomobile bind \
  -target=android \
  -androidapi 24 \
  -javapkg ir.hokm.engine \
  -o "$OUT" \
  ./engine

ls -lh "$OUT"
echo "Engine bound. Build the app with: cd app && flutter build apk --debug"
