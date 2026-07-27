param(
    [Parameter(Mandatory = $false)]
    [ValidatePattern('^\d+\.\d+\.\d+$')]
    [string]$Version
)

$ErrorActionPreference = 'Stop'
$Root = [System.IO.Path]::GetFullPath((Split-Path -Parent $PSScriptRoot))
$Dist = Join-Path $Root 'dist'
$VerifyDir = Join-Path $Root 'build\verify-portable'
$SourceVersion = (Get-Content (Join-Path $Root 'core\VERSION') -Raw).Trim()
$VerifyPath = [System.IO.Path]::GetFullPath($VerifyDir)
$RootPrefix = $Root.TrimEnd('\') + '\'
if (-not $VerifyPath.StartsWith($RootPrefix, [System.StringComparison]::OrdinalIgnoreCase)) {
    throw "Refusing to modify path outside the repository: $VerifyPath"
}

if ([string]::IsNullOrWhiteSpace($Version)) {
    $Version = $SourceVersion
}
if ($Version -ne $SourceVersion) {
    throw "Verification version $Version does not match core/VERSION ($SourceVersion)."
}

$RequiredAssets = @(
    'MTGA-Collection-Exporter-Online-Setup-x64.exe',
    'MTGA-Collection-Exporter-Offline-Setup-x64.exe',
    'MTGA-Collection-Exporter-Portable-x64.zip',
    'SHA256SUMS.txt',
    'update-manifest.json'
)
$BinaryAssets = $RequiredAssets[0..2]
$DistItems = @(Get-ChildItem -LiteralPath $Dist -Force)
$ActualAssets = @($DistItems | Where-Object { -not $_.PSIsContainer } | Select-Object -ExpandProperty Name)
$UnexpectedAssets = @(
    $DistItems |
        Where-Object { $_.PSIsContainer -or $_.Name -notin $RequiredAssets } |
        Select-Object -ExpandProperty Name
)
if ($UnexpectedAssets.Count -gt 0) {
    throw "Unexpected release assets: $($UnexpectedAssets -join ', ')."
}
if ($ActualAssets.Count -ne $RequiredAssets.Count) {
    throw "Expected exactly $($RequiredAssets.Count) release assets, found $($ActualAssets.Count)."
}
foreach ($Name in $RequiredAssets) {
    $Path = Join-Path $Dist $Name
    if (-not (Test-Path -LiteralPath $Path -PathType Leaf)) {
        throw "Missing release asset: $Name"
    }
    if ((Get-Item -LiteralPath $Path).Length -eq 0) {
        throw "Release asset is empty: $Name"
    }
}

$ExpectedHashes = @{}
foreach ($Line in Get-Content (Join-Path $Dist 'SHA256SUMS.txt')) {
    if ($Line -notmatch '^([0-9a-fA-F]{64})\s{2}(.+)$') {
        throw "Invalid SHA256SUMS.txt line: $Line"
    }
    $Name = $Matches[2]
    if ($ExpectedHashes.ContainsKey($Name)) {
        throw "Duplicate checksum entry: $Name"
    }
    $ExpectedHashes[$Name] = $Matches[1].ToLowerInvariant()
}
if ($ExpectedHashes.Count -ne $BinaryAssets.Count) {
    throw "Expected $($BinaryAssets.Count) checksum entries, found $($ExpectedHashes.Count)."
}
foreach ($Name in $BinaryAssets) {
    $Actual = (Get-FileHash -LiteralPath (Join-Path $Dist $Name) -Algorithm SHA256).Hash.ToLowerInvariant()
    if ($ExpectedHashes[$Name] -ne $Actual) {
        throw "Checksum mismatch for $Name."
    }
}

$Manifest = Get-Content (Join-Path $Dist 'update-manifest.json') -Raw | ConvertFrom-Json
if ($Manifest.version -ne $Version) {
    throw "Manifest version $($Manifest.version) does not match $Version."
}
if ($Manifest.version -notmatch '^\d+\.\d+\.\d+$') {
    throw "Manifest version is not semantic: $($Manifest.version)."
}
$OfflineName = 'MTGA-Collection-Exporter-Offline-Setup-x64.exe'
$OfflineHash = (Get-FileHash -LiteralPath (Join-Path $Dist $OfflineName) -Algorithm SHA256).Hash.ToLowerInvariant()
if ($Manifest.sha256 -notmatch '^[0-9a-f]{64}$' -or $Manifest.sha256 -ne $OfflineHash) {
    throw 'The update manifest hash does not match the offline installer.'
}
$ExpectedDownload = 'https://github.com/CowOnClorox/MTGA-Collection-Exporter/releases/latest/download/' + $OfflineName
if ($Manifest.download_url -ne $ExpectedDownload) {
    throw 'The update manifest contains an unexpected download URL.'
}

if (Test-Path -LiteralPath $VerifyDir) {
    Remove-Item -LiteralPath $VerifyDir -Recurse -Force
}
New-Item -Path $VerifyDir -ItemType Directory | Out-Null
try {
    Expand-Archive -LiteralPath (Join-Path $Dist 'MTGA-Collection-Exporter-Portable-x64.zip') -DestinationPath $VerifyDir
    $PortableApp = Join-Path $VerifyDir 'MTGA Collection Exporter.exe'
    if (-not (Test-Path -LiteralPath $PortableApp -PathType Leaf)) {
        throw 'Portable archive does not contain the application executable.'
    }
    $PortableUninstaller = Join-Path $VerifyDir 'Uninstall MTGA Collection Exporter.exe'
    if (Test-Path -LiteralPath $PortableUninstaller) {
        throw 'Portable archive must not contain the installed-app uninstaller.'
    }

    $ExpectedFileVersion = "$Version.0"
    $Executables = @(
        (Join-Path $Dist 'MTGA-Collection-Exporter-Online-Setup-x64.exe'),
        (Join-Path $Dist 'MTGA-Collection-Exporter-Offline-Setup-x64.exe'),
        $PortableApp
    )
    $StagedUninstaller = Join-Path $Root 'build\release-staging\Uninstall MTGA Collection Exporter.exe'
    if (Test-Path -LiteralPath $StagedUninstaller -PathType Leaf) {
        $Executables += $StagedUninstaller
    }
    foreach ($Path in $Executables) {
        $Info = (Get-Item -LiteralPath $Path).VersionInfo
        if ($Info.FileVersion -ne $ExpectedFileVersion) {
            throw "$(Split-Path $Path -Leaf) reports file version $($Info.FileVersion), expected $ExpectedFileVersion."
        }
        if (-not [string]::IsNullOrWhiteSpace($Info.LegalCopyright)) {
            throw "$(Split-Path $Path -Leaf) contains a copyright claim."
        }
    }
} finally {
    Remove-Item -LiteralPath $VerifyDir -Recurse -Force -ErrorAction SilentlyContinue
}

Write-Host "Release $Version verified: assets, checksums, manifest, portable payload, versions, and metadata are valid."
