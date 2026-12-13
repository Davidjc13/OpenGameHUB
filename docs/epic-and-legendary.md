# Epic Games (Native Pure-Go Integration)

> **Filename note:** This file retains its historical filename (`epic-and-legendary.md`) for link compatibility. **`legendary.exe` has been completely removed** from OpenGameHUB. Authentication, token refresh, Windows asset listing, bulk catalog fetching, and installed manifest scanning are now implemented **100% natively in pure Go (`CGO_ENABLED=0`)** with DPAPI-encrypted token storage.

---

## Architecture overview

OpenGameHUB communicates directly with Epic Games' public launcher OAuth2, Assets, and Catalog endpoints in pure Go — eliminating the external Python/PyInstaller `legendary.exe` binary, bootstrap downloader, and plaintext `user.json` token storage. Game downloads and installations remain delegated to the official **Epic Games Launcher** via the `com.epicgames.launcher://` protocol.

### Components

| File | Role |
|------|------|
| `internal/providers/epic/cloud.go` | `CloudClient`: OAuth2 code exchange, automatic refresh-token renewal, session revocation, Windows Assets API, concurrent Bulk Catalog API, DLC/UE filtering, and `keyImages` cover selection |
| `internal/providers/epic/manifests.go` | `ScanInstalledManifests`: parses canonical Epic Games Launcher `*.item` JSON manifests |
| `internal/providers/epic/adapter.go` | Clean Architecture adapters implementing `application.InstalledScanner`, `application.CloudLibraryProvider`, `application.EpicAccountGateway`, and `application.IdleConnectionCloser` |
| `internal/storage/epic_tokens.go` | `EpicTokenStore`: DPAPI-encrypted `%LocalAppData%\OpenGameHUB\epic\tokens.dat` + one-time non-destructive migration from legacy `~/.config/legendary/user.json` |
| `internal/auth/` + `cmd/ogh-auth` | Ephemeral WebView2 helper (`ogh-auth.exe`) that captures `authorizationCode` directly from `https://www.epicgames.com/id/api/redirect` without any third-party redirect domain |

---

## Epic authentication flow

### Connect (Settings → Epic Games)

```mermaid
sequenceDiagram
    participant User
    participant App as OpenGameHUB (AuthUseCase)
    participant Host as ogh-auth.exe (WebView2)
    participant Epic as epicgames.com

    User->>App: Click Connect Epic Games
    App->>Host: Spawn isolated AuthProfile session
    Host->>Epic: Navigate to /id/login?redirectUrl=/id/api/redirect?...
    User->>Epic: Sign in on Epic login page
    Epic-->>Host: JSON response at /id/api/redirect { authorizationCode }
    Host->>App: Return { ok: true, code } on stdout & delete AuthProfile
    App->>Epic: POST /account/api/oauth/token (grant_type=authorization_code)
    App->>App: Encrypt tokens with DPAPI → %LocalAppData%\OpenGameHUB\epic\tokens.dat
    App->>App: Save EpicAccountId + EpicDisplayName in settings.json
```

Key details:

- **Direct Epic redirect URL**: `epic.AuthorizeURL()` opens `https://www.epicgames.com/id/login?redirectUrl=https%3A%2F%2Fwww.epicgames.com%2Fid%2Fapi%2Fredirect%3FclientId%3D34a02cf8f4414e29b15921876da36f9a%26responseType%3Dcode`. No third-party domain (such as `legendary.gl`) is involved or allowlisted.
- **No JS injection**: `ogh-auth.exe` inspects only the capped (≤ 1 MiB) HTTP response body of `/id/api/redirect` via WebView2 `WebResourceResponseReceived` and extracts the JSON `authorizationCode` field.
- **Token exchange (`CloudClient.CompleteLogin`)**: Exchanges `authorization_code` (`token_type=eg1`) at `https://account-public-service-prod03.ol.epicgames.com/account/api/oauth/token` using the public Epic Games Launcher OAuth client credentials.
- **Automatic refresh (`CloudClient.EnsureAccessToken`)**: Checks `IsAccessTokenValid(now)` with a 5-minute safety margin and transparently renews expired access tokens via `grant_type=refresh_token` while holding an internal mutex.
- **Fallback if WebView2 host is unavailable**: `AuthUseCase.ConnectEpic` opens `AuthorizeURL()` in the system browser.

See [auth-browser-security.md](auth-browser-security.md) for the full WebView2 security model.

### Disconnect

`AuthUseCase.DisconnectEpic` → `CloudClient.Logout`:

1. Best-effort `DELETE https://account-public-service-prod03.ol.epicgames.com/account/api/oauth/sessions/kill/{accessToken}` (8 s timeout).
2. Deletes `%LocalAppData%\OpenGameHUB\epic\tokens.dat` via `EpicTokenStore.Clear()`.
3. Clears `EpicAccountId` and `EpicDisplayName` from `settings.json`.

---

## DPAPI token storage & one-time legacy migration

Tokens are persisted exclusively in Windows DPAPI (`CryptProtectData`, `CurrentUser` scope):

- **Path**: `%LocalAppData%\OpenGameHUB\epic\tokens.dat`
- **Fields (`storage.EpicTokenData`)**: `accessToken`, `refreshToken`, `expiresAt`, `refreshExpiresAt`, `accountId`, `displayName`
- **Display metadata in `settings.json`**: `EpicAccountId` and `EpicDisplayName` only (never tokens).

### Non-destructive migration from legacy Legendary installs

On first check (`CloudClient.EnsureMigrated`), if `tokens.dat` does not yet exist, `EpicTokenStore.MigrateFromLegendary` checks `%LEGENDARY_CONFIG_PATH%\user.json` (or `%USERPROFILE%\.config\legendary\user.json`). If a valid `refresh_token` is found, it imports the session into DPAPI-encrypted `tokens.dat` **without modifying or deleting** the user's legacy file. After migration, OpenGameHUB never reads or writes `~/.config/legendary/` again.

---

## Cloud library (`CloudClient.ListCloudGames`)

1. **Windows Assets API**: `GET https://launcher-public-service-prod06.ol.epicgames.com/launcher/api/public/assets/Windows?label=Live` (16 MiB body cap).
   - Filters out Unreal Engine assets (`namespace == "ue"`) and deduplicates by `appName`.
   - Groups `catalogItemId` values by `namespace`.
2. **Bulk Catalog API**: `GET https://catalog-public-service-prod06.ol.epicgames.com/catalog/api/shared/namespace/{ns}/bulk/items`
   - Requests up to **50 items per batch** with **4 concurrent workers** (`includeDLCDetails=true`, `includeMainGameDetails=true`, `country=US`, `locale=en`).
   - Filters out DLCs and non-game items (`isNonGameCatalogItem`: skips items with `mainGameItem != nil` or categories under `addons`, `dlc`, `engines`, `plugins`, `mods`, `digitalextras`).
3. **Cover selection (`pickCatalogCoverURL`)**: Picks the first HTTPS image matching `DieselGameBoxTall`, `OfferImageTall`, `Thumbnail`, or `DieselGameBox`.
4. **Deduplication against installed games**: Excludes entries matching an already-installed Epic `PlatformGameId` (`appName`) or normalized title.
5. **Stable ID**: `epic:legendary:{appName}` (kept unchanged so existing user favorites, collections, and cached covers in `library.db` stay intact across upgrades).
6. **Install LaunchSpec**:
   ```text
   com.epicgames.launcher://apps/{namespace}%3A{catalogItemId}%3A{appName}?action=install
   ```
   (`%3A` URL-encodes the `:` separator in Epic's composite `Sandbox:Catalog:Artifact` identifier.)

---

## Installed Epic games (`internal/providers/epic/manifests.go`)

`ScanInstalledManifests()` reads all `*.item` JSON manifests in:

```text
C:\ProgramData\Epic\EpicGamesLauncher\Data\Manifests\
%PROGRAMDATA%\Epic\EpicGamesLauncher\Data\Manifests\
```

Rules:

- Skips incomplete installs (`bIsIncompleteInstall == true`) and missing install directories.
- Deduplicates by lowercase `InstallLocation`.
- **Stable ID**: `epic:manifest:{AppName}@{absNormalizedInstallPath}`
- **LaunchSpec**:
  1. Direct game executable discovered by `domain.FindBestGameExecutable(installPath)` (`executable`)
  2. Fallback protocol `com.epicgames.launcher://apps/{AppName}?action=launch&silent=true` (`protocol`)

---

## Related documents

- [platform-integrations.md](platform-integrations.md) — cross-platform overview
- [cloud-providers.md](cloud-providers.md) — `application.CloudLibraryProvider` registration
- [auth-browser-security.md](auth-browser-security.md) — ephemeral WebView2 host (`ogh-auth.exe`) and allowlists
- [storage-and-settings.md](storage-and-settings.md) — DPAPI paths under `%LocalAppData%\OpenGameHUB\`
