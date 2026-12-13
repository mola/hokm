#!/usr/bin/env bash
# Source this to get Flutter, Android SDK and Go on PATH.
#   source ~/android/hokm/scripts/env.sh
export ANDROID_HOME="${ANDROID_HOME:-$HOME/Android/Sdk}"
export ANDROID_SDK_ROOT="$ANDROID_HOME"
export JAVA_HOME="${JAVA_HOME:-/usr/lib/jvm/default}"
export FLUTTER_ROOT="${FLUTTER_ROOT:-$HOME/development/flutter}"
export CHROME_EXECUTABLE="${CHROME_EXECUTABLE:-/usr/bin/chromium}"

export PATH="$FLUTTER_ROOT/bin:$ANDROID_HOME/cmdline-tools/latest/bin:$ANDROID_HOME/platform-tools:$ANDROID_HOME/emulator:$PATH"

# Google hosts are blocked from Iran; the local proxy is required for
# `pub get`, SDK downloads and Gradle.
if [ -n "${HOKM_PROXY:-}" ]; then
  export http_proxy="$HOKM_PROXY"
  export https_proxy="$HOKM_PROXY"
fi
