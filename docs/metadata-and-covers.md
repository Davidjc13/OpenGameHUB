# Metadata and covers

## Goal

Display crisp, aspect-normalized covers across Desktop Mode (grid, list, detail drawer) and Console Mode (carousel and blurred hero backdrop) **without requiring external API keys**, while supporting user-uploaded custom covers and keeping RAM strictly bounded even on 1,000+ game libraries.

Everything in the cover pipeline is **100% pure Go (`CGO_ENABLED=0`)** using the Go standard library (`image/jpeg`, `image/png`, `image/gif`) and `golang.org/x/image` (`draw.BiLinear`, `webp`) — zero GDI+, Skia, or C# image wrappers.

---

## Storage layout

| Path / Column | Role |
|---------------|------|
| `%LocalAppData%\OpenGameHUB\covers\{sanitizedGameId}.jpg` | Disk cover cache: normalized **600×900 JPEG** (quality 85) |
| `library.db` → `games.cover_path` | Persisted path to the cached cover file |
| `library.db` → `games.custom_cover` | `1` when the user selected a custom image (blocks auto-download overwrite across refreshes) |

Filename sanitization (`storage.SanitizeFileName` / `covers.sanitizeFileName`) replaces control characters and Windows-reserved path characters (`<>:"/\|?*`) with `_`.

---

## Clean Architecture contracts (`internal/application/ports.go`)

```go
type CoverSource interface {
    Name() string
    Resolve(ctx context.Context, game domain.UnifiedGame, settings domain.AppSettings) (string, error)
}

type CoverService interface {
    ReconcileCachedCovers(games []domain.UnifiedGame) int
    EnsureCover(ctx context.Context, game *domain.UnifiedGame) (string, error)
    EnrichCovers(ctx context.Context, games []domain.UnifiedGame, maxCovers int, onProgress func(done, total int)) int
    SetCustomCover(game *domain.UnifiedGame, sourceImagePath string) error
    ResetCustomCover(ctx context.Context, game *domain.UnifiedGame) (string, error)
    CachePathFor(gameID string) string
    ClearCache() error
}
```

`covers.MetadataService` (`internal/covers/metadata.go`) implements `application.CoverService` and `application.IdleConnectionCloser`. It depends only on:

- `application.CoverPathStore` (persists `UpdateCoverPath`, `SetCustomCover`, `ResetCustomCover`)
- `application.SettingsReader` (reads `CoverQualityMode`, IGDB, and SteamGridDB credentials)
- `[]application.CoverSource` (platform cover sources injected by the Composition Root from `providers.NewDefaultRegistry().CoverSources()`)

Sources returning multiple ordered fallback URLs implement the optional `covers.MultiURLCoverSource` extension (`ResolveAll`).

---

## Injected platform cover sources (`internal/providers/cover_sources.go`)

Registered in priority order by `providers.NewDefaultRegistry()`:

| Order | Source (`Name()`) | Behavior |
|-------|-------------------|----------|
| 1 | `SteamLocalCoverSource` (`steam-local-cache`) | Zero-network lookup in `<steamDir>\appcache\librarycache` (legacy flat `<id>_library_600x900*.jpg` / `<id>_header.jpg` and nested `<id>\...\*library_capsule*.jpg`) |
| 2 | `CatalogURLCoverSource` (`catalog-url`) | Uses HTTPS `game.CatalogCoverUrl` already attached during scanning/enrichment (Epic `keyImages`, Xbox DisplayCatalog `Poster`, Ubisoft CDN, etc.) |
| 3 | `SteamCDNCoverSource` (`steam-cdn`) | Deterministic Fastly Steam CDN URLs (`library_600x900.jpg`, `library_600x900_2x.jpg`, `header.jpg`) |
| 4 | `BattleNetCoverSource` (`battlenet-cdn`) | Blizzard CDN (`bnetproduct-a.akamaihd.net`) + static IGDB cover IDs from `battlenet/games.json` |
| 5 | `RiotCoverSource` (`riot-catalog`) | Static IGDB `t_cover_big` URLs keyed by Riot product slug, launch flag, or title |
| 6 | `RockstarCoverSource` (`rockstar-cdn`) | Rockstar FOB CDN (`media-rockstargames-com.akamaized.net/.../fob/1280/<slug>.jpg`) + IGDB fallback |
| 7 | `SteamStoreAPICoverSource` (`steam-store-api`) | Queries `store.steampowered.com/api/appdetails` for hash-based `header_image`, `background_raw`, and `capsule_image` |

---

## Resolution cascade (`MetadataService.EnsureCover`)

For a game without a valid cached cover on disk (and `HasCustomCover == false`):

1. **Already cached**: Checks existing `game.CoverPath` or `{covers}/{sanitizedGameId}.jpg` via `IsValidImageFile` (magic-byte validation).
2. **Level 0 (zero network)**:
   - `FindLocalCover(game.InstallPath)` — scans for `cover.*`, `poster.*`, `keyart.*`, `tile.*`, `library_600x900.jpg`, `header.jpg`, `splash.*`, etc. (≥ 20 KB valid images) inside the game's install directory.
   - Local non-HTTP `CatalogCoverUrl` (deferred for Xbox Game Pass so high-res Store/API posters are preferred over low-res `AppxManifest.xml` square tiles).
3. **Level 1 (injected `[]application.CoverSource`)**: Iterates all 7 platform sources above in order, downloading HTTPS candidates or ingesting local file paths (e.g. Steam's local `librarycache`).
4. **Level 2 (optional user-configured APIs)**:
   - `IgdbClient.FindCoverURL` — Twitch OAuth `client_credentials` token (cached in memory) → `POST https://api.igdb.com/v4/games` → `t_cover_big` URL.
   - `SearchSteamGridDB` — `steamgriddb.com/api/v2/search/autocomplete` → `grids/game/{id}?dimensions=600x900`.
5. **Level 3 (free web search fallbacks)**:
   - `SearchSteamStoreCovers` — `store.steampowered.com/api/storesearch` → Steam CDN + `appdetails`.
   - `SearchWikipediaCover` — `en.wikipedia.org/w/api.php` (`prop=pageimages&pithumbsize=600`).
6. **Deferred fallback**: For Xbox Game Pass games where no remote poster succeeded, ingests the local `AppxManifest.xml` logo.

Every downloaded or local cover is normalized to **600×900 JPEG (quality 85)** via `NormalizeToCacheFile` (center-cropped to 2:3 aspect ratio, bilinear-scaled, written atomically via `.tmp` + rename) and persisted through `CoverPathStore.UpdateCoverPath`.

---

## Bounded background enrichment (`MetadataService.EnrichCovers`)

- Returns immediately if `CoverQualityMode == CoverQualityNone`.
- Runs `ReconcileCachedCovers` first to register any already-cached files without network traffic.
- Downloads missing covers with **strict bounded concurrency (max 2 worker goroutines)** up to `maxCovers` (0 = unlimited).
- Calls `debug.FreeOSMemory()` when the batch finishes to return transient decode buffers to Windows.

---

## Custom covers (`SetCustomCover` / `ResetCustomCover`)

- **Set custom cover**: User picks an image in the Detail Drawer (`dialogs.OpenImage`). `MetadataService.SetCustomCover` normalizes it to 600×900 JPEG at `CachePathFor(game.Id)`, sets `game.HasCustomCover = true`, and commits via `CoverPathStore.SetCustomCover`. `GameDatabase.SyncScannedGames` preserves `custom_cover = 1` and `cover_path` across every subsequent library refresh.
- **Reset custom cover**: `MetadataService.ResetCustomCover` clears `HasCustomCover`, removes the cached file, calls `CoverPathStore.ResetCustomCover`, and re-runs `EnsureCover` from automatic sources.

---

## Download safety (`internal/covers/downloader.go`)

`SafeDownloader.DownloadAndNormalize` enforces defense-in-depth before decoding any remote image:

| Control | Implementation |
|---------|----------------|
| **HTTPS-only + DNS-label host allowlist** | `IsCoverURLAllowed` checks `https://` and compares DNS labels right-to-left against `AllowedCoverHosts` (`steamstatic.com`, `igdb.com`, `steamgriddb.com`, `wikimedia.org`, `epicgames.com`, `unrealengine.com`, `ubistatic3-a.akamaihd.net`, `media-rockstargames-com.akamaized.net`, `bnetproduct-a.akamaihd.net`, `store-images.s-microsoft.com`). |
| **Redirect validation** | Re-checks the final `resp.Request.URL` after HTTP redirects against `AllowedCoverHosts`. |
| **Size cap** | `MaxCoverDownloadBytes = 10 MiB` (`io.LimitReader`). |
| **Magic-byte validation** | `IsValidImageBytes` verifies JPEG (`FF D8 FF`), PNG, GIF87a/89a, or WebP (`RIFF....WEBP`) headers before writing/decoding. |
| **Timeouts** | 8 s HTTP client timeout, 10 s per-URL download context timeout, `User-Agent: OpenGameHUB/1.0`. |

---

## UI thumbnail loading & memory bounds (`internal/ui/cover_loader.go`)

To keep desktop and console RAM under target budgets (see [performance-profiling.md](performance-profiling.md)):

- **Quality-scaled decode sizes (`ui.CoverThumbDimensions`)**:
  - `CoverQualityNone` (0): no grid/list covers decoded (detail drawer still decodes 180×270 when opened)
  - `CoverQualityLow` (1, default): **165×240** RGBA thumbnails
  - `CoverQualityHigh` (2): **240×348** RGBA thumbnails
  - Detail drawer: **180×270** RGBA
  - Console Mode blurred hero backdrop (`ensureConsoleHeroBackdrop`): **96×144** RGBA (~55 KB RAM) upscaled with `paint.FilterLinear`
- **Bounded decode concurrency**: `App.decodeSem` caps concurrent background cover decodes to **2 goroutines**.
- **Active-window pruning**:
  - Desktop Mode (`pruneCoverOpsLocked`): retains `paint.ImageOp` entries only for games on the **current page** plus the currently selected detail-drawer game.
  - Console Mode (`pruneConsoleCoverOpsLocked`): retains only the visible carousel window (`visibleCarouselSlot + 2` items around the focused card).
- **Post-load memory trim**: When `loadingImg` drains to 0, `releasePostSyncMemory()` releases idle buffers.
- `covers.LRUCache` (`internal/covers/cache.go`) also provides a reusable mutex-protected bounded RGBA LRU cache for tests and tooling.

---

## Related documents

- [platform-integrations.md](platform-integrations.md) — per-storefront cover sources
- [ui-and-viewmodels.md](ui-and-viewmodels.md) — Gio UI pagination, cards, and Console Mode rendering
- [storage-and-settings.md](storage-and-settings.md) — `%LocalAppData%\OpenGameHUB\covers\` and `library.db`
- [performance-profiling.md](performance-profiling.md) — memory budgets and profiling tools
