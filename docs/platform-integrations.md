# Platform integrations

How OpenGameHUB discovers installed games, owned cloud libraries, launch targets, and artwork across all 9 supported PC storefronts — **100% in pure Go (`CGO_ENABLED=0`)** with zero C# / .NET / GameLib / GameFinder / `legendary.exe` dependencies.

Legend:

- **Official / Public API** — publisher HTTP/OAuth endpoint
- **Local scan** — manifests, Windows Registry, SQLite, or executables already on the PC
- **Local cache / logs** — launcher caches on disk (protobuf, YAML, SQLite, AES-encrypted files, or logs)

---

## Clean Architecture contracts

Every storefront plugs into `internal/application.LibraryUseCase` through uniform Clean Architecture ports declared in `internal/application/ports.go` and wired in `internal/providers/registry.go` (`providers.NewDefaultRegistry()`):

| Port | Role |
|------|------|
| `application.InstalledScanner` | `Platform() domain.Platform`, `ScanInstalled(ctx) ([]domain.UnifiedGame, error)` |
| `application.CloudLibraryProvider` | `Platform() domain.Platform`, `IsAvailable(settings) bool`, `FetchCloudGames(ctx, settings, installed) ([]domain.UnifiedGame, error)` |
| `application.PostScanEnricher` | `Enrich(ctx, settings, games) []domain.UnifiedGame` — merges playtime and catalog cover URLs after deduplication |
| `application.LaunchTargetResolver` | `Platform() domain.Platform`, `ResolveLaunchTarget(ctx, game) (domain.LaunchSpec, bool)` — on-demand install/launch URI resolution |
| `application.CoverSource` | `Name() string`, `Resolve(ctx, game, settings) (string, error)` — platform cover lookup injected into `covers.MetadataService` |
| Account gateways (`XboxAccountGateway`, `EpicAccountGateway`, `SteamAccountGateway`, `BattleNetAccountGateway`) | Account status, OAuth URL generation, code exchange, and logout used by `application.AuthUseCase` |

---

## Summary across all 9 platforms

| Platform | Package (`internal/providers/...`) | Installed scanner | Cloud library | Install / Launch | Playtime | Covers |
|----------|------------------------------------|-------------------|---------------|------------------|----------|--------|
| **Steam** | `steam` | `libraryfolders.vdf` + `appmanifest_*.acf` | Steam Web API (`IPlayerService/GetOwnedGames/v1`) or local `localconfig.vdf` + `librarycache/*.json` | `steam.exe -applaunch <id>` / `steam://install/<id>` | Web API or `localconfig.vdf` (`steam.Enricher`) | Local `appcache/librarycache`, Fastly CDN, Store `appdetails` |
| **Epic Games** | `epic` | `%ProgramData%\Epic\EpicGamesLauncher\Data\Manifests\*.item` | Native Go OAuth2 + Windows Assets + Bulk Catalog APIs | Game `.exe` / `com.epicgames.launcher://apps/...` | Session process monitor | Epic `keyImages` (`CatalogCoverUrl`) + cover pipeline |
| **GOG Galaxy** | `gog` | `galaxy-2.0.db` (`InstalledBaseProducts`) via pure-Go `modernc.org/sqlite` | `galaxy-2.0.db` (`LibraryReleases`, `ProductsToReleaseKeys`, `GamePieces` type 407) | `GalaxyClient.exe /command=runGame ...` / `goggalaxy://openGameView/<key>` | Session process monitor | Cover pipeline |
| **Ubisoft Connect** | `ubisoft` | `HKLM\SOFTWARE\Ubisoft\Launcher\Installs\*` | Protobuf + YAML `%LocalAppData%\Ubisoft Game Launcher\cache\configuration\configurations` | `uplay://launch/<id>/0` / `uplay://install/<id>` | Session process monitor | Ubisoft CDN (`ubistatic3-a.akamaihd.net`) via `ubisoft.CoverEnricher` |
| **EA Desktop / Origin** | `ea` | `HKLM\SOFTWARE\{EA Games,Origin Games,Electronic Arts}` + `__Installer\installerdata.xml` | Pure-Go AES-256-CBC/SHA-1/SHA3-256 `IS` decryption + EA Desktop log fallback | `origin2://game/launch?offerIds=...` / `link2ea://openlibrary?slug=...` | Session process monitor | Cover pipeline |
| **Battle.net** | `battlenet` | Uninstall registry `--uid=` entries + embedded `games.json` | Protobuf `%ProgramData%\Battle.net\Agent\product.db` + optional `%LocalAppData%\OpenGameHUB\battlenet\library-cache.json` | `Battle.net.exe --exec="launch <id>"` / `--exec="install <id>"` | Session process monitor | `bnetproduct-a.akamaihd.net` + static IGDB IDs (`battlenet.CoverEnricher`) |
| **Rockstar Games** | `rockstar` | Decrypted `titles.dat` + `HKLM\SOFTWARE\Rockstar Games\*` + Uninstall registry | Pure-Go AES-256-CBC `titles.dat` & `recognised_titles.dat` | `Launcher.exe -launchTitleInFolder "..."` / `-enableFullMode -install=<id>` | Session process monitor | Rockstar FOB CDN + IGDB fallback (`rockstar.CoverEnricher`) |
| **Riot Games** | `riot` | `%ProgramData%\Riot Games\Metadata\*.live\*.product_settings.yaml` | Known live products + `Metadata\` discovery | `RiotClientServices.exe --launch-product=<id> --launch-patchline=live [--skip-to-install]` | Session process monitor | Static IGDB map (`riot.CoverEnricher`) |
| **Xbox / PC Game Pass** | `xbox` | `.GamingRoot` (`RGBX`) + `GamingServices\PackageRepository\Root` + `AppxManifest.xml` | Xbox Live OAuth PKCE → XBL → XSTS + PC Game Pass SIGL + DisplayCatalog | Manifest/folder `.exe`, `msxbox://game/?productId=...`, `ms-windows-store://pdp/?PFN=...` | Session process monitor | DisplayCatalog `Poster` + `AppxManifest.xml` logos |

---

## Steam (`internal/providers/steam`)

- **Installed (`steam.InstalledScanner` / `steam.ScanInstalled`)**: Locates Steam via `HKCU\Software\Valve\Steam` (`SteamPath`) or standard directories, reads `steamapps/libraryfolders.vdf` (both modern `"path"` and legacy numeric keys), and parses every `appmanifest_*.acf`. Produces `steam:path:<sha256[:16]>` IDs and launches via `steam.exe -applaunch <appID>` (falling back to `steam://rungameid/<appID>`).
- **Cloud (`steam.CloudProvider`)**:
  - **Option A — Steam Web API (recommended):** Queries `https://api.steampowered.com/IPlayerService/GetOwnedGames/v1/` using the user's Steam API key (DPAPI `secrets.dat`) and SteamID64. Captures playtime and `rtime_last_played`.
  - **Option B — Local VDF fallback (zero API key):** Reads `config/loginusers.vdf` (`steam.DetectActiveLocalAccount`), converts SteamID64 to AccountID (`steamID64 & 0xFFFFFFFF`), and reads `userdata/<accountId>/config/localconfig.vdf` + `librarycache/*.json` (`steam.ReadLocalOwnedApps`).
  - Uninstalled games receive `steam://install/<appID>` launch specs.
- **Post-scan enrichment (`steam.Enricher`)**: Merges playtime and last-played timestamps captured during `FetchCloudGames` onto deduplicated installed Steam games and ensures `CatalogCoverUrl` is populated.
- **Covers**: Local `appcache/librarycache` (`SteamLocalCoverSource`), deterministic Fastly CDN (`SteamCDNCoverSource`), and Steam Store `appdetails` (`SteamStoreAPICoverSource`).

---

## Epic Games (`internal/providers/epic`)

See dedicated document: [epic-and-legendary.md](epic-and-legendary.md).

- **Installed (`epic.InstalledScanner`)**: Parses `%ProgramData%\Epic\EpicGamesLauncher\Data\Manifests\*.item` JSON manifests directly in Go.
- **Cloud (`epic.CloudProvider` + `epic.CloudClient`)**: Native Go OAuth2 + Windows Assets API + Bulk Catalog API backed by DPAPI `%LocalAppData%\OpenGameHUB\epic\tokens.dat` (with one-time non-destructive migration from legacy `~/.config/legendary/user.json`). Zero `legendary.exe` binary or Python dependency.
- **Install**: Native `com.epicgames.launcher://apps/{namespace}%3A{catalogId}%3A{appName}?action=install` protocol.

---

## GOG Galaxy (`internal/providers/gog`)

- **Installed (`gog.InstalledScanner`)**: Opens `%ProgramData%\GOG.com\Galaxy\storage\galaxy-2.0.db` read-only (`?mode=ro`) with pure-Go `modernc.org/sqlite`, joining `InstalledBaseProducts` with `GamePieces` (`gamePieceTypeId = 407` for original titles). Launches via `GalaxyClient.exe /command=runGame /gameId=<id> /path="..."` or `goggalaxy://openGameView/gog_<id>`.
- **Cloud (`gog.CloudProvider`)**: Queries `LibraryReleases`, `ProductsToReleaseKeys`, `ReleaseProperties` (`isDlc = 0 AND isVisibleInLibrary = 1`), and `GamePieces` type 407. Uninstalled entries use `goggalaxy://openGameView/<releaseKey>`.

---

## Ubisoft Connect (`internal/providers/ubisoft`)

- **Installed (`ubisoft.InstalledScanner`)**: Enumerates `HKLM\SOFTWARE\Ubisoft\Launcher\Installs\*` across both 64-bit and 32-bit registry views, enriching titles from the local configuration cache or `Uninstall\Uplay Install <id>` keys. Launches via `uplay://launch/<uplayId>/0`.
- **Cloud (`ubisoft.CloudProvider`)**: Parses `%LocalAppData%\Ubisoft Game Launcher\cache\configuration\configurations` (or `<InstallDir>\cache\configuration\configurations`) using OpenGameHUB's zero-dependency protobuf wire decoder (`internal/protowire`) and `gopkg.in/yaml.v3`. Filters out third-party wrapper entries (`third_party_platform`), ULC/DLC (`is_ulc`, `addons`), and entries without `start_game`. Uninstalled games use `uplay://install/<uplayId>`.
- **Covers (`ubisoft.CoverEnricher`)**: Resolves localized `thumb_image` assets under `https://ubistatic3-a.akamaihd.net/orbit/uplay_launcher_3_0/assets/`.

---

## EA Desktop / Origin (`internal/providers/ea`)

See dedicated document: [ea-desktop.md](ea-desktop.md).

- **Installed (`ea.InstalledScanner`)**: Scans `HKLM\SOFTWARE\{EA Games,Origin Games,Electronic Arts}` (64-bit & 32-bit views) and `{installDir}\__Installer\installerdata.xml`.
- **Cloud (`ea.CloudProvider`)**: Pure-Go hardware fingerprint collection (`GetSystemFirmwareTable`, `GetVolumeInformationW`, `cfgmgr32.dll`, and x86-64 `CPUID` assembly — zero WMI), SHA-1 + SHA3-256 key derivation, and AES-256-CBC decryption of `%ProgramData%\EA Desktop\...\IS`, with EA Desktop log parsing as fallback.
- **Install**: `link2ea://openlibrary?slug=<slug>&platform=EA`.

---

## Battle.net (`internal/providers/battlenet`)

See dedicated document: [battlenet.md](battlenet.md).

- **Installed (`battlenet.InstalledScanner`)**: Scans Windows Uninstall registry keys for Battle.net/Blizzard entries carrying `--uid=<uid>`, mapping product codes against the embedded `internal/providers/battlenet/games.json` catalog.
- **Cloud (`battlenet.CloudProvider`)**: Decodes `%ProgramData%\Battle.net\Agent\product.db` with `internal/protowire` and merges optional `%LocalAppData%\OpenGameHUB\battlenet\library-cache.json`.
- **Covers (`battlenet.CoverEnricher`, `providers.BattleNetCoverSource`)**: Uses `bnetproduct-a.akamaihd.net` `CoverUrl` and static IGDB IDs from `games.json`.

---

## Rockstar Games (`internal/providers/rockstar`)

- **Installed (`rockstar.InstalledScanner`)**: Reads install paths from decrypted `%ProgramData%\Rockstar Games\Launcher\titles.dat` / `recognised_titles.dat`, `HKLM\SOFTWARE\Rockstar Games\*`, and Uninstall entries published by Rockstar Games. Launches via `Launcher.exe -launchTitleInFolder "<installDir>"` (or best game executable fallback).
- **Cloud (`rockstar.CloudProvider`)**: Decrypts `titles.dat` and `recognised_titles.dat` in pure Go using AES-256-CBC (zero key + zero IV), parses `tl`/`titles` ownership flags (`eo`, `owned`, `entitled`), filters excluded launcher/SP helper IDs, and builds `Launcher.exe -enableFullMode -install=<titleID>` specs.
- **Covers (`rockstar.CoverEnricher`, `providers.RockstarCoverSource`)**: Resolves Rockstar FOB CDN (`media-rockstargames-com.akamaized.net/.../fob/1280/<slug>.jpg`) with static IGDB fallback.

---

## Riot Games (`internal/providers/riot`)

See dedicated document: [riot.md](riot.md).

- **Installed (`riot.InstalledScanner`)**: Scans `%ProgramData%\Riot Games\Metadata\*.live\*.product_settings.yaml` for `product_install_full_path`.
- **Cloud (`riot.CloudProvider`)**: Combines the built-in live Riot catalog (LoL, VALORANT, Legends of Runeterra, 2XKO, Teamfight Tactics) with `Metadata\` folder discovery.
- **Covers (`riot.CoverEnricher`, `providers.RiotCoverSource`)**: Static IGDB cover URLs keyed by product slug, launch flag, or normalized title.

---

## Xbox PC / Game Pass (`internal/providers/xbox`)

See dedicated document: [xbox.md](xbox.md).

- **Installed (`xbox.InstalledScanner`)**: Parses binary `.GamingRoot` (`RGBX`) files across all fixed drives, checks `XboxGames`, enumerates `HKLM\SOFTWARE\Microsoft\GamingServices\PackageRepository\Root`, and reads each game's `AppxManifest.xml`.
- **Cloud (`xbox.CloudProvider`)**: Authenticates via isolated WebView2 OAuth PKCE → XBL → XSTS (DPAPI-encrypted tokens) and fetches the PC Game Pass SIGL catalog + Microsoft DisplayCatalog metadata (with high-resolution `Poster` covers).
- **Install resolution (`xbox.LaunchTargetResolver`)**: Resolves PFN-only install links on demand via DisplayCatalog lookup into `msxbox://game/?productId=<bigId>`.

---

## Deduplication and platform priority

When the same game is detected on multiple storefronts, `domain.Deduplicate` and `domain.GroupByTitle` use `Platform.Priority()` (`internal/domain/platform.go`):

`Riot (100) > Steam (95) > Ubisoft (90) > EA (88) > GOG (80) > Battle.net (75) > Rockstar (70) > Game Pass (68) > Epic (60) > Custom (10)`

`domain.FilterEpicWrappers` also suppresses duplicate Epic wrappers when the native launcher already owns the title.

---

## Legal transparency

OpenGameHUB is **not affiliated** with any of these platforms. It uses:

- Public APIs where the user provides credentials or signs in with their own account (Steam, Epic, Xbox, IGDB, SteamGridDB)
- Data already stored locally on the user's machine by official launchers (manifests, caches, registry, SQLite databases, logs)

Official storefront launchers remain required to download, install, and run games.

See [cloud-providers.md](cloud-providers.md) for the uniform provider contracts and wiring details.
