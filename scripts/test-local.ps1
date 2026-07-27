param(
    [switch]$BuildOnly,
    [switch]$UseProductionData,
    [switch]$Fresh
)

$ErrorActionPreference = 'Stop'
$Root = Split-Path -Parent $PSScriptRoot
$Build = Join-Path $Root 'build\local-test'
$TestData = Join-Path $Root 'build\local-test-data'
$Portable = Join-Path $Root 'dist\MTGA-Collection-Exporter-Portable-x64.zip'
$App = Join-Path $Build 'MTGA Collection Exporter.exe'

Set-Location $Root
& (Join-Path $PSScriptRoot 'build-release.ps1')

if (Test-Path -LiteralPath $Build) {
    Remove-Item -LiteralPath $Build -Recurse -Force
}
New-Item -Path $Build -ItemType Directory | Out-Null
Expand-Archive -LiteralPath $Portable -DestinationPath $Build -Force

if ($Fresh -and (Test-Path -LiteralPath $TestData)) {
    Remove-Item -LiteralPath $TestData -Recurse -Force
}

Write-Host "Release-quality portable build: $App"
Write-Host "Installer and release assets: $(Join-Path $Root 'dist')"
if ($BuildOnly) {
    exit 0
}

if ($UseProductionData) {
    Remove-Item Env:MTGA_EXPORTER_DATA_DIR -ErrorAction SilentlyContinue
    Write-Warning 'The test app will use your normal application settings and history.'
} else {
    $env:MTGA_EXPORTER_DATA_DIR = $TestData
    Write-Host "Isolated test data: $TestData"
}

Write-Host 'Close any running MTGA Collection Exporter window, then use the launched app for the checklist in docs/TESTING.md.'
Start-Process -FilePath $App -WorkingDirectory $Build
