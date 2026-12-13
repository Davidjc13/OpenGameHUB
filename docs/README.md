# OpenGameHUB Documentation

Transparent technical documentation: what each layer does, where data comes from, and why each architectural decision was made.

> OpenGameHUB is a **100% pure-Go** (`CGO_ENABLED=0`) Windows 10/11 desktop application. There is no Linux support for now.

## Index

| Document | Contents |
|----------|----------|
| [project-structure.md](project-structure.md) | **Project layout**: Clean Architecture layers, SOLID boundaries, adding storefronts |
| [architecture.md](architecture.md) | System overview, Composition Root, startup, refresh, launch, and CI/CD flows |
| [design-decisions.md](design-decisions.md) | Why pure Go + Gio, Clean Architecture, SQLite, native providers, and ephemeral WebView2 |
| [data-model.md](data-model.md) | `UnifiedGame`, `LaunchSpec`, `Platform`, `AppSettings`, SQLite schema & DPAPI stores |
| [platform-integrations.md](platform-integrations.md) | Steam, Epic, GOG, Ubisoft, EA, Battle.net, Rockstar, Riot, Xbox by source type |
| [cloud-providers.md](cloud-providers.md) | `CloudLibraryProvider` port pattern and per-storefront behavior |
| [epic-and-legendary.md](epic-and-legendary.md) | Native Epic OAuth2, cloud catalog, protocol install, and legacy token migration |
| [ea-desktop.md](ea-desktop.md) | Pure-Go `IS` decryption (CPUID/SMBIOS/cfgmgr32), logs, registry scan, onboarding |
| [battlenet.md](battlenet.md) | Battle.net `product.db` protobuf decoding, registry scan, and embedded catalog |
| [riot.md](riot.md) | Riot Client local metadata, catalog, install args, and covers |
| [xbox.md](xbox.md) | Xbox / PC Game Pass `.GamingRoot` scanner, OAuth PKCE cloud, on-demand Store install |
| [metadata-and-covers.md](metadata-and-covers.md) | `CoverSource` chain, `MetadataService`, custom covers, bounded LRU memory |
| [performance-profiling.md](performance-profiling.md) | Go GC/RAM tuning, `-bench-seconds`, `pprof`, `cmd/ogh-diag`, post-sync trim |
| [ui-and-viewmodels.md](ui-and-viewmodels.md) | Gio Desktop & Console Mode UI, SRP view modules, themes, and hotkeys |
| [auth-browser-security.md](auth-browser-security.md) | Pure-Go ephemeral WebView2 OAuth host (`ogh-auth.exe`): threat model & controls |
| [storage-and-settings.md](storage-and-settings.md) | Disk paths, `settings.json`, DPAPI secrets, and portable preferences transfer |
| [app-updater.md](app-updater.md) | GitHub Releases updater, SHA-256 verification, silent Inno Setup, and CI signing |
| [migration-from-csharp.md](migration-from-csharp.md) | In-app update from the legacy C# build to the Go build: flow, supported versions, tests, release candidates |
| [windows-specific.md](windows-specific.md) | Pure-Go Win32/COM/DPAPI/XInput/CoreAudio bindings, Registry, and Inno Setup 6 |
| [developer-mode.md](developer-mode.md) | `OPENGAMEHUB_DEV=1` overlay, debug actions, and local reset |
| [testing.md](testing.md) | Decoupled `tests/` black-box suite, AST architecture rules, coverage, and CI |
| [go-rewrite-plan.md](go-rewrite-plan.md) | Complete migration history (Phases 0–7) and C# vs Pure-Go benchmarks |

## Project principles

1. **No affiliation** — We are not Steam, Epic, EA, etc. We read local launcher data and public/authenticated APIs where available.
2. **Official launchers to play** — OpenGameHUB unifies discovery, launch, and install handoff; official clients still own DRM, patching, and downloads.
3. **Local cache first** — The library renders immediately from SQLite; full multi-platform scanning runs asynchronously.
4. **Optional integrations** — Every storefront scanner and cloud provider runs isolated; missing credentials or launchers never block the rest of the library.
5. **Clean Architecture & low footprint** — Zero C#/.NET CLR, zero `legendary.exe`, zero coupled tests; strict dependency direction enforced by AST tests.

## Quick code map

```text
cmd/opengamehub/main.go
  └─ wireAppServices() (cmd/opengamehub/wire.go)  [Composition Root]
       ├─ internal/application/AppServices
       │    ├─ LibraryUseCase       (scan, merge, enrich, persist, covers, launch, playtime)
       │    ├─ CollectionUseCase    (user collections & memberships)
       │    ├─ CustomGameUseCase    (custom executables & installed program scanner)
       │    ├─ AuthUseCase          (Steam, Epic, Xbox, Battle.net sign-in/out)
       │    ├─ SettingsUseCase      (settings, DPAPI secrets, export/import)
       │    └─ UpdateUseCase        (GitHub Releases check & verified silent update)
       ├─ Adapters
       │    ├─ internal/storage/    (modernc.org/sqlite, settings.json, DPAPI stores)
       │    ├─ internal/providers/  (9 native storefronts + Registry + CoverSources)
       │    ├─ internal/covers/     (MetadataService, disk cache, 600×900 normalizer)
       │    ├─ internal/launcher/   (ShellExecute/exec, Toolhelp32 monitor, scanner)
       │    ├─ internal/auth/       (ephemeral WebView2 COM host runner -> ogh-auth.exe)
       │    ├─ internal/updates/    (GitHub API + SHA-256 + silent Inno helper)
       │    └─ internal/winapi/ · internal/media/ · internal/logging/
       └─ Presentation
            └─ internal/ui/ (Gio Desktop & Console Mode) + internal/console/ + internal/input/ + internal/i18n/
```

See [project-structure.md](project-structure.md) for the full layer guide and how to integrate new storefronts.

## Runtime data

| Path | What it stores |
|------|----------------|
| `%LocalAppData%\OpenGameHUB\settings.json` | User preferences (non-secret) |
| `%LocalAppData%\OpenGameHUB\secrets.dat` | DPAPI-encrypted API keys (Steam, IGDB, SteamGridDB) |
| `%LocalAppData%\OpenGameHUB\epic\tokens.dat` | DPAPI-encrypted Epic Games OAuth2 tokens |
| `%LocalAppData%\OpenGameHUB\xbox\` | DPAPI-encrypted Xbox Live / XSTS tokens |
| `%LocalAppData%\OpenGameHUB\library.db` | Unified library, collections, and saved favorites (SQLite) |
| `%LocalAppData%\OpenGameHUB\covers\` | Cached cover artwork (normalized JPEG) |
| `%LocalAppData%\OpenGameHUB\logs\app.log` | Rotating, secret-sanitized diagnostic log |
| `%LocalAppData%\OpenGameHUB\AuthProfile\{session}\` | Ephemeral WebView2 profile for OAuth (deleted on exit + orphan cleanup on startup) |
