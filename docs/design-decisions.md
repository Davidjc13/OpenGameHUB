# Design decisions

This document captures the **why** behind architectural and engineering decisions visible in the codebase.

## Pure Go + Gio (`CGO_ENABLED=0`) over .NET / Avalonia / Electron

**Decision:** build OpenGameHUB as a 100% pure-Go (`go 1.26.0`, `CGO_ENABLED=0`) desktop application rendered with [Gio](https://gioui.org) (Direct3D 11 on Windows).

**Reasons:**

- A game launcher runs alongside demanding games; idle memory and CPU must stay negligible (~3–6 MB Working Set, ~11–13 MB Go heap, near-0% idle CPU vs 170–280 MB under the earlier .NET 8 + Avalonia + Skia/ANGLE implementation).
- Single static ~18–19 MB `OpenGameHUB.exe` with zero runtime framework installation, zero DLL sprawl, and zero CGO build dependencies.
- Full control over GC tuning (`debug.SetGCPercent(25)`, `debug.SetMemoryLimit(32 MiB)`), font memory (`text.NoSystemFonts()`), bounded cover decoding (max 2 decoders), and explicit OS working-set trimming.

See [go-rewrite-plan.md](go-rewrite-plan.md) for full before/after benchmarks.

---

## Clean Architecture + SOLID enforced by AST tests

**Decision:** separate `internal/domain` (pure stdlib), `internal/application` (segregated ports + 6 use cases), infrastructure/provider adapters, and `internal/ui` (Gio presentation), wired only in `cmd/opengamehub/wire.go`, and enforce all boundaries mechanically in [`tests/architecture/clean_arch_test.go`](../tests/architecture/clean_arch_test.go).

**Reasons:**

- Prevents platform-specific code, SQLite queries, or Win32 syscalls from leaking into UI or domain rules.
- Segregated ports (`InstalledScanner`, `CloudLibraryProvider`, `PostScanEnricher`, `LaunchTargetResolver`, `CoverSource`) let new storefronts plug in via `internal/providers/registry.go` without editing `LibraryUseCase` or `MetadataService` (Open/Closed Principle).
- Every use case can be tested deterministically with pure Go fakes without real launchers, network, or Windows Registry state.

---

## Decoupled black-box test suite (`tests/`)

**Decision:** place all tests in `tests/` (`tests/architecture/`, `tests/unit/`, `tests/integration/`) and enforce **zero** `*_test.go` files inside `internal/`, `cmd/`, or `scripts/`.

**Reasons:**

- Tests exercise exported contracts (`package foo_test`) rather than private internals, discouraging brittle implementation-coupled tests.
- Keeps production packages clean and makes test coverage boundaries explicit (`-coverpkg=./internal/... ./tests/...`).

---

## Pure-Go SQLite (`modernc.org/sqlite`) as local library

**Decision:** persist the unified library, collections, and saved favorites in `%LocalAppData%\OpenGameHUB\library.db` using `modernc.org/sqlite` with a single connection (`SetMaxOpenConns(1)`) and `PRAGMA cache_size = -2000` (~2 MiB cap).

**Reasons:**

- Instant startup: `LibraryUseCase.LoadCachedGames()` displays the library before any disk or network scan begins.
- Preserves favorites, collections, custom covers, custom games, and playtime across sessions.
- 100% schema-compatible with existing `%LocalAppData%\OpenGameHUB\library.db` files and single-file portable.
- Zero CGO requirement (`CGO_ENABLED=0`).

**Trade-off:** scanning must reconcile with persisted rows (`SyncScannedGames` removes uninstalled/stale rows while re-applying favorites, custom covers, and `PlatformCustom` entries).

---

## Native Go storefront scanners & providers (zero GameLib.NET, zero GameFinder, zero `legendary.exe`)

**Decision:** implement all 9 storefronts (Steam, Epic, GOG, Ubisoft, EA, Battle.net, Rockstar, Riot, Xbox/Game Pass) directly in pure Go under `internal/providers/*`.

**Reasons:**

- Eliminates .NET CLR overhead, Python/PyInstaller subprocesses (`legendary.exe`), and third-party runtime dependencies.
- Full 9-provider scan dropped from ~20–25 s / 305 MB WS down to ~5–6 s / ~5.5 MB WS.
- Each scanner and cloud provider runs in isolation inside `LibraryUseCase.RefreshLibrary`; if one storefront fails, cached catalog rows for that provider are preserved (`domain.PreserveCatalogEntriesForFailedProviders`) and the rest of the library succeeds.

---

## Native Epic OAuth2 + `com.epicgames.launcher://` install protocol

**Decision:** authenticate directly with Epic Games OAuth2 (`internal/providers/epic/cloud.go`), store tokens encrypted with Windows DPAPI in `%LocalAppData%\OpenGameHUB\epic\tokens.dat` (with one-time non-destructive migration from legacy `~/.config/legendary/user.json`), and trigger installs via `com.epicgames.launcher://apps/...?action=install`.

**Reasons:**

- Eliminates bundling or auto-downloading `legendary.exe`.
- Delegating installs to the official Epic Games Launcher ensures proper DRM, patching, install paths, and uninstallation without blocking OpenGameHUB on multi-gigabyte downloads.

See [epic-and-legendary.md](epic-and-legendary.md).

---

## Pure-Go ephemeral WebView2 OAuth host (`cmd/ogh-auth`)

**Decision:** run interactive OAuth sign-in (Steam, Epic, Xbox, Battle.net) in a dedicated pure-Go child binary (`tools/auth/ogh-auth.exe`) using direct `ICoreWebView2*` COM vtables (`internal/auth/webview2_windows.go`) and a disposable `%LocalAppData%\OpenGameHUB\AuthProfile\{session}` directory.

**Reasons:**

- WebView2 (`msedgewebview2.exe`) can allocate 150–250 MB while open; isolating it in an ephemeral helper ensures **0 MB resident** memory after sign-in completes or is cancelled.
- Enforces strict HTTPS + right-to-left DNS allowlists (`internal/auth/policy.go`), disables DevTools/host objects/downloads, caps response reads, and deletes the temporary profile on exit (plus startup orphan cleanup via `AuthUseCase.CleanupOrphanedProfiles()`).

See [auth-browser-security.md](auth-browser-security.md).

---

## Deduplication, platform priority & multi-store grouping

**Decision:**
1. `domain.FilterEpicWrappers` and `domain.Deduplicate` collapse duplicate entries sharing an install path, catalog ID, or normalized title using `Platform.Priority()`:
   `Riot (100) > Steam (95) > Ubisoft (90) > EA (88) > GOG (80) > Battle.net (75) > Rockstar (70) > Game Pass (68) > Epic (60) > Custom (10)`.
2. `domain.GroupByTitle` groups distinct multi-store copies of the same title under a primary `UnifiedGame` with `AlternateListings` so users see one card and can pick their preferred storefront when launching.

**Reason:** Epic frequently acts as a wrapper for native Riot/Ubisoft/EA titles, and many players own the same game across Steam, Epic, GOG, and Game Pass.

---

## Stable IDs & `LaunchSpec`

**Decision:**
- Every game gets a deterministic, platform-prefixed ID (e.g. `steam:{appId}`, `epic:legendary:{appName}`, `gamepass:catalog:{pfn}`, `{slug}:path:{hash}`, `custom:{slug}-{hash}`). Favorites, collections, and cover cache filenames key off `Id`, so formats remain stable across upgrades.
- `LaunchSpec` stores a single `(Kind, Value)` pair (`protocol`, `executable`, or `launcher-args`) in SQLite so persistence stays decoupled from launcher execution (`internal/launcher/launcher.go`).

---

## Layered cover resolution (`CoverSource` chain)

**Decision:** `internal/covers/metadata.go` (`MetadataService`) resolves covers in layers via injected `[]application.CoverSource` plus generic fallbacks: local folder / disk cache -> Steam local cache -> transient `CatalogCoverUrl` -> Steam CDN / Battle.net / Riot / Rockstar / Steam Store API -> optional IGDB & SteamGridDB -> Wikipedia fallback, normalizing downloaded images to 600×900 JPEG.

**Reason:** minimizes rate-limited API calls, works out-of-the-box with zero API keys, and keeps `internal/covers` decoupled from `internal/providers/*` and `internal/storage`.

---

## Pure-Go EA Desktop `IS` decryption (zero WMI)

**Decision:** decrypt EA Desktop's local encrypted `InstallInfo` (`IS`) cache directly in Go (`internal/providers/ea/crypto.go`, `hwinfo_windows.go`, `cpuid_amd64.s`) using Win32 `GetVolumeInformationW`, SMBIOS `GetSystemFirmwareTable('RSMB')`, amd64 `CPUID`, and `cfgmgr32.dll` (`CM_Get_Device_ID_ListW`), with EA log parsing as fallback.

**Reason:** EA offers no public third-party library API; replacing WMI (`Win32_VideoController`) and `GameFinder` with direct Win32/SMBIOS/CPUID calls removed both .NET and slow COM/WMI overhead. See [ea-desktop.md](ea-desktop.md).

---

## Game Pass install: on-demand PFN -> Store big-id resolution

**Decision:** when installing an uninstalled Game Pass title, `LibraryUseCase.LaunchAndRecord` invokes `xbox.LaunchTargetResolver` (`ResolveStoreProductId`) to map the Package Family Name (PFN) to the Microsoft Store big-id via `displaycatalog.mp.microsoft.com`, then opens `msxbox://game/?productId={bigId}` (falling back to `ms-windows-store://pdp/?PFN={pfn}`).

**Reason:** Xbox title-history APIs expose legacy numeric IDs that fail inside `msxbox://`; resolving PFN -> big-id on click keeps refresh fast while ensuring working deep links. See [xbox.md](xbox.md).

---

## Verified GitHub Releases updater & Inno Setup 6

**Decision:** query `api.github.com/repos/Davidjc13/OpenGameHUB/releases?per_page=30`, require an HTTPS GitHub host and a matching `.sha256` sidecar, verify SHA-256 before executing anything, and run the per-user Inno Setup 6 installer silently via a detached `apply-update.cmd` relaunch script.

**Reason:** no custom update infrastructure required, identical artifact for manual and in-app updates, and cryptographic integrity enforcement before execution. See [app-updater.md](app-updater.md).

---

## Windows-only focus & Developer mode

- **Windows-only:** all target PC game launchers, Registry keys, DPAPI, `.GamingRoot`/Appx, XInput, CoreAudio, and WebView2 COM target Windows 10/11 x64. See [windows-specific.md](windows-specific.md).
- **Developer mode:** gated behind `OPENGAMEHUB_DEV=1` (or `-bench-seconds > 0` for the metrics overlay) so diagnostic reset actions and live memory metrics stay hidden in regular end-user sessions. See [developer-mode.md](developer-mode.md).
