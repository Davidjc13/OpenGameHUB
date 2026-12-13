# OpenGameHUB

A lightweight, **100% pure-Go** Windows desktop meta-launcher that unifies your game libraries across multiple storefronts in one place. Browse installed and cloud games in Desktop Mode or 10-foot fullscreen Console Mode, launch or install them through their official launchers, and keep cover art, collections, and playtime in a single local library.

## Features

- **Multi-platform library (9 storefronts + custom games)** — Native Go detection for Steam, Epic Games, GOG, Ubisoft Connect, EA App, Battle.net, Rockstar Games, Riot Games, **Xbox PC / Game Pass**, and user-added custom executables.
- **Cloud libraries** — Owned-but-uninstalled games from Steam (Web API or local VDF), Epic Games (direct OAuth2 + catalog API, no `legendary.exe`), Xbox / PC Game Pass (OAuth PKCE + SIGL/DisplayCatalog), GOG, Ubisoft, EA App, Riot, Rockstar, and Battle.net.
- **Install & launch via official launchers** — Launches installed titles or triggers official store install flows (`steam://`, `com.epicgames.launcher://`, `msxbox://`, `uplay://`, Riot Client, etc.) and tracks play sessions + Discord Rich Presence.
- **Desktop & fullscreen Console Mode** — Responsive Grid/List desktop UI plus a 10-foot controller-driven Console Mode (`F11` or `--console`) with XInput gamepad navigation, On-Screen Keyboard, CoreAudio volume OSD, and Spotify media controls.
- **Cover art pipeline** — Local caches, platform CDNs, IGDB, SteamGridDB, Steam Store, Wikipedia, and custom user covers, normalized and cached locally with bounded RAM usage.
- **Collections, favorites & filters** — Multi-store game grouping, custom collections, favorites, search, platform filters, and 6 sort modes.
- **Low resource footprint** — Pure Go (`CGO_ENABLED=0`) + Gio D3D11 UI with idle Working Set typically around **3–6 MB** and ~11–13 MB Go heap.
- **Localization & themes** — English and Spanish UI (`en` / `es`) with Dark, Light, and System themes.

## Requirements

- Windows 10/11 (x64)
- [Go 1.26+](https://go.dev/dl/) (for development)
- Installed storefronts for the platforms you use (Steam, Epic, etc.)
- Microsoft Edge WebView2 Runtime (pre-installed on Windows 10/11) for optional interactive OAuth sign-in

### Optional integrations

| Integration | Purpose |
|-------------|---------|
| Steam Web API key + SteamID64 | Cloud Steam library and playtime sync |
| Epic Games sign-in | Native Epic cloud library (DPAPI-encrypted OAuth2 tokens) |
| Xbox Live sign-in | Xbox / PC Game Pass cloud library (DPAPI-encrypted PKCE tokens) |
| IGDB Client ID + Secret | Enhanced cover art for non-Steam games |
| SteamGridDB API key | Alternative cover art source |
| Discord Application ID | Discord Rich Presence while playing |

## Getting started

```powershell
git clone https://github.com/Davidjc13/OpenGameHUB.git
cd OpenGameHUB
go run ./cmd/opengamehub
```

To launch directly in fullscreen Console Mode:

```powershell
go run ./cmd/opengamehub --console
```

### Run tests & architecture checks

```powershell
go test -count=1 ./tests/...
```

With coverage across `internal/`:

```powershell
go test -count=1 -coverpkg=./internal/... -coverprofile=coverage/coverage.out ./tests/...
```

### Publish standalone executables

```powershell
.\publish-go.ps1
```

Outputs (compiled with `CGO_ENABLED=0`, `GOOS=windows`, `GOARCH=amd64`, `-H=windowsgui`):
- `publish/win-x64/OpenGameHUB.exe` — Main desktop & console launcher
- `publish/win-x64/tools/auth/ogh-auth.exe` — Pure-Go ephemeral WebView2 OAuth host (0 MB resident when idle)

### Build a Windows installer (`Setup.exe`)

Requires [Inno Setup 6](https://jrsoftware.org/isinfo.php) (installed automatically via `winget` if missing).

```powershell
.\build-installer.ps1 -AppVersion 1.0.0
```

Outputs:
- `dist/OpenGameHUB-Setup-1.0.0.exe`
- `dist/OpenGameHUB-Setup-1.0.0.exe.sha256`

The installer:
- Installs to `%LocalAppData%\Programs\OpenGameHUB` (per-user, no admin required)
- Creates Start Menu shortcuts and an optional desktop icon
- Registers an uninstaller in Windows Settings
- Includes English and Spanish installer & UI languages
- Shows the GPL-3.0 license during setup

GitHub tag builds (`alpha-*`, `beta-*`, `x.y.z`) automatically build, optionally Authenticode-sign, checksum, and attach both files to the GitHub Release.

## Updating from the C# version

Installs of the legacy C#/.NET build (`beta-0.1.6`, or `beta-0.1.3` and earlier) update themselves to the Go build from the in-app updater, keeping all data. `beta-0.1.4` and `beta-0.1.5` have a broken updater: install the Go release manually once. See [docs/migration-from-csharp.md](docs/migration-from-csharp.md).

## Configuration

Open **Settings** in the app (`Ctrl+,`) to configure:

- **Language & Theme** — English / Spanish, System / Light / Dark, font scale, cover quality
- **Account connections** — Steam, Epic Games, Xbox / Game Pass, Battle.net
- **Metadata & Presence** — IGDB, SteamGridDB, Discord Application ID
- **Preferences backup** — Export / Import portable preferences JSON

Settings are stored at `%LocalAppData%\OpenGameHUB\settings.json`, with API secrets and OAuth tokens encrypted separately using Windows DPAPI.

## Data storage

| Path | Contents |
|------|----------|
| `%LocalAppData%\OpenGameHUB\library.db` | Game library & collections (SQLite) |
| `%LocalAppData%\OpenGameHUB\settings.json` | Non-secret user preferences |
| `%LocalAppData%\OpenGameHUB\secrets.dat` | DPAPI-encrypted API keys |
| `%LocalAppData%\OpenGameHUB\epic\tokens.dat` | DPAPI-encrypted Epic OAuth2 tokens |
| `%LocalAppData%\OpenGameHUB\xbox\` | DPAPI-encrypted Xbox OAuth / XSTS tokens |
| `%LocalAppData%\OpenGameHUB\covers\` | Cached cover artwork |
| `%LocalAppData%\OpenGameHUB\logs\app.log` | Secret-sanitized rotating diagnostic log |

## Project structure

OpenGameHUB follows **Clean Architecture** and **SOLID** principles, enforced automatically by AST import tests in [`tests/architecture/clean_arch_test.go`](tests/architecture/clean_arch_test.go):

```text
OpenGameHUB/
├── cmd/
│   ├── opengamehub/         Composition root (main.go, wire.go)
│   ├── ogh-auth/            Pure-Go ephemeral WebView2 OAuth helper
│   └── ogh-diag/            Headless scan & memory benchmark CLI
├── internal/
│   ├── domain/              Pure entities, enums & rules (stdlib only)
│   ├── application/         Segregated ports & 6 use cases (domain + stdlib only)
│   ├── storage/             SQLite repositories, settings & DPAPI token stores
│   ├── providers/           9 native storefront integrations + registry
│   ├── covers/              MetadataService, cover cache & image normalizer
│   ├── launcher/            Game launching, process monitor & program scanner
│   ├── auth/                Ephemeral WebView2 COM host & OAuth policy
│   ├── updates/             GitHub Releases updater & SHA-256 verification
│   ├── winapi/              Pure-Go Win32/COM/DPAPI/IPC adapters
│   ├── media/               CoreAudio master volume & Spotify media control
│   ├── input/               Pure-Go XInput gamepad poller
│   ├── console/             Console Mode navigation, catalog & OSK
│   ├── ui/                  Gio Desktop & Console Mode presentation layer
│   ├── i18n/                Embedded en.json / es.json localization
│   ├── logging/             Rotating secret-sanitized file logger
│   └── protowire/           Minimal protobuf wire decoder (Ubisoft / Battle.net)
├── scripts/                 Build utilities (gen-icon, gen-winres, signing, checksum)
├── installer/               Inno Setup 6 script (OpenGameHUB.iss)
├── tests/                   Decoupled black-box architecture, unit & integration tests
└── docs/                    Technical documentation (see docs/README.md)
```

See [docs/README.md](docs/README.md) for the complete technical documentation index.

## Tech stack

- **Go 1.26** (`CGO_ENABLED=0`, zero C#/.NET dependencies)
- **Gio** (`gioui.org`) — GPU-accelerated Direct3D 11 desktop & console UI
- **SQLite** (`modernc.org/sqlite`) — Pure-Go local database
- **Pure-Go Windows APIs** (`golang.org/x/sys/windows` + COM vtables) — DPAPI, Registry, ShellExecute, Win32 Dialogs, XInput, CoreAudio, WebView2 COM, SMBIOS/CPUID

## License

This project is licensed under the [GNU General Public License v3.0](LICENSE).
