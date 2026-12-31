#Requires -Version 5.1
<#
.SYNOPSIS
    Build only the Windows portable exe into release/.
    The desktop UI is the MyGo native app (cmd/rta-native), so no WebView2
    runtime is required; MyGo links its own GPU renderer.

.PARAMETER RequireSign
    Fail the build if Microsoft Trusted Signing is not available.
#>
[CmdletBinding()]
param(
    [switch]$RequireSign
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

$RepoRoot = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path
$AppDir = Join-Path $RepoRoot 'cmd\rta-excel-filler'
$ReleaseDir = Join-Path $RepoRoot 'release'
$BuildDir = Join-Path $RepoRoot 'build'
$MyGoConfig = Join-Path $RepoRoot 'mygo.json'

function Test-CommandExists {
    param([Parameter(Mandatory = $true)][string]$Name)
    return $null -ne (Get-Command $Name -ErrorAction SilentlyContinue)
}

function Invoke-Checked {
    param(
        [Parameter(Mandatory = $true)][string]$Label,
        [Parameter(Mandatory = $true)][scriptblock]$Script
    )
    Write-Host "== $Label =="
    & $Script
    if ($null -ne $LASTEXITCODE -and $LASTEXITCODE -ne 0) {
        throw "$Label failed with exit code $LASTEXITCODE"
    }
}

if (-not (Test-CommandExists 'go')) {
    throw 'Go is not on PATH. Install Go 1.27.3 or newer.'
}

$wailsInfo = Get-Content -LiteralPath (Join-Path $AppDir 'wails.json') -Raw | ConvertFrom-Json
$Version = [string]$wailsInfo.info.productVersion
if ($Version -notmatch '^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$') {
    throw 'wails.json must contain a stable numeric productVersion.'
}
$resourceInfo = Get-Content -LiteralPath (Join-Path $AppDir 'build\windows\info.json') -Raw | ConvertFrom-Json
if ($resourceInfo.fixed.product_version -ne "$Version.0" -or
    $resourceInfo.fixed.file_version -ne "$Version.0" -or
    $resourceInfo.info.'0409'.ProductVersion -ne $Version) {
    throw 'Windows resource versions must match wails.json.'
}
$mygoInfo = Get-Content -LiteralPath $MyGoConfig -Raw | ConvertFrom-Json
if ([string]$mygoInfo.version -cne $Version) {
    throw 'mygo.json version must match wails.json.'
}
if ($env:GITHUB_REF_TYPE -eq 'tag' -and $env:GITHUB_REF_NAME -cne "v$Version") {
    throw 'Build tag does not match productVersion.'
}

function Invoke-AuthenticodeSign {
    param([Parameter(Mandatory = $true)][string[]]$Files)
    $signer = Join-Path $PSScriptRoot 'sign-windows.ps1'
    $signArgs = @{ Files = $Files }
    if ($RequireSign) {
        $signArgs.Required = $true
    }
    & $signer @signArgs
    if ($null -ne $LASTEXITCODE -and $LASTEXITCODE -ne 0) {
        throw "Authenticode signing failed with exit code $LASTEXITCODE"
    }
}

New-Item -ItemType Directory -Force -Path $ReleaseDir | Out-Null

# go tool mygo build embeds the icon, manifest and version resources from
# mygo.json, and appends MYGO_LDFLAGS after its own -ldflags so the release
# version reaches internal/buildinfo.Version.
$previousMygoLdflags = $env:MYGO_LDFLAGS
Push-Location $RepoRoot
try {
    $env:MYGO_LDFLAGS = "-X github.com/Miku0139oao/rta-sales-client-go/internal/buildinfo.Version=$Version"
    Invoke-Checked 'go tool mygo build' {
        go tool mygo build -platform windows/amd64 -skip-installer -version $Version
    }
}
finally {
    if ($null -eq $previousMygoLdflags) {
        Remove-Item Env:MYGO_LDFLAGS -ErrorAction SilentlyContinue
    }
    else {
        $env:MYGO_LDFLAGS = $previousMygoLdflags
    }
    Pop-Location
}

$builtExe = Join-Path $BuildDir 'windows-amd64\RTA-Excel-Filler.exe'
if (-not (Test-Path -LiteralPath $builtExe)) {
    throw "go tool mygo build did not produce $builtExe"
}

Invoke-AuthenticodeSign -Files @($builtExe)

$portablePath = Join-Path $ReleaseDir 'RTA-Excel-Filler-portable.exe'
Copy-Item -LiteralPath $builtExe -Destination $portablePath -Force
# Hash this build's exact output only, after signing. Ignore stale release files.
$hash = Get-FileHash -Algorithm SHA256 -LiteralPath $portablePath
('{0}  RTA-Excel-Filler-portable.exe' -f $hash.Hash.ToLowerInvariant()) |
    Set-Content -LiteralPath (Join-Path $ReleaseDir 'SHA256SUMS.txt') -Encoding ascii
Write-Host "Desktop artifacts written to $ReleaseDir"
