#Requires -Version 5.1
<#
.SYNOPSIS
    Start the MyGo native desktop app with live reload (go tool mygo dev).
#>
[CmdletBinding()]
param()

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

$RepoRoot = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path

if ($null -eq (Get-Command go -ErrorAction SilentlyContinue)) {
    throw 'Go is not on PATH. Install Go 1.27.3 or newer.'
}

Push-Location $RepoRoot
try {
    & go tool mygo dev .
    if ($LASTEXITCODE -ne 0) {
        throw "go tool mygo dev failed with exit code $LASTEXITCODE"
    }
}
finally {
    Pop-Location
}
