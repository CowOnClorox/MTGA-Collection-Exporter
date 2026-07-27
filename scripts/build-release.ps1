param(
    [Parameter(Mandatory = $false)]
    [ValidatePattern('^\d+\.\d+\.\d+$')]
    [string]$Version
)

$ErrorActionPreference = 'Stop'
$Root = [System.IO.Path]::GetFullPath((Split-Path -Parent $PSScriptRoot))
$Dist = Join-Path $Root 'dist'
$Staging = Join-Path $Root 'build\release-staging'
$Payload = Join-Path $Root 'cmd\installer\payload'
$LdFlags = '-H windowsgui -s -w'
$Utf8NoBOM = New-Object System.Text.UTF8Encoding($false)
$SourceVersion = (Get-Content (Join-Path $Root 'core\VERSION') -Raw).Trim()

if ([string]::IsNullOrWhiteSpace($Version)) {
    $Version = $SourceVersion
}
if ($Version -ne $SourceVersion) {
    throw "Requested version $Version does not match core/VERSION ($SourceVersion)."
}

function Assert-WorkspacePath {
    param([Parameter(Mandatory)][string]$Path)

    $Resolved = [System.IO.Path]::GetFullPath($Path)
    $Prefix = $Root.TrimEnd('\') + '\'
    if (-not $Resolved.StartsWith($Prefix, [System.StringComparison]::OrdinalIgnoreCase)) {
        throw "Refusing to modify path outside the repository: $Resolved"
    }
}

function Reset-Directory {
    param([Parameter(Mandatory)][string]$Path)

    Assert-WorkspacePath $Path
    Remove-Item -LiteralPath $Path -Recurse -Force -ErrorAction SilentlyContinue
    New-Item -Path $Path -ItemType Directory | Out-Null
}

function Assert-NativeSuccess {
    param([Parameter(Mandatory)][string]$Description)

    if ($LASTEXITCODE -ne 0) {
        throw "$Description failed with exit code $LASTEXITCODE."
    }
}

function Copy-PackageFiles {
    param([Parameter(Mandatory)][string]$Destination)

    foreach ($Name in @('LICENSE', 'README.md', 'PRIVACY.md', 'THIRD_PARTY_NOTICES.md')) {
        Copy-Item -LiteralPath (Join-Path $Root $Name) -Destination $Destination
    }
    $LicenseDir = Join-Path $Destination 'licenses'
    New-Item -Path $LicenseDir -ItemType Directory -Force | Out-Null
    Copy-Item -LiteralPath (Join-Path $Root 'licenses\GO-LICENSE.txt') -Destination $LicenseDir
    Copy-Item -LiteralPath (Join-Path $Root 'assets\app.ico') -Destination (Join-Path $Destination 'MTGA Collection Exporter.ico')
}

Set-Location $Root
Reset-Directory $Dist
Reset-Directory $Staging
Reset-Directory $Payload
[System.IO.File]::WriteAllText((Join-Path $Payload 'placeholder.txt'), "build placeholder`n", $Utf8NoBOM)

try {
    $GoFiles = @(Get-ChildItem -Path $Root -Recurse -Filter '*.go' -File | Select-Object -ExpandProperty FullName)
    $Unformatted = @(& gofmt -l $GoFiles)
    Assert-NativeSuccess 'gofmt'
    if ($Unformatted.Count -gt 0) {
        throw "Go files require formatting:`n$($Unformatted -join "`n")"
    }

    go test -mod=readonly -shuffle=on -count=1 ./...
    Assert-NativeSuccess 'go test'
    go vet -mod=readonly ./...
    Assert-NativeSuccess 'go vet'

    go install github.com/tc-hib/go-winres@v0.3.3
    Assert-NativeSuccess 'go-winres installation'
    $GoPath = go env GOPATH
    Assert-NativeSuccess 'go env GOPATH'
    $Winres = Join-Path $GoPath 'bin\go-winres.exe'
    if (-not (Test-Path -LiteralPath $Winres -PathType Leaf)) {
        throw "go-winres was not found at $Winres."
    }

    foreach ($Target in @('exporter', 'uninstaller', 'bootstrap', 'installer')) {
        Push-Location (Join-Path $Root "cmd\$Target")
        try {
            & $Winres make --file-version "$Version.0" --product-version "$Version.0"
            Assert-NativeSuccess "go-winres for $Target"
        } finally {
            Pop-Location
        }
    }

    $App = Join-Path $Staging 'MTGA Collection Exporter.exe'
    $Uninstaller = Join-Path $Staging 'Uninstall MTGA Collection Exporter.exe'
    $Online = Join-Path $Dist 'MTGA-Collection-Exporter-Online-Setup-x64.exe'
    $Offline = Join-Path $Dist 'MTGA-Collection-Exporter-Offline-Setup-x64.exe'

    go build -mod=readonly -trimpath -buildvcs=false -ldflags $LdFlags -o $App ./cmd/exporter
    Assert-NativeSuccess 'exporter build'
    go build -mod=readonly -trimpath -buildvcs=false -ldflags $LdFlags -o $Uninstaller ./cmd/uninstaller
    Assert-NativeSuccess 'uninstaller build'
    go build -mod=readonly -trimpath -buildvcs=false -ldflags $LdFlags -o $Online ./cmd/bootstrap
    Assert-NativeSuccess 'online installer build'

    Remove-Item -LiteralPath (Join-Path $Payload 'placeholder.txt') -Force
    Copy-Item -LiteralPath $App, $Uninstaller -Destination $Payload
    Copy-PackageFiles $Payload

    go build -mod=readonly -trimpath -buildvcs=false -ldflags "$LdFlags -X main.appVersion=$Version" -o $Offline ./cmd/installer
    Assert-NativeSuccess 'offline installer build'

    $PortableDir = Join-Path $Staging 'portable'
    New-Item -Path $PortableDir -ItemType Directory | Out-Null
    Copy-Item -LiteralPath $App -Destination $PortableDir
    Copy-PackageFiles $PortableDir
    $PortableZip = Join-Path $Dist 'MTGA-Collection-Exporter-Portable-x64.zip'
    Compress-Archive -Path (Join-Path $PortableDir '*') -DestinationPath $PortableZip -CompressionLevel Optimal

    $Assets = @($Online, $Offline, $PortableZip)
    $Checksums = foreach ($Asset in $Assets) {
        $Hash = (Get-FileHash -LiteralPath $Asset -Algorithm SHA256).Hash.ToLowerInvariant()
        "$Hash  $(Split-Path $Asset -Leaf)"
    }
    $Checksums | Set-Content (Join-Path $Dist 'SHA256SUMS.txt') -Encoding ascii

    $OfflineHash = (Get-FileHash -LiteralPath $Offline -Algorithm SHA256).Hash.ToLowerInvariant()
    $Manifest = [ordered]@{
        version      = $Version
        download_url = 'https://github.com/CowOnClorox/MTGA-Collection-Exporter/releases/latest/download/MTGA-Collection-Exporter-Offline-Setup-x64.exe'
        sha256       = $OfflineHash
        notes        = "MTGA Collection Exporter $Version"
        notes_url    = "https://github.com/CowOnClorox/MTGA-Collection-Exporter/releases/tag/v$Version"
    }
    $ManifestJSON = $Manifest | ConvertTo-Json
    [System.IO.File]::WriteAllText((Join-Path $Dist 'update-manifest.json'), $ManifestJSON, $Utf8NoBOM)

    & (Join-Path $PSScriptRoot 'verify-release.ps1') -Version $Version
} finally {
    Reset-Directory $Payload
    [System.IO.File]::WriteAllText(
        (Join-Path $Payload 'placeholder.txt'),
        "Release builds replace this file with the installer payload.`n",
        $Utf8NoBOM
    )
    Assert-WorkspacePath $Staging
    Remove-Item -LiteralPath $Staging -Recurse -Force -ErrorAction SilentlyContinue
    Get-ChildItem -Path $Root -Recurse -Filter 'rsrc_windows_*.syso' -File | Remove-Item -Force
}

Write-Host "Release assets created in $Dist"
