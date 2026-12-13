# Go Rewrite Plan (Completed — 100% Pure Go & Clean Architecture)

## Goals

- Cut idle Private Bytes / Working Set from **170–280 MB** (.NET 8 + Avalonia + Skia/ANGLE) down to **single-digit MB Working Set** and minimal Go heap.
- Keep idle CPU near **0%** (event-driven UI rendering, foreground-only adaptive gamepad polling, bounded concurrency).
- Preserve **100% compatibility** with existing `%LocalAppData%\OpenGameHUB` user data (`library.db`, `settings.json`, DPAPI `secrets.dat`, `xbox/*.dat`, `covers/`, stable game IDs).
- Eliminate every C#/.NET dependency (`GameLib.NET`, `GameFinder`, Avalonia, WebView2 .NET host) and `legendary.exe` so the entire repository and shipped binaries are **100% pure Go (`CGO_ENABLED=0`)**.

## Final Architecture (100% Pure Go — Zero C#/.NET)

1. **Main Process (`cmd/opengamehub`, pure Go 1.26 + Gio D3D11 UI)**:
   - Zero .NET CLR, zero WebView2 in-process, zero Skia/ANGLE, zero Python/`legendary.exe`.
   - Tuned Go runtime (`debug.SetGCPercent(25)`, `debug.SetMemoryLimit(32 MiB)`), `PRAGMA cache_size = -2000` (2 MiB SQLite cache), `text.NoSystemFonts()`, bounded cover cache, max 2 concurrent cover decoders, post-sync working-set trim.
   - Strict **Clean Architecture + SOLID** boundaries (`internal/domain` -> `internal/application` -> adapters + `internal/ui`, wired in `cmd/opengamehub/wire.go`) enforced by AST tests in `tests/architecture/clean_arch_test.go`.
   - All **9 storefront providers** (installed + cloud), Desktop UI, Console Mode (XInput, CoreAudio COM volume, Spotify media, OSK), cover pipeline, updater, and DPAPI secret/token stores run natively in pure Go.
2. **Pure-Go Ephemeral OAuth WebView2 Host (`cmd/ogh-auth` -> `tools/auth/ogh-auth.exe`)**:
   - Pure-Go Win32 + direct `ICoreWebView2*` COM vtable child binary invoked **only** during interactive Steam/Epic/Xbox/Battle.net sign-in; destroys `AuthProfile/{session}` and exits immediately (**0 MB resident**).

## Migration Phases

- **Phase 0 (Completed)**: Go toolchain setup, `ogh-diag` memory benchmark, Gio UI PoC with paginated cover grid + live RAM metrics, temporary ephemeral `ogh-bridge.exe`.
- **Phase 1 (Completed)**: Full backend parity in Go — all **9 providers** (Steam VDF/ACF + Web API + local VDF, Epic `.item` + cloud, GOG `galaxy-2.0.db`, Ubisoft protobuf+YAML, EA registry/XML + decryption + log fallback, Battle.net `product.db` protobuf + registry + embedded catalog, Riot metadata/catalog, Rockstar AES `titles.dat`, Xbox DPAPI tokens + PC Game Pass SIGL/DisplayCatalog + `AppxManifest.xml`), full `MetadataService` cover pipeline (local, CDNs, IGDB, SteamGridDB, Steam Store, Wikipedia, 600×900 JPEG normalizer), multi-store grouping, `ProcessMonitor` (`CreateToolhelp32Snapshot`, 0 WMI), `CustomGameUseCase`, `PreferencesTransfer`, OAuth security policies (`AuthHostPolicy`, PKCE), GitHub Releases updater + SHA-256 verification, and `ogh-diag -diff` shadow parity verification.
  - **Measured Phase 1 results (real 532-game scan across all 9 providers)**:
    - Scan time: **7.82 s** (vs 20.2 s in legacy C# `tools/Diag`)
    - Working set: **8.5 MB -> 24.7 MB** (vs 24.3 -> **305.4 MB** in legacy C# `tools/Diag`)
    - Go heap alloc: **0.5 MB -> 1.5 MB** (vs 0.8 -> **59.2 MB** in legacy C# `tools/Diag`)
    - Covers resolved/available: **531 / 532** (52/52 Steam, 5/5 Riot, 474/474 Game Pass)
    - UI profiling fix: switching Gio to `text.NoSystemFonts()` + cached `paint.ImageOp` cut live Go UI heap in half (34 MB -> 17 MB) and eliminated per-frame D3D11 texture allocations.
- **Phase 2 (Completed)**: Full Desktop UI in pure Go + Gio (`cmd/opengamehub`):
  - **2A (i18n, Themes, Hotkeys, Native Dialogs)**: Full `en`/`es` JSON catalogs (`internal/i18n`), Dark / Light / System themes (`internal/ui/theme.go`), font scaling, keyboard hotkeys (`F5`, `Ctrl+F`, `Ctrl+,`, `Esc`, `←`/`→`), Win32 `GetOpenFileNameW`/`GetSaveFileNameW`/`MessageBoxW` dialogs (`internal/winapi/dialogs_windows.go`), and full SQLite CRUD for collections/custom covers.
  - **2B (MainWindow, Grid/List, Collections, Detail Drawer)**: Responsive paginated Grid and List views, card size controls, sidebar with All/Favorites/Installed/Platforms/Collections, search + 6 sort modes, multi-store game grouping, right-side detail drawer (Launch, Choose Store, Favorite, Collections, Open Folder, Change/Reset Custom Cover, Delete Custom Game), playtime tracking + Discord IPC presence, and update banner.
  - **2C (Settings & Modals)**: Complete Settings modal, Add Custom Game (Win32 picker + Windows Uninstall Registry scanner), Collection Create/Rename, Store Choice, Steam Setup wizard, and Onboarding banner.
  - **2D (Isolated Ephemeral WebView2 Auth Host)**: Ephemeral auth process enforcing `auth-browser-security.md` (disposable `AuthProfile/{session}` wiped on exit + startup orphan cleanup, HTTPS + DNS-label right-to-left allowlist, no script injection, 1 MiB response cap), **0 MB** WebView2 resident overhead after sign-in.
  - **2E (Runtime Hardening & Windows Integration)**: Secret-sanitized rotating file logger (`%LocalAppData%\OpenGameHUB\logs\app.log`), global `recover()` crash handler, verified SHA-256 silent Inno Setup in-app updater, and pure-Go COFF `.syso` resource generator (`scripts/gen-winres`) embedding `Assets/app.ico` + `app.manifest`.
  - **2F (Packaging & CI)**: `publish-go.ps1`, Inno Setup integration in `build-installer.ps1` + parameterized `installer/OpenGameHUB.iss`.
  - **Measured Phase 2 Desktop GUI benchmark (`OpenGameHUB.exe`, 530 real games, `-bench-seconds 5`)**:
    - Binary size: **18.2 MB** (`-trimpath -ldflags="-s -w -H=windowsgui"`)
    - Working Set (post-sync/idle): **5.6 MB** · Go Heap Alloc: **11.5 MB** · Goroutines: **6**
- **Phase 3 (Completed)**: Fullscreen Console Mode in pure Go + Gio:
  - **3A (`internal/input`)**: Pure-Go dynamic XInput loader (`xinput1_4.dll`/`1_3`/`9_1_0`, 0 CGO), foreground-only adaptive polling (**33 ms** interactive / **400 ms** idle), stick deadzone + initial/sustained repeat, and Media Guide hold/tap state machine (hold `X` 350 ms, `LT`/`RT` volume repeat, `Back`/`Start` search).
  - **3B (`internal/media`)**: Native Windows media keys (`keybd_event`), Spotify desktop window reader + `WM_APPCOMMAND` control, pure-Go COM vtable CoreAudio master volume/mute controller (`IMMDeviceEnumerator` -> `IAudioEndpointVolume`), and 2-second floating volume OSD.
  - **3C (`internal/console`)**: Console Mode region navigation state machine (`Search`, `Exit`, `Play`, `Categories`, `Games`, `Media`), dynamic category strip, and 5-row QWERTY On-Screen Keyboard (`OnScreenKeyboard`).
  - **3D (`internal/ui/console_*.go`)**: Fullscreen 10-foot Gio UI with Hero poster panel, category strip, bounded horizontal cover carousel, controller hints bar + hold-X charge indicator, Media Guide overlay, Volume OSD, OSK overlay, Discord Rich Presence, `F11` hotkey, top-bar Console Mode button, and `--console` CLI flag.
  - **Measured Phase 3 benchmarks (`OpenGameHUB.exe`, `18.4 MB`, 530 real games, `-bench-seconds 5`)**:
    - **Desktop Mode**: Working Set **3.3 MB**, Go Heap **11.6 MB**, **7** goroutines.
    - **Console Mode (`-console`)**: Working Set **3.2 MB**, Go Heap **10.2 MB**, **8** goroutines, **6** carousel covers resident.
- **Phase 4 (Completed — C# scanning bridge eliminated)**: Replaced every remaining `bridge/OghCSharpBridge` dependency (`GameFinder.StoreHandlers.Xbox`, `GameLib.NET`, `GameFinder.StoreHandlers.EADesktop.Crypto`) with pure-Go native implementations and deleted `bridge/OghCSharpBridge/` and `internal/bridge/`:
  - **4A (`internal/providers/xbox/scanner_windows.go`)**: Native `.GamingRoot` (`RGBX` + UTF-16LE) fixed-drive scanner + `GamingServices\PackageRepository\Root` registry + `AppxManifest.xml` parser.
  - **4B (`ubisoft`, `riot`, `rockstar`, `domain`)**: Native installed scanners for Ubisoft (`SOFTWARE\Ubisoft\Launcher\Installs`), Riot (`ProgramData\Riot Games\Metadata\*\*.product_settings.yaml`), and Rockstar (`titles.dat` + Registry + Uninstall), plus `FilterEpicWrappers`.
  - **4C (`internal/providers/ea/crypto.go`, `hwinfo_windows.go`, `cpuid_amd64.s`)**: Pure-Go EA Desktop `IS` decryption (`SHA-1` + `SHA3-256` + `AES-256-CBC`) using Win32 `GetVolumeInformationW`, SMBIOS `GetSystemFirmwareTable('RSMB')`, amd64 `CPUID`, and `cfgmgr32.dll` `CM_Get_Device_ID_ListW` (zero WMI, zero subprocesses).
  - **4D (Shadow A/B parity diff)**: Confirmed **532/532** exact game and ID parity while cutting full 9-provider scan duration from **24.58 s** down to **5.66 s** (**4.3× faster**), **5.7 MB** working set, **1.2 MB** Go heap.
- **Phase 5 (Completed — `legendary.exe` eliminated)**: Replaced the external `legendary.exe` Python/PyInstaller CLI with a 100% pure-Go Epic Games OAuth2 + Windows Assets + Bulk Catalog client:
  - **5A (`internal/storage/epic_tokens.go`)**: DPAPI-encrypted `%LocalAppData%\OpenGameHUB\epic\tokens.dat` store with one-time non-destructive migration from `~/.config/legendary/user.json`.
  - **5B (`internal/providers/epic/cloud.go`)**: Direct `epicgames.com/id/login` OAuth2 (`authorization_code` + automatic `refresh_token` + session revocation on logout), `/launcher/api/public/assets/Windows?label=Live`, batched `/catalog/api/shared/namespace/{ns}/bulk/items` (concurrency 4, DLC/UE filtering, cover `keyImages` priority, stable `epic:legendary:<appName>` IDs).
  - **5C/5D**: Wired native `EpicCloud`, removed `legendary.gl` from OAuth allowlists, stopped bundling `tools/legendary.exe`.
- **Phase 6 (Completed — 1:1 Visual Parity & Responsive Dynamic UI)**: Recreated the Dark/Light visual design system, responsive breakpoints (`Compact < 820dp`, `Medium 820–1039dp`, `Wide >= 1040dp`), full-bleed Grid cards, List rows, floating `DetailDrawer`, Console Mode cinema backdrop/carousel/overlays, and Settings/Modals in pure Go + Gio.
  - **Measured Phase 6 benchmark (`OpenGameHUB.exe`, `18.7 MB`, 532 real games, `-bench-seconds 5 -bench-console-toggle`)**:
    - Working Set: **4.2 MB**, Go Heap: **12.5 MB**, **7** goroutines, **8** resident covers.
- **Phase 7 (Completed — C# Retirement, Pure-Go OAuth Host, Clean Architecture & SOLID Refactor, Decoupled Test Suite, Unified Go CI/CD & Inno Setup)**:
  - **7A (Pure-Go WebView2 OAuth Host)**: Replaced the last .NET helper (`bridge/OghAuthHost`) with `cmd/ogh-auth` + `internal/auth/webview2_windows.go` (direct `ICoreWebView2*` COM vtables, zero .NET runtime), built by `publish-go.ps1` into `publish/win-x64/tools/auth/ogh-auth.exe`.
  - **7B (Complete C#/.NET Retirement)**: Deleted all `.cs`, `.csproj`, `.sln`, `.axaml`, `.resx`, and legacy C# publish/CI files; enforced permanently by `TestRule6_ZeroDotNetArtifacts`.
  - **7C (Clean Architecture & SOLID Refactor)**:
    - Extracted pure domain entities/rules into `internal/domain/` (stdlib only).
    - Replaced `internal/library` with segregated ports (`internal/application/ports.go`) and 6 focused use cases (`LibraryUseCase`, `CollectionUseCase`, `CustomGameUseCase`, `AuthUseCase`, `SettingsUseCase`, `UpdateUseCase`, `AppServices`) depending solely on `internal/domain` + stdlib.
    - Split `internal/storage/` (`database.go`, `migrations.go`, `game_repo.go`, `collection_repo.go`, `repo_adapter.go`, `ports_check.go`, etc.), centralized all 9 storefronts in `internal/providers/registry.go` + `cover_sources.go`, decoupled `internal/covers/` via `CoverPathStore`/`SettingsReader`/`[]CoverSource`, split `internal/ui/` by SRP (`header_view.go`, `sidebar_view.go`, `desktop_events.go`, `cover_loader.go`, `library_actions.go`, `console_hero.go`, `console_carousel.go`, `console_overlays.go`, etc.), and isolated all wiring in `cmd/opengamehub/wire.go`.
  - **7D (Decoupled Black-Box Test Suite & AST Architecture Guard)**: Moved every test out of `internal/`, `cmd/`, and `scripts/` into `tests/` (`tests/architecture/clean_arch_test.go`, 14 `tests/unit/*` packages, and `tests/integration/library_pipeline_test.go`) enforcing Rules 1–6 on every run.
  - **7E (Unified Go CI/CD & Inno Setup)**: Consolidated CI into `.github/workflows/build-installer.yml` with 3 jobs (`ci`, `installer-check` with Inno Setup 6 on every push/PR, and `publish` on tags with optional Azure Trusted Signing / Authenticode PFX signing of `OpenGameHUB.exe`, `tools/auth/ogh-auth.exe`, and `OpenGameHUB-Setup-<ver>.exe`).

## Summary: Legacy C# (.NET 8 / Avalonia) vs Final Pure Go (Phases 0–7 Complete)

| Metric (Real 530+ game library) | Legacy C# (.NET 8 + Avalonia) | Final Pure Go (Phases 0–7 Complete) |
|---|---|---|
| Headless 9-provider full scan | 20.2 s · 305.4 MB WS · 59.2 MB heap | **5.7 s** · **5.5 MB WS** · **1.2 MB heap** |
| Desktop UI idle Working Set | 170–280 MB | **3.3–4.2 MB** (11–12.5 MB Go heap) |
| Console Mode Working Set | ~220+ MB | **3.2–4.2 MB** (10–12.5 MB Go heap) |
| External runtime dependencies | .NET 8 + GameLib.NET + GameFinder + `legendary.exe` + C# WebView2 host | **None (100% pure Go, `CGO_ENABLED=0`)** |
| Shipped binaries | Self-contained multi-DLL (~150+ MB) | **`OpenGameHUB.exe` (~18.7 MB) + `tools/auth/ogh-auth.exe`** |
| Architecture & test hygiene | Coupled internal tests, mixed layers | **AST-enforced Clean Architecture + 100% decoupled `tests/`** |
