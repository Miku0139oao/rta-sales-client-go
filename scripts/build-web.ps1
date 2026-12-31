param([string]$OutputDirectory = (Join-Path $PSScriptRoot '../release/web'))
$ErrorActionPreference = 'Stop'
$taskRoot = Split-Path $PSScriptRoot -Parent
$taskOutput = [IO.Path]::GetFullPath($OutputDirectory)
New-Item -ItemType Directory -Force -Path $taskOutput | Out-Null
Push-Location (Join-Path $taskRoot 'desktop/frontend')
try {
  bun install --frozen-lockfile
  if ($LASTEXITCODE -ne 0) { throw 'Frontend dependencies failed' }
  bun run build:web
  if ($LASTEXITCODE -ne 0) { throw 'Web frontend build failed' }
  Copy-Item -LiteralPath 'dist-web' -Destination (Join-Path $taskOutput 'static') -Recurse -Force
} finally { Pop-Location }
Push-Location $taskRoot
try {
  go build -trimpath -o (Join-Path $taskOutput 'rta-web.exe') ./cmd/rta-web
  if ($LASTEXITCODE -ne 0) { throw 'RTA relay build failed' }
} finally { Pop-Location }
Write-Output ('Built static frontend and RTA relay in ' + $taskOutput)
