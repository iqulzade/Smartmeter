# Derives build metadata from git and builds + starts the stack.
# Usage:  .\scripts\build.ps1
$ErrorActionPreference = "Stop"

$version = (git describe --tags --always 2>$null)
if (-not $version) { $version = "0.0.0-dev" }

$env:VERSION    = $version
$env:COMMIT     = (git rev-parse --short HEAD 2>$null)
$env:BUILD_TIME = ([DateTime]::UtcNow.ToString("yyyy-MM-ddTHH:mm:ssZ"))

Write-Host "Building SmartMeter: version=$($env:VERSION) commit=$($env:COMMIT) build_time=$($env:BUILD_TIME)"

docker compose build
docker compose up -d
