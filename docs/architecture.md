# Overall architecture

## Stack

OpenGameHUB is a **100% pure-Go** (`go 1.26.0`, `CGO_ENABLED=0`) Windows desktop application with zero C#, zero .NET CLR, zero Avalonia, zero GameLib.NET, zero GameFinder, and zero `legendary.exe`.

| Layer | Technology | Reason |
|-------|------------|--------|
| Language & Runtime | Go 1.26 (`CGO_ENABLED=0`) | Single static binary, ~3–6 MB idle Working Set, fast startup |
| UI (Desktop & Console) | [Gio](https://gioui.org) (`gioui.org` D3D11) | Immediate-mode GPU-rendered UI, bounded allocations, no Skia/ANGLE or Chromium overhead |
| Persistence | Pure-Go SQLite (`modernc.org/sqlite`) | Single local `library.db` file, 2 MiB bounded page cache, zero CGO |
| Storefront detection & cloud | Native Go (`internal/providers/*`) | Direct VDF/ACF, SQLite, YAML, protobuf, AES/SHA3, Registry, and OAuth2/REST clients across all 9 storefronts |
| Windows integration | Pure-Go Win32 / COM (`golang.org/x/sys/windows` + vtables) | DPAPI, ShellExecute, native file dialogs, Toolhelp32, XInput, CoreAudio, Discord IPC |
| Interactive OAuth | Ephemeral pure-Go WebView2 host (`cmd/ogh-auth` -> `tools/auth/ogh-auth.exe`) | Isolated child process for Steam/Epic/Xbox/Battle.net sign-in; exits and wipes profile immediately (**0 MB resident**) |

Target: `GOOS=windows GOARCH=amd64 CGO_ENABLED=0` (see [windows-specific.md](windows-specific.md)).

## Clean Architecture & SOLID boundaries

Dependencies point strictly **inward** toward pure domain rules and application use cases. Boundaries are mechanically verified on every `go test` run by AST inspection in [`tests/architecture/clean_arch_test.go`](../tests/architecture/clean_arch_test.go):

```text
                  ┌──────────────────────────────────────────────┐
                  │  Composition Roots                           │
                  │  cmd/opengamehub (wire.go) · cmd/ogh-diag    │
                  └──────────────┬───────────────┬───────────────┘
                                 │ wires         │ injects *application.AppServices
                                 ▼               ▼
┌─────────────────────────────────────────┐   ┌──────────────────────────────────────┐
│  Infrastructure Adapters                │   │  Presentation Layer                  │
│  storage · providers/* · covers         │   │  internal/ui (Gio Desktop & Console) │
│  launcher · auth · updates · winapi     │   │  internal/console · internal/input   │
│  media · logging · protowire            │   │  internal/i18n (en.json / es.json)   │
└───────────────────┬─────────────────────┘   └──────────────────┬───────────────────┘
                    │ implements segregated ports                │ calls use cases & ports
                    ▼                                            ▼
                  ┌──────────────────────────────────────────────┐
                  │  Application Layer (internal/application)    │
                  │  ports.go · 6 Use Cases · AppServices facade │
                  │  Imports ONLY stdlib + internal/domain       │
                  └──────────────────────┬───────────────────────┘
                                         │
                                         ▼
                  ┌──────────────────────────────────────────────┐
                  │  Domain Layer (internal/domain)              │
                  │  UnifiedGame · Platform · LaunchSpec · Rules │
                  │  Imports ONLY Go standard library            │
                  └──────────────────────────────────────────────┘
```

Enforced architecture rules (`tests/architecture/clean_arch_test.go`):

1. **Domain Purity** — `internal/domain` imports only the Go standard library.
2. **Application Purity** — `internal/application` imports only the Go standard library and `internal/domain`.
3. **Covers Decoupling** — `internal/covers` never imports `internal/providers/*` or `internal/storage`; it receives `application.CoverPathStore`, `application.SettingsReader`, and `[]application.CoverSource`.
4. **UI Presentation Boundary** — `internal/ui` never imports `internal/storage`, `internal/providers/*`, `internal/covers`, `internal/winapi`, `internal/auth`, `internal/updates`, `internal/media`, `internal/logging`, or `golang.org/x/sys/*`. It communicates exclusively through `*application.AppServices` (plus `domain`, `console`, `input`, and `i18n`).
5. **Zero Coupled Tests** — No `*_test.go` files inside `internal/`, `cmd/`, or `scripts/`; all tests live in `tests/`.
6. **Zero C#/.NET Artifacts** — No `.cs`, `.csx`, `.csproj`, `.sln`, `.axaml`, or `.resx` files anywhere in the repository.

See [project-structure.md](project-structure.md) for the complete package tree and extension guide.

## Application startup

```text
cmd/opengamehub/main.go
  ├─ Tune Go runtime: debug.SetGCPercent(25), debug.SetMemoryLimit(32 MiB)
  ├─ Parse flags: -db, -console, -bench-seconds, -bench-console-toggle, -memprofile
  ├─ logging.InitDefault() → %LocalAppData%\OpenGameHUB\logs\app.log
  ├─ defer recoverAndReportCrash() → crash log + Win32 MessageBoxW
  ├─ wireAppServices(dbPath) (cmd/opengamehub/wire.go)
  │    ├─ storage.OpenGameDatabase + NewGameRepositoryAdapter + NewSettingsService
  │    ├─ providers.NewDefaultRegistry() (all 9 storefronts + cover sources)
  │    ├─ covers.NewMetadataServiceWithSources(...)
  │    ├─ launcher, auth.HostRunner, updates.UpdaterAdapter, winapi adapters, media, logging
  │    └─ Assemble 6 use cases → *application.AppServices
  ├─ services.Auth.CleanupOrphanedProfiles()
  ├─ gui := ui.NewApp(services)
  ├─ gui.LoadInitial() → immediate SQLite cache read + cover reconciliation
  └─ gui.Run(RunOptions) + app.Main()
       ├─ Start XInputPoller (foreground-only adaptive polling)
       ├─ If --console: enter fullscreen Console Mode
       ├─ If RefreshLibraryOnStartup: launch background RefreshLibrary()
       └─ If version != "dev": background UpdateUseCase.CheckForUpdate()
```

Persistent diagnostic logs live at `%LocalAppData%\OpenGameHUB\logs\app.log` with automatic rotation and secret scrubbing. Fatal panics are captured by `recoverAndReportCrash`, written to the log, and reported via a native Win32 message box.

**Why load cache before scanning:** the user sees their complete library immediately on launch even when a full multi-platform refresh runs in the background.

## Application use cases (`internal/application`)

Instead of a single monolithic service, orchestration is split by Single Responsibility Principle into 6 focused use cases bundled behind `*application.AppServices` (`internal/application/facade.go`):

| Use Case | File | Responsibility |
|----------|------|----------------|
| `LibraryUseCase` | `internal/application/library_usecase.go` | Cached load, 9-storefront refresh orchestration, deduplication, enrichment, cover operations, game launch, play session tracking, post-sync memory trim |
| `CollectionUseCase` | `internal/application/collection_usecase.go` | Create, rename, delete user collections; manage game memberships |
| `CustomGameUseCase` | `internal/application/custom_game_usecase.go` | Add/delete custom executables, resolve `.lnk` shortcuts, scan Windows installed programs |
| `AuthUseCase` | `internal/application/auth_usecase.go` | Interactive OAuth orchestration via `AuthHostRunner` and platform gateways (Steam, Epic, Xbox, Battle.net) |
| `SettingsUseCase` | `internal/application/settings_usecase.go` | Load/save settings & DPAPI secrets, portable preferences JSON export/import, reset |
| `UpdateUseCase` | `internal/application/update_usecase.go` | Check GitHub Releases, download & verify SHA-256 installer, fallback to release page |

All dependencies are defined as segregated interfaces in `internal/application/ports.go` (`GameReader`, `GameWriter`, `CoverPathStore`, `InstalledScanner`, `CloudLibraryProvider`, `PostScanEnricher`, `LaunchTargetResolver`, `CoverSource`, etc.). Concrete platform adapters are registered once in `internal/providers/registry.go` (`NewDefaultRegistry`) and injected in `cmd/opengamehub/wire.go`.

## Flow: refresh library (`LibraryUseCase.RefreshLibrary`)

```text
LibraryUseCase.RefreshLibrary(ctx)
│
├─ 0. Read existing games from GameRepository; preserve PlatformCustom entries
│
├─ 1. Run each InstalledScanner (isolated error handling per platform)
│      Steam · Epic · EA · Battle.net · Ubisoft · Riot · Rockstar · Xbox · GOG
│
├─ 2. Run each available CloudLibraryProvider (IsAvailable(settings))
│      Steam · Epic · GOG · Ubisoft · EA · Riot · Rockstar · Battle.net · Xbox
│      (failures recorded in failedCloud map without aborting other storefronts)
│
├─ 3. domain.PreserveCatalogEntriesForFailedProviders()
│      (keeps previously cached catalog titles for any failed cloud provider)
│
├─ 4. domain.FilterEpicWrappers() → domain.Deduplicate()
│      (dedup by install path, catalog ID, and normalized title using Platform.Priority)
│
├─ 5. Run each PostScanEnricher
│      Steam playtime/metadata · Ubisoft/Riot/Rockstar/Battle.net catalog cover URLs
│
├─ 6. GameRepository.SyncScannedGames(merged)
│      (transactional upsert + delete stale rows; preserves favorites & custom covers)
│
├─ 7. Reload final games from SQLite (attaching transient CatalogCoverUrl where needed)
│
└─ 8. ReleasePostSyncMemory()
       ├─ CloseIdleConnections() on HTTP/TLS pools
       ├─ PRAGMA shrink_memory on SQLite
       └─ runtime.GC() + debug.FreeOSMemory() + Win32 SetProcessWorkingSetSize
```

## Flow: launch / install & playtime tracking

```text
UI Launch action (Desktop grid/list/drawer or Console Hero)
│
├─ Multi-store grouped title? → show Store Choice modal if user picks a listing
│
└─ LibraryUseCase.LaunchAndRecord(ctx, game)
     ├─ If !game.IsInstalled:
     │    run matching LaunchTargetResolver (e.g. Xbox PFN → Microsoft Store big-id)
     ├─ GameLauncher.Launch(game)
     │    ├─ protocol      → Win32 ShellExecuteW("open", url)
     │    ├─ executable    → exec.Command(path, args...)
     │    └─ launcher-args → exec.Command(launcherPath, parsedArgs...)
     └─ RecordLauncherLaunch(game.Id, now)

If installed launch succeeded:
└─ LibraryUseCase.TrackPlaySession(ctx, game) (async)
     ├─ ProcessMonitor.MonitorSession (Toolhelp32 snapshot polling, zero WMI)
     ├─ PresenceClient.SetPlaying(title, discordAppID) via Discord Named Pipe IPC
     └─ On exit: clear Presence + AddPlaytimeMinutes + update LastPlayed in SQLite
```

See [ea-desktop.md](ea-desktop.md), [epic-and-legendary.md](epic-and-legendary.md), [riot.md](riot.md), [xbox.md](xbox.md), and [metadata-and-covers.md](metadata-and-covers.md) for platform-specific details.

## Presentation layer (`internal/ui`, `internal/console`, `internal/i18n`)

The Gio presentation layer is decomposed by Single Responsibility Principle:

| Module | Role |
|--------|------|
| `internal/ui/app.go` · `desktop_events.go` · `hotkeys.go` | Window lifecycle, event loop, keyboard shortcuts, gamepad frame dispatch |
| `internal/ui/header_view.go` · `sidebar_view.go` · `cards_view.go` · `detail_drawer.go` | Desktop 4-row shell, responsive sidebar, Grid/List cards, floating detail drawer |
| `internal/ui/settings_view.go` · `dialogs_view.go` | Settings modal, Add Custom Game, Collections, Store Choice, Steam Setup, Onboarding |
| `internal/ui/console_view.go` · `console_hero.go` · `console_carousel.go` · `console_overlays.go` | 10-foot Console Mode: Hero backdrop, carousel, Media Guide, Volume OSD, OSK |
| `internal/ui/cover_loader.go` · `library_actions.go` | Bounded-concurrency cover decoding (max 2 decoders), async use-case actions |
| `internal/ui/theme.go` · `icons.go` · `metrics.go` · `slider.go` · `components.go` | Dark/Light palettes, pure-vector icons, responsive layout metrics, custom widgets |
| `internal/console/` | Console Mode state machine (`navigation.go`, `catalog.go`, `keyboard.go`) |
| `internal/i18n/` | Embedded `en.json` and `es.json` translation catalogs |

## Auxiliary executables & build tools

- `cmd/ogh-auth` -> `tools/auth/ogh-auth.exe`: Pure-Go ephemeral WebView2 COM OAuth host (see [auth-browser-security.md](auth-browser-security.md)).
- `cmd/ogh-diag`: Headless CLI for full 9-provider scans, shadow DB parity diffs (`-diff`), cover enrichment, and memory profiling (see [performance-profiling.md](performance-profiling.md)).
- `scripts/gen-icon`: Generates `Assets/app.ico` from `Assets/app.png`.
- `scripts/gen-winres`: Generates the Windows COFF resource (`cmd/opengamehub/rsrc_windows_amd64.syso`) embedding `Assets/app.ico` and `app.manifest`.

## CI and releases

`.github/workflows/build-installer.yml` runs on `windows-2022` with Go from `go.mod`:

| Trigger | `ci` job | `installer-check` job | `publish` job |
|---------|----------|----------------------|---------------|
| Push / PR to `main`/`master` | `gofmt` + `go vet` + `go test` w/ coverage + PR comment + Go build verification | Installs Inno Setup 6, builds & verifies `OpenGameHUB-Setup-ci.exe` + `.sha256` | — |
| Tag `alpha-*`, `beta-*`, `x.y.z` | Same | Skipped (superseded by `publish`) | Publishes Go binaries, optionally signs (`OpenGameHUB.exe` + `ogh-auth.exe`), builds & optionally signs Inno Setup installer, writes `.sha256`, attaches to GitHub Release |
| Manual `workflow_dispatch` | Same | Runs | — |

See [app-updater.md](app-updater.md) and [testing.md](testing.md).
