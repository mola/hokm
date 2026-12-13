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

## The config file

`run.sh` (and `run.bat`) start the server with `-config hokm.json`. When the
file is missing it is **written on first run**, so there is always something to
edit; `hokm-server -print-config` prints the same defaults to stdout.

```json
{
  "addr": "0.0.0.0:8080",
  "dbDriver": "sqlite",
  "dbDSN": "file:data/hokm.db?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)",
  "webDir": "web",
  "voiceDir": "data/voice",
  "avatarDir": "data/avatars",
  "secret": "",
  "asanak": { "username": "ENTER_YOUR_USERNAME", "password": "ENTER_YOUR_PASSWORD", "source": "ENTER_YOUR_SOURCE" },
  "timings": { "turnSeconds": 25, "botFill": true, "reconnectGraceSeconds": 45 }
}
```

- **Network**: `addr` is the listen address (`0.0.0.0:8080` accepts every
  interface, `127.0.0.1:8080` only this machine).
- **Database**: `dbDriver` is `sqlite` or `postgres`, `dbDSN` the matching DSN.
  Relative paths resolve against the folder the launcher `cd`s into.
- **SMS login**: replace the three placeholders with the Asanak panel account —
  while they still start with `ENTER_YOUR_` the server treats SMS as disabled and
  `/v1/auth/providers` answers `sms: false`. The `asanak` block takes the panel's own account; the environment
  names work too, both `ASANAK_USERNAME` / `ASANAK_PASSWORD` / `ASANAK_SOURCE`
  and the `HOKM_`-prefixed spellings. With credentials the API returns
  `sms: true` from `/v1/auth/providers` and stops handing the code back for
  development.
- **Secret**: empty means one is generated once into `data/secret`; set it
  explicitly when several servers must accept each other's sessions.
- Values in the environment always win over the file, so a systemd unit or a
  docker `-e` still overrides what is on disk.

## Where the data lives

`dist/data/` holds everything that is not code: `hokm.db` (accounts, friends,
tournaments), `secret` (the signing key, so sessions survive restarts), the
uploaded voice clips and avatar portraits. `scripts/build-dist.sh` **preserves**
that folder and your `hokm.json` across rebuilds — moving to another machine
means copying `dist/` with `data/` intact, and logging in with the same phone
number then finds the same account.

A fresh database explains the classic symptom: "I logged in with my number and
my profile was gone" — the number created a new account because it was a new
database, not because the login was wrong.
