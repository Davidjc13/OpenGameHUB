# Xbox PC / Game Pass

OpenGameHUB supports **installed** Xbox / PC Game Pass games (pure-Go `.GamingRoot` + Windows GamingServices registry + `AppxManifest.xml` scanner) and an optional **PC Game Pass cloud catalog** when the user connects a Microsoft account. Everything runs natively in pure Go (`CGO_ENABLED=0`) with zero GameFinder or .NET dependencies.

---

## Components

| File | Role |
|------|------|
| `internal/providers/xbox/scanner_windows.go` | Pure-Go installed game scanner: enumerates fixed drives (`GetLogicalDrives` / `GetDriveTypeW`), parses binary `.GamingRoot` (`RGBX`), scans `XboxGames` and `GamingServices\PackageRepository\Root` |
| `internal/providers/xbox/manifest.go` | Parses `AppxManifest.xml` (or `Content\AppxManifest.xml`) for `Identity@Name`, `DisplayName`, `Category`, `Application@Id`, `Executable`, and local package logos |
| `internal/providers/xbox/oauth.go` | Exchanges Microsoft OAuth2 authorization code + PKCE `code_verifier` → Xbox Live (`user.auth.xboxlive.com`) → XSTS (`xsts.auth.xboxlive.com`), persisting tokens via DPAPI |
| `internal/providers/xbox/cloud.go` | `CreateOAuthSession` (PKCE S256 + CSRF state), `CloudClient`, PC Game Pass SIGL v2 + Microsoft DisplayCatalog v7.0 batch fetcher, poster selection, and on-demand PFN → Store ProductId lookup |
| `internal/providers/xbox/adapter.go` | Clean Architecture adapters implementing `application.InstalledScanner`, `application.CloudLibraryProvider`, `application.XboxAccountGateway`, `application.LaunchTargetResolver`, and `application.IdleConnectionCloser` |
| `internal/storage/xbox_tokens.go` | `XboxTokenStore`: DPAPI-encrypted `%LocalAppData%\OpenGameHUB\xbox\{login.dat,xsts.dat}` |

---

## Installed games (`xbox.InstalledScanner`)

### Library root discovery (`discoverGamingRoots`)

1. **Fixed drives**: Queries `kernel32.dll!GetLogicalDrives` and `GetDriveTypeW` (`DRIVE_FIXED = 3`). On every fixed drive:
   - Reads `<drive>\.GamingRoot` and parses its binary header (`ParseGamingRoot`): 4-byte ASCII magic `"RGBX"`, 4-byte little-endian version, followed by a UTF-16LE null-terminated relative path (e.g. `XboxGames`).
   - Also checks `<drive>\XboxGames` directly.
2. **GamingServices registry**: Enumerates subkeys of `HKLM\SOFTWARE\Microsoft\GamingServices\PackageRepository\Root` (both 64-bit and 32-bit registry views) and adds each subkey's `Root` string value.

### Manifest scanning (`ScanInstalledFromRoots` + `manifest.go`)

For each game directory under a discovered root:

- Locates `AppxManifest.xml` at `{gameDir}\AppxManifest.xml` or `{gameDir}\Content\AppxManifest.xml`.
- Keeps manifests where `Properties/Category` is `games`/`game` or an `Application` element declares a non-empty `Executable`.
- Resolves title from `Properties/DisplayName` (falling back to the folder name when empty or an unresolved `ms-resource:` URI).
- Resolves local fallback artwork from `Square150x150Logo`, `Properties/Logo`, `Square44x44Logo`, or `VisualElements/Logo` (deferred in the cover cascade so high-res Store/IGDB/SteamGridDB covers are tried first).
- **Stable ID**: `gamepass:path:{sha256(normalizedInstallPath)[:16]}`
- **PlatformGameId**: `Identity@Name` (or directory name)
- **LaunchSpec**: `executable` — manifest executable (under `{gameDir}` or `{gameDir}\Content`, skipping utility executables) or fallback from `domain.FindBestGameExecutable(gameDir)`.

---

## Microsoft account OAuth & DPAPI tokens

### Sign-in flow (`AuthUseCase.ConnectXbox`)

1. User clicks **Connect Xbox** in Settings.
2. `xbox.CreateOAuthSession()` generates:
   - 32-byte random base64url CSRF `state`
   - 64-byte random base64url PKCE `code_verifier` + SHA-256 `code_challenge` (`code_challenge_method=S256`)
   - Authorize URL on `https://login.live.com/oauth20_authorize.srf` (`redirect_uri=https://login.live.com/oauth20_desktop.srf`, `scope=Xboxlive.signin Xboxlive.offline_access`).
3. `ogh-auth.exe` opens an isolated WebView2 window allowlisted strictly to `login.live.com`, `login.microsoftonline.com`, `account.live.com`, and `signup.live.com` (see [auth-browser-security.md](auth-browser-security.md)).
4. On redirect to `login.live.com/oauth20_desktop.srf`, `ogh-auth.exe` verifies `state`, extracts `code`, closes the browser, and deletes the temporary `AuthProfile`.
5. Outside WebView2, `CloudClient.CompleteLogin(ctx, code, codeVerifier)` runs the 3-step token exchange:
   - `POST https://login.live.com/oauth20_token.srf` (with `code_verifier`) → Microsoft Live access & refresh tokens → DPAPI `%LocalAppData%\OpenGameHUB\xbox\login.dat`
   - `POST https://user.auth.xboxlive.com/user/authenticate` (`RpsTicket: "d=" + accessToken`) → XBL User Token
   - `POST https://xsts.auth.xboxlive.com/xsts/authorize` (`SandboxId: "RETAIL"`, `RelyingParty: "http://xboxlive.com"`) → XSTS token + Gamertag (`DisplayClaims.Xui[0].Gtg`) → DPAPI `%LocalAppData%\OpenGameHUB\xbox\xsts.dat`
6. `XboxGamertag` is saved to `settings.json` for UI display only.

If `ogh-auth.exe` / WebView2 is unavailable, `AuthUseCase.ConnectXbox` opens the authorize URL in the system browser as fallback.

### Disconnect

`AuthUseCase.DisconnectXbox` calls `XboxTokenStore.Clear()` (removing `login.dat`, `xsts.dat`, and any legacy `xsts-licensing.dat`) and clears `XboxGamertag` in `settings.json`.

---

## PC Game Pass cloud catalog (`xbox.CloudProvider`)

When `XboxTokenStore.HasTokens()` is true (`login.dat` and `xsts.dat` both present and non-empty), `CloudClient.ScanCloudGames` fetches the installable PC Game Pass catalog:

1. **SIGL v2 catalog IDs**:
   ```text
   GET https://catalog.gamepass.com/sigls/v2?id=fdd9e2a7-0fee-49f6-ad69-4354098401ff&language=en-us&market=US
   ```
2. **DisplayCatalog v7.0 batch metadata**:
   - Batches 25 product IDs per request (`productBatchSize = 25`):
     ```text
     GET https://displaycatalog.mp.microsoft.com/v7.0/products?bigIds={ids}&market=US&languages=en-us
     ```
   - Filters to PC-installable titles (`IsInstallableOnPc`): checks `(PC)` / `(Windows)` title markers, `ProductGroupName` containing `pc`, attributes `PcGamePad` or `XPA`, or SKU `InstallationTerms` containing `restrictivepc`, `installationtermspc`, `restrictivexpa`, or `installationtermsxpa`.
   - Extracts `PackageFamilyName`, normalized title (stripping `(PC)`, `(Windows)`, `(BATTLEMODE)`, `for Windows 10`, `- Windows 10`), and best cover via `SelectPosterURL` (largest pixel area matching `Poster` → `BoxArt` → `BrandedKeyArt` → `TitledHeroArt` → `Tile` → `Logo`, normalized to HTTPS).
3. **Deduplication against installed games**: Excludes entries whose PFN or normalized title matches an already-installed `PlatformGamePass` entry.
4. **Cloud entry fields**:
   - **Stable ID**: `gamepass:catalog:{lowercase(pfn || storeProductId || title)}`
   - **PlatformGameId**: `pfn` (or `storeProductId`)
   - **CatalogCoverUrl**: high-resolution DisplayCatalog `Poster` URL
   - **LaunchSpec**: `protocol` → `msxbox://game/?productId={storeProductId}` (or `ms-windows-store://pdp/?PFN={pfn}` if no product ID was returned)

---

## On-demand install target resolution (`xbox.LaunchTargetResolver`)

When a user clicks **Install** on an uninstalled Game Pass entry whose `LaunchSpec` starts with `ms-windows-store://` and has a `PlatformGameId` (PFN), `LibraryUseCase` invokes `xbox.LaunchTargetResolver.ResolveLaunchTarget` (6-second timeout):

```text
GET https://displaycatalog.mp.microsoft.com/v7.0/products/lookup
    ?alternateId=PackageFamilyName&value={pfn}&market=US&languages=en-us&fieldsTemplate=Details
```

If DisplayCatalog returns a Store big-ID (e.g. `9MWR1NC6VQ6L`), the launch target is upgraded to `msxbox://game/?productId={bigId}` so the Xbox PC app opens directly to the installable product page; otherwise the original `ms-windows-store://` URI is launched as fallback.

---

## Storage paths

| Path | Contents |
|------|----------|
| `%LocalAppData%\OpenGameHUB\xbox\login.dat` | Microsoft OAuth access/refresh tokens (Windows DPAPI `CurrentUser`) |
| `%LocalAppData%\OpenGameHUB\xbox\xsts.dat` | XSTS authorization token & Gamertag claims (Windows DPAPI `CurrentUser`) |
| `%LocalAppData%\OpenGameHUB\settings.json` → `XboxGamertag` | Display-only gamertag for Settings UI |

---

## Related documents

- [platform-integrations.md](platform-integrations.md) — cross-platform summary
- [cloud-providers.md](cloud-providers.md) — `CloudLibraryProvider` & `LaunchTargetResolver` ports
- [auth-browser-security.md](auth-browser-security.md) — PKCE + CSRF state & isolated WebView2 host
- [metadata-and-covers.md](metadata-and-covers.md) — deferred local manifest logo fallback
