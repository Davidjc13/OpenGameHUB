# Testing

OpenGameHUB uses a **100% decoupled black-box Go test suite** under `tests/`. All tests use standard Go `testing` (`package <name>_test`) and run with `CGO_ENABLED=0` — no launchers, no network calls, and no live GUI required.

**Rule 5 (`clean_arch_test.go`)**: There must be **zero** `*_test.go` files inside `internal/`, `cmd/`, or `scripts/`. Every test belongs in `tests/`.

## Run locally

From the repository root:

```powershell
go test -count=1 ./tests/...
```

### Run with coverage across `internal/`

```powershell
$env:CGO_ENABLED = "0"
New-Item -ItemType Directory -Force -Path ./coverage | Out-Null
go test -count=1 -coverpkg=./internal/... -coverprofile=coverage/coverage.out ./tests/...
go tool cover -func=coverage/coverage.out
go tool cover -html=coverage/coverage.out -o ./coverage/coverage.html
```

Open `coverage/coverage.html` in a browser to inspect line-by-line coverage.

### Formatting and static analysis

```powershell
gofmt -l .
go vet ./...
```

To auto-format Go files:

```powershell
gofmt -w .
```

Run `gofmt -l .`, `go vet ./...`, and `go test -count=1 ./tests/...` before pushing — CI executes the exact same checks.

## Test suite layout

```text
tests/
├── architecture/
│   └── clean_arch_test.go          AST enforcement of Clean Architecture & repo hygiene
├── integration/
│   └── library_pipeline_test.go    End-to-end LibraryUseCase + SQLite + covers + providers pipeline
└── unit/
    ├── application/                Library, Collection, CustomGame, Auth, Settings & Update use cases
    ├── auth/                       OAuth URL allowlist policy, response capture, HostRunner adapter
    ├── console/                    Region navigation, category catalog, On-Screen Keyboard
    ├── covers/                     MetadataService (port-injected), SafeImageDownloader, cache
    ├── domain/                     Merger, deduplication, Epic wrapper filter, grouping, sorting, custom games
    ├── i18n/                       en.json / es.json loading, key parity, formatting
    ├── input/                      Gamepad deadzone, repeat timing, hold-X Media Guide state machine
    ├── launcher/                   LaunchSpec execution, process monitor, shortcut/program scanner
    ├── logging/                    Rotating file logger, secret sanitization, LoggerAdapter
    ├── media/                      Media controller, Spotify/CoreAudio state, MediaAdapter
    ├── providers/                  All 9 storefront parsers, EA crypto, Epic/Xbox OAuth, Steam VDF, adapters
    ├── storage/                    SQLite migrations, SyncScannedGames, collections, settings, DPAPI stores
    ├── ui/                         Responsive layout metrics, grid/list sizing, slider, console view helpers
    └── updates/                    Version comparison, SHA-256 verification, GitHub Releases updater adapter
```

## Architecture enforcement (`tests/architecture/clean_arch_test.go`)

`clean_arch_test.go` parses Go AST imports across the repository and fails the build if any Clean Architecture or hygiene rule is violated:

| Test | Enforced Rule |
|------|---------------|
| `TestRule1_DomainPurity` | `internal/domain` imports **only** Go standard library packages |
| `TestRule2_ApplicationPurity` | `internal/application` imports **only** Go stdlib and `internal/domain` |
| `TestRule3_CoversDecoupling` | `internal/covers` must **not** import `internal/providers/*` or `internal/storage` |
| `TestRule4_UIPresentationBoundary` | `internal/ui` must **not** import `internal/storage`, `internal/providers/*`, `internal/covers`, `internal/winapi`, `internal/auth`, `internal/updates`, `internal/media`, `internal/logging`, `internal/library`, or `golang.org/x/sys/*` |
| `TestRule5_ZeroCoupledTestFiles` | Zero `*_test.go` files inside `internal/`, `cmd/`, or `scripts/` |
| `TestRule6_ZeroDotNetArtifacts` | Zero `.cs`, `.csx`, `.csproj`, `.sln`, `.axaml`, or `.resx` files anywhere in the repository |

## Adding tests

1. Add new `*_test.go` files under the matching `tests/unit/<package>/` directory (or `tests/integration/` for multi-package flows).
2. Always use an external black-box package name (e.g. `package application_test`, `package providers_test`) and test exported behavior through ports/interfaces.
3. Keep unit tests deterministic: inject fakes/stubs, `t.TempDir()`, or `httptest.NewServer` instead of touching `%LocalAppData%`, real launchers, or external networks.
4. For real-launcher diagnostics or live library parity diffs, use `cmd/ogh-diag` (`go run ./cmd/ogh-diag -scan` / `-diff`).

## CI pipeline (`.github/workflows/build-installer.yml`)

Every push, pull request, tag, and manual `workflow_dispatch` runs on `windows-2022`:

1. **`ci` job**:
   - `gofmt -l .` (fails if any Go file is unformatted)
   - `go vet ./...`
   - `CGO_ENABLED=0 go test -count=1 -coverpkg=./internal/... -coverprofile=coverage/coverage.out ./tests/...`
   - `go tool cover -func` (`summary.txt`) + `go tool cover -html` (`coverage.html`)
   - On pull requests: posts/updates a sticky PR comment with `summary.txt` and uploads the `coverage-report` artifact
   - Build verification: `.\publish-go.ps1 -AppVersion ci -OutputDir .\publish\win-x64` + `go build ... ./cmd/ogh-diag`
2. **`installer-check` job** (non-tag pushes & PRs, `needs: ci`):
   - Installs Inno Setup 6 via Chocolatey
   - Runs `.\build-installer.ps1 -AppVersion ci -SkipWingetInstall -SkipSign`
   - Verifies non-empty `dist/OpenGameHUB-Setup-ci.exe` and `.sha256`, uploads as CI artifact
3. **`publish` job** (tags `alpha-*`, `beta-*`, `x.y.z` only, `needs: ci`):
   - Publishes Go binaries, optionally Authenticode-signs `OpenGameHUB.exe` & `tools/auth/ogh-auth.exe`, compiles & optionally signs Inno Setup installer, writes `.sha256`, and attaches both files to the GitHub Release
