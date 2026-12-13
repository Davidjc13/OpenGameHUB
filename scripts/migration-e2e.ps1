<#
.SYNOPSIS
  End-to-end test of the in-app update from a legacy C# release to the Go build.

.DESCRIPTION
  1. Installs a published C# release (for example beta-0.1.6) silently.
  2. Starts it briefly so it creates its own data, then seeds known user data
     (a game, a favorite, a collection, settings) plus C#-only leftovers.
  3. Runs the exact update helper that C# release writes (.vbs for 0.1.4+, .cmd
     before) against the freshly built Go installer, like a click on "Update".
  4. Checks that the install folder now holds the Go build only, that the Go app
     was relaunched and started, that user data survived and that the C#-only
     leftovers were removed.

  Windows only. Needs: gh (authenticated through GH_TOKEN), python, go.
#>
param(
    [Parameter(Mandatory = $true)]
    [string]$LegacyTag,

    [Parameter(Mandatory = $true)]
    [string]$GoInstaller,

    [Parameter(Mandatory = $true)]
    [string]$ExpectedVersion,

    [string]$Repository = "Davidjc13/OpenGameHUB",
    [string]$WorkDir = (Join-Path $env:RUNNER_TEMP "migration-e2e")
)

$ErrorActionPreference = "Stop"
Set-StrictMode -Version Latest

$appDir = Join-Path $env:LOCALAPPDATA "Programs\OpenGameHUB"
$appExe = Join-Path $appDir "OpenGameHUB.exe"
$dataDir = Join-Path $env:LOCALAPPDATA "OpenGameHUB"
$uninstallKey = "HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\{A7B3C4D5-E6F7-4890-ABCD-EF1234567890}_is1"

function Step([string]$message) {
    Write-Host ""
    Write-Host "==> $message" -ForegroundColor Cyan
}

function Fail([string]$message) {
    Write-Host "FAIL: $message" -ForegroundColor Red
    throw $message
}

function Stop-App {
    Get-Process -Name "OpenGameHUB" -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue
    Start-Sleep -Seconds 2
}

function Wait-Until([scriptblock]$condition, [int]$timeoutSeconds, [string]$what) {
    $deadline = (Get-Date).AddSeconds($timeoutSeconds)
    while ((Get-Date) -lt $deadline) {
        if (& $condition) { return }
        Start-Sleep -Seconds 2
    }
    Fail "timed out after $timeoutSeconds s waiting for: $what"
}

$GoInstaller = (Resolve-Path -LiteralPath $GoInstaller).Path
New-Item -ItemType Directory -Force -Path $WorkDir | Out-Null

# --- 1. Install the legacy C# release ---------------------------------------
Step "Downloading $LegacyTag"
$legacyDir = Join-Path $WorkDir $LegacyTag
New-Item -ItemType Directory -Force -Path $legacyDir | Out-Null
gh release download $LegacyTag --repo $Repository --pattern "OpenGameHUB-Setup-*.exe*" --dir $legacyDir --clobber
if ($LASTEXITCODE -ne 0) { Fail "could not download $LegacyTag" }
$legacySetup = Get-ChildItem -LiteralPath $legacyDir -Filter "OpenGameHUB-Setup-*.exe" | Select-Object -First 1
$legacySum = (Get-Content -LiteralPath "$($legacySetup.FullName).sha256" -Raw).Trim().Split()[0]
if ((Get-FileHash -LiteralPath $legacySetup.FullName -Algorithm SHA256).Hash -ne $legacySum.ToUpperInvariant()) {
    Fail "checksum mismatch for $($legacySetup.Name)"
}

Step "Installing $LegacyTag silently"
$p = Start-Process -FilePath $legacySetup.FullName -ArgumentList "/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART" -Wait -PassThru
if ($p.ExitCode -ne 0) { Fail "legacy installer exit code $($p.ExitCode)" }
if (-not (Test-Path -LiteralPath (Join-Path $appDir "OpenGameHUB.dll"))) {
    Fail "the legacy C# build was not installed in $appDir"
}
$legacyDllCount = @(Get-ChildItem -LiteralPath $appDir -Filter "*.dll").Count
Write-Host "Legacy install has $legacyDllCount DLLs"

# --- 2. Let C# create its data, then seed known user data -------------------
Step "Starting the C# app once so it creates its data"
$csharp = Start-Process -FilePath $appExe -WorkingDirectory $appDir -PassThru
Start-Sleep -Seconds 25
Stop-App
if (Test-Path -LiteralPath (Join-Path $dataDir "library.db")) {
    Write-Host "C# created library.db"
} else {
    Write-Host "C# did not create library.db on this runner; seeding it with the C# schema" -ForegroundColor Yellow
}

Step "Seeding user data and C#-only leftovers"
$seedScript = Join-Path $WorkDir "seed.py"
@'
import json, os, sqlite3, sys
data = sys.argv[1]
os.makedirs(data, exist_ok=True)
db = sqlite3.connect(os.path.join(data, "library.db"))
db.executescript("""
CREATE TABLE IF NOT EXISTS games (
    id TEXT PRIMARY KEY, platform INTEGER NOT NULL, platform_game_id TEXT NOT NULL, title TEXT NOT NULL,
    is_installed INTEGER NOT NULL, install_path TEXT, cover_path TEXT, playtime_minutes INTEGER NOT NULL DEFAULT 0,
    last_played TEXT, is_favorite INTEGER NOT NULL DEFAULT 0, launch_kind TEXT NOT NULL, launch_value TEXT NOT NULL,
    updated_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS collections (id TEXT PRIMARY KEY, name TEXT NOT NULL, sort_order INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL, updated_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS collection_games (collection_id TEXT NOT NULL REFERENCES collections(id) ON DELETE CASCADE,
    game_id TEXT NOT NULL, added_at TEXT NOT NULL, PRIMARY KEY (collection_id, game_id));
CREATE TABLE IF NOT EXISTS saved_favorites (game_id TEXT PRIMARY KEY);
""")
cols = [r[1] for r in db.execute("PRAGMA table_info(games)")]
if "custom_cover" not in cols:
    db.execute("ALTER TABLE games ADD COLUMN custom_cover INTEGER NOT NULL DEFAULT 0")
now = "2026-10-18T16:41:03.1234567Z"
db.execute("INSERT OR REPLACE INTO games (id, platform, platform_game_id, title, is_installed, install_path, cover_path,"
           " custom_cover, playtime_minutes, last_played, is_favorite, launch_kind, launch_value, updated_at)"
           " VALUES ('custom:e2e-marker', 10, 'e2e-marker', 'Migration Marker', 1, 'C:\\\\Games\\\\Marker', NULL, 0,"
           " 42, ?, 1, 'executable', 'C:\\\\Games\\\\Marker\\\\marker.exe', ?)", (now, now))
db.execute("INSERT OR IGNORE INTO saved_favorites (game_id) VALUES ('custom:e2e-marker')")
db.execute("INSERT OR REPLACE INTO collections (id, name, sort_order, created_at, updated_at)"
           " VALUES ('e2e00000000000000000000000000001', 'E2E Collection', 0, ?, ?)", (now, now))
db.execute("INSERT OR REPLACE INTO collection_games (collection_id, game_id, added_at)"
           " VALUES ('e2e00000000000000000000000000001', 'custom:e2e-marker', ?)", (now,))
db.commit()
db.close()

path = os.path.join(data, "settings.json")
settings = {}
if os.path.exists(path):
    with open(path, encoding="utf-8-sig") as f:
        settings = json.load(f)
settings.update({"Language": "es", "ThemeMode": 2, "GridCardSize": 260.5, "RefreshLibraryOnStartup": False})
with open(path, "w", encoding="utf-8") as f:
    json.dump(settings, f, indent=2)

os.makedirs(os.path.join(data, "tools"), exist_ok=True)
open(os.path.join(data, "tools", "legendary.exe"), "wb").write(b"legacy")
os.makedirs(os.path.join(data, "BattleNetProfile", "EBWebView"), exist_ok=True)
open(os.path.join(data, "BattleNetProfile", "EBWebView", "Cookies"), "wb").write(b"legacy")
'@ | Set-Content -LiteralPath $seedScript -Encoding utf8
python $seedScript $dataDir
if ($LASTEXITCODE -ne 0) { Fail "seeding user data failed" }

# --- 3. Run the exact update helper that C# release writes -------------------
Step "Running the $LegacyTag update helper against the Go installer"
$updatesDir = Join-Path $env:TEMP "OpenGameHUB\updates"
New-Item -ItemType Directory -Force -Path $updatesDir | Out-Null
$installerCopy = Join-Path $updatesDir (Split-Path -Leaf $GoInstaller)
Copy-Item -LiteralPath $GoInstaller -Destination $installerCopy -Force

$legacyHelperIsVbs = $true
if ($LegacyTag -match '^(alpha-|beta-0\.1\.[0-3]$)') { $legacyHelperIsVbs = $false }

if ($legacyHelperIsVbs) {
    # Services/Updates/AppUpdateService.cs BuildUpdateHelperScript (beta-0.1.6).
    $vbsInstaller = $installerCopy.Replace('"', '""')
    $vbsExe = $appExe.Replace('"', '""')
    $vbsDir = $appDir.Replace('"', '""')
    $helper = Join-Path $updatesDir "apply-update-e2e.vbs"
    @"
Set shell = CreateObject("WScript.Shell")
q = Chr(34)
shell.Run q & "$vbsInstaller" & q & " /SILENT /CLOSEAPPLICATIONS", 0, True
Set fso = CreateObject("Scripting.FileSystemObject")
If fso.FileExists("$vbsExe") Then
  shell.CurrentDirectory = "$vbsDir"
  shell.Run q & "$vbsExe" & q, 1, False
End If
"@ | Set-Content -LiteralPath $helper -Encoding ascii
    Start-Process -FilePath "wscript.exe" -ArgumentList "//B", "//Nologo", "`"$helper`"" | Out-Null
} else {
    # Services/Updates/AppUpdateService.cs BuildUpdateHelperBatch (beta-0.1.3).
    $helper = Join-Path $updatesDir "apply-update-e2e.cmd"
    @"
@echo off
"$installerCopy" /SILENT /CLOSEAPPLICATIONS
if exist "$appExe" start "" /D "$appDir" "$appExe"
"@ | Set-Content -LiteralPath $helper -Encoding ascii
    Start-Process -FilePath "cmd.exe" -ArgumentList "/c start `"`" /MIN `"$helper`"" | Out-Null
}

$logPath = Join-Path $dataDir "logs\app.log"
Wait-Until {
    (Test-Path -LiteralPath $logPath) -and
    (Select-String -LiteralPath $logPath -SimpleMatch "OpenGameHUB starting (version=$ExpectedVersion)" -Quiet)
} 300 "the relaunched Go app to start (log line with version=$ExpectedVersion)"
Write-Host "The update helper relaunched the Go app"
Start-Sleep -Seconds 10
Stop-App

# --- 4. Verify ------------------------------------------------------------------
Step "Verifying the install folder"
$dlls = @(Get-ChildItem -LiteralPath $appDir -Filter "*.dll" -ErrorAction SilentlyContinue)
if ($dlls.Count -gt 0) { Fail "legacy DLLs left in ${appDir}: $($dlls.Name -join ', ')" }
foreach ($gone in @("runtimes", "Assets", "tools\legendary.exe", "createdump.exe")) {
    if (Test-Path -LiteralPath (Join-Path $appDir $gone)) { Fail "legacy item left in install folder: $gone" }
}
if (-not (Test-Path -LiteralPath (Join-Path $appDir "tools\auth\ogh-auth.exe"))) { Fail "ogh-auth.exe is missing" }
$buildInfo = go version -m $appExe 2>&1 | Out-String
if ($buildInfo -notmatch "github.com/Davidjc13/OpenGameHUB") { Fail "OpenGameHUB.exe is not the Go build:`n$buildInfo" }
$displayVersion = (Get-ItemProperty -LiteralPath $uninstallKey).DisplayVersion
if ($displayVersion -ne $ExpectedVersion) { Fail "uninstall entry shows version '$displayVersion', expected '$ExpectedVersion'" }

Step "Verifying user data"
$checkScript = Join-Path $WorkDir "check.py"
@'
import json, os, sqlite3, sys
data = sys.argv[1]
db = sqlite3.connect(os.path.join(data, "library.db"))
row = db.execute("SELECT title, is_favorite, playtime_minutes FROM games WHERE id = 'custom:e2e-marker'").fetchone()
assert row == ("Migration Marker", 1, 42), f"marker game changed or missing: {row}"
members = db.execute("SELECT game_id FROM collection_games WHERE collection_id = 'e2e00000000000000000000000000001'").fetchall()
assert members == [("custom:e2e-marker",)], f"collection changed: {members}"
with open(os.path.join(data, "settings.json"), encoding="utf-8-sig") as f:
    s = json.load(f)
assert s.get("Language") == "es" and s.get("ThemeMode") == 2 and s.get("GridCardSize") == 260.5, f"settings changed: {s}"
print("user data intact")
'@ | Set-Content -LiteralPath $checkScript -Encoding utf8
python $checkScript $dataDir
if ($LASTEXITCODE -ne 0) { Fail "user data did not survive the migration" }

Step "Verifying C#-only leftovers were removed by the Go app"
foreach ($gone in @("tools\legendary.exe", "BattleNetProfile")) {
    if (Test-Path -LiteralPath (Join-Path $dataDir $gone)) { Fail "C#-only leftover still present: $gone" }
}

Write-Host ""
Write-Host "Migration from $LegacyTag to $ExpectedVersion succeeded ($legacyDllCount legacy DLLs removed)." -ForegroundColor Green
