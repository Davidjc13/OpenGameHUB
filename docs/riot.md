# Riot Games (Riot Client)

## Overview

Riot Games does not publish a third-party REST API for a user's installed or owned PC library. OpenGameHUB discovers installed and installable Riot titles **100% natively in pure Go (`CGO_ENABLED=0`)** by reading Riot Client's local JSON and YAML metadata under `%ProgramData%\Riot Games\` combined with the built-in catalog of live Riot titles.

There is **no Riot account linking** in OpenGameHUB — launch and install delegate directly to the locally installed `RiotClientServices.exe`.

---

## Components

| File | Role |
|------|------|
| `internal/providers/riot/installed.go` | `ScanInstalled` / `ScanInstalledFromDir`: parses `%ProgramData%\Riot Games\Metadata\*.live\*.product_settings.yaml` using `gopkg.in/yaml.v3` |
| `internal/providers/riot/riot.go` | `FindClientServicesExecutable`, `IsLauncherInstalled`, `ReadLibraryEntries`, `ScanCloudGames`, `GetCoverURLs`, `EnrichCatalogCoverURLs` |
| `internal/providers/riot/adapter.go` | Clean Architecture adapters implementing `application.InstalledScanner`, `application.CloudLibraryProvider`, and `application.PostScanEnricher` (`CoverEnricher`) |
| `internal/providers/cover_sources.go` | `RiotCoverSource` (`application.CoverSource` named `"riot-catalog"`) |

---

## Finding Riot Client (`FindClientServicesExecutable`)

Searches in order:

1. **`%ProgramData%\Riot Games\RiotClientInstalls.json`**: Checks `rc_live`, `rc_default`, `rc_beta`, and all paths under `associated_client`.
2. **Standard installation directories**:
   - `C:\Riot Games\Riot Client\RiotClientServices.exe`
   - `C:\Program Files\Riot Games\Riot Client\RiotClientServices.exe`
   - `C:\Program Files (x86)\Riot Games\Riot Client\RiotClientServices.exe`

`IsLauncherInstalled()` returns `true` when any candidate executable exists on disk, which also gates `riot.CloudProvider.IsAvailable`.

---

## Installed games (`riot.InstalledScanner`)

`ScanInstalled()` enumerates directories inside `%ProgramData%\Riot Games\Metadata\`:

1. Matches directory names against `^([a-z0-9_]+)\.([a-z0-9_]+)$` (case-insensitive). Multi-dot patch folders such as `league_of_legends.live.game_patch` are ignored automatically.
2. Keeps only the **`live`** patchline and excludes `riot_client` / `riotclient`.
3. Reads `{dir}\{dir}.product_settings.yaml` and unmarshals `product_install_full_path`.
4. Verifies the install directory exists on disk (`domain.NormalizeInstallPath`) and deduplicates by normalized path.
5. Normalizes `teamfighttactics` → `tft`, resolves canonical display title from `knownProducts` (falling back to title-cased slug), and builds:
   - **Stable ID**: `riot:path:{sha256(normalizedInstallPath)[:16]}`
   - **PlatformGameId**: canonical product ID (e.g. `valorant`, `league_of_legends`, `tft`)
   - **LaunchSpec**: `launcher-args` → `{RiotClientServices.exe}|--launch-product={prod} --launch-patchline=live` (or direct executable fallback if `RiotClientServices.exe` is missing)
   - **CatalogCoverUrl**: primary IGDB cover URL from `GetCoverURLs`

---

## Cloud catalog (`riot.CloudProvider`)

`ReadLibraryEntries()` merges the built-in live Riot catalog with any extra `{product}.live` directories discovered in `%ProgramData%\Riot Games\Metadata\`:

| `ProductID` | Display title | Patchline |
|-------------|---------------|-----------|
| `league_of_legends` | League of Legends | `live` |
| `valorant` | VALORANT | `live` |
| `bacon` | Legends of Runeterra | `live` |
| `lion` | 2XKO | `live` |
| `tft` | Teamfight Tactics | `live` |

For each catalog entry, `ScanCloudGames`:

1. Skips the entry if `isProductInstalled` finds an existing `product_install_full_path` in its `.product_settings.yaml`.
2. Skips the entry if `matchesAnyInstalled` matches an already-installed Riot game by `PlatformGameId`, `--launch-product=` flag inside `LaunchSpec.Value`, or normalized title.
3. Emits an uninstalled `UnifiedGame`:
   - **Stable ID**: `riot:catalog:{productId}@{patchline}` (e.g. `riot:catalog:valorant@live`)
   - **PlatformGameId**: `{productId}`
   - **LaunchSpec**: `launcher-args` → `{RiotClientServices.exe}|--launch-product={productId} --launch-patchline={patchline} --skip-to-install`

---

## Covers (`riot.GetCoverURLs`, `riot.CoverEnricher`, `providers.RiotCoverSource`)

Because Riot titles are not listed on Steam, OpenGameHUB maps product slugs (extracted from `--launch-product=`, `PlatformGameId`, or normalized title) to public IGDB `t_cover_big` image IDs (no IGDB API key required):

| Product ID / Title | IGDB image IDs |
|--------------------|----------------|
| `league_of_legends` / League of Legends | `co49wj`, `cobpn7` |
| `valorant` / VALORANT | `cobtjo` |
| `bacon` / Legends of Runeterra | `co3wnv` |
| `tft` / Teamfight Tactics | `co8jux` |
| `lion` / 2XKO | `cobwkh` |

`riot.CoverEnricher` fills `CatalogCoverUrl` during post-scan enrichment, and `providers.RiotCoverSource` (`"riot-catalog"`) supplies ordered fallback URLs inside `covers.MetadataService`. Unknown/future Riot titles fall through to IGDB/SteamGridDB (if configured), Steam Store search, and Wikipedia.

---

## Deduplication and filtering

- **Platform priority**: `domain.PlatformRiot.Priority() == 100` (highest priority) so native Riot installs always win over Epic Games wrapper listings (`domain.FilterEpicWrappers`).
- **Exclusion filter (`internal/domain/filter.go`)**: Filters out phantom Riot metadata entries containing `.live`, `.pbe`, or `.game_patch`.

---

## Related documents

- [platform-integrations.md](platform-integrations.md) — cross-platform summary
- [cloud-providers.md](cloud-providers.md) — `InstalledScanner`, `CloudLibraryProvider`, and `PostScanEnricher` ports
- [metadata-and-covers.md](metadata-and-covers.md) — cover cascade and `CoverSource` adapters
