# Developer mode, diagnostics, and benchmarking

OpenGameHUB includes a built-in Developer Mode, live memory overlay, CLI benchmark flags, a standalone diagnostic CLI (`cmd/ogh-diag`), and rotating secret-sanitized logging — all implemented natively in pure Go.

---

## Enabling Developer Mode (`OPENGAMEHUB_DEV=1`)

Developer UI features are hidden from normal end users by default. Set `OPENGAMEHUB_DEV=1` before launching `OpenGameHUB.exe` or `go run ./cmd/opengamehub`:

```powershell
$env:OPENGAMEHUB_DEV = "1"
go run ./cmd/opengamehub
```

When `OPENGAMEHUB_DEV=1` is set (`cmd/opengamehub/main.go` → `ui.RunOptions{ShowMetrics: true}`):

1. **Live dev metrics overlay** appears in the bottom-right corner of **both Desktop Mode and Console Mode**, refreshing every 2 seconds via `MemoryMonitor.CaptureSnapshot()` (`internal/winapi/memory_windows.go`):
   - Windows Process Private Bytes & Working Set (MB)
   - Go Heap Alloc (MB), GC cycle count, and active goroutine count
   - Number of currently loaded cover textures in UI memory (`len(a.imageOps)`)
2. **Developer section in Settings** (`internal/ui/settings_view.go`) unlocks two testing tools:
   - **Reset onboarding prompts** (`btnDevResetConn` → `SettingsUseCase.ResetOnboardingPrompts()`): clears `DismissSteamApiKeyPrompt`, `DismissEaLibraryPrompt`, and `DismissLegendaryPrompt` so first-run onboarding flows can be re-tested without wiping credentials or the database.
   - **Clear local library database** (`btnDevClearDB` → `LibraryUseCase.ClearDatabase()`): wipes all rows in `library.db` (`ClearAllGames`) and clears in-memory UI cover textures so the next library refresh tests scanning from a clean slate (without deleting `settings.json`, DPAPI secrets, or OAuth tokens).

---

## CLI flags on `OpenGameHUB.exe` (`cmd/opengamehub/main.go`)

| Flag | Default | Purpose |
|------|---------|---------|
| `-db <path>` | `%LocalAppData%\OpenGameHUB\library.db` | Open a custom or test SQLite library database |
| `-console` | `false` | Launch directly into fullscreen Console Mode |
| `-bench-seconds <N>` | `0` | Automated memory benchmark: disables startup scan & update check, enables the metrics overlay, runs for `N` seconds, executes `releasePostSyncMemory()`, prints a `BENCH_RESULT` line to stdout, and exits cleanly |
| `-bench-console-toggle` | `false` | When combined with `-bench-seconds > 0`, automatically transitions Desktop → Console Mode (after 1.5 s) → Desktop (after 2.0 s) → settle (1.5 s) to verify zero memory retention across mode switches |
| `-memprofile <path>` | `""` | Writes a Go `runtime/pprof` heap profile to `<path>` right before benchmark exit |

Example benchmark run with heap profile:

```powershell
go run ./cmd/opengamehub -bench-seconds 6 -bench-console-toggle -memprofile heap.prof
go tool pprof -top heap.prof
```

Output format:

```text
BENCH_RESULT games=412 loaded_covers=18 private_mb=24.3 working_set_mb=31.8 go_heap_mb=6.2 gc=14 goroutines=11
```

### Environment variables for development & diagnostics

| Variable | Effect |
|----------|--------|
| `OPENGAMEHUB_DEV=1` | Enables the live metrics overlay and Settings Developer tools |
| `OPENGAMEHUB_AUTH_HOST_PATH=<path>` | Overrides executable discovery for `ogh-auth.exe` (`internal/auth/client.go`) |
| `OPENGAMEHUB_NO_POST_SYNC_IDLE=1` | Skips post-sync `runtime.GC()` + `debug.FreeOSMemory()` + working-set trim (`LibraryUseCase.ReleasePostSyncMemory`) for raw allocation profiling |
| `OPENGAMEHUB_NO_POST_SYNC_TRIM=1` | Runs Go GC / `FreeOSMemory` but skips Win32 `EmptyWorkingSet` trimming |

---

## Diagnostic CLI: `cmd/ogh-diag`

`cmd/ogh-diag/main.go` is a headless pure-Go CLI that wires the exact same `providers.NewDefaultRegistry()`, `covers.MetadataService`, and `application.LibraryUseCase` as the GUI without opening a window.

| Flag | Purpose |
|------|---------|
| `-db <path>` | Target `library.db` path (defaults to `%LocalAppData%\OpenGameHUB\library.db`) |
| `-scan` | Run a full refresh scan across all 9 providers and print per-platform totals, installed counts, cover coverage, duration, and memory deltas |
| `-diff <ref.db>` | Shadow-scan all 9 providers into a temporary SQLite DB and print an exact ID parity report (`matched %`, `[-Ref]`, `[+Scan]`) against `<ref.db>` |
| `-enrich-covers <N>` | After load/scan, download up to `N` missing covers (`-1` for all missing covers) |

Examples:

```powershell
# Inspect cached library.db stats and memory footprint
go run ./cmd/ogh-diag

# Run a full 9-platform native Go scan
go run ./cmd/ogh-diag -scan

# Shadow-scan and compare parity against a reference database
go run ./cmd/ogh-diag -diff C:\path\to\reference-library.db

# Download up to 20 missing covers headlessly
go run ./cmd/ogh-diag -enrich-covers 20
```

---

## Rotating sanitized logs (`internal/logging/log.go`)

- **Path**: `%LocalAppData%\OpenGameHUB\logs\app.log`
- **Rotation**: Automatically rotates to `app.log.1` once `app.log` reaches **2 MiB** (`maxLogBytes = 2 << 20`).
- **Automatic secret redaction (`logging.Sanitize`)**: Every line is sanitized before hitting disk, redacting `access_token`, `refresh_token`, `id_token`, `code`, `code_verifier`, `api_key`, `apikey`, `key`, `client_secret`, `password`, `token`, `Bearer ...`, and `XBL3.0 ...`.
- **Crash recovery**: `recoverAndReportCrash` in `cmd/opengamehub/main.go` catches unhandled panics, writes a `[FATAL]` stack trace to `app.log`, and displays a native Win32 error dialog pointing to the log path (suppressed during `-bench-seconds`).
- **Quick access**: Settings includes an **Open Logs Folder** button (`Launcher.OpenLogsFolder()`), available in both normal and developer modes.

---

## Related documents

- [performance-profiling.md](performance-profiling.md) — memory budgets, pprof workflows, and GC tuning
- [storage-and-settings.md](storage-and-settings.md) — `%LocalAppData%\OpenGameHUB\` layout
- [testing.md](testing.md) — unit, architecture, and headless Gio UI tests
