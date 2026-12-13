# UI and Presentation Layer (Gio)

> **Filename note:** This file retains its historical filename (`ui-and-viewmodels.md`) for link compatibility. OpenGameHUB's presentation layer is implemented in **pure Go using Gio (`gioui.org`)** with strict Clean Architecture dependency boundaries — zero Avalonia, XAML, or C# ViewModels.

---

## Architecture and dependency boundary

`internal/ui/` is an immediate-mode Gio presentation layer that talks **only** to:

- `internal/domain` — domain models, platform metadata, filtering, grouping, and sorting
- `internal/application` — the `*application.AppServices` facade (`Library`, `Collections`, `CustomGames`, `Auth`, `Settings`, `Updates`, `Dialogs`, `Presence`, `Memory`, `Media`, `Launcher`, `ThemeDetector`, `Logger`)
- `internal/console` — pure state machines for Console Mode catalog, focus navigation, and on-screen keyboard
- `internal/i18n` — embedded EN/ES localization
- `internal/input` — XInput gamepad poller and normalized `ConsoleInput` events

`internal/ui/` **never imports** `internal/storage`, `internal/providers`, `internal/covers`, `internal/auth`, `internal/launcher`, or `internal/winapi`. Every concrete adapter is wired once in the Composition Root (`cmd/opengamehub/wire.go`).

To keep RAM minimal on Windows, `NewApp` initializes the Gio text shaper with `text.NoSystemFonts()` and embedded `gofont.Collection()`, avoiding multi-megabyte system font fallback scans.

---

## Package structure (`internal/ui/`)

| File | Responsibility |
|------|----------------|
| `app.go` | `App` state container, `RunOptions`, Gio `app.Window` event loop, background memory ticker & benchmark runner, root layout composition, and headless testing hooks (`StepFrame`, `LayoutRoot`, `LayoutGridCard`, etc.) |
| `desktop_events.go` | Desktop Mode click, keyboard, search, sort dropdown, card-size popover, and pagination event handling |
| `header_view.go` | Top toolbar: search box, Grid/List toggle, sort selector, card-size popover (presets + slider), Refresh, Add Custom Game, Console Mode button, Settings button, and app-update banner |
| `sidebar_view.go` | Responsive sidebar rail (`TierWide` 228 dp, `TierMedium` 196 dp, `TierCompact` < 820 dp collapsible drawer): All / Favorites / Installed, per-platform filters with live counts, and User Collections CRUD |
| `cards_view.go` | Paginated Grid cards (`layoutGameGridCard`) and List rows: cover artwork, platform color badge, cloud-entry dim overlay, favorite star, play/manage quick actions, and multi-store indicator |
| `detail_drawer.go` | Floating right detail drawer (`layoutFloatingDetailDrawer`): Play/Install CTA, multi-store picker trigger, favorite toggle, playtime & last-played info, Open Folder, Change/Reset Custom Cover, Delete Custom Game, and collection membership chips |
| `settings_view.go` | Scrollable Settings modal: Language, Theme, Cover Quality, Font Scale, Refresh on Startup, Page Slide, account connections (Steam, Epic, Xbox, Battle.net), IGDB/SteamGridDB/Discord App ID fields, Check Updates, Export/Import Preferences, Open Logs Folder, and Developer tools (when `OPENGAMEHUB_DEV=1`) |
| `dialogs_view.go` | Modals: New/Rename Collection, Add Custom Game (with installed-program scanner + `.exe`/`.lnk` picker), Multi-Store Choice modal, Steam Setup wizard (local detection + browser capture + API test), and first-run Onboarding prompts |
| `cover_loader.go` | Bounded async pure-Go thumbnail decoder (concurrency 2), visible-page and Console Mode carousel pruning, and 96×144 Console Mode blurred hero backdrop |
| `library_actions.go` | Initial cache load, async multi-platform refresh, launch/install orchestration (including multi-store disambiguation), session tracking, favorite/collection/cover mutations, and post-sync memory release |
| `console_view.go` | Fullscreen 10-foot Console Mode entry/exit, XInput gamepad + keyboard input routing, and system media transport bar |
| `console_hero.go` | Console Mode cinema hero panel: blurred backdrop, focused game title/platform/status, and Play/Install CTA |
| `console_carousel.go` | Console Mode category strip and horizontal sliding game cover carousel |
| `console_overlays.go` | Console Mode on-screen keyboard overlay, media/volume OSD, and dev metrics overlay |
| `theme.go` | `ThemePalette` (`DarkPalette`, `LightPalette`, `ResolvePaletteWithSystem`), corner radii tokens, `PlatformColor`, `PlatformPlaceholderColor`, `FontScaleMultiplier`, `ScaledSp`, and `CoverThumbDimensions` |
| `icons.go` | Crisp vector icon drawing (`IconKind`) rendered directly with Gio clip paths |
| `metrics.go` | Responsive `LayoutTier`, `CalculateGridMetrics`, `ListPageSizeFromHeight`, `ClampCardSize` (160–320 dp, default 224 dp, presets 168 / 224 / 288 dp) |
| `slider.go` | Custom draggable `AvaloniaSlider` widget used in the card-size popover |
| `hotkeys.go` | Keyboard shortcut matcher (`MatchHotkey`) and layered Escape dismissal (`ResolveDismiss`) |
| `components.go` | Shared Gio buttons, icon buttons, rounded surfaces, and text helpers |

---

## Desktop Mode flows

### Responsive layout & pagination (`metrics.go`)

| Breakpoint (`windowWidthDp`) | `LayoutTier` | Sidebar behavior |
|------------------------------|--------------|------------------|
| `< 820 dp` | `TierCompact` | Collapsible overlay drawer |
| `820 – 1039 dp` | `TierMedium` | Compact 196 dp sidebar |
| `>= 1040 dp` | `TierWide` | Full 228 dp sidebar |

- **Grid mode**: `CalculateGridMetrics(viewportW, viewportH, cardSize)` computes columns, rows, `PageSize`, and `RenderCount` dynamically from the active card width (160–320 dp) and cover aspect ratio (`1.45`).
- **List mode**: `ListPageSizeFromHeight(viewportH)` computes page size from a 132 dp row height (minimum 6 rows).
- Only games on the **current page** (plus the selected detail-drawer game) decode cover textures (`pruneCoverOpsLocked`), preventing RAM spikes on large libraries.

### Keyboard shortcuts (`hotkeys.go`)

| Shortcut | Action (`LibraryHotkey`) |
|----------|--------------------------|
| `Ctrl+F` | Focus library search (`HotkeyFocusSearch`) |
| `Ctrl+R` or `F5` | Refresh library (`HotkeyRefreshLibrary`) |
| `Ctrl+N` | Open Add Custom Game modal (`HotkeyAddCustomGame`) |
| `Ctrl+D` | Toggle favorite on selected game (`HotkeyToggleFavorite`) |
| `Ctrl+1` / `Ctrl+2` | Switch to Grid / List view (`HotkeySetGridView`, `HotkeySetListView`) |
| `Ctrl+,` | Open Settings modal (`HotkeyOpenSettings`) |
| `Enter` | Launch/install selected game (`HotkeyLaunchSelected`) |
| `PageUp` / `PageDown` | Previous / next page (`HotkeyPreviousPage`, `HotkeyNextPage`) |
| `Escape` | Close active modal/popover → clear search → close detail drawer (`ResolveDismiss`) |

### Multi-store grouping & store choice

Games owned on multiple platforms are grouped by normalized title (`domain.GroupByTitle`) into a primary listing plus `AlternateListings`. Launching or installing a grouped title with multiple listings opens `modalStoreChoice` (`dialogs_view.go`) so the user can choose which storefront to run.

---

## Console Mode (`internal/console/` + `internal/ui/console_*.go`)

Console Mode provides a fullscreen, controller-first 10-foot interface launchable from the toolbar button or with `-console`:

- **Catalog (`internal/console/catalog.go`)**: `BuildCategories` builds All, Installed, Favorites, plus every platform present in the library; `FilterGames` sorts by `LastPlayed` descending then title ascending.
- **Navigation state machine (`internal/console/navigation.go`)**: `Apply` transitions focus cleanly across `RegionSearch`, `RegionExit`, `RegionPlay`, `RegionCategories`, `RegionGames`, and `RegionMedia` for both keyboard and XInput gamepad inputs (`internal/input/xinput_windows.go`).
- **On-screen keyboard (`internal/console/keyboard.go`)**: 5-row controller-navigable QWERTY keyboard (`OnScreenKeyboard`) for searching without a physical keyboard.
- **Cinema backdrop (`cover_loader.go`)**: Decodes a 96×144 RGBA thumbnail (~55 KB RAM) upscaled with `paint.FilterLinear` for a smooth blurred hero background.

---

## Localization (`internal/i18n/`)

- Embedded catalogs: `internal/i18n/en.json` and `internal/i18n/es.json` (`//go:embed`).
- `i18n.ResolveLanguage`: respects explicit `"en"` / `"es"` settings, or auto-detects Windows UI language via `kernel32.dll!GetUserDefaultUILanguage` (primary language ID `0x0A` → Spanish, otherwise English).
- `i18n.T(key, args...)`: formats `{0}`, `{1}`, … placeholders with fallback to English and then raw key name.

---

## Threading and concurrency

- Gio renders and processes events on its window event loop goroutine.
- Long-running work (library refresh, cover decode/download, OAuth flows, update checks, file dialogs) runs on background goroutines, updates shared `App` fields under `a.mu`, and triggers repaint via `w.Invalidate()`.

---

## Related documents

- [metadata-and-covers.md](metadata-and-covers.md) — cover cache, download cascade, and thumbnail pruning
- [storage-and-settings.md](storage-and-settings.md) — persisted display settings and portable preferences
- [developer-mode.md](developer-mode.md) — dev metrics overlay and UI benchmark flags
- [testing.md](testing.md) — headless Gio frame/layout tests
