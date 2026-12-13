# Performance and resource profiling

OpenGameHUB is engineered to stay lightweight while running alongside PC games. RAM and CPU are controlled around **Go GC bounds**, **SQLite page cache limits**, **Gio font & texture caching**, **cover decode concurrency**, **adaptive gamepad polling**, and **post-sync working-set trimming** (see [metadata-and-covers.md](metadata-and-covers.md)).

**Judge real-world footprint using Working Set, Private Bytes, and Go Heap together** in a normal idle session — note that Windows Direct3D 11 GPU driver reservations appear in Private Bytes even when Go heap and Working Set are in the low single-digit megabytes.

## Built-in low-memory profile

| Subsystem | Configuration | File |
|-----------|---------------|------|
| Go GC | `debug.SetGCPercent(25)` + `debug.SetMemoryLimit(32 << 20)` (32 MiB) | `cmd/opengamehub/main.go` |
| SQLite (`modernc.org/sqlite`) | Single connection (`SetMaxOpenConns(1)`), `PRAGMA cache_size = -2000` (~2 MiB), `PRAGMA temp_store = FILE`, `PRAGMA shrink_memory` | `internal/storage/database.go` |
| Gio fonts | `text.NewShaper(text.NoSystemFonts(), text.WithCollection(gofont.Collection()))` — avoids loading multi-MB Windows system fonts | `internal/ui/app.go` |
| Cover decoding | Max **2** concurrent decoders (`decodeSem`), cached `paint.ImageOp`, LRU pruning (`pruneCoverOpsLocked`), 600×900 JPEG normalization | `internal/ui/cover_loader.go`, `internal/covers/downloader.go` |
| XInput gamepad | Foreground-only adaptive polling: **33 ms** interactive / **400 ms** idle | `internal/input/gamepad.go` |
| OAuth WebView2 | Isolated ephemeral child process (`tools/auth/ogh-auth.exe`) — **0 MB resident** after sign-in | `cmd/ogh-auth/`, `internal/auth/` |

### Measured baseline (real 530+ game library)

| Scenario | Working Set | Go Heap Alloc | Goroutines | Notes |
|----------|-------------|---------------|------------|-------|
| Headless 9-provider full scan (`cmd/ogh-diag -scan`) | ~5.5 MB | ~1.2 MB | — | ~5.7 s total across all 9 storefronts |
| Desktop UI idle (`-bench-seconds 5`) | ~3.3–5.6 MB | ~11.5–12.5 MB | 6–7 | Single ~18.7 MB `OpenGameHUB.exe` |
| Console Mode (`-console -bench-seconds 5`) | ~3.2–4.2 MB | ~10.2–12.5 MB | 7–8 | 6–8 carousel covers resident |

Compare **before and after changes on the same machine** rather than treating numbers from a different library as fixed contracts.

## Built-in CLI benchmarks & Go `pprof`

`cmd/opengamehub` includes built-in benchmark and heap-profile flags:

```powershell
# Desktop mode 5-second idle benchmark + Go heap profile
go run ./cmd/opengamehub -bench-seconds 5 -memprofile heap.prof

# Desktop -> Console Mode -> Desktop round-trip benchmark
go run ./cmd/opengamehub -bench-seconds 5 -bench-console-toggle -memprofile heap-toggle.prof

# Direct Console Mode benchmark
go run ./cmd/opengamehub -console -bench-seconds 5
```

On exit, the app runs `ReleasePostSyncMemory()` and prints a single machine-readable line:

```text
BENCH_RESULT games=532 loaded_covers=8 private_mb=... working_set_mb=4.2 go_heap_mb=12.5 gc=... goroutines=7
```

Inspect a captured heap profile with Go's standard `pprof`:

```powershell
go tool pprof -top heap.prof
go tool pprof -http=:8080 heap.prof
```

## Developer overlay (`OPENGAMEHUB_DEV=1`)

Activate the live metrics overlay (updated every 2 seconds via `winapi.CaptureMemorySnapshot` -> `GetProcessMemoryInfo` + `runtime.ReadMemStats`):

```powershell
$env:OPENGAMEHUB_DEV = "1"
go run ./cmd/opengamehub
```

The overlay is also enabled automatically whenever `-bench-seconds > 0`. It displays Working Set, Private Bytes, Go Heap Alloc, GC count, goroutines, and loaded cover count.

## Headless scan & parity CLI (`cmd/ogh-diag`)

Measure 9-provider library scanning, cover enrichment, and memory without launching the Gio UI:

```powershell
# Cached SQLite read baseline
go run ./cmd/ogh-diag

# Full 9-provider native Go scan
go run ./cmd/ogh-diag -scan

# Shadow-scan into a temporary DB and compare exact ID parity against a reference library.db
go run ./cmd/ogh-diag -diff "$env:LOCALAPPDATA\OpenGameHUB\library.db"

# Scan and download up to 20 missing covers (-1 for all)
go run ./cmd/ogh-diag -scan -enrich-covers 20
```

Example output shape:

```text
Mode: FULL SCAN (all 9 providers, 100% native Go)
Total: 532 (28 installed, 504 cloud) in 5.66s
Covers: 531 cached on disk, 531 with cover or catalog URL
Working set:   5.1 MB -> 5.7 MB
Private bytes: 4.2 MB -> 6.8 MB
Go heap alloc: 0.6 MB -> 1.2 MB (GCs=18, goroutines=4)
```

## Measuring with VMMap & verifying WebView2 cleanup

Use [VMMap](https://learn.microsoft.com/en-us/sysinternals/downloads/vmmap) on `OpenGameHUB.exe` while idle to separate Go heap, mapped files, image pages, and Direct3D 11 GPU driver private allocations.

For interactive OAuth sign-in (`tools/auth/ogh-auth.exe` + `msedgewebview2.exe`):

1. Note `msedgewebview2.exe` process count in Task Manager -> Details **before** clicking Sign in.
2. Complete or cancel sign-in in the ephemeral auth window.
3. Confirm `ogh-auth.exe` and its child `msedgewebview2.exe` processes exit completely and `%LocalAppData%\OpenGameHUB\AuthProfile\{session}` is deleted.

## Post-sync memory release

At the end of every library refresh (`LibraryUseCase.ReleasePostSyncMemory` in `internal/application/library_usecase.go`):

1. Closes idle HTTP/TLS connections across all `IdleConnectionCloser` ports (Epic, Xbox, Steam Store, `http.DefaultTransport`, `MetadataService`).
2. Calls `GameRepository.ReleaseUnusedMemory()` (`PRAGMA shrink_memory;`).
3. Runs `runtime.GC()` + `debug.FreeOSMemory()` to return unused Go spans to Windows.
4. Calls `MemoryMonitor.TrimWorkingSet()` (`SetProcessWorkingSetSize(hProc, -1, -1)`).

Opt-out environment variables for diagnostics:

```powershell
$env:OPENGAMEHUB_NO_POST_SYNC_IDLE = "1"   # skip GC, FreeOSMemory, and working-set trim
$env:OPENGAMEHUB_NO_POST_SYNC_TRIM = "1"   # run GC + FreeOSMemory only; skip SetProcessWorkingSetSize
```

## Diagnostic logs

Rotating, secret-sanitized diagnostic logs are written to `%LocalAppData%\OpenGameHUB\logs\app.log` (`internal/logging/log.go`). They record startup, refresh timings, provider warnings, update downloads, and crash panics without leaking API keys or OAuth tokens.

## Related code

| File | Role |
|------|------|
| `cmd/opengamehub/main.go` | GC tuning (`SetGCPercent`, `SetMemoryLimit`), `-bench-*`, `-memprofile` |
| `cmd/ogh-diag/main.go` | Headless 9-provider scan, memory & `-diff` parity benchmark CLI |
| `internal/application/library_usecase.go` | `RefreshLibrary` and `ReleasePostSyncMemory` |
| `internal/winapi/memory_windows.go` | `CaptureMemorySnapshot` (`GetProcessMemoryInfo`) and `TrimWorkingSet` |
| `internal/storage/database.go` | SQLite single-connection pool, 2 MiB cache cap, `PRAGMA shrink_memory` |
| `internal/ui/app.go` | `text.NoSystemFonts()`, 2-second dev metrics ticker, benchmark harness |
| `internal/ui/cover_loader.go` | 2-decoder semaphore (`decodeSem`) and page-scoped `paint.ImageOp` pruning |
| `internal/input/gamepad.go` | Foreground-only 33 ms / 400 ms adaptive XInput polling |
