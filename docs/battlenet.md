# Battle.net

OpenGameHUB scans installed and owned Battle.net games **100% natively in pure Go (`CGO_ENABLED=0`)** using Windows Uninstall registry scanning, a zero-dependency protobuf wire parser (`internal/protowire`) over Battle.net Agent's `product.db`, and an embedded game catalog (`internal/providers/battlenet/games.json`).

---

## Components

| File | Role |
|------|------|
| `internal/providers/battlenet/battlenet.go` | `ScanInstalledFromRegistry`, `ScanCloudGames`, `ReadMergedCloudEntries`, `ParseProductDBBytes` (protobuf decoding), `GetCoverURLs`, `EnrichCatalogCoverURLs`, and optional account library cache reader |
| `internal/providers/battlenet/games.json` | Embedded catalog (`//go:embed games.json`) mapping Battle.net `InternalId` / `ProductId` / `ApiTitleId` / `Aliases` to canonical names, Blizzard CDN `CoverUrl`, and fallback `IgdbCoverId` |
| `internal/providers/battlenet/adapter.go` | Clean Architecture adapters implementing `application.InstalledScanner`, `application.CloudLibraryProvider`, `application.PostScanEnricher` (`CoverEnricher`), and `application.BattleNetAccountGateway` |
| `internal/protowire/wire.go` | Zero-dependency protobuf wire decoder (`ConsumeTag`, `ConsumeVarint`, `ConsumeBytes`, `SkipField`) shared by Battle.net (`product.db`) and Ubisoft (`configurations`) |
| `internal/providers/cover_sources.go` | `BattleNetCoverSource` (`application.CoverSource` named `"battlenet-cdn"`) |

---

## Installed games (`battlenet.InstalledScanner`)

`ScanInstalledFromRegistry()` scans `HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\*` across both 32-bit (`WOW64_32KEY`) and 64-bit (`WOW64_64KEY`) registry views:

1. Matches entries whose `UninstallString` references `battle.net` or `blizzard` and contains `--uid=<uid>`.
2. Filters out launcher/utility UIDs (`agent`, `bna`, `battle.net`) and test/beta suffixes (`(test|beta)$`).
3. Verifies `InstallLocation` exists on disk and deduplicates by UID.
4. Resolves canonical `ProductID` and title from embedded `games.json` (falling back to registry `DisplayName`).
5. Produces:
   - **Stable ID**: `battlenet:registry:{uid}`
   - **PlatformGameId**: `{ProductID}` (e.g. `D3`, `Pro`, `Fen`, `WTCG`)
   - **LaunchSpec**: `launcher-args` → `{Battle.net.exe}|--exec="launch {ProductID}"` (or direct executable fallback if `Battle.net.exe` is not found)

`FindLauncherExecutable()` checks:

- `C:\Program Files (x86)\Battle.net\Battle.net.exe`
- `C:\Program Files\Battle.net\Battle.net.exe`
- `C:\Program Files (x86)\Battle.net\Battle.net Launcher.exe`

---

## Cloud library (`battlenet.CloudProvider`)

Available whenever `FindLauncherExecutable() != ""`. `ReadMergedCloudEntries` combines two local sources:

### 1. Protobuf `product.db` (`ParseProductDBBytes`)

Reads `%ProgramData%\Battle.net\Agent\product.db` directly with `internal/protowire`:

| Protobuf path | Decoded field |
|---------------|---------------|
| `ProductDatabase.product_installs` (field 1, repeated message) | `ProductInstall` entry |
| `ProductInstall.uid` (field 1, string) | Internal UID (e.g. `prometheus`, `fenris`, `hs_beta`) |
| `ProductInstall.product_code` (field 2, string) | Product code |
| `ProductInstall.settings.install_path` (field 3 → field 1, string) | Install directory |
| `ProductInstall.cached_product_state.base_product_state` (field 4 → field 1 → fields 1 & 2, varints) | `installed` and `playable` booleans |

Rules:

- Excludes `agent`, `bna`, `battle.net`, and `(test|beta)$` UIDs — with an explicit exception for Hearthstone's historical UID `hs_beta`.
- Maps each entry to its canonical `CatalogGame` from `games.json`.
- Keeps entries where `playable == true || installed == true`, then `ScanCloudGames` emits only entries not already installed on disk or in the installed scan list.

### 2. Optional account library cache (`readAccountLibraryCache`)

If `%LocalAppData%\OpenGameHUB\battlenet\library-cache.json` exists, `ReadMergedCloudEntries` merges its `ownedGames[]` entries (mapping `titleId` against `ApiTitleId` or `localizedName` against `Name`/`Aliases` in `games.json`).

In Settings, clicking **Connect Battle.net** (`AuthUseCase.ConnectBattleNet`) opens `https://account.battle.net/games` in the browser via `BattleNetAccountGateway`.

### Cloud entry fields & install command

- **Stable ID**: `battlenet:catalog:{lowercase(ProductID)}`
- **PlatformGameId**: `{ProductID}`
- **LaunchSpec**: `launcher-args` → `{Battle.net.exe}|--exec="install {ProductID}"` (e.g. `--exec="install D3"`)

---

## Covers (`battlenet.GetCoverURLs`, `battlenet.CoverEnricher`, `providers.BattleNetCoverSource`)

`GetCoverURLs(platformGameID, title)` resolves the matching `CatalogGame` from embedded `games.json` (by normalized title/alias first, then by `InternalId`/`ProductId`) and returns ordered candidate URLs:

1. `CoverUrl` — vertical portrait card on `bnetproduct-a.akamaihd.net` (when present)
2. `https://images.igdb.com/igdb/image/upload/t_cover_big/{IgdbCoverId}.jpg` — public IGDB cover (no API key required)

Titles without either entry fall through to optional IGDB/SteamGridDB keys, Steam Store search, and Wikipedia inside `covers.MetadataService`.

---

## Limitations

- Blizzard does not offer an official third-party OAuth API for personal game ownership; `product.db` reflects titles synced or played through the local Battle.net Agent.
- New Battle.net releases may require adding an entry to `internal/providers/battlenet/games.json`.
- Windows only (registry uninstall keys and `%ProgramData%\Battle.net\Agent\product.db`).

---

## Related documents

- [platform-integrations.md](platform-integrations.md) — cross-platform summary
- [cloud-providers.md](cloud-providers.md) — `InstalledScanner`, `CloudLibraryProvider`, and `PostScanEnricher` ports
- [metadata-and-covers.md](metadata-and-covers.md) — cover resolution cascade
