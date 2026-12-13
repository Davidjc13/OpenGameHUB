# EA Desktop and Origin

## Why no public API

EA does not expose a third-party REST API for a user's owned PC library. Practical sources on Windows are:

1. **Encrypted local `IS` cache** — EA Desktop writes `InstallInfo` (`IS`) to `%ProgramData%\EA Desktop\...`, encrypted with a hardware-derived AES-256-CBC key
2. **EA Desktop logs** — EA Desktop logs `IS update: set installInfo ...` snapshots when syncing
3. **Registry + `__Installer\installerdata.xml`** — locally installed games

OpenGameHUB implements **all three layers natively in pure Go (`CGO_ENABLED=0`)** with **zero GameFinder, zero WMI, and zero subprocesses**. There is no EA account login inside OpenGameHUB — the user simply stays signed in to EA Desktop on the same PC.

---

## Components

| File | Role |
|------|------|
| `internal/providers/ea/ea.go` | `ScanInstalled` (registry + XML), `ScanCloudGames`, `ParseInstallInfoJSON`, `ReadCatalogFromLogs`, `ParseLogContent`, slug/DLC filtering, and EA executable discovery |
| `internal/providers/ea/crypto.go` | Pure-Go AES-256-CBC decryption (`DecryptInstallInfoBytes`, `DecryptInstallInfoFileNative`), SHA-1 + SHA3-256 key derivation (`DeriveInstallInfoKey`), PKCS#7 unpadding |
| `internal/providers/ea/hwinfo_windows.go` | Pure-Go Windows hardware fingerprint collector (`CollectHardwareCandidates`, SMBIOS `RSMB` parser, `GetVolumeInformationW`, `cfgmgr32.dll` display PNPDeviceIDs, CPU registry) |
| `internal/providers/ea/cpuid_amd64.s` | Plan 9 x86-64 assembly (`cpuidLeaf1`) executing `CPUID` leaf 1 for `ProcessorID` without WMI |
| `internal/providers/ea/adapter.go` | Clean Architecture adapters implementing `application.InstalledScanner` and `application.CloudLibraryProvider` |

---

## Installed games (`ea.InstalledScanner` / `ea.ScanInstalled`)

### Data sources

| Source | Path / Registry key | What it provides |
|--------|---------------------|------------------|
| Windows Registry (64-bit & 32-bit views) | `HKLM\SOFTWARE\EA Games\*`, `HKLM\SOFTWARE\Origin Games\*`, `HKLM\SOFTWARE\Electronic Arts\*` | `Install Dir` / `InstallDir`, `DisplayName` |
| Installer XML | `{installDir}\__Installer\installerdata.xml` | Localized title (`en_US` preferred) via `gameTitles>gameTitle` and first `contentIDs>contentID` |

### Stable IDs and launch specs

- **Stable ID**: `ea:path:{sha256(normalizedInstallPath)[:16]}`
- **PlatformGameId**: `contentID` from `installerdata.xml` (when present)
- **LaunchSpec**:
  1. `protocol`: `origin2://game/launch?offerIds={contentID}` (when `contentID` is present)
  2. `executable`: best non-utility game `.exe` via `domain.FindBestGameExecutable(installDir)`

---

## Cloud library (`ea.CloudProvider` / `ea.ScanCloudGames`)

`ea.CloudProvider.IsAvailable` returns `true` whenever `FindEaDesktopExecutable()` finds EA Desktop or Origin:

1. `C:\Program Files\Electronic Arts\EA Desktop\EA Desktop\EADesktop.exe`
2. `C:\Program Files\Electronic Arts\EA Desktop\EADesktop.exe`
3. `C:\Program Files (x86)\Origin\Origin.exe`
4. `HKLM\SOFTWARE\WOW6432Node\Origin` → `ClientPath`

### Encrypted `IS` file location

```text
%ProgramData%\EA Desktop\530c11479fe252fc5aabc24935b9776d4900eb3ba58fdc271e0d6229413ad40e\IS
```

### Pure-Go hardware fingerprinting (zero WMI)

`CollectHardwareCandidates()` in `hwinfo_windows.go` gathers the exact 9 hardware fields EA Desktop uses, directly via Win32 syscalls and x86-64 assembly:

| Field | Pure-Go Win32 / CPU source |
|-------|----------------------------|
| `BaseBoardManufacturer`, `BaseBoardSerialNumber` | `kernel32.dll!GetSystemFirmwareTable('RSMB')` → SMBIOS Type 2 (fallback `HKLM\HARDWARE\DESCRIPTION\System\BIOS`) |
| `BIOSManufacturer`, `BIOSSerialNumber` | `GetSystemFirmwareTable('RSMB')` → SMBIOS Type 0 (BIOS Vendor) & Type 1 offset 7 (System Serial) |
| `VolumeSerialNumber` | `kernel32.dll!GetVolumeInformationW("C:\")` formatted as uppercase hex (`%X`) |
| `VideoControllerDeviceID` | `cfgmgr32.dll!CM_Get_Device_ID_ListW` for Display class GUID `{4d36e968-e325-11ce-bfc1-08002be10318}` |
| `ProcessorManufacturer`, `ProcessorName` | `HKLM\HARDWARE\DESCRIPTION\System\CentralProcessor\0` (`VendorIdentifier`, `ProcessorNameString`) |
| `ProcessorID` | `cpuidLeaf1()` in `cpuid_amd64.s` (`CPUID` leaf `EAX=1`, formatted as `%08X%08X` of `EDX`, `EAX`) |

Because systems with integrated + discrete GPUs have multiple display controllers, `CollectHardwareCandidates` produces one candidate per detected GPU `PNPDeviceID` (plus whitespace-trimmed SMBIOS variants).

### Pure-Go key derivation & AES-256-CBC decryption (`crypto.go`)

1. Format the 9 fields joined with trailing semicolons (`HardwareInfo.FormatHardwareString()`), converted to ASCII (`non-ASCII -> '?'`).
2. Compute `hwSHA1 = SHA-1(ascii(hardwareString))` as lowercase hex.
3. Derive the 32-byte AES key with standard-library `crypto/sha3`:
   ```text
   key = SHA3-256("allUsersGenericIdIS" + hex(hwSHA1))
   ```
4. Skip the 64-byte header prefix (`InstallInfoHeaderSkipBytes = 64`), decrypt the remaining bytes with **AES-256-CBC** using the precomputed 16-byte IV (`InstallInfoIV()`), and strip PKCS#7 padding.
5. Accept the first candidate whose plaintext contains `"installInfos"`.

### Filtering decrypted entries (`ParseInstallInfoJSON`)

Only entries satisfying all conditions are emitted:

- `installedStatus` equals `"NotInstalled"` (case-insensitive)
- Non-empty `softwareId`
- Valid kebab-case `baseSlug` (`^[a-z0-9]+(-[a-z0-9]+)*$`, length ≥ 2)
- Not a DLC/addon/trial/currency slug (filters `-dlc`, `-addon`, `-pack`, `-bundle`, `-soundtrack`, `-ost`, `-bonus`, `-pre-order`, `-preorder`, `-upgrade`, `-expansion`, `-season-pass`, `-starter`, `-kit`, `-stuff-pack`, `-game-pack`, `-currency`, `-points`, `-coins`, `-credits`, `-trial`, `-demo`, `-beta`, `-pts`, `-test`)

Titles are formatted from the slug via `SlugToTitle` (e.g. `star-wars-jedi-survivor` → `Star Wars Jedi Survivor`).

### Log fallback (`ReadCatalogFromLogs` / `ParseLogContent`)

If `IS` is missing or decryption fails across all hardware candidates, OpenGameHUB falls back to EA Desktop logs:

```text
%LocalAppData%\Electronic Arts\EA Desktop\Logs\{EADesktop.log, EADesktop.bak, EADesktopVerbose.log, EADesktopVerbose.bak}
%LocalAppData%\EADesktop\Logs\{...}
```

It matches timestamped lines:

```text
[{RFC3339}] ... IS update: set installInfo for softwareId=[...] baseSlug=[...] installedStatus=[...]
```

Keeping only the newest timestamp per `baseSlug`, it emits `NotInstalled` non-DLC entries.

### Cloud game IDs & install spec

- **Stable ID**: `ea:catalog:{softwareId}@{baseSlug}`
- **PlatformGameId**: `{softwareId}`
- **LaunchSpec**: `protocol` → `link2ea://openlibrary?slug={baseSlug}&platform=EA`
- **Deduplication**: Skips cloud entries whose `softwareId` or normalized title already matches an installed EA game. EA holds deduplication priority **88** (above Epic's **60**).

---

## Limitations

- **Windows only** — depends on Windows Registry, SMBIOS firmware tables, `cfgmgr32.dll`, and EA protocols.
- **No playtime API** — playtime is tracked only locally by OpenGameHUB's session process monitor when launched from OpenGameHUB.
- **Hardware-bound cache** — major hardware changes or VM migrations require opening EA Desktop once to refresh the `IS` file; log fallback covers intermediate scans.
- **Official launcher required** — EA Desktop handles actual downloads and updates.

---

## Related documents

- [platform-integrations.md](platform-integrations.md) — cross-platform summary
- [cloud-providers.md](cloud-providers.md) — `application.CloudLibraryProvider` architecture
- [windows-specific.md](windows-specific.md) — Win32 APIs used across the Go codebase
