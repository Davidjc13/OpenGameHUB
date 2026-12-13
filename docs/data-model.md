# Data model

All core domain entities and enums live in `internal/domain/` (pure Go standard library only) and map cleanly to SQLite (`internal/storage/`) and JSON (`settings.json`).

## `UnifiedGame`

File: `internal/domain/models.go`

**Single** representation of a game in the library across all 9 storefronts and custom executables.

| Field | Go Type | JSON tag | Description |
|-------|---------|----------|-------------|
| `Id` | `string` | `id` | Stable primary key (see ID conventions below) |
| `Platform` | `Platform` | `platform` | Integer enum `0..10` |
| `PlatformGameId` | `string` | `platformGameId` | Storefront-native ID (Steam AppId, Epic `appName`, PFN, etc.) |
| `Title` | `string` | `title` | Display title |
| `IsInstalled` | `bool` | `isInstalled` | Detected as installed locally |
| `InstallPath` | `string` | `installPath,omitempty` | Install folder or executable path |
| `CoverPath` | `string` | `coverPath,omitempty` | Local cover cache path (persisted in SQLite) |
| `HasCustomCover` | `bool` | `hasCustomCover` | User-selected cover; prevents automatic overwrite |
| `CatalogCoverUrl` | `string` | `-` | Transient catalog image URL (not persisted in SQLite) |
| `PlaytimeMinutes` | `int` | `playtimeMinutes` | Accumulated minutes (Steam API + `ProcessMonitor` sessions) |
| `LastPlayed` | `*time.Time` | `lastPlayed,omitempty` | Last launch/session timestamp (UTC) |
| `IsFavorite` | `bool` | `isFavorite` | User-marked favorite |
| `LaunchSpec` | `LaunchSpec` | `launchSpec` | Portable launch/install specification |
| `AlternateListings` | `[]UnifiedGame` | `alternateListings,omitempty` | Runtime-only grouped copies of the same title on other storefronts (`domain.GroupByTitle`) |

User-defined **collections** are persisted in dedicated tables (`collections`, `collection_games`); favorites remain tracked on `games.is_favorite` and backed up in `saved_favorites`.

## `LaunchSpec`

File: `internal/domain/models.go`

```go
type LaunchSpec struct {
    Kind  string `json:"kind"`
    Value string `json:"value"`
}
```

| `Kind` | `Value` format | Example |
|--------|----------------|---------|
| `protocol` | Full URI | `steam://rungameid/570`, `com.epicgames.launcher://apps/...?action=install`, `msxbox://game/?productId=...` |
| `executable` | `path` or `path\|args` | `C:\Games\foo.exe` |
| `launcher-args` | `launcherPath\|arguments` | `C:\Riot Games\Riot Client\RiotClientServices.exe\|--launch-product=valorant` |

Constructors: `domain.ProtocolLaunch`, `domain.ExecutableLaunch`, `domain.LauncherArgsLaunch`.

## `Platform`

File: `internal/domain/platform.go`

Integer values are frozen to preserve 100% compatibility with existing `library.db` files:

| Constant | Value | `Label()` | `Slug()` | `Priority()` |
|----------|-------|-----------|----------|--------------|
| `PlatformUnknown` | `0` | `Unknown` | `unknown` | `0` |
| `PlatformSteam` | `1` | `Steam` | `steam` | `95` |
| `PlatformEpic` | `2` | `Epic` | `epic` | `60` |
| `PlatformGog` | `3` | `Gog` | `gog` | `80` |
| `PlatformUbisoft` | `4` | `Ubisoft` | `ubisoft` | `90` |
| `PlatformEa` | `5` | `EA` | `ea` | `88` |
| `PlatformBattleNet` | `6` | `Battle.net` | `battlenet` | `75` |
| `PlatformRockstar` | `7` | `Rockstar` | `rockstar` | `70` |
| `PlatformRiot` | `8` | `Riot` | `riot` | `100` |
| `PlatformGamePass` | `9` | `Game Pass` | `gamepass` | `68` |
| `PlatformCustom` | `10` | `Custom` | `custom` | `10` |

## UI & Preference Enums (`internal/domain/models.go`)

- `CoverQualityMode`: `CoverQualityNone (0)`, `CoverQualityLow (1)`, `CoverQualityHigh (2)`
- `UiFontScale`: `FontScaleExtraSmall (0)` .. `FontScaleExtraLarge (4)`
- `ThemeMode`: `ThemeSystem (0)`, `ThemeLight (1)`, `ThemeDark (2)`
- `LibraryViewMode`: `ViewModeGrid (0)`, `ViewModeList (1)`
- `SortOption`: `SortLastPlayedDesc (0)`, `SortTitleAsc (1)`, `SortTitleDesc (2)`, `SortPlatform (3)`, `SortInstalledFirst (4)`, `SortPlaytimeDesc (5)`
- `LibraryViewKind`: `ViewAllGames (0)`, `ViewFavorites (1)`, `ViewInstalled (2)`, `ViewUserCollection (3)`

## `AppSettings` & Secrets

File: `internal/domain/models.go` + `internal/storage/settings.go` / `secrets.go`

Non-secret preferences serialize as PascalCase JSON (`AppSettingsDocument`) to `%LocalAppData%\OpenGameHUB\settings.json` for seamless backward compatibility with existing user profiles. Secrets live exclusively in Windows DPAPI-encrypted binary files (`secrets.dat`, `epic/tokens.dat`, `xbox/*.dat`).

| Field | Persisted in | Use |
|-------|--------------|-----|
| `Language` | `settings.json` | `en` / `es` |
| `SteamId` | `settings.json` | SteamID64 for Web API |
| `SteamApiKey` | `secrets.dat` (DPAPI) | Steam Web API key |
| `IgdbClientId` | `settings.json` | IGDB OAuth client ID |
| `IgdbClientSecret` | `secrets.dat` (DPAPI) | IGDB OAuth client secret |
| `SteamGridDbApiKey` | `secrets.dat` (DPAPI) | SteamGridDB bearer token |
| `CoverQualityMode` | `settings.json` | `None` / `Low` / `High` (default `Low`) |
| `UiFontScale` | `settings.json` | Text scale (default `Normal`) |
| `ThemeMode` | `settings.json` | `System` / `Light` / `Dark` (default `System`) |
| `LibraryViewMode` | `settings.json` | `Grid` / `List` (default `Grid`) |
| `GridCardSize` | `settings.json` | Card width in dp (default `224`) |
| `PageSlideEnabled` | `settings.json` | Enable pagination slide transition |
| `RefreshLibraryOnStartup` | `settings.json` | Auto-scan on app launch |
| `DismissSteamApiKeyPrompt` / `DismissEaLibraryPrompt` / `DismissLegendaryPrompt` | `settings.json` | Dismissed onboarding prompts |
| `EpicAccountId`, `EpicDisplayName` | `settings.json` | Display metadata for connected Epic account (tokens in `epic/tokens.dat`) |
| `XboxGamertag` | `settings.json` | Display metadata for connected Xbox account (tokens in `xbox/`) |
| `BattleNetDisplayName` | `settings.json` | Connected Battle.net account indicator |
| `DiscordApplicationId` | `settings.json` | Custom Discord Rich Presence application ID |
| `DiscordConsoleNotificationsEnabled`, `SuppressSystemDiscordToasts` | `settings.json` | Console Mode Discord notification preferences |

## SQLite schema (`library.db`)

Files: `internal/storage/database.go`, `internal/storage/migrations.go`, `internal/storage/game_repo.go`, `internal/storage/collection_repo.go`

Connection settings (`OpenGameDatabase`):
- `modernc.org/sqlite` (`CGO_ENABLED=0`), `SetMaxOpenConns(1)`, `SetMaxIdleConns(1)`
- `PRAGMA foreign_keys = ON`
- `PRAGMA cache_size = -2000` (caps page cache to ~2 MiB)
- `PRAGMA temp_store = FILE`
- `PRAGMA busy_timeout = 5000`

### Table `games`

| Column | Type | Notes |
|--------|------|-------|
| `id` | `TEXT PRIMARY KEY` | `UnifiedGame.Id` |
| `platform` | `INTEGER NOT NULL` | `domain.Platform` (`0..10`) |
| `platform_game_id` | `TEXT NOT NULL` | Storefront ID |
| `title` | `TEXT NOT NULL` | Display name |
| `is_installed` | `INTEGER NOT NULL` | `0` / `1` |
| `install_path` | `TEXT` | Install folder or executable |
| `cover_path` | `TEXT` | Path inside `%LocalAppData%\OpenGameHUB\covers\` |
| `custom_cover` | `INTEGER NOT NULL DEFAULT 0` | Added by `migrate()`; `1` protects user cover |
| `playtime_minutes` | `INTEGER NOT NULL DEFAULT 0` | Total playtime minutes |
| `last_played` | `TEXT` | RFC3339 / ISO 8601 UTC timestamp |
| `is_favorite` | `INTEGER NOT NULL DEFAULT 0` | `0` / `1` |
| `launch_kind` | `TEXT NOT NULL` | `protocol` / `executable` / `launcher-args` |
| `launch_value` | `TEXT NOT NULL` | Launch target payload |
| `updated_at` | `TEXT NOT NULL` | RFC3339Nano UTC timestamp |

### Table `collections`

| Column | Type | Notes |
|--------|------|-------|
| `id` | `TEXT PRIMARY KEY` | 32-char lowercase hex UUIDv4 |
| `name` | `TEXT NOT NULL` | Collection display name |
| `sort_order` | `INTEGER NOT NULL DEFAULT 0` | Sidebar ordering |
| `created_at` | `TEXT NOT NULL` | ISO 8601 UTC |
| `updated_at` | `TEXT NOT NULL` | ISO 8601 UTC |

### Table `collection_games`

| Column | Type | Notes |
|--------|------|-------|
| `collection_id` | `TEXT NOT NULL` | FK -> `collections(id) ON DELETE CASCADE` |
| `game_id` | `TEXT NOT NULL` | `UnifiedGame.Id` (indexed via `idx_collection_games_game`) |
| `added_at` | `TEXT NOT NULL` | ISO 8601 UTC |

Primary key: `(collection_id, game_id)`. System views (All Games, Favorites, Installed) are derived filters in `domain.ApplyFilterPipeline`, not persisted tables.

### Table `saved_favorites`

| Column | Type | Notes |
|--------|------|-------|
| `game_id` | `TEXT PRIMARY KEY` | Persists favorite IDs across scans or transient removals |

### `SyncScannedGames` behavior

During a library refresh (`internal/storage/game_repo.go`):

1. Snapshot existing favorites (`games.is_favorite` + `saved_favorites`), `cover_path`, `custom_cover`, and local playtime/last-played metadata.
2. Re-apply saved favorites (matching by `id`, platform+path, or normalized title) and preserve `custom_cover` / existing cached `cover_path`.
3. Transactional upsert (`ON CONFLICT(id) DO UPDATE`) for all scanned games.
4. Remove stale rows no longer present in the merged scan (custom games are preserved beforehand by `LibraryUseCase.RefreshLibrary`, and failed cloud providers preserve their cached catalog rows via `domain.PreserveCatalogEntriesForFailedProviders`).

## ID generation conventions

| Source | Pattern |
|--------|---------|
| Installed (path-based) | `{slug}:path:{sha256-prefix}` |
| Steam cloud | `steam:{appId}` / `steam:store:{appId}` |
| Epic cloud | `epic:legendary:{appName}` |
| Ubisoft cloud | `ubisoft:{uplayId}` / `ubisoft:catalog:{uplayId}` |
| EA cloud | `ea:catalog:{softwareId}@{slug}` |
| Riot cloud | `riot:catalog:{productId}@{patchline}` |
| GOG cloud | `gog:catalog:{gogId}@{releaseKey}` |
| Rockstar cloud | `rockstar:catalog:{titleId}` |
| Xbox / Game Pass cloud | `gamepass:catalog:{pfn}` |
| Custom game | `custom:{slug}-{hash}` |

Changing existing ID patterns is a breaking change for user favorites, collections, and cached covers.
