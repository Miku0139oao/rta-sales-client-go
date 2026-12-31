# Public MCP tunnel relay

`rta-relay` and `rta-tunnel` expose the local RTA MCP HTTP server to cloud AI clients (ChatGPT, Claude, Microsoft Copilot, …) through a public HTTPS URL without opening any inbound port on the user's machine. The local connector dials out to the relay over WebSocket; the public relay terminates TLS (itself or behind a CDN such as Cloudflare) and forwards MCP HTTP requests over that outbound connection.

This is separate from the RTA web relay (`rta-web`, `/api/rta/*`): the MCP tunnel forwards arbitrary MCP HTTP traffic, including OAuth discovery and JSON-RPC, for the local `rta-mcp` server.

## Current deployment: rtasales.com

The relay runs on the rtasales.com web host behind Cloudflare, alongside `rta-web`:

- **Connector relay URL / control endpoint**: `https://mcp.rtasales.com` (`/api/health`, `/api/tunnels/{id}/connect`).
- **Tunnel hostnames**: `https://<tunnel-id>.rtasales.com/...` — single-level labels under the apex, because Cloudflare Universal SSL covers `rtasales.com` and `*.rtasales.com`; a second-level `*.mcp.rtasales.com` wildcard would require Advanced Certificate Manager.
- **Relay process**: systemd unit `rta-relay` (`deploy/rta-relay.service`), binary `/usr/local/bin/rta-relay`, environment `/etc/rta-relay.env` (mode `0600`):
  `RTA_RELAY_LISTEN=127.0.0.1:8790`, `RTA_RELAY_TUNNEL_DOMAIN=rtasales.com`, `RTA_RELAY_TRUSTED_PROXIES=127.0.0.1/32,::1/128`, `RTA_RELAY_CONNECT_KEY=<64 hex chars>`. It speaks plain HTTP on loopback only; Caddy terminates the origin TLS with its internal CA (Cloudflare Full).
- **Caddy**: blocks appended from `deploy/rtasales-mcp-tunnel.caddy` route `*.rtasales.com` to the relay (no `encode`, `flush_interval -1`, WebSocket-friendly) and `mcp.rtasales.com` to the relay control mux with `Host` rewritten to `rtasales.com`. Existing `rtasales.com` / `www.rtasales.com` blocks keep serving `rta-web`.
- **Cloudflare DNS** (proxied, orange cloud): `A *.rtasales.com` and `A mcp` records (IPv4 and IPv6) point at the web host. Keep caching off for these hostnames and leave WebSockets enabled (default).
- **Connect key**: stored on the server in `/etc/rta-relay.env` and on the operator's Windows machine at `%APPDATA%\RTA Excel Filler\mcp-relay-connect-key`.

Run the local connector next to the local MCP server (see `bin/rta-tunnel.exe`):

```powershell
$env:RTA_TUNNEL_CONNECT_KEY = (Get-Content "$env:APPDATA\RTA Excel Filler\mcp-relay-connect-key" -Raw).Trim()
.\bin\rta-tunnel.exe --relay https://mcp.rtasales.com --upstream http://127.0.0.1:8788
```

The connector prints `rta-tunnel: public MCP URL: https://<id>.rtasales.com/mcp`; give that URL to the AI client. Redeploy the relay with `scripts/deploy-mcp-relay.ps1`.

```
Cloud AI client ──HTTPS──▶ CDN (TLS edge) ──HTTPS/HTTP──▶ rta-relay
   https://<id>.mcp.example.com/mcp                         │  outbound WebSocket (wss)
                                                             ▼
                                         rta-tunnel ──HTTP──▶ rta-mcp (127.0.0.1:8788)
```

## Design

- **Per-tunnel hostnames**: tunnel `abc` under domain `mcp.example.com` is served at `https://abc.mcp.example.com/`. MCP OAuth endpoints use root-relative paths (`/mcp`, `/authorize`, `/token`, `/register`, `/.well-known/oauth-protected-resource`, `/.well-known/oauth-authorization-server`), so each tunnel needs its own origin. The relay sends the public `Host`, `X-Forwarded-Proto: https`, `X-Forwarded-Host` and `X-Forwarded-For` to the local MCP server, which lets it derive its public origin with or without `--public-url`.
- **Outbound WebSocket**: the connector connects to `wss://<relay>/api/tunnels/<id>/connect` with `Authorization: Bearer <secret>` (and `X-Relay-Key` when the relay sets `--connect-key`). The relay authenticates with the SHA-256 of the secret, keeps it in memory only, and never logs secrets.
- **Frames**: text JSON frames. Relay → connector: `ready`, `request`, `cancel`; connector → relay: `response`, `body` (32 KiB chunks, streamed and flushed), `error`. Request bodies are buffered whole up to 4 MiB; responses stream, so SSE and long tool calls flush progressively.
- **Reconnect**: the connector retries with 1 s → 30 s backoff and pings every 25 s. Reconnecting with the same id/secret replaces the previous connection (the old one is closed with WebSocket status 1008).
- **Trusted proxies**: `CF-Connecting-IP`, `X-Forwarded-For` and `X-Forwarded-Proto` are honored only when the TCP peer is in `--trusted-proxies` or Cloudflare's published ranges (`--cdn cloudflare`).

## Relay deployment

Build:

```sh
go build -o bin/rta-relay ./cmd/rta-relay
go build -o bin/rta-tunnel ./cmd/rta-tunnel
```

### Option A — Cloudflare CDN + TLS at the origin (recommended)

1. Create a proxied wildcard DNS record: `*.mcp.example.com` → origin IP (orange cloud), plus `mcp.example.com` for the control endpoint. Cloudflare Universal SSL only covers the apex and its first-level wildcard (`example.com`, `*.example.com`); a second-level wildcard like `*.mcp.example.com` needs Advanced Certificate Manager. Without it, use single-level tunnel labels (`*.example.com`) and route the control host through a Caddy site that rewrites `Host` to the apex, as in the rtasales.com deployment above.
2. Run the relay on loopback with a TLS certificate:

   ```sh
   rta-relay \
     --listen 127.0.0.1:8790 \
     --tunnel-domain mcp.example.com \
     --cdn cloudflare \
     --tls-cert /etc/rta-relay/fullchain.pem \
     --tls-key /etc/rta-relay/privkey.pem \
     --connect-key "$RTA_RELAY_CONNECT_KEY"
   ```

   The certificate can be a Cloudflare Origin CA certificate (valid up to 15 years, trusted only by Cloudflare) or a public CA certificate (e.g. Let's Encrypt DNS-01 wildcard). Put a reverse proxy such as Caddy/nginx in front of `127.0.0.1:8790` only if the relay itself cannot be bound to the public TLS port; in that case the relay may keep `127.0.0.1:8790` plain HTTP behind the loopback proxy and `--trusted-proxies 127.0.0.0/8`.
3. In Cloudflare: SSL/TLS mode **Full (strict)**; WebSockets are enabled by default; keep caching disabled for `*.mcp.example.com` (do not add a cache rule). Cloudflare's default proxy read timeout is 100 seconds — a single MCP tool call that produces no response bytes for longer than that is cut off at the edge. The relay streams headers and chunks as soon as the upstream emits them, so long-running tools stay alive as long as they send something or the client tolerates the edge timeout.
4. Optionally run `cloudflared tunnel` instead of exposing the origin: point the tunnel ingress at `http://127.0.0.1:8790` and run the relay without `--tls-cert`.

### Option B — Direct TLS without a CDN

Point a wildcard A/AAAA record `*.mcp.example.com` (and `mcp.example.com`) at the host and give the relay a wildcard certificate:

```sh
rta-relay \
  --listen 0.0.0.0:8790 \
  --tunnel-domain mcp.example.com \
  --tls-cert /etc/rta-relay/fullchain.pem \
  --tls-key /etc/rta-relay/privkey.pem \
  --connect-key "$RTA_RELAY_CONNECT_KEY"
```

The relay speaks TLS 1.2+ and refuses to serve plain HTTP on a non-loopback address unless `--allow-plain-http` is passed explicitly.

### Relay flags

| Flag | Env | Default | Description |
| --- | --- | --- | --- |
| `--listen` | `RTA_RELAY_LISTEN` | `127.0.0.1:8790` | Listen address. `:443` when serving TLS directly to the internet. |
| `--tunnel-domain` | `RTA_RELAY_TUNNEL_DOMAIN` | — (required) | Public DNS suffix for tunnels, e.g. `mcp.example.com`. |
| `--public-scheme` | `RTA_RELAY_PUBLIC_SCHEME` | `https` | Scheme in tunnel URLs and fallback `X-Forwarded-Proto`. |
| `--tls-cert` / `--tls-key` | `RTA_RELAY_TLS_CERT` / `RTA_RELAY_TLS_KEY` | — | PEM certificate chain and key. Set both or neither. |
| `--cdn` | `RTA_RELAY_CDN` | — | `cloudflare` trusts Cloudflare edge ranges for client IP / scheme headers. |
| `--trusted-proxies` | `RTA_RELAY_TRUSTED_PROXIES` | — | Extra trusted proxy CIDRs (comma separated), e.g. `127.0.0.0/8`. |
| `--connect-key` | `RTA_RELAY_CONNECT_KEY` | — | Shared key (16+ chars) required as `X-Relay-Key` to register/connect a tunnel. Strongly recommended for a public relay so strangers cannot allocate tunnels. |
| `--max-tunnels` | `RTA_RELAY_MAX_TUNNELS` | `1024` | Maximum registered tunnels. |
| `--max-inflight` | `RTA_RELAY_MAX_INFLIGHT` | `32` | Maximum concurrent forwarded requests per tunnel. |
| `--allow-plain-http` | `RTA_RELAY_ALLOW_PLAIN_HTTP` | `false` | Permit plain HTTP on a non-loopback listen address (not recommended). |

Control endpoints (on the relay's own host, e.g. `https://mcp.example.com`):

- `GET /api/health` → `{"ok":true,"tunnels":N,"connected":M}`
- `GET /api/tunnels/{id}/connect` → WebSocket upgrade for connectors (`Authorization: Bearer <secret>`, optional `X-Relay-Key`)

## Connector usage

Start the local MCP server in HTTP mode and the connector next to it:

```sh
rta-mcp --transport http --addr 127.0.0.1:8788 --path /mcp \
  --public-url https://<id>.mcp.example.com

rta-tunnel --relay https://mcp.example.com \
  --upstream http://127.0.0.1:8788 \
  --connect-key "$RTA_TUNNEL_CONNECT_KEY"
```

On first run `rta-tunnel` generates a random tunnel id (16 base32 characters, DNS-safe) and a 256-bit secret, saves them to the state file (mode `0600`, default `<user config dir>/RTA Excel Filler/mcp-tunnel.json`) and prints the public URL:

```
rta-tunnel: public MCP URL: https://<id>.mcp.example.com/mcp
```

Later runs reuse the saved credentials for the same relay. `--reset` discards them and registers a new tunnel id (use this to rotate credentials; the old id stays reserved on the relay until it has been offline for the retention window and its record is reaped, and the relay itself keeps no persistent state). Setting `--public-url` on `rta-mcp` is optional: the tunnel forwards the public `Host` and `X-Forwarded-Proto: https`, so OAuth metadata derives the tunnel origin automatically; setting it explicitly guarantees the same origin even for requests not arriving through the tunnel.

### Connector flags

| Flag | Env | Default | Description |
| --- | --- | --- | --- |
| `--relay` | `RTA_TUNNEL_RELAY` | — (required) | Relay origin, `https://mcp.example.com` (or `wss://`, or `http://127.0.0.1:8790` for loopback development). |
| `--upstream` | `RTA_TUNNEL_UPSTREAM` | `http://127.0.0.1:8788` | Local MCP HTTP origin to expose. |
| `--id` / `--secret` | `RTA_TUNNEL_ID` / `RTA_TUNNEL_SECRET` | saved or generated | Explicit tunnel credentials; must be given together and are persisted to the state file. |
| `--connect-key` | `RTA_TUNNEL_CONNECT_KEY` | — | `X-Relay-Key` matching the relay's `--connect-key`. |
| `--state` | `RTA_TUNNEL_STATE` | user config dir + `RTA Excel Filler/mcp-tunnel.json` | Credential state file. |
| `--mcp-path` | `RTA_TUNNEL_MCP_PATH` | `/mcp` | Path appended to the printed public URL. |
| `--reset` | `RTA_TUNNEL_RESET` | `false` | Discard saved credentials and generate new ones. |

## Client configuration

Register the public URL as a remote MCP server in the AI client:

- URL: `https://<id>.mcp.example.com/mcp`
- Transport: Streamable HTTP
- OAuth: the client discovers `/.well-known/oauth-protected-resource` and `/.well-known/oauth-authorization-server` on the same tunnel origin; the consent page and token endpoints are served by the local `rta-mcp` through the tunnel. The public origin must therefore be reachable over HTTPS and match the URL the client was given.

## Security notes

- Run the relay only with TLS (directly, or via a CDN/reverse proxy that terminates TLS and keeps the origin on loopback/TLS). Connector secrets travel in the WebSocket handshake `Authorization` header.
- Set `--connect-key` on public relays. Without it anyone who can reach `/api/tunnels/{id}/connect` can register a new tunnel id (up to `--max-tunnels`). Connection attempts are rate-limited per client IP (burst 20, 20/min).
- The relay stores only the SHA-256 of each tunnel secret; tunnel records live in memory and vanish after 10 minutes offline.
- Requests are size-limited (4 MiB body, 32 concurrent in-flight per tunnel, 32 MiB queued response buffer); exceed them and the relay answers 413/503/502 with a JSON `{"error","message"}` body. Hop-by-hop headers and `Connection`-listed headers are stripped in both directions; `Strict-Transport-Security` is added on HTTPS responses.
- The tunnel does not authenticate MCP clients itself; use `rta-mcp`'s token/OAuth protection. Anyone with the public URL can reach the local MCP endpoint, so keep the tunnel id private and rotate it with `--reset` if it leaks.

## Limitations

- In-memory relay state: restarting `rta-relay` drops tunnel registrations; connectors reconnect and re-register automatically with the same credentials.
- One active connector per tunnel id; a second connection replaces the first.
- Request bodies are buffered before forwarding; request streaming and upstream WebSocket upgrades are not supported.
- Changing the secret of an existing tunnel id while the relay retains the old record is rejected (`403`); use `--reset` for a new id.
- Edge timeouts (Cloudflare's 100 s read timeout by default) apply to long tool calls that send nothing.

## Local testing

```sh
# Terminal 1 — relay on loopback (plain HTTP is allowed for loopback)
rta-relay --listen 127.0.0.1:8790 --tunnel-domain mcp.test

# Terminal 2 — connector for a local MCP server
rta-tunnel --relay http://127.0.0.1:8790 --upstream http://127.0.0.1:8788 --state ./tmp/mcp-tunnel.json

# Terminal 3 — call the tunnel with the public Host header
curl -sS -X POST http://127.0.0.1:8790/mcp \
  -H 'Host: <id>.mcp.test' \
  -H 'Content-Type: application/json' \
  -H 'Accept: application/json, text/event-stream' \
  -d '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}'
```

Run the tests with `go test -race ./internal/mcptunnel ./cmd/rta-relay ./cmd/rta-tunnel`.
