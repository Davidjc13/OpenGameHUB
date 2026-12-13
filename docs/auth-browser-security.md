# Auth browser security model

OpenGameHUB uses a **pure-Go, ephemeral WebView2 COM helper process** (`tools/auth/ogh-auth.exe`, built from `cmd/ogh-auth` + `internal/auth`) for interactive account sign-in with external platforms (Xbox/Microsoft, Epic Games, Steam, and Battle.net). The browser exists solely to let the user sign in on the provider's official pages, capture the OAuth authorization code (or Steam Web API key), close immediately, and erase its temporary browser profile.

Because `ogh-auth.exe` runs out-of-process and exits right after sign-in, **`OpenGameHUB.exe` retains 0 MB of WebView2 / Chromium overhead** in memory once authentication completes.

---

## Threat model

| Threat | Defense goal |
|--------|--------------|
| **Session bleed** | Auth cookies must never mix with the user's normal Edge profile or persist after sign-in closes. |
| **Open navigation** | A compromised or unexpected redirect must never navigate the WebView outside the provider's strict HTTPS allowlist. |
| **Script / COM bridge attacks** | Web pages must never call into host code (`AreHostObjectsAllowed = 0`) and the host must never inject JS (`ExecuteScript` / `AddScriptToExecuteOnDocumentCreated` are never bound or called). |
| **Over-collection** | Never read password fields, cookies, or arbitrary DOM — capture only the OAuth authorization code (or Steam API key on `/dev/apikey`). |
| **Memory DoS via responses** | Cap every inspected `IStream` HTTP response body at **1 MiB** (`MaxResponseBytes`). |
| **Secret storage** | Store all OAuth tokens and API keys encrypted with Windows DPAPI (`CurrentUser`), never plaintext in `settings.json` or SQLite. |
| **Expanded browser surface** | Disable DevTools, context menus, browser accelerator keys, status bar, zoom, built-in error pages, pop-ups, and file downloads. |
| **Secret leakage in logs** | Redact tokens, authorization codes, API keys, and auth headers centrally in `internal/logging/log.go`. |

---

## Architecture (ephemeral child process)

```mermaid
sequenceDiagram
    participant User
    participant App as OpenGameHUB.exe (AuthUseCase)
    participant Host as ogh-auth.exe (Pure-Go COM + WebView2)
    participant IdP as Identity Provider

    User->>App: Click Connect Account
    App->>App: CleanupOrphanedProfiles()
    App->>Host: Spawn ogh-auth.exe --provider ... --url ... [--state ...]
    Host->>Host: Create AuthProfile/{32-hex} & load EmbeddedBrowserWebView.dll
    Host->>IdP: Navigate to allowlisted HTTPS startURL
    User->>IdP: Sign in on official IdP page
    IdP->>Host: Redirect (Xbox) or allowlisted response (Epic/Steam)
    Host->>Host: Extract code/key only (<= 1 MiB IStream cap)
    Host->>Host: Teardown COM, remove AuthProfile/{hex} (with retries)
    Host-->>App: Single JSON HostResult line on stdout & exit
    App->>IdP: Exchange code for tokens via native Go net/http
    App->>App: Persist tokens via Windows DPAPI
```

### Source files

| File | Role |
|------|------|
| `cmd/ogh-auth/main.go` | Entry point delegating to `auth.RunAuthHostCLI(os.Args[1:])` (built as `tools/auth/ogh-auth.exe`, `CGO_ENABLED=0`) |
| `internal/auth/cli.go` | Flag parsing (`--provider`, `--url`, `--state`, `--title`), startup HTTPS allowlist check, random 16-byte hex `AuthProfile/{hex}` creation & retry cleanup, JSON stdout writer |
| `internal/auth/webview2_windows.go` | Pure-Go Win32 window + COM vtable calls into Evergreen `EmbeddedBrowserWebView.dll` (`CreateWebViewEnvironmentWithOptionsInternal`), hardened `ICoreWebView2Settings`/`Settings3`, event handlers, and capped `IStream` reader |
| `internal/auth/capture.go` | `CaptureSession`: navigation allowlist enforcement, redirect/response routing, 1 MiB `MaxResponseBytes` cap |
| `internal/auth/policy.go` | `ParseAuthURL` (strict HTTPS), `IsHostAllowed` (right-to-left DNS-label suffix matching), `PathMatches` (whole-segment), provider allowlists, and Xbox/Epic/Steam extractors |
| `internal/auth/client.go` | `RunIsolatedAuth` (5-minute timeout, executable lookup via `OPENGAMEHUB_AUTH_HOST_PATH` or `tools/auth/ogh-auth.exe`) and `CleanupOrphanedProfiles` |
| `internal/auth/adapter.go` | `HostRunner` implementing `application.AuthHostRunner` |

**Fallback if WebView2 / `ogh-auth.exe` is unavailable:** `application.AuthUseCase` opens the provider's authorize URL in the user's default system browser.

---

## Security controls

### 1. Isolated disposable WebView2 profile

- Each invocation allocates a random 128-bit hex directory: `%LocalAppData%\OpenGameHUB\AuthProfile\{32-hex}\`.
- `webview2_windows.go` locates Microsoft's Evergreen WebView2 Runtime (`EmbeddedBrowserWebView.dll` under `{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}`) and calls `CreateWebViewEnvironmentWithOptionsInternal(1, 0, profileDir, nil, handler)` — never touching the user's Edge profile.
- On window close (success, cancel, or error), `teardownCOM()` closes the controller and releases COM references, and `removeDirWithRetry` deletes `AuthProfile/{hex}` (up to 8 attempts with 150 ms backoff).
- **Orphan cleanup**: `CleanupOrphanedProfiles()` runs both on `OpenGameHUB.exe` startup (`cmd/opengamehub/main.go`) and before every `RunIsolatedAuth` invocation so crashes cannot leave cookies behind.

### 2. Strict HTTPS & DNS-label host allowlist (`policy.go`)

- `ParseAuthURL` rejects anything that is not an absolute `https://` URL with a non-empty hostname (`http:`, `javascript:`, `data:`, `file:`, relative paths are all blocked).
- `IsHostAllowed` compares DNS labels **right-to-left** (case-insensitive) so `epicgames.com` allows `www.epicgames.com` but rejects `evilepicgames.com` and `epicgames.com.evil.tld`.
- `PathMatches` compares URL path segments whole-segment, case-insensitively (so `/dev/apikey-evil` never matches `/dev/apikey`).
- Both `NavigationStarting` (cancels disallowed navigations) and `WebResourceResponseReceived` (ignores disallowed responses) enforce the allowlist.

| Provider | Allowlisted HTTPS hosts (`internal/auth/policy.go`) |
|----------|-----------------------------------------------------|
| `xbox` | `login.live.com`, `login.microsoftonline.com`, `account.live.com`, `signup.live.com` |
| `epic` | `epicgames.com`, `unrealengine.com` *(note: `legendary.gl` has been completely removed)* |
| `steam` | `steamcommunity.com`, `steampowered.com` |
| `battlenet` | `battle.net`, `blizzard.com` |

### 3. Zero JavaScript execution & zero host objects

`webview2_windows.go` explicitly sets `AreHostObjectsAllowed = 0` and never binds or invokes `ExecuteScript`, `AddScriptToExecuteOnDocumentCreated`, or `AddHostObjectToScript`.

### 4. Hardened WebView2 surface (`onControllerCreated`)

| Setting / Event | Hardened state |
|-----------------|----------------|
| `AreDevToolsEnabled` | `0` (disabled) |
| `AreDefaultContextMenusEnabled` | `0` (disabled) |
| `AreBrowserAcceleratorKeysEnabled` (`Settings3`) | `0` (disabled) |
| `AreHostObjectsAllowed` | `0` (disabled) |
| `IsStatusBarEnabled` | `0` (disabled) |
| `IsZoomControlEnabled` | `0` (disabled) |
| `IsBuiltInErrorPageEnabled` | `0` (disabled) |
| `NewWindowRequested` | `Handled = 1` (pop-ups blocked) |
| `DownloadStarting` (`ICoreWebView2_4`) | `Cancel = 1`, `Handled = 1` (downloads blocked) |

### 5. Minimal callback-only capture + 1 MiB `IStream` cap

| Provider | Capture point | Extracted artifact |
|----------|---------------|--------------------|
| **Xbox** | `NavigationStarting` on `login.live.com/oauth20_desktop.srf` | Query param `code` **only after** `state` matches expected CSRF state (`ExtractXboxAuthCode`); cancels navigation and closes window immediately |
| **Epic** | `WebResourceResponseReceived` on `/id/api/redirect` (≤ 1 MiB) | JSON field `authorizationCode` only (`ExtractEpicAuthCode`) |
| **Steam** | `WebResourceResponseReceived` on `steamcommunity.com` / `/dev/apikey` (≤ 1 MiB) | `g_steamID` (17 digits) + 32-hex API key on `/dev/apikey` (`ExtractSteamCredentials`); closes once both are captured |

All token exchanges (`xbox.CloudClient.CompleteLogin`, `epic.CloudClient.CompleteLogin`) and API validations (`steam.AccountGateway.VerifyCredentials`) run **outside** `ogh-auth.exe` in native Go `net/http`.

### 6. Xbox PKCE (S256) + CSRF `state`

`xbox.CreateOAuthSession()` generates a 32-byte random CSRF `state` and a 64-byte random PKCE `code_verifier` (with `S256` `code_challenge`). `ogh-auth.exe` validates `state` on redirect, and `CompleteLogin` submits `code_verifier` to `login.live.com/oauth20_token.srf` purely from memory.

### 7. Windows DPAPI token & secret storage

All long-lived credentials are encrypted via `winapi.ProtectData` / `winapi.UnprotectData` (`CryptProtectData` / `CryptUnprotectData`, `CurrentUser` scope):

| Secret | Storage path | Store type |
|--------|--------------|------------|
| Xbox Live OAuth & XSTS tokens | `%LocalAppData%\OpenGameHUB\xbox\login.dat`, `xsts.dat` | `storage.XboxTokenStore` |
| Epic Games OAuth2 tokens | `%LocalAppData%\OpenGameHUB\epic\tokens.dat` | `storage.EpicTokenStore` |
| Steam API key, IGDB Client Secret, SteamGridDB API key | `%LocalAppData%\OpenGameHUB\secrets.dat` | `storage.SecretsStore` (versioned JSON envelope) |

Display metadata (`EpicAccountId`, `EpicDisplayName`, `XboxGamertag`, `BattleNetDisplayName`, `SteamId`) lives in `settings.json` with **zero tokens or secrets**.

### 8. Log sanitization

`internal/logging/log.go` (`logging.Sanitize`) strips `access_token=`, `refresh_token=`, `id_token=`, `code=`, `code_verifier=`, `api_key=`, `apikey=`, `key=`, `client_secret=`, `password=`, `token=`, `Bearer ...`, and `XBL3.0 ...` from every line written to `app.log`.

---

## Developer guardrails

1. **Never** add `ExecuteScript`, `AddScriptToExecuteOnDocumentCreated`, or `AddHostObjectToScript` to `internal/auth/webview2_windows.go`.
2. **Never** widen provider host allowlists in `internal/auth/policy.go` without auditing the provider's exact OAuth redirect chain.
3. **Never** persist `%LocalAppData%\OpenGameHUB\AuthProfile\` across sessions.
4. **Never** write OAuth tokens or API keys to `settings.json` or `library.db`.

---

## Related documents

- [storage-and-settings.md](storage-and-settings.md) — DPAPI paths and settings layout
- [epic-and-legendary.md](epic-and-legendary.md) — native Go Epic OAuth2 + DPAPI storage
- [xbox.md](xbox.md) — Xbox PKCE → XBL → XSTS flow
- [developer-mode.md](developer-mode.md) — `OPENGAMEHUB_AUTH_HOST_PATH` and sanitized logs
