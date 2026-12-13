# OpenGameHUB beta-0.2.0

OpenGameHUB has been rewritten in Go. The app is the same, with your library,
favorites, collections, covers, settings and connected accounts, but it now uses
a few MB of memory instead of a few hundred.

## Updating from an earlier version

- **beta-0.1.6, or beta-0.1.3 and earlier:** use *Update* in the app as usual.
  It installs this version and reopens OpenGameHUB.
- **beta-0.1.4 or beta-0.1.5:** the updater in these two versions has a bug and
  cannot install updates. Download `OpenGameHUB-Setup-beta-0.2.0.exe` below and run
  it once. Your data is kept.

## What changes

- 100% Go: no .NET runtime, no Avalonia, no `legendary.exe`. The update removes
  them from the install folder.
- Epic Games sign-in is native; your Legendary sign-in is imported automatically.
- Sign-in windows run in a separate, short-lived process.
- The updater checks the installer's size, download host, SHA-256 and, when
  present, its Authenticode signature.

## Known limitations

- Releases are not code-signed yet, so Windows SmartScreen may warn on a manual install.
