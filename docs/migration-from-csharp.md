# Updating from the C# build to the Go build

OpenGameHUB `beta-0.2.0` is the first release of the Go rewrite. Users of the
legacy C#/.NET (Avalonia) build move to it through the in-app updater they already
have: no manual download or install.

## How the update works

1. The C# app lists the GitHub releases and picks the highest tag that has an
   `OpenGameHUB-Setup-*.exe` asset. Its `ReleaseVersionComparer` ranks
   `beta-0.2.0` (and `beta-0.2.0-rcN`) above every C# release.
2. It downloads the Go installer and its `.sha256` sidecar and verifies the hash.
3. It writes its update helper (`.vbs` in `beta-0.1.4`+, `.cmd` before) and exits.
4. The helper runs the installer with `/SILENT /CLOSEAPPLICATIONS`. The Go installer
   has the same Inno Setup `AppId`, folder (`%LocalAppData%\Programs\OpenGameHUB`) and
   executable name, so it replaces `OpenGameHUB.exe`. Its `[InstallDelete]` section
   removes the .NET runtime, Avalonia DLLs, `runtimes\`, `Assets\`,
   `tools\legendary.exe` and `OpenGameHUB.exe.WebView2\` (only when the legacy
   `OpenGameHUB.dll` is present).
5. The helper relaunches `OpenGameHUB.exe`, which is now the Go build.
6. On startup the Go app reads the same data in `%LocalAppData%\OpenGameHUB`
   (`library.db`, `settings.json`, `secrets.dat`, `xbox\`, `covers\`), imports the
   Epic tokens from Legendary's `user.json` once, and removes C#-only leftovers
   (`tools\legendary.exe`, `BattleNetProfile\`) through `internal/legacy`.

## Which C# versions update themselves

| Installed version | Update helper | Updates to Go by itself |
|---|---|---|
| `beta-0.1.6` | `.vbs`, quotes written with `Chr(34)` | Yes |
| `beta-0.1.5`, `beta-0.1.4` | `.vbs` with `""path""`, a VBScript syntax error | **No**: the installer never starts. Install `beta-0.2.0` manually once |
| `beta-0.1.3` and earlier | `.cmd` | Yes |

## Compatibility guarantees and tests

- `internal/updates.CompareVersions` follows the C# `ReleaseVersionComparer`
  exactly (`tests/unit/updates/version_parity_test.go`).
- `tests/integration/csharp_migration_test.go` rebuilds the files `beta-0.1.6`
  writes (SQLite schema and timestamps, settings, DPAPI secrets, Xbox tokens) and
  checks the Go build reads them.
- `.github/workflows/migration-e2e.yml` installs `beta-0.1.6` and `beta-0.1.3` on a
  Windows runner, runs their exact update helper against the Go installer built
  from the commit, and checks the install folder, the relaunch, user data and the
  leftover cleanup.

## Release candidates

Test releases use `beta-0.2.0-rcN`. Both updaters rank them below `beta-0.2.0` and
above every C# release. Suffixes compare as text, so stop at `rc9` (`rc10` sorts
below `rc9`). Release candidates are public prereleases: every C# user on
`beta-0.1.6` or `beta-0.1.3`- is offered them, so test each one right away and
delete it once `beta-0.2.0` is out.

## Rolling back

The Go build keeps the C# data format, so reinstalling a C# release (for example
`beta-0.1.6`) by hand reads the same library and settings again.
