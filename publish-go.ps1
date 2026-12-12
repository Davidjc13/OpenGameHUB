param(
    [string]$AppVersion = "dev",
    [string]$OutputDir = "",
    [switch]$SelfContainedHelpers
)

$ErrorActionPreference = "Stop"

$root = Split-Path -Parent $MyInvocation.MyCommand.Path
Set-Location $root

if (-not $OutputDir) {
    $OutputDir = Join-Path $root "publish\win-x64-go"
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

Write-Host "Generating Windows icon & manifest resource (.syso)..." -ForegroundColor Cyan
& $goCmd run ./scripts/gen-winres -ico Assets/app.ico -manifest app.manifest -out cmd/opengamehub/rsrc_windows_amd64.syso
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

Write-Host "Building OpenGameHUB.exe (Go, windowsgui, version=$AppVersion)..." -ForegroundColor Cyan
$env:GOOS = "windows"
$env:GOARCH = "amd64"
$env:CGO_ENABLED = "0"
$ldflags = "-s -w -H=windowsgui -X main.Version=$AppVersion"
& $goCmd build -trimpath -ldflags $ldflags -o (Join-Path $OutputDir "OpenGameHUB.exe") ./cmd/opengamehub
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

$scFlag = if ($SelfContainedHelpers) { "true" } else { "false" }

Write-Host "Publishing ephemeral C# bridge (tools/bridge/ogh-bridge.exe, self-contained=$scFlag)..." -ForegroundColor Cyan
dotnet publish bridge/OghCSharpBridge/OghCSharpBridge.csproj `
    -c Release -r win-x64 --self-contained $scFlag `
    -o (Join-Path $OutputDir "tools\bridge")
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

Write-Host "Publishing ephemeral WebView2 auth host (tools/auth/ogh-auth.exe, self-contained=$scFlag)..." -ForegroundColor Cyan
dotnet publish bridge/OghAuthHost/OghAuthHost.csproj `
    -c Release -r win-x64 --self-contained $scFlag `
    -o (Join-Path $OutputDir "tools\auth")
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

$legendary = Join-Path $root "third-party\legendary\legendary.exe"
if (Test-Path -LiteralPath $legendary) {
    Copy-Item -LiteralPath $legendary -Destination (Join-Path $OutputDir "tools\legendary.exe") -Force
}

$exe = Get-Item (Join-Path $OutputDir "OpenGameHUB.exe")
Write-Host ""
Write-Host "Published Go package to: $OutputDir" -ForegroundColor Green
Write-Host "OpenGameHUB.exe size: $([math]::Round($exe.Length / 1MB, 1)) MB" -ForegroundColor Green
