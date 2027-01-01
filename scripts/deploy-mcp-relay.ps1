# Build and deploy rta-relay (public MCP tunnel relay) to the rtasales.com web host.
# Keeps the existing /etc/rta-relay.env; create it once on the server before the
# first run (see docs/public-mcp-relay.md). The hosted public relay leaves
# RTA_RELAY_CONNECT_KEY unset; private relays set it. Set RTA_RELAY_ADMIN_TOKEN
# (24+ chars) in /etc/rta-relay.env to enable the /admin dashboard and API.
# Usage (from repo root):
#   $env:RTA_DEPLOY_HOST = 'root@your-server'; .\scripts\deploy-mcp-relay.ps1 [-SkipCaddy]
# or: .\scripts\deploy-mcp-relay.ps1 -HostName 'root@your-server' [-SkipCaddy]

param(
    [switch]$SkipCaddy,
    [string]$HostName = $env:RTA_DEPLOY_HOST
)

$ErrorActionPreference = 'Stop'
if ([string]::IsNullOrWhiteSpace($HostName)) {
    throw 'Set -HostName or RTA_DEPLOY_HOST to the server SSH target (e.g. root@your-server).'
}

$root = Resolve-Path (Join-Path $PSScriptRoot '..')
$hostName = $HostName
$binary = Join-Path $root 'bin\rta-relay-linux-amd64'

New-Item -ItemType Directory -Force -Path (Split-Path $binary) | Out-Null
$savedEnv = @{
    GOOS       = $env:GOOS
    GOARCH     = $env:GOARCH
    CGO_ENABLED = $env:CGO_ENABLED
}
$env:GOOS = 'linux'
$env:GOARCH = 'amd64'
$env:CGO_ENABLED = '0'
try {
    Push-Location $root
    try {
        go build -trimpath -ldflags '-s -w' -o $binary ./cmd/rta-relay
    } finally {
        Pop-Location
    }
} finally {
    foreach ($key in $savedEnv.Keys) {
        if ($null -eq $savedEnv[$key]) { Remove-Item "Env:$key" -ErrorAction SilentlyContinue } else { Set-Item "Env:$key" $savedEnv[$key] }
    }
}
if (-not (Test-Path $binary)) {
    throw 'linux rta-relay binary was not built'
}

ssh $hostName "test -f /etc/rta-relay.env || { echo 'missing /etc/rta-relay.env on server (set RTA_RELAY_PUBLIC_HOST etc. first)' >&2; exit 1; }"
scp -q $binary "${hostName}:/tmp/rta-relay-linux-amd64"
scp -q (Join-Path $root 'deploy\rta-relay.service') "${hostName}:/tmp/rta-relay.service"

if (-not $SkipCaddy) {
    scp -q (Join-Path $root 'deploy\rtasales-mcp-tunnel.caddy') "${hostName}:/tmp/rtasales-mcp-tunnel.caddy"
}

ssh $hostName @'
set -euo pipefail
install -m 755 /tmp/rta-relay-linux-amd64 /usr/local/bin/rta-relay
rm -f /tmp/rta-relay-linux-amd64
install -m 644 /tmp/rta-relay.service /etc/systemd/system/rta-relay.service
rm -f /tmp/rta-relay.service
systemctl daemon-reload
systemctl enable --now rta-relay >/dev/null
systemctl restart rta-relay
sleep 1
systemctl is-active --quiet rta-relay
curl -fsS -m 5 http://127.0.0.1:8790/api/health; echo
if [ -f /tmp/rtasales-mcp-tunnel.caddy ]; then
  if ! grep -q '^mcp\.rtasales\.com {' /etc/caddy/Caddyfile; then
    cp /etc/caddy/Caddyfile "/etc/caddy/Caddyfile.bak.mcp-tunnel-$(date +%Y%m%d-%H%M%S)"
    printf '\n' >> /etc/caddy/Caddyfile
    cat /tmp/rtasales-mcp-tunnel.caddy >> /etc/caddy/Caddyfile
  fi
  rm -f /tmp/rtasales-mcp-tunnel.caddy
  caddy validate --config /etc/caddy/Caddyfile >/dev/null 2>&1
  systemctl reload caddy
  sleep 2
  systemctl is-active --quiet caddy
fi
'@
Write-Host "Deployed rta-relay to ${hostName} (shared MCP URL https://mcp.rtasales.com/mcp, OAuth login picks the session)"
