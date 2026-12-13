# Cloud library providers & storefront contracts

OpenGameHUB separates storefront discovery from business orchestration using Clean Architecture ports in `internal/application/ports.go`. All 9 storefronts implement these contracts in pure Go and are assembled once in `internal/providers/registry.go`.

---

## Core storefront ports (`internal/application/ports.go`)

```go
// InstalledScanner discovers locally installed games for a single platform (OCP/DIP).
type InstalledScanner interface {
    Platform() domain.Platform
    ScanInstalled(ctx context.Context) ([]domain.UnifiedGame, error)
}

// CloudLibraryProvider fetches owned/catalog games for a single platform (OCP/DIP).
type CloudLibraryProvider interface {
    Platform() domain.Platform
    IsAvailable(settings domain.AppSettings) bool
    FetchCloudGames(ctx context.Context, settings domain.AppSettings, installed []domain.UnifiedGame) ([]domain.UnifiedGame, error)
}

// PostScanEnricher enriches merged games with platform metadata (playtime, catalog cover URLs, etc.).
type PostScanEnricher interface {
    Enrich(ctx context.Context, settings domain.AppSettings, games []domain.UnifiedGame) []domain.UnifiedGame
}

// LaunchTargetResolver optionally resolves an on-demand launch/install spec prior to launching.
type LaunchTargetResolver interface {
    Platform() domain.Platform
    ResolveLaunchTarget(ctx context.Context, game domain.UnifiedGame) (domain.LaunchSpec, bool)
}
```

### Responsibilities

| Contract | Purpose |
|----------|---------|
| `InstalledScanner` | Scans local disk, registry, manifests, or launcher DBs for installed games (`IsInstalled = true`). |
| `CloudLibraryProvider` | Checks `IsAvailable(settings)` and returns owned/catalog **uninstalled** games (`IsInstalled = false`), skipping titles already present in `installed`. |
| `PostScanEnricher` | Runs after cross-platform deduplication to merge playtime/last-played stats or backfill deterministic `CatalogCoverUrl` values. |
| `LaunchTargetResolver` | Optionally rewrites a game's `LaunchSpec` right before launching (for example, resolving a Game Pass PFN to a Microsoft Store ProductId). |
| `IdleConnectionCloser` | Releases idle HTTP/TLS pools after library refresh (`CloseIdleConnections()`). |

---

## Central registration: `providers.NewDefaultRegistry()`

File: `internal/providers/registry.go`

`NewDefaultRegistry()` constructs a `providers.Registry` containing all 9 storefronts and passes its slices into `application.NewLibraryUseCase` (wired in `cmd/opengamehub/wire.go` and `cmd/ogh-diag/main.go`):

- **InstalledScanners (9):** `steam`, `epic`, `ea`, `battlenet`, `ubisoft`, `riot`, `rockstar`, `xbox`, `gog`
- **CloudProviders (9):** `steam`, `epic`, `gog`, `ubisoft`, `ea`, `riot`, `rockstar`, `battlenet`, `xbox`
- **Enrichers (5):** `steam.Enricher`, `ubisoft.CoverEnricher`, `riot.CoverEnricher`, `rockstar.CoverEnricher`, `battlenet.CoverEnricher`
- **LaunchResolvers (1):** `xbox.LaunchTargetResolver`
- **CoverSources (7):** `SteamLocalCoverSource`, `CatalogURLCoverSource`, `SteamCDNCoverSource`, `BattleNetCoverSource`, `RiotCoverSource`, `RockstarCoverSource`, `SteamStoreAPICoverSource`
- **Account Gateways (4):** `XboxGateway`, `EpicGateway`, `SteamGateway`, `BattleNetGateway`
- **IdleClosers:** `epic.CloudClient`, `xbox.CloudClient`, `SteamStoreAPICoverSource`, `defaultTransportCloser` (plus `covers.MetadataService`)

### Error isolation during refresh (`LibraryUseCase.RefreshLibrary`)

1. Custom user-added games (`domain.PlatformCustom`) from the existing DB are preserved.
2. Each `InstalledScanner` runs in isolation; errors are logged and appended to `RefreshStats.PlatformFailures` without aborting other storefronts.
3. Each `CloudLibraryProvider` runs only if `IsAvailable(settings)` returns `true`. If a cloud provider fails (for example, temporary network outage), `failedCloud[platform]` is marked and `domain.PreserveCatalogEntriesForFailedProviders` keeps previously cached cloud entries for that storefront instead of wiping them.
4. `domain.FilterEpicWrappers` and `domain.Deduplicate` merge the full set.
5. Every `PostScanEnricher` runs over the deduplicated slice.
6. `GameRepository.SyncScannedGames` persists the library while preserving user favorites, custom covers, and cached cover paths.
7. `ReleasePostSyncMemory` closes idle HTTP connections, shrinks SQLite page cache (`PRAGMA shrink_memory`), runs GC + `debug.FreeOSMemory()`, and trims the Windows working set.

---

## Provider reference (all 9 storefronts)

### 1. Steam (`internal/providers/steam`)

- **Scanner**: `steam.InstalledScanner` — parses `libraryfolders.vdf` + `appmanifest_*.acf`.
- **CloudProvider**: `steam.CloudProvider`
  - **Available if**: Always returns `true` (uses Steam Web API when configured, otherwise falls back to local `loginusers.vdf` + `localconfig.vdf` + `librarycache/*.json`).
  - **LaunchSpec**: `protocol` → `steam://install/<appID>`.
  - **Stats handoff**: Retains per-AppID playtime and `LastPlayed` in memory for `steam.Enricher` to apply onto installed games without a second API call.
- **PostScanEnricher**: `steam.Enricher` — merges playtime/last-played and ensures `CatalogCoverUrl` points to Fastly Steam CDN.

### 2. Epic Games (`internal/providers/epic`)

- **Scanner**: `epic.InstalledScanner` — parses `%ProgramData%\Epic\EpicGamesLauncher\Data\Manifests\*.item`.
- **CloudProvider**: `epic.CloudProvider` (backed by `*epic.CloudClient`)
  - **Available if**: `epic.CloudClient.IsAuthenticated()` (DPAPI `%LocalAppData%\OpenGameHUB\epic\tokens.dat`, with automatic one-time migration from legacy `~/.config/legendary/user.json`).
  - **Source**: Direct pure-Go HTTP calls to Epic's Windows Assets API and Bulk Catalog API (batched 50 items per request, 4 concurrent workers).
  - **LaunchSpec**: `protocol` → `com.epicgames.launcher://apps/<namespace>%3A<catalogItemId>%3A<appName>?action=install`.
- See [epic-and-legendary.md](epic-and-legendary.md).

### 3. GOG Galaxy (`internal/providers/gog`)

- **Scanner**: `gog.InstalledScanner` — reads `InstalledBaseProducts` + `GamePieces` (type 407) from `galaxy-2.0.db` (`?mode=ro`).
- **CloudProvider**: `gog.CloudProvider`
  - **Available if**: `%ProgramData%\GOG.com\Galaxy\storage\galaxy-2.0.db` exists.
  - **Source**: `LibraryReleases` joined with `ProductsToReleaseKeys`, `ReleaseProperties` (`isDlc = 0 AND isVisibleInLibrary = 1`), and `GamePieces` type 407.
  - **LaunchSpec**: `protocol` → `goggalaxy://openGameView/<releaseKey>`.

### 4. Ubisoft Connect (`internal/providers/ubisoft`)

- **Scanner**: `ubisoft.InstalledScanner` — enumerates `HKLM\SOFTWARE\Ubisoft\Launcher\Installs\*` (64-bit & 32-bit views).
- **CloudProvider**: `ubisoft.CloudProvider`
  - **Available if**: Ubisoft Connect install directory and `cache\configuration\configurations` file exist.
  - **Source**: Protobuf (`internal/protowire`) + YAML (`gopkg.in/yaml.v3`) local cache reader (`ubisoft.ReadLibraryEntries`).
  - **LaunchSpec**: `protocol` → `uplay://install/<uplayId>`.
- **PostScanEnricher**: `ubisoft.CoverEnricher` — fills `CatalogCoverUrl` with Ubisoft CDN thumbnail URLs.

### 5. EA Desktop / Origin (`internal/providers/ea`)

- **Scanner**: `ea.InstalledScanner` — scans Windows Registry (`EA Games`, `Origin Games`, `Electronic Arts`) + `__Installer\installerdata.xml`.
- **CloudProvider**: `ea.CloudProvider`
  - **Available if**: `ea.FindEaDesktopExecutable() != ""`.
  - **Source**: Pure-Go AES-256-CBC decryption of `%ProgramData%\EA Desktop\...\IS` (`ea.DecryptInstallInfoFileNative`), falling back to EA Desktop log parsing (`ea.ReadCatalogFromLogs`).
  - **LaunchSpec**: `protocol` → `link2ea://openlibrary?slug=<baseSlug>&platform=EA`.
- See [ea-desktop.md](ea-desktop.md).

### 6. Riot Games (`internal/providers/riot`)

- **Scanner**: `riot.InstalledScanner` — reads `%ProgramData%\Riot Games\Metadata\*.live\*.product_settings.yaml`.
- **CloudProvider**: `riot.CloudProvider`
  - **Available if**: `riot.IsLauncherInstalled()` (`RiotClientServices.exe` located via `RiotClientInstalls.json` or default folders).
  - **Source**: Built-in live product catalog + `Metadata\` folder discovery (`riot.ReadLibraryEntries`).
  - **LaunchSpec**: `launcher-args` → `RiotClientServices.exe|--launch-product=<id> --launch-patchline=live --skip-to-install`.
- **PostScanEnricher**: `riot.CoverEnricher` — populates static IGDB cover URLs.
- See [riot.md](riot.md).

### 7. Rockstar Games (`internal/providers/rockstar`)

- **Scanner**: `rockstar.InstalledScanner` — combines installed paths from decrypted `titles.dat` with `HKLM\SOFTWARE\Rockstar Games\*` and Uninstall registry keys.
- **CloudProvider**: `rockstar.CloudProvider`
  - **Available if**: `rockstar.FindLauncherExecutable() != ""`.
  - **Source**: Pure-Go AES-256-CBC decryption (zero key/IV) of `%ProgramData%\Rockstar Games\Launcher\titles.dat` and `recognised_titles.dat`.
  - **LaunchSpec**: `launcher-args` → `Launcher.exe|-enableFullMode -install=<titleID>`.
- **PostScanEnricher**: `rockstar.CoverEnricher` — populates Rockstar FOB CDN / IGDB cover URLs.

### 8. Battle.net (`internal/providers/battlenet`)

- **Scanner**: `battlenet.InstalledScanner` — scans Windows Uninstall registry keys for Battle.net/Blizzard `--uid=` entries.
- **CloudProvider**: `battlenet.CloudProvider`
  - **Available if**: `battlenet.FindLauncherExecutable() != ""`.
  - **Source**: Pure-Go protobuf parser (`internal/protowire`) over `%ProgramData%\Battle.net\Agent\product.db`, merged with optional `%LocalAppData%\OpenGameHUB\battlenet\library-cache.json` and mapped via embedded `games.json`.
  - **LaunchSpec**: `launcher-args` → `Battle.net.exe|--exec="install <ProductID>"`.
- **PostScanEnricher**: `battlenet.CoverEnricher` — populates Blizzard CDN / IGDB cover URLs.
- See [battlenet.md](battlenet.md).

### 9. Xbox / PC Game Pass (`internal/providers/xbox`)

- **Scanner**: `xbox.InstalledScanner` — reads `.GamingRoot` (`RGBX`), `XboxGames`, `GamingServices\PackageRepository\Root`, and `AppxManifest.xml`.
- **CloudProvider**: `xbox.CloudProvider` (backed by `*xbox.CloudClient`)
  - **Available if**: `xbox.CloudClient.IsAuthenticated()` (DPAPI `xbox/login.dat` and `xbox/xsts.dat` present).
  - **Source**: PC Game Pass SIGL v2 + Microsoft DisplayCatalog v7.0 batch lookup (25 products per batch, PC-installable filter).
  - **LaunchSpec**: `protocol` → `msxbox://game/?productId=<StoreProductID>` (or `ms-windows-store://pdp/?PFN=<PFN>` fallback).
- **LaunchTargetResolver**: `xbox.LaunchTargetResolver` — resolves PFN-only `ms-windows-store://` specs to `msxbox://game/?productId=<bigId>` at click time.
- See [xbox.md](xbox.md).

---

## Adding a new platform

Thanks to the Open/Closed Principle (OCP) design in `internal/application/ports.go`:

1. Add a new enum constant and label/slug/priority in `internal/domain/platform.go`.
2. Create `internal/providers/<platform>/` implementing `application.InstalledScanner` and (optionally) `application.CloudLibraryProvider`, `application.PostScanEnricher`, `application.LaunchTargetResolver`, and `application.CoverSource`.
3. Register the new adapters in `providers.NewRegistry()` (`internal/providers/registry.go`).
4. Add unit tests for parsing and adapters in `internal/providers/<platform>/`.

No changes are required in `LibraryUseCase`, `storage.GameDatabase`, or `covers.MetadataService`.
