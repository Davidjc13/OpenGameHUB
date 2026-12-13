$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $MyInvocation.MyCommand.Path
$png = Join-Path $root "Assets\app.png"
$ico = Join-Path $root "Assets\app.ico"

$goCmd = Get-Command go -ErrorAction SilentlyContinue
if ($goCmd) {
    $goExe = $goCmd.Source
} elseif (Test-Path (Join-Path $env:LOCALAPPDATA "Programs\go\bin\go.exe")) {
    $goExe = Join-Path $env:LOCALAPPDATA "Programs\go\bin\go.exe"
} else {
    throw "Go toolchain not found on PATH or in $env:LOCALAPPDATA\Programs\go\bin\go.exe"
}

Push-Location $root
try {
    & $goExe run ./scripts/gen-icon -in $png -out $ico
    if ($LASTEXITCODE -ne 0) {
        exit $LASTEXITCODE
    }
} finally {
    Pop-Location
}
