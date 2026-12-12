# Go Rewrite Plan (Memory & Resource Optimization)

## Goals

- Cut idle Private Bytes from **170–280 MB** (.NET 8 + Avalonia + Skia/ANGLE) down to **20–50 MB** in Go.
- Keep idle CPU near **0%** (event-driven UI rendering, adaptive gamepad polling, bounded concurrency).
- Preserve **100% compatibility** with existing `%LocalAppData%\OpenGameHUB` user data (`library.db`, `settings.json`, DPAPI `secrets.dat`, `xbox/*.dat`, `covers/`, stable game IDs).
- Keep C# dependencies (`GameLib.NET`, `GameFinder.StoreHandlers.EADesktop`, `GameFinder.StoreHandlers.Xbox`) and `legendary.exe` (Epic/Heroic CLI) **strictly out-of-process and ephemeral** during transition so they occupy **0 MB** when idle, with a phased roadmap to replace every one in pure Go.

## Architecture (Strangler Fig + Ephemeral Helpers)

1. **Main Process (`cmd/opengamehub`, pure Go + Gio D3D11 UI)**:
   - No .NET CLR, no WebView2, no Skia/ANGLE overhead.
   - Tuned Go runtime (`GOGC=50`, `GOMEMLIMIT=64MiB`), `PRAGMA cache_size = -2000` (2 MiB SQLite cache), bounded LRU cover cache (`48` downscaled thumbnails), max 2 concurrent cover decoders.
2. **Ephemeral C# Bridge (`bridge/OghCSharpBridge` -> `ogh-bridge.exe`)**:
   - Headless .NET 8 console tool invoked **only** during library scan (`scan-installed`, `scan-xbox`, `ea-decrypt <path>`).
   - Emits JSON on `stdout` and exits immediately; Windows reclaims 100% of CLR/GameLib/GameFinder memory on exit.
3. **Ephemeral OAuth WebView2 (`cmd/ogh-auth`, Phase 2)**:
   - Isolated child process for Steam/Epic/Xbox/Battle.net login; destroys `AuthProfile/{uuid}` and exits on completion (0 MB resident).
4. **Epic / `legendary.exe` (temporary -> Phase 5 pure Go)**:
   - Invoked via `os/exec` (`internal/providers/epic/legendary.go`) until replaced by a native Go Epic OAuth2 + Assets/Catalog client storing tokens in DPAPI.

## Migration Phases

- **Phase 0 (Completed)**: Go toolchain (`1.27.4`), `ogh-diag` memory benchmark, Gio UI PoC with paginated cover grid + live RAM metrics, ephemeral `ogh-bridge.exe`.
- **Phase 1 (Completed)**: Full backend parity in Go — all **9 providers** (Steam VDF/ACF + Web API + local VDF, Epic `.item` + `legendary`, GOG `galaxy-2.0.db`, Ubisoft protobuf+YAML, EA registry/XML + ephemeral bridge decrypt + log fallback, Battle.net `product.db` protobuf + registry + embedded catalog, Riot metadata/catalog, Rockstar AES `titles.dat`, Xbox DPAPI tokens + PC Game Pass SIGL/DisplayCatalog + `AppxManifest.xml`), full `MetadataService` cover pipeline (local, CDNs, IGDB, SteamGridDB, Steam Store, Wikipedia, 600×900 JPEG normalizer), `GameLibraryGrouper`, `GameProcessMonitor` (`CreateToolhelp32Snapshot`, 0 WMI), `CustomGameService`, `PreferencesTransfer`, OAuth security policies (`AuthHostPolicy`, PKCE), GitHub Releases updater + SHA-256 verification, and `ogh-diag -diff` shadow parity verification.
  - **Measured Phase 1 results (real 532-game scan across all 9 providers, ephemeral `ogh-bridge`)**:
    - Scan time: **7.82 s** (vs 20.2 s in C# `tools/Diag`)
    - Working set: **8.5 MB → 24.7 MB** (vs 24.3 → **305.4 MB** in C# `tools/Diag`)
    - Go heap alloc: **0.5 MB → 1.5 MB** (vs 0.8 → **59.2 MB** in C# `tools/Diag`)
    - Covers resolved/available: **531 / 532** (52/52 Steam, 5/5 Riot, 474/474 Game Pass)
    - UI profiling fix: switching Gio to `text.NoSystemFonts()` + cached `paint.ImageOp` cut live Go UI heap in half (34 MB → 17 MB) and eliminated per-frame D3D11 texture allocations.
- **Phase 2 (Next)**: Full Desktop UI in Gio (Grid/List, Sidebar collections, Settings, onboarding, `en`/`es` i18n, custom covers, updater) + isolated `ogh-auth` WebView2 helper + Inno Setup packaging + further D3D11/software GPU memory profiling.
- **Phase 3**: Console Mode (fullscreen gamepad UI, XInput, CoreAudio volume, Discord IPC, OSK, SMTC/Discord toast integration).
- **Phase 4 (Remove C# entirely)**: Replace `GameFinder.Xbox` (`.GamingRoot` scanner), remaining `GameLib.NET` launchers (Ubisoft/Rockstar registry + existing native scanners), and `GameFinder.EADesktop` (Go WMI/SMBIOS hardware fingerprint + `crypto/aes`). Validate 1:1 parity via `ogh-diag -diff`, then delete `bridge/OghCSharpBridge`.
- **Phase 5 (Remove `legendary.exe`)**: Implement native Go Epic OAuth2 + Assets/Catalog client with DPAPI token storage and one-time migration from `~/.config/legendary/user.json`.
