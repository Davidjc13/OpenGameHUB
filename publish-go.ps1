param(
    [string]$AppVersion = "dev",
    [string]$OutputDir = ""
)

$ErrorActionPreference = "Stop"

$root = Split-Path -Parent $MyInvocation.MyCommand.Path
Set-Location $root

if (-not $OutputDir) {
    $OutputDir = Join-Path $root "publish\win-x64"
}

$goCmd = Get-Command go -ErrorAction SilentlyContinue | Select-Object -ExpandProperty Source
if (-not $goCmd) {
    $portableGo = Join-Path $env:LOCALAPPDATA "Programs\go\bin\go.exe"
    if (Test-Path -LiteralPath $portableGo) {
        $goCmd = $portableGo
    } else {
        throw "Go toolchain not found on PATH or at $portableGo"
    }
}

Write-Host "Using Go: $goCmd" -ForegroundColor Cyan
New-Item -ItemType Directory -Force -Path $OutputDir | Out-Null
New-Item -ItemType Directory -Force -Path (Join-Path $OutputDir "tools") | Out-Null

# Clean up any stale legacy helper outputs from pre-migration builds
$legacyBridgeDir = Join-Path $OutputDir "tools\bridge"
if (Test-Path -LiteralPath $legacyBridgeDir) {
    Remove-Item -LiteralPath $legacyBridgeDir -Recurse -Force
}
$legacyLegendary = Join-Path $OutputDir "tools\legendary.exe"
if (Test-Path -LiteralPath $legacyLegendary) {
    Remove-Item -LiteralPath $legacyLegendary -Force
}

$authOutDir = Join-Path $OutputDir "tools\auth"
if (Test-Path -LiteralPath $authOutDir) {
    Remove-Item -LiteralPath $authOutDir -Recurse -Force
}
New-Item -ItemType Directory -Force -Path $authOutDir | Out-Null

Write-Host "Generating Assets/app.ico..." -ForegroundColor Cyan
& $goCmd run ./scripts/gen-icon -in Assets/app.png -out Assets/app.ico
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

Write-Host "Generating Windows icon & manifest resource (.syso)..." -ForegroundColor Cyan
& $goCmd run ./scripts/gen-winres -ico Assets/app.ico -manifest app.manifest -out cmd/opengamehub/rsrc_windows_amd64.syso
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

$prevGoos = $env:GOOS
$prevGoarch = $env:GOARCH
$prevCgo = $env:CGO_ENABLED
try {
    $env:GOOS = "windows"
    $env:GOARCH = "amd64"
    $env:CGO_ENABLED = "0"

    $appExePath = Join-Path $OutputDir "OpenGameHUB.exe"
    Write-Host "Building OpenGameHUB.exe (Go, windowsgui, version=$AppVersion)..." -ForegroundColor Cyan
    $appLdflags = "-s -w -H=windowsgui -X main.Version=$AppVersion"
    & $goCmd build -trimpath -ldflags $appLdflags -o $appExePath ./cmd/opengamehub
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

    $authExePath = Join-Path $authOutDir "ogh-auth.exe"
    Write-Host "Building ephemeral WebView2 auth host (tools/auth/ogh-auth.exe, Go, windowsgui)..." -ForegroundColor Cyan
    $authLdflags = "-s -w -H=windowsgui"
    & $goCmd build -trimpath -ldflags $authLdflags -o $authExePath ./cmd/ogh-auth
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
} finally {
    $env:GOOS = $prevGoos
    $env:GOARCH = $prevGoarch
    $env:CGO_ENABLED = $prevCgo
}

$appExe = Get-Item -LiteralPath (Join-Path $OutputDir "OpenGameHUB.exe")
$authExe = Get-Item -LiteralPath (Join-Path $authOutDir "ogh-auth.exe")
Write-Host ""
Write-Host "Published Go package to: $OutputDir" -ForegroundColor Green
Write-Host "OpenGameHUB.exe size: $([math]::Round($appExe.Length / 1MB, 2)) MB" -ForegroundColor Green
Write-Host "tools/auth/ogh-auth.exe size: $([math]::Round($authExe.Length / 1MB, 2)) MB" -ForegroundColor Green
