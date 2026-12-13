# Hokm dev environment (Manjaro)

## Why Flutter is not from the AUR

`pamac build flutter` fails with:

```
Missing dependencies:
  -> dart>=3.11.0
  -> dart<3.12.0
```

The AUR `flutter` package is split into sixteen artifacts and depends on a
*virtual* `dart` provider. `pamac` resolves the provider in the dependency
graph but does not build it first, so makepkg runs with `dart` absent and stops.
Fighting that chain buys nothing: Flutter is a self-contained tarball.

## What is installed instead

| Component | Path | Notes |
|---|---|---|
| Flutter 3.50.3 (Dart 3.14.3) | `~/development/flutter` | official stable tarball |
| Android cmdline-tools 24.0.0 | `~/Android/Sdk/cmdline-tools/latest` | from `dl.google.com` |
| SDK on this machine | `$HOME/Android/Sdk` | `ANDROID_HOME` |
| Android Studio | `/opt/android-studio` | installed, but had **no SDK** configured |
| JDK | `/usr/lib/jvm/default` (21) | already present |

Google's hosts (`storage.googleapis.com`, `dl.google.com`) are not reachable
directly from Iran, so every download in this setup went through the local
proxy:

```bash
export http_proxy=http://127.0.0.1:10808
export https_proxy=$http_proxy
```

## Reproduce

```bash
# Flutter (about 1.5 GB)
mkdir -p ~/development && cd ~/development
curl -LO https://storage.googleapis.com/flutter_infra_release/releases/stable/linux/flutter_linux_3.50.3-stable.tar.xz
tar xf flutter_linux_3.50.3-stable.tar.xz

# Android SDK command-line tools
mkdir -p ~/Android/Sdk/cmdline-tools
curl -LO https://dl.google.com/android/repository/commandlinetools-linux-17093898_latest.zip
unzip -q commandlinetools-linux-17093898_latest.zip -d ~/Android/Sdk/cmdline-tools
mv ~/Android/Sdk/cmdline-tools/cmdline-tools ~/Android/Sdk/cmdline-tools/latest

export ANDROID_HOME=$HOME/Android/Sdk
export PATH=$HOME/development/flutter/bin:$ANDROID_HOME/cmdline-tools/latest/bin:$ANDROID_HOME/platform-tools:$PATH

yes | sdkmanager --licenses
sdkmanager "platform-tools" "platforms;android-36" "build-tools;36.0.0"
flutter config --android-sdk "$ANDROID_HOME"
flutter doctor -v
```

Use `scripts/env.sh` to get a working shell in one line:

```bash
source ~/android/hokm/scripts/env.sh
```

## Gradle also needs the proxy

Gradle downloads its distribution and every dependency, so put this in
`~/.gradle/gradle.properties` once:

```properties
systemProp.http.proxyHost=127.0.0.1
systemProp.http.proxyPort=10808
systemProp.https.proxyHost=127.0.0.1
systemProp.https.proxyPort=10808
```

Without it `flutter build apk` hangs at "Running Gradle task
'assembleDebug'" with no error, which looks like a code problem but is not.

## Serving the web build to other machines

`dist/run.sh` binds `0.0.0.0:8080`, so another device on the LAN opens
`http://<this-machine-ip>:8080`. If it does not connect, the firewall is the usual
cause (`sudo firewall-cmd --add-port=8080/tcp`).

The bundle carries CanvasKit and Roboto itself; it never talks to `gstatic.com`.

On a phone the app cannot use the emulator default `10.0.2.2`. Open بازی آنلاین;
if it fails, type the server address (`<this-machine-ip>:8080`) into the field on
the failure card and press «ذخیره و تلاش دوباره». It is remembered.

## Known-good checks

```bash
flutter --version                  # 3.50.3, Dart 3.14.3
flutter doctor -v                  # Android toolchain: green
adb version                        # from platform-tools
go version                         # 1.27.4
java -version                      # 21
```

`flutter doctor` may complain about the Android Studio plugin versions. That is
harmless for command-line builds; it only affects the IDE plugin.
