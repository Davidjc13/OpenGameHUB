# Project structure

Guide to OpenGameHUB's pure-Go **Clean Architecture** layout: layers, dependency rules, library lifecycle, and how to integrate a new storefront without touching core orchestration code.

For architectural rationale see [design-decisions.md](design-decisions.md). For per-storefront details see [platform-integrations.md](platform-integrations.md).

---

## Guiding principle

Separate **pure business entities & rules** (`internal/domain`), **application use cases & segregated ports** (`internal/application`), **concrete infrastructure & storefront adapters** (`internal/storage`, `internal/providers/*`, `internal/covers`, `internal/launcher`, `internal/auth`, `internal/updates`, `internal/winapi`, `internal/media`, `internal/logging`), and **presentation** (`internal/ui`, `internal/console`, `internal/input`, `internal/i18n`). Only the Composition Root (`cmd/opengamehub/wire.go`) wires concrete adapters to application ports.

```text
┌────────────────────────────────────────────────────────────────────┐
│  Presentation — internal/ui · internal/console · internal/input    │
│                 internal/i18n                                      │
└───────────────────────────────┬────────────────────────────────────┘
                                │ consumes *application.AppServices
┌───────────────────────────────▼────────────────────────────────────┐
│  Application — internal/application (ports.go + 6 Use Cases)       │
│  Depends ONLY on Go stdlib + internal/domain                       │
└──────────────┬────────────────────────────────▲────────────────────┘
               │ uses                           │ implemented by
               ▼                                │
┌───────────────────────────┐   ┌───────────────┴────────────────────┐
│  Domain — internal/domain │   │  Infrastructure & Storefront       │
│  Pure Go stdlib only      │◄──│  Adapters (providers/*, storage,   │
│  Models, Enums, Rules     │   │  covers, launcher, auth, updates,  │
└───────────────────────────┘   │  winapi, media, logging)           │
                                └────────────────────────────────────┘
```

All dependency rules are enforced automatically at test time via AST inspection in [`tests/architecture/clean_arch_test.go`](../tests/architecture/clean_arch_test.go).

---

## Folder tree

```text
OpenGameHUB/
├── cmd/
│   ├── opengamehub/                 Main desktop/console binary
│   │   ├── main.go                  Entry point, GC tuning, flags, crash recovery
│   │   ├── wire.go                  Composition Root (wires adapters -> AppServices)
│   │   └── rsrc_windows_amd64.syso  Embedded icon + app.manifest resource
│   ├── ogh-auth/                    Pure-Go ephemeral WebView2 OAuth host (tools/auth/ogh-auth.exe)
│   └── ogh-diag/                    Headless 9-provider scan, parity diff & memory benchmark CLI
│
├── internal/
│   ├── domain/                      PURE DOMAIN (stdlib only — Rule 1)
│   │   ├── models.go                UnifiedGame, LaunchSpec, UserCollection, AppSettings, enums
│   │   ├── platform.go              Platform enum (0..10), labels, slugs, priority
│   │   ├── merger.go                Deduplication, Epic wrapper filter, failed-provider preservation
│   │   ├── grouper.go               Multi-store title grouping (AlternateListings)
│   │   ├── filter.go                Junk exclusion + search/view/platform/collection/sort pipeline
│   │   ├── custom_game.go           Custom game ID & construction helpers
│   │   └── helpers.go               Title normalization & path helpers
│   │
│   ├── application/                 USE CASES & PORTS (domain + stdlib only — Rule 2)
│   │   ├── ports.go                 Segregated interfaces (ISP/DIP)
│   │   ├── types.go                 DTOs & sentinel errors (RefreshStats, ReleaseInfo, etc.)
│   │   ├── facade.go                AppServices DI container passed to internal/ui
│   │   ├── library_usecase.go       Cache load, refresh orchestration, covers, launch, playtime
│   │   ├── collection_usecase.go    Collection CRUD & game memberships
│   │   ├── custom_game_usecase.go   Custom executables, .lnk resolution, program scan
│   │   ├── auth_usecase.go          Steam, Epic, Xbox, Battle.net sign-in/out flows
│   │   ├── settings_usecase.go      Settings save, export/import, reset
│   │   └── update_usecase.go        GitHub Releases check & verified silent install
│   │
│   ├── storage/                     SQLite & DPAPI persistence adapters
│   │   ├── database.go              GameDatabase (modernc.org/sqlite, 2 MiB cache, single conn)
│   │   ├── migrations.go            Schema init & migrations (games, collections, saved_favorites)
│   │   ├── game_repo.go             Game CRUD, SyncScannedGames, favorites, playtime
│   │   ├── collection_repo.go       Collection & membership CRUD
│   │   ├── repo_adapter.go          GameRepositoryAdapter implementing application ports
│   │   ├── ports_check.go           Compile-time interface conformance assertions
│   │   ├── paths.go                 %LocalAppData%\OpenGameHUB paths & filename sanitization
│   │   ├── settings.go              settings.json + DPAPI secrets integration
│   │   ├── secrets.go               DPAPI secrets.dat store
│   │   ├── epic_tokens.go           DPAPI epic/tokens.dat + one-time Legendary migration
│   │   ├── xbox_tokens.go           DPAPI xbox/*.dat OAuth/XBL/XSTS token store
│   │   └── preferences_transfer.go  Portable preferences JSON export/import
│   │
│   ├── providers/                   All 9 storefront integrations (OCP/DIP)
│   │   ├── registry.go              NewDefaultRegistry() — central provider wiring
│   │   ├── cover_sources.go         Platform CoverSource implementations
│   │   ├── steam/                   ACF/VDF local scan, Web API, local VDF cloud, playtime enricher
│   │   ├── epic/                    .item manifest scan, direct OAuth2 + Assets/Catalog cloud
│   │   ├── gog/                     Registry scan + galaxy-2.0.db cloud catalog
│   │   ├── ubisoft/                 Registry scan + configurations protobuf/YAML + cover enricher
│   │   ├── ea/                      Registry/XML scan, pure-Go IS decrypt (cpuid_amd64.s + hwinfo), log fallback
│   │   ├── battlenet/               product.db protobuf + registry + embedded games.json catalog
│   │   ├── riot/                    ProgramData metadata YAML + catalog + cover enricher
│   │   ├── rockstar/                AES titles.dat + registry/uninstall + cover enricher
│   │   └── xbox/                    .GamingRoot/GamingServices/AppxManifest scan, OAuth PKCE + SIGL cloud, Store big-id resolver
│   │
│   ├── covers/                      Cover pipeline (no providers/* or storage imports — Rule 3)
│   │   ├── metadata.go              MetadataService using CoverPathStore, SettingsReader, []CoverSource
│   │   ├── clients.go               IGDB, SteamGridDB, Wikipedia cover clients
│   │   ├── downloader.go            SafeImageDownloader (SSRF/size guards, 600×900 JPEG normalizer)
│   │   └── cache.go                 Disk cache helpers
│   │
│   ├── launcher/                    Execution & process tracking
│   │   ├── launcher.go              Protocol / executable / launcher-args runner
│   │   ├── process_monitor.go       Toolhelp32 play-session monitor (zero WMI)
│   │   └── program_scanner_windows.go Windows Uninstall registry scanner & .lnk resolver
│   │
│   ├── auth/                        Ephemeral OAuth host & security policy
│   │   ├── policy.go                HTTPS + right-to-left DNS allowlist, state validation
│   │   ├── capture.go               OAuth redirect/JSON response parsing
│   │   ├── client.go                HostRunner spawning tools/auth/ogh-auth.exe
│   │   ├── adapter.go               application.AuthHostRunner adapter
│   │   ├── cli.go                   ogh-auth CLI entry & profile cleanup
│   │   ├── webview2_windows.go      Pure-Go WebView2 COM host (ICoreWebView2* vtables)
│   │   └── webview2_other.go        Non-Windows build stub
│   │
│   ├── updates/                     GitHub Releases updater
│   │   ├── updater.go               Release API, CompareVersions, SHA-256 verify, apply-update.cmd
│   │   └── adapter.go               UpdaterAdapter implementing application.UpdateService
│   │
│   ├── winapi/                      Pure-Go Win32/COM adapters
│   │   ├── dpapi_windows.go         CryptProtectData / CryptUnprotectData
│   │   ├── dialogs_windows.go       GetOpenFileNameW / GetSaveFileNameW / MessageBoxW
│   │   ├── memory_windows.go        GetProcessMemoryInfo / SetProcessWorkingSetSize
│   │   ├── process_windows.go       CreateToolhelp32Snapshot process enumeration
│   │   ├── shell_windows.go         ShellExecuteW + system light/dark theme registry read
│   │   ├── discord_ipc_windows.go   Discord Rich Presence named pipe client
│   │   └── adapters.go              application port adapters (Dialogs, Memory, Presence, Theme)
│   │
│   ├── media/                       CoreAudio master volume COM + Spotify media controls
│   ├── input/                       Pure-Go dynamic XInput loader & foreground poller
│   ├── console/                     Console Mode region navigation, category catalog & OSK
│   ├── i18n/                        Embedded en.json / es.json translations & T() helper
│   ├── logging/                     Rotating, secret-sanitized app.log + Logger adapter
│   ├── protowire/                   Minimal zero-dependency protobuf wire decoder
│   └── ui/                          Gio Desktop & Console UI (Presentation boundary — Rule 4)
│       ├── app.go                   App struct, NewApp, Run loop, window management
│       ├── desktop_events.go        Click/filter/pagination event handlers
│       ├── hotkeys.go               Keyboard shortcuts (F5, F11, Ctrl+F, Ctrl+,, Esc, arrows)
│       ├── header_view.go           Top bar, search, sort dropdown, card-size popover, update banner
│       ├── sidebar_view.go          All/Favorites/Installed, platforms, user collections
│       ├── cards_view.go            Full-bleed Grid cards & List rows
│       ├── detail_drawer.go         Floating right-hand detail panel
│       ├── settings_view.go         Settings modal (all tabs & account connections)
│       ├── dialogs_view.go          Custom game, collections, store choice, Steam setup, onboarding
│       ├── cover_loader.go          Async cover decode (max 2 decoders) & LRU pruning
│       ├── library_actions.go       Async calls into AppServices use cases
│       ├── console_view.go          Console Mode layout & gamepad dispatch
│       ├── console_hero.go          Hero backdrop, scrim & game metadata
│       ├── console_carousel.go      Bounded horizontal cover carousel
│       ├── console_overlays.go      Media Guide, Volume OSD, OSK overlays
│       ├── theme.go · icons.go · metrics.go · slider.go · components.go
│
├── scripts/                         Build & release helpers
│   ├── gen-icon/main.go             PNG -> multi-size ICO generator
│   ├── gen-winres/main.go           ICO + app.manifest -> COFF .syso generator
│   ├── sign-authenticode.ps1        Optional PFX Authenticode signing
│   ├── code-sign.ps1                Signing helper
│   └── write-installer-checksum.ps1 Generates .exe.sha256 sidecar
│
├── installer/OpenGameHUB.iss        Inno Setup 6 per-user installer definition
├── publish-go.ps1                   Builds OpenGameHUB.exe + tools/auth/ogh-auth.exe
├── build-installer.ps1              Staged Publish -> Sign -> Inno -> Checksum driver
├── .github/workflows/build-installer.yml  Unified Go CI, installer-check & release workflow
├── tests/                           Decoupled black-box test suite (Rule 5)
│   ├── architecture/                AST Clean Architecture & hygiene enforcement
│   ├── unit/                        14 per-package unit test suites
│   └── integration/                 End-to-end library pipeline integration tests
└── docs/                            Technical documentation
```

---

## Core port contracts (`internal/application/ports.go`)

Storefront integrations plug into `LibraryUseCase` and `MetadataService` via narrow interfaces:

| Port | Role |
|------|------|
| `InstalledScanner` | `Platform() domain.Platform` + `ScanInstalled(ctx) ([]domain.UnifiedGame, error)` |
| `CloudLibraryProvider` | `Platform()`, `IsAvailable(settings)`, `FetchCloudGames(ctx, settings, installed)` |
| `PostScanEnricher` | `Enrich(ctx, settings, games) []domain.UnifiedGame` (playtime, catalog cover URLs) |
| `LaunchTargetResolver` | `Platform()` + `ResolveLaunchTarget(ctx, game) (domain.LaunchSpec, bool)` (on-demand install target lookup) |
| `CoverSource` | `Name()` + `Resolve(ctx, game, settings) (string, error)` (ordered cover resolution chain) |
| `IdleConnectionCloser` | `CloseIdleConnections()` called during post-sync memory cleanup |

Every provider package exposes thin adapter constructors (`NewInstalledScanner`, `NewCloudProvider`, `NewCoverEnricher`, `NewAccountGateway`, etc.) that satisfy these ports. `internal/providers/registry.go` (`NewDefaultRegistry`) aggregates them once for `cmd/opengamehub/wire.go` and `cmd/ogh-diag/main.go`.

### Stable `UnifiedGame.Id` conventions

| Platform | ID pattern |
|----------|------------|
| Installed (path-based) | `{slug}:path:{sha256-prefix}` |
| Steam cloud | `steam:{appId}` / `steam:store:{appId}` |
| Epic cloud | `epic:legendary:{appName}` |
| Ubisoft cloud | `ubisoft:catalog:{uplayId}` / `ubisoft:{uplayId}` |
| EA cloud | `ea:catalog:{softwareId}@{slug}` |
| Riot cloud | `riot:catalog:{productId}@{patchline}` |
| GOG cloud | `gog:catalog:{gogId}@{releaseKey}` |
| Rockstar cloud | `rockstar:catalog:{titleId}` |
| Xbox / Game Pass cloud | `gamepass:catalog:{pfn}` |
| Custom game | `custom:{slug}-{hash}` |

Stable prefixes allow `domain.Deduplicate` and SQLite `SyncScannedGames` to preserve favorites, collections, and custom covers across scans.

---

## Adding a new storefront (Open/Closed Principle)

Adding a new platform requires **zero changes** to `LibraryUseCase` or `MetadataService`:

1. **Domain (`internal/domain/platform.go`)**: Add a `Platform` constant (append a new integer value — never renumber existing values), plus its `Label()`, `Slug()`, `Priority()`, and `ParsePlatformLauncherName()` mapping.
2. **Provider package (`internal/providers/<name>/`)**: Implement local scanning, cloud catalog fetching, launch spec generation, and an `adapter.go` satisfying the relevant `application` ports (`InstalledScanner`, `CloudLibraryProvider`, `PostScanEnricher`, `LaunchTargetResolver`, and/or account gateway).
3. **Register (`internal/providers/registry.go`)**: Append the new adapters to `scanners`, `cloudProviders`, `enrichers`, `launchResolvers`, `coverSources` (in `cover_sources.go`), and `idleClosers` inside `NewRegistry`.
4. **UI palette & localization**: Add platform colors in `internal/ui/theme.go` (`PlatformColor` / `PlatformPlaceholderColor`) and localized strings in `internal/i18n/en.json` and `internal/i18n/es.json`.
5. **Filters & tests**: Add any junk-entry exclusion rules in `internal/domain/filter.go`, add black-box unit tests under `tests/unit/providers/`, and verify `go test -count=1 ./tests/...` passes all architecture rules.
6. **Documentation**: Document the integration in [platform-integrations.md](platform-integrations.md) (and an optional `docs/<name>.md` guide).

---

## Where to put things (quick decision)

| Question | Package |
|----------|---------|
| Pure entity, enum, deduplication, grouping, or filter rule? | `internal/domain/` |
| Cross-cutting orchestration or port interface? | `internal/application/` |
| SQLite schema, settings, or DPAPI encrypted store? | `internal/storage/` |
| Specific to one game storefront? | `internal/providers/<platform>/` |
| Cover downloading, resizing, or generic metadata (IGDB/SGDB/Wiki)? | `internal/covers/` |
| Launching games, process monitoring, or installed program discovery? | `internal/launcher/` |
| Win32 syscalls, DPAPI, native dialogs, Discord IPC? | `internal/winapi/` |
| Ephemeral WebView2 OAuth host or URL allowlist policy? | `internal/auth/` + `cmd/ogh-auth/` |
| Desktop or Console Mode screens, widgets, themes, or hotkeys? | `internal/ui/` + `internal/console/` |
| Translatable text (`en` / `es`)? | `internal/i18n/en.json` & `es.json` |
| Unit, integration, or architecture tests? | `tests/` (never inside `internal/`, `cmd/`, or `scripts/`) |

---

## Testing & CI

- **Tests**: 100% decoupled black-box suite under `tests/` (`tests/architecture/`, `tests/unit/`, `tests/integration/`). Run with `go test -count=1 ./tests/...`. See [testing.md](testing.md).
- **CI/CD**: `.github/workflows/build-installer.yml` runs `ci` (`gofmt`, `go vet`, `go test` with coverage, Go binary build), `installer-check` (Inno Setup 6 verification on every push/PR), and `publish` (tagged releases with optional Azure Trusted Signing / PFX + GitHub Release). See [app-updater.md](app-updater.md).

---

## Related documents

| Document | Contents |
|----------|----------|
| [architecture.md](architecture.md) | Startup, refresh, launch, and CI/CD flows |
| [design-decisions.md](design-decisions.md) | Architectural rationale and trade-offs |
| [cloud-providers.md](cloud-providers.md) | Each `CloudLibraryProvider` implementation |
| [data-model.md](data-model.md) | SQLite schema, Go domain structs, and DPAPI stores |
| [metadata-and-covers.md](metadata-and-covers.md) | Cover resolution chain and caching |
| [testing.md](testing.md) | Decoupled test suite and AST architecture rules |
