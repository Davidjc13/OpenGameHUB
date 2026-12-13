# Storage and settings

All OpenGameHUB user data lives under the current Windows user's `%LocalAppData%\OpenGameHUB\` directory (no administrator privileges required) and is managed in pure Go by `internal/storage/`.

---

## Disk paths (`internal/storage/paths.go`)

| Path | Contents | Managed by |
|------|----------|------------|
| `%LocalAppData%\OpenGameHUB\library.db` | SQLite library, collections, memberships, saved favorites | `storage.GameDatabase` (`modernc.org/sqlite`) |
| `%LocalAppData%\OpenGameHUB\settings.json` | Non-secret preferences & display metadata (PascalCase JSON) | `storage.SettingsService` |
| `%LocalAppData%\OpenGameHUB\secrets.dat` | Steam API key, IGDB Client Secret, SteamGridDB API key (Windows DPAPI) | `storage.SecretsStore` |
| `%LocalAppData%\OpenGameHUB\epic\tokens.dat` | Epic Games OAuth2 access & refresh tokens (Windows DPAPI) | `storage.EpicTokenStore` |
| `%LocalAppData%\OpenGameHUB\xbox\login.dat` | Microsoft Live OAuth access & refresh tokens (Windows DPAPI) | `storage.XboxTokenStore` |
| `%LocalAppData%\OpenGameHUB\xbox\xsts.dat` | Xbox XSTS authorization token & gamertag claims (Windows DPAPI) | `storage.XboxTokenStore` |
| `%LocalAppData%\OpenGameHUB\covers\{sanitizedGameId}.jpg` | Normalized 600×900 JPEG cover cache | `covers.MetadataService` |
| `%LocalAppData%\OpenGameHUB\AuthProfile\{32-hex}\` | Disposable WebView2 OAuth profile (deleted immediately after sign-in; orphans cleaned on startup) | `internal/auth` (`ogh-auth.exe`) |
| `%LocalAppData%\OpenGameHUB\logs\app.log` (`app.log.1`) | Rotating secret-sanitized diagnostic log (2 MiB rotation threshold) | `internal/logging` |
| `%LocalAppData%\OpenGameHUB\battlenet\library-cache.json` | Optional cached Battle.net account games JSON | `internal/providers/battlenet` |
| `%TEMP%\OpenGameHUB\updates\` | Temporary downloaded release installer (SHA-256 verified) | `internal/updates` |

> **Legacy cleanup note:** OpenGameHUB no longer ships or downloads `legendary.exe`, and does **not** use `%LocalAppData%\OpenGameHUB\tools\legendary.exe` or actively read/write `%USERPROFILE%\.config\legendary\`. If a user previously had `~/.config/legendary/user.json`, `EpicTokenStore.MigrateFromLegendary` performs a single **one-time, non-destructive import** into DPAPI-encrypted `epic\tokens.dat` when `tokens.dat` does not exist yet, and never touches the legacy folder again.

Installed application directory (Inno Setup):

```text
%LocalAppData%\Programs\OpenGameHUB\
  OpenGameHUB.exe
  tools\auth\ogh-auth.exe
```

---

## Storage package layout (`internal/storage/`)

| File | Role |
|------|------|
| `paths.go` | Resolves `%LocalAppData%\OpenGameHUB` and subdirectories (`library.db`, `settings.json`, `secrets.dat`, `covers`, `logs`, `xbox`, `epic`, `tools`) + `SanitizeFileName` |
| `database.go` | `OpenGameDatabase` (pure-Go `modernc.org/sqlite`, single connection, `PRAGMA foreign_keys = ON`, `cache_size = -2000` (~2 MiB cap), `temp_store = FILE`, `busy_timeout = 5000`) and `ReleaseUnusedMemory()` (`PRAGMA shrink_memory`) |
| `migrations.go` | Schema initialization and idempotent migrations for `games` (including `custom_cover`), `collections`, `collection_games`, `idx_collection_games_game`, and `saved_favorites` |
| `game_repo.go` | `GetAllGames`, `UpsertGame`/`UpsertGames`, `SyncScannedGames` (preserves favorites, custom covers, cached cover paths, and `last_played`), `DeleteGame`, `SetFavorite`, `RecordLauncherLaunch`, `AddPlaytimeMinutes`, `UpdateCoverPath`, `SetCustomCoverPath`, `ResetCustomCover`, `ClearAllGames` |
| `collection_repo.go` | `GetAllCollections`, `CreateCollection`, `RenameCollection`, `DeleteCollection`, `SetGameInCollection`, `GetAllCollectionMemberships`, `GetCollectionGameIDs` |
| `repo_adapter.go` | `GameRepositoryAdapter` adapting `*GameDatabase` to `application.GameRepository`, `application.CoverPathStore`, and `application.CollectionRepository` |
| `settings.go` | `SettingsService` implementing `application.SettingsStore` & `application.SettingsReader`, JSON load/save, legacy migrations, and database-attached preferences export/import |
| `secrets.go` | `SecretsStore` (`secrets.dat`): DPAPI-encrypted versioned envelope (`version: 1` + `domain.SettingsSecrets`) with automatic removal when empty |
| `epic_tokens.go` | `EpicTokenStore` (`epic\tokens.dat`): DPAPI-encrypted `EpicTokenData` + one-time non-destructive `MigrateFromLegendary` |
| `xbox_tokens.go` | `XboxTokenStore` (`xbox\login.dat`, `xbox\xsts.dat`): DPAPI-encrypted `XboxLiveTokenData` & `XboxAuthorizationData` |
| `preferences_transfer.go` | `PortablePreferences` (`OpenGameHUB-preferences.json`, `Version: 1`): portable export/import of UI preferences, favorites, and collections |

---

## Settings & secrets (`SettingsService` + `SecretsStore`)

- `settings.json` stores `domain.AppSettingsDocument` using PascalCase JSON keys for backward compatibility across versions (`Language`, `SteamId`, `IgdbClientId`, `CoverQualityMode`, `UiFontScale`, `ThemeMode`, `LibraryViewMode`, `GridCardSize`, `PageSlideEnabled`, `RefreshLibraryOnStartup`, `Dismiss*Prompt`, display account names, Discord settings).
- On startup, `SettingsService.load()` automatically handles legacy migrations:
  - Maps removed `ShowGridCovers` boolean to `CoverQualityMode` (`None` or `Low`).
  - Defaults missing `RefreshLibraryOnStartup` to `true`.
  - Migrates any legacy plaintext `SteamApiKey`, `IgdbClientSecret`, or `SteamGridDbApiKey` found in old `settings.json` files into DPAPI-encrypted `secrets.dat` and rewrites `settings.json` without them.
- **Do not commit** `settings.json`, `secrets.dat`, `epic\tokens.dat`, or `xbox\*.dat`.

---

## Portable preferences export/import (`preferences_transfer.go`)

Settings → **Export / Import Preferences** reads and writes `OpenGameHUB-preferences.json` (`PreferencesFormatVersion = 1`):

- **Included**: `Language`, `ThemeMode`, `UiFontScale`, `CoverQualityMode`, `PageSlideEnabled`, `LibraryViewMode`, `GridCardSize`, non-custom `FavoriteGameIds`, and `Collections` (name + non-custom `GameIds`).
- **Excluded**: API keys (`secrets.dat`), OAuth tokens (`epic/`, `xbox/`), account IDs (`SteamId`, `EpicAccountId`, `XboxGamertag`), onboarding dismiss flags, and manually added local games (`custom:*` IDs).
- Files with a `Version` newer than `PreferencesFormatVersion` are rejected cleanly.
- Import merges collections by case-insensitive name and marks imported favorites in `library.db` (even before the corresponding games are scanned, via `saved_favorites`).

---

## SQLite database (`library.db`)

- Opened with `SetMaxOpenConns(1)` and `PRAGMA cache_size = -2000` (~2 MiB cap) so SQLite memory stays tiny even on large libraries.
- `SyncScannedGames` runs in a single transaction, preserving user favorites (`games.is_favorite` + `saved_favorites`), `custom_cover`, existing valid `cover_path`, and `last_played` timestamps while pruning uninstalled/removed entries.
- After every sync or cover load, `ReleaseUnusedMemory()` runs `PRAGMA shrink_memory;`.

---

## User privacy & transparency

OpenGameHUB only accesses the paths listed above and standard local launcher data on the user's PC. There is no OpenGameHUB backend server and no telemetry; the only outbound requests are to official storefront APIs (for accounts the user explicitly connects), optional metadata APIs (IGDB/SteamGridDB/Steam/Wikipedia), and GitHub Releases for app updates.

See [data-model.md](data-model.md) for the full `UnifiedGame`, `AppSettings`, and SQLite schema reference.
