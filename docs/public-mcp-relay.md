# Public MCP tunnel relay

`rta-relay` and `rta-tunnel` expose the local RTA MCP HTTP server to cloud AI clients (ChatGPT, Claude, Microsoft Copilot, …) through one shared public HTTPS URL without opening any inbound port on the user's machine. The local connector dials out to the relay over WebSocket; the public relay terminates TLS (itself or behind a CDN such as Cloudflare) and forwards MCP HTTP requests over that outbound connection.

This is separate from the RTA web relay (`rta-web`, `/api/rta/*`): the MCP tunnel forwards MCP HTTP traffic and handles the OAuth authorization flow for the local `rta-mcp` server.

## Current deployment: rtasales.com

The relay runs on the rtasales.com web host behind Cloudflare, alongside `rta-web`. It is an **open public relay**: any RTA desktop app or `rta-tunnel` user can connect without a shared connect key; the per-session pairing code gates authorization.

- **Shared MCP URL for every client**: `https://mcp.rtasales.com/mcp`. Configure it once in ChatGPT / Claude / Copilot — it never changes, even when the local session id is reset.
- **Pairing-code login (no session list)**: when the AI client starts OAuth, the relay's login page asks only for the chosen session's **pairing code** (`XXXX-XXXX`, shown by `rta-tunnel` and the desktop app's MCP Relay page). The relay matches the code against the currently connected sessions and issues a relay access token bound to that session; all MCP requests using that token are forwarded to it. Session names and ids are never listed on the login page, so anyone can share the same host safely without seeing other people's devices.
- **Relay process**: systemd unit `rta-relay` (`deploy/rta-relay.service`), binary `/usr/local/bin/rta-relay`, environment `/etc/rta-relay.env` (mode `0600`):
  `RTA_RELAY_LISTEN=127.0.0.1:8790`, `RTA_RELAY_PUBLIC_HOST=mcp.rtasales.com`, `RTA_RELAY_TRUSTED_PROXIES=127.0.0.1/32,::1/128`. The public relay does **not** set `RTA_RELAY_CONNECT_KEY`. It speaks plain HTTP on loopback only; Caddy terminates the origin TLS with its internal CA (Cloudflare Full).
- **Caddy**: the block from `deploy/rtasales-mcp-tunnel.caddy` serves `mcp.rtasales.com` (internal TLS, no `encode`, `flush_interval -1`, WebSocket-friendly, Cloudflare-aware client IP handling) and proxies it to `127.0.0.1:8790`. Existing `rtasales.com` / `www.rtasales.com` blocks keep serving `rta-web`.
- **Cloudflare DNS** (proxied, orange cloud): the `A mcp` and `AAAA mcp` records point at the web host. No wildcard record is needed. Keep caching off and WebSockets enabled (default).
- **Admin dashboard**: `https://mcp.rtasales.com/admin` (token-protected; see [Admin dashboard](#admin-dashboard)). The operator token lives in `/etc/rta-relay.env` as `RTA_RELAY_ADMIN_TOKEN`; bans and audit events persist in `/var/lib/rta-relay/admin-state.json` next to the OAuth state file.
- **Abuse limits**: connector registrations are rate limited per client IP (burst 20, 20/min), at most `--max-tunnels-per-ip` (default 32) tunnels are owned by one IP, and the OAuth endpoints (`/register`, `/authorize`, `/token`) are rate limited per IP (burst 120, 120/min); IPv6 clients are limited per /64. The admin dashboard adds IP/CIDR bans and per-client/tunnel token revocation on top.

Run the local connector next to the local MCP server (see `bin/rta-tunnel.exe`):

```powershell
.\bin\rta-tunnel.exe --relay https://mcp.rtasales.com --upstream http://127.0.0.1:8788
```

Only self-hosted relays that set `--connect-key` need `--connect-key` / `RTA_TUNNEL_CONNECT_KEY`.

The connector prints its session pairing code and `rta-tunnel: public MCP URL: https://mcp.rtasales.com/mcp`. The desktop app's MCP Relay page uses the same relay URL and shows the same shared URL. Redeploy the relay with `scripts/deploy-mcp-relay.ps1`.

```
Cloud AI client ──HTTPS──▶ Cloudflare edge ──HTTPS──▶ Caddy ──HTTP──▶ rta-relay
  https://mcp.rtasales.com/mcp                                         │ outbound WebSocket (wss)
                                                                       ▼
                                          rta-tunnel ──HTTP──▶ rta-mcp (127.0.0.1:8788)
```

## Design

- **One public MCP endpoint**: `https://<relay-host>/mcp` is the single protected resource. Every connector publishes itself at that URL; no per-tunnel subdomain or path is part of the client configuration.
- **Relay as OAuth 2.1 authorization server**: the relay serves RFC 9728 protected-resource metadata (`/.well-known/oauth-protected-resource`, `/.well-known/oauth-protected-resource/mcp`), RFC 8414 authorization-server metadata (`/.well-known/oauth-authorization-server`, `/.well-known/openid-configuration`), dynamic client registration (`POST /register`), the login/consent page (`GET/POST /authorize`) and the token endpoint (`POST /token`, authorization code + PKCE S256 and refresh tokens). Access tokens are opaque and bound to the session matched at login; `POST /mcp` with a valid `Authorization: Bearer <token>` is forwarded to that session's connector, any other request gets `401` with `WWW-Authenticate: Bearer resource_metadata=...`.
- **Session pairing code**: each connector derives an 8-character code from its tunnel credentials (`SessionCodeFor` in `internal/mcptunnel`) and presents it in `X-Session-Code` when it connects (the relay stores only its SHA-256). The login page never lists connected sessions or device names: it only asks for the pairing code. On approval the relay looks up the connected session whose stored code hash matches and binds the issued authorization code to it; five wrong codes discard the consent request. Pairing always requires the code (there is no remembered-browser bypass).
- **Local MCP authentication**: the relay consumes its own bearer token and marks the forwarded request (`X-Rta-Relay-Session`). The connector supplies the local `rta-mcp` credential: either the static `--upstream-token` (`rta-mcp --auth-token`) or, when that is not configured, an automatically obtained local OAuth token. For the automatic mode the connector registers itself with the local server, approves its own consent request (a static PIN is required only if the local server enforces one, in which case pass `--upstream-token`), exchanges the code and refreshes on expiry or when the local server restarts. The relay token is never forwarded to the local server and the marker never reaches it.
- **Outbound WebSocket**: the connector connects to `wss://<relay>/api/tunnels/<id>/connect` with `Authorization: Bearer <secret>` (and `X-Relay-Key` when the relay sets `--connect-key`). The relay authenticates the SHA-256 of the secret and keeps it in memory only.
- **Frames**: text JSON frames. Relay → connector: `ready`, `request`, `cancel`; connector → relay: `response`, `body` (32 KiB chunks, streamed and flushed), `error`. Request bodies are buffered whole up to 4 MiB; responses stream, so SSE and long tool calls flush progressively.
- **Reconnect**: the connector retries with 1 s → 30 s backoff and pings every 25 s. Reconnecting with the same id/secret replaces the previous connection (the old one is closed with WebSocket status 1008).
- **Trusted proxies**: `CF-Connecting-IP`, `X-Forwarded-For` and `X-Forwarded-Proto` are honored only when the TCP peer is in `--trusted-proxies` or Cloudflare's published ranges (`--cdn cloudflare`).
- **Legacy host-per-tunnel mode (optional)**: with `--tunnel-domain mcp.example.com` and no `--public-host`, tunnel `abc` is served at `https://abc.mcp.example.com/` with its own origin and the local server's own OAuth flow. It needs a wildcard DNS record and certificate and is not used by the rtasales.com deployment.

## Relay deployment

Build:

```sh
go build -o bin/rta-relay ./cmd/rta-relay
go build -o bin/rta-tunnel ./cmd/rta-tunnel
```

### Option A — Cloudflare CDN + TLS at the origin (recommended)

1. Create one proxied DNS record: `mcp.example.com` → origin (orange cloud). No wildcard is needed.
2. Put the relay behind a loopback TLS reverse proxy such as Caddy (`tls internal` works with Cloudflare SSL mode **Full**; Full (strict) needs a Cloudflare Origin CA or public certificate). See `deploy/rtasales-mcp-tunnel.caddy` for a Caddy block that disables compression, flushes immediately for SSE, keeps WebSockets alive across reloads, and only trusts `CF-Connecting-IP` from Cloudflare ranges.
3. Run the relay on loopback:

   ```sh
   rta-relay \
     --listen 127.0.0.1:8790 \
     --public-host mcp.example.com \
     --trusted-proxies 127.0.0.0/8,::1/128 \
     --connect-key "$RTA_RELAY_CONNECT_KEY"
   ```

   Alternatively let the relay terminate TLS itself with `--tls-cert`/`--tls-key` on `0.0.0.0:443`, `--cdn cloudflare` to trust Cloudflare edge ranges, and bind `mcp.example.com` DNS (no wildcard needed).
4. In Cloudflare: WebSockets are enabled by default; keep caching disabled for `mcp.example.com`. Cloudflare's default proxy read timeout is 100 seconds — a single MCP tool call that produces no response bytes for longer than that is cut off at the edge. The relay streams headers and chunks as soon as the upstream emits them, so long-running tools stay alive as long as they send something or the client tolerates the edge timeout.
5. Optionally run `cloudflared tunnel` instead of exposing the origin: point the tunnel ingress at `http://127.0.0.1:8790` and run the relay without `--tls-cert`.

### Option B — Direct TLS without a CDN

Point `mcp.example.com` (single A/AAAA record) at the host and give the relay a certificate for that name:

```sh
rta-relay \
  --listen 0.0.0.0:443 \
  --public-host mcp.example.com \
  --tls-cert /etc/rta-relay/fullchain.pem \
  --tls-key /etc/rta-relay/privkey.pem \
  --connect-key "$RTA_RELAY_CONNECT_KEY"
```

The relay speaks TLS 1.2+ and refuses to serve plain HTTP on a non-loopback address unless `--allow-plain-http` is passed explicitly.

### Relay flags

| Flag | Env | Default | Description |
| --- | --- | --- | --- |
| `--listen` | `RTA_RELAY_LISTEN` | `127.0.0.1:8790` | Listen address. `:443` when serving TLS directly to the internet. |
| `--public-host` | `RTA_RELAY_PUBLIC_HOST` | handshake `Host` | Shared host[:port] serving every tunnel at `https://<public-host>/mcp` with the OAuth pairing-code login, e.g. `mcp.rtasales.com`. |
| `--tunnel-domain` | `RTA_RELAY_TUNNEL_DOMAIN` | — | Legacy host-per-tunnel DNS suffix, e.g. `mcp.example.com` → `https://abc.mcp.example.com/` (ignored when `--public-host` is set). |
| `--public-scheme` | `RTA_RELAY_PUBLIC_SCHEME` | `https` | Scheme in public URLs and fallback `X-Forwarded-Proto`. |
| `--tls-cert` / `--tls-key` | `RTA_RELAY_TLS_CERT` / `RTA_RELAY_TLS_KEY` | — | PEM certificate chain and key. Set both or neither. |
| `--cdn` | `RTA_RELAY_CDN` | — | `cloudflare` trusts Cloudflare edge ranges for client IP / scheme headers. |
| `--trusted-proxies` | `RTA_RELAY_TRUSTED_PROXIES` | — | Extra trusted proxy CIDRs (comma separated), e.g. `127.0.0.0/8`. |
| `--connect-key` | `RTA_RELAY_CONNECT_KEY` | — | Shared key (16+ chars) required as `X-Relay-Key` to register/connect a tunnel. Leave unset for an open public relay (like `mcp.rtasales.com`); set it for a private/self-hosted relay so strangers cannot allocate tunnels. |
| `--admin-token` | `RTA_RELAY_ADMIN_TOKEN` | — | Bearer token (24+ chars, no whitespace) that unlocks `/admin` and its JSON API. Leave unset to disable the admin surface entirely (it then answers `404`). |
| `--state-file` | `RTA_RELAY_STATE_FILE` | — (in-memory) | JSON file (mode `0600`) persisting dynamic clients, pending consents, one-time codes, access/refresh tokens and the signing key across relay restarts. The systemd unit sets `/var/lib/rta-relay/oauth-state.json`. |
| `--max-tunnels` | `RTA_RELAY_MAX_TUNNELS` | `1024` | Maximum registered tunnels. |
| `--max-tunnels-per-ip` | `RTA_RELAY_MAX_TUNNELS_PER_IP` | `32` | Maximum registered tunnels owned by one client IP. |
| `--max-inflight` | `RTA_RELAY_MAX_INFLIGHT` | `32` | Maximum concurrent forwarded requests per tunnel. |
| `--allow-plain-http` | `RTA_RELAY_ALLOW_PLAIN_HTTP` | `false` | Permit plain HTTP on a non-loopback listen address (not recommended). |

Control endpoints:

- `GET /api/health` → `{"ok":true,"tunnels":N,"connected":M}`
- `GET /api/tunnels/{id}/connect` → WebSocket upgrade for connectors (`Authorization: Bearer <secret>`, optional `X-Relay-Key`, `X-Session-Code`, `X-Session-Name`)

Shared-host endpoints (when `--public-host` is set or no `--tunnel-domain` is given):

- `POST /mcp` (also `GET`/`DELETE` for Streamable HTTP streams) — requires a relay bearer token
- `GET /` — small human-readable page explaining how to connect and how many sessions are online
- `GET /.well-known/oauth-protected-resource[/mcp]`, `GET /.well-known/oauth-authorization-server`, `GET /.well-known/openid-configuration`
- `POST /register`, `GET/POST /authorize`, `POST /token`
- `/admin`, `/admin/app.js`, `/admin/app.css` and `/admin/api/*` — admin dashboard and management API (only when `--admin-token` is set; see below)

## Admin dashboard

Setting `--admin-token` / `RTA_RELAY_ADMIN_TOKEN` enables a small operator dashboard at `https://<public-host>/admin` plus the JSON API it calls. Open the page, paste the token (kept in the tab's `sessionStorage` only), and the page refreshes every 5 seconds while visible. The console has a sidebar (總覽, Sessions, OAuth 用戶端, 授權 Token, 封鎖名單, 事件紀錄), search and status filters, per-row action menus with confirmation dialogs, light/dark themes and a phone layout that turns tables into stacked cards.

What it manages:

- **Overview**: connected/registered tunnels, OAuth clients, pending consents/codes, active access/refresh grants, ban count, uptime, and since-start counters (`tunnel_connect`, `clients_registered`, `authorize_get`, `authorize_approved`, `authorize_denied`, `authorize_code_rejected`, `token_issued`, `token_refreshed`, `mcp_requests`, `rate_limited`, `blocked_requests`).
- **Tunnels (sessions)**: id, connector-supplied session name (operator-only; the login page still never lists it), online state, owner IP, created/last-seen times and grant counts. Actions: **disconnect** (closes the active connector socket; the connector may reconnect), **delete** (removes the tunnel registration, closes the socket and revokes its access/refresh tokens and pending authorization codes), **ban IP**.
- **OAuth clients**: name, id, redirect URIs, registration time and grant counts — never the client secret. Actions: **revoke grants** (all access/refresh tokens and pending codes for that client) and **delete client** (also drops its pending consents; the client must register again).
- **Grants**: access/refresh token metadata — kind, client, bound session, scope, expiry and a short SHA-256 fingerprint of the token. Token values are never returned.
- **Bans**: per-IP or CIDR bans with an optional reason. Banning an address immediately closes and deletes every tunnel owned by an address inside the range, revokes their grants, and refuses future connector connects, OAuth requests (`/register`, `/authorize`, `/token`) and forwarded `/mcp` traffic from that range (`403 access_denied`). Bans are persistent (`admin-state.json`) and can be lifted with **unban**.
- **Audit events**: newest-first log (persisted; the last 500 admin actions plus the last 200 of each public event type, so public traffic cannot push admin actions out) of tunnel connects/disconnects, client registrations, pairing approvals/denials/rejections, token issuance/refresh and every admin action, each with time, client IP, tunnel/client ids and a short message. Events never contain tokens, pairing codes, connector secrets or client secrets.

API (all under `/admin/api/`, JSON, `Authorization: Bearer <admin-token>` required; `401` with `WWW-Authenticate: Bearer` otherwise):

| Method & path | Purpose |
| --- | --- |
| `GET /admin/api/overview` | Counters and live counts. |
| `GET /admin/api/tunnels` | List registered tunnels. |
| `POST /admin/api/tunnels/{id}/disconnect` | Close the active connector connection. |
| `POST /admin/api/tunnels/{id}/delete` | Delete tunnel + revoke its grants. |
| `GET /admin/api/clients` | List OAuth clients (no secrets). |
| `POST /admin/api/clients/{id}/revoke` | Revoke a client's tokens/codes (keeps the registration). |
| `POST /admin/api/clients/{id}/delete` | Delete the client registration and all its grants/consents. The id is remembered and refused, so the client must register again. |
| `GET /admin/api/grants` | List access/refresh grants (metadata + fingerprint). |
| `POST /admin/api/revoke` | Body `{"clientId":"…"}` and/or `{"tunnelId":"…"}`; revokes matching grants/codes. |
| `GET /admin/api/bans` | List bans. |
| `POST /admin/api/bans` | Body `{"target":"203.0.113.7"}` or CIDR plus optional `"reason"`. |
| `POST /admin/api/unban` | Body `{"target":"…"}`. |
| `GET /admin/api/events?limit=N` | Audit events, newest first (default 200, max 500). |

Example:

```sh
curl -sS https://mcp.example.com/admin/api/overview \
  -H "Authorization: Bearer $RTA_RELAY_ADMIN_TOKEN"
curl -sS https://mcp.example.com/admin/api/bans \
  -H "Authorization: Bearer $RTA_RELAY_ADMIN_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"target":"203.0.113.0/24","reason":"abuse"}'
```

The dashboard HTML/JS/CSS is public shell code without any data; every API call needs the token, which is compared against a SHA-256 verifier in constant time. Failed admin auth attempts are throttled per IP (burst 10, 10/min); unauthenticated admin requests are limited to 120/min per IP and requests with a valid token to 1200/min. The admin API is exempt from IP bans so the operator cannot lock themselves out. Bans and admin actions are written immediately, public events within about two seconds, to `admin-state.json` next to `--state-file` (mode `0600`, atomic rename); without a state file they live in memory only.

## Connector usage

Start the local MCP server in HTTP mode and the connector next to it:

```sh
rta-mcp --transport http --addr 127.0.0.1:8788 --path /mcp

rta-tunnel --relay https://mcp.example.com \
  --upstream http://127.0.0.1:8788 \
  --connect-key "$RTA_TUNNEL_CONNECT_KEY"
```

If the local MCP server was started with `--auth-token` (or the desktop app's MCP token is set), pass the same value as `--upstream-token`; otherwise the connector obtains a local OAuth token automatically.

On first run `rta-tunnel` generates a random session id and a 256-bit secret, saves them to the state file (mode `0600`, default `<user config dir>/RTA Excel Filler/mcp-tunnel.json`) and prints the pairing code and public URL:

```
rta-tunnel: session pairing code: ABCD-EFGH (enter it on the relay login page to authorize this session)
rta-tunnel: public MCP URL: https://mcp.example.com/mcp
```

Later runs reuse the saved credentials for the same relay, so both the pairing code and the client's MCP URL stay the same across restarts and reconnects. `--reset` discards them and registers a new session id and pairing code (the shared MCP URL does not change; tokens already issued for the old session stop working, so authorize the session again in the client).

### Connector flags

| Flag | Env | Default | Description |
| --- | --- | --- | --- |
| `--relay` | `RTA_TUNNEL_RELAY` | — (required) | Relay origin, `https://mcp.example.com` (or `wss://`, or `http://127.0.0.1:8790` for loopback development). |
| `--upstream` | `RTA_TUNNEL_UPSTREAM` | `http://127.0.0.1:8788` | Local MCP HTTP origin to expose. |
| `--upstream-token` | `RTA_TUNNEL_UPSTREAM_TOKEN` | — | Static bearer token/PIN of the local MCP server (`rta-mcp --auth-token`). When empty, the connector obtains a local OAuth token automatically. |
| `--session-name` | `RTA_TUNNEL_SESSION_NAME` | local host name | Connector label kept for diagnostics; the login page never displays it. |
| `--id` / `--secret` | `RTA_TUNNEL_ID` / `RTA_TUNNEL_SECRET` | saved or generated | Explicit session credentials; must be given together and are persisted to the state file. |
| `--connect-key` | `RTA_TUNNEL_CONNECT_KEY` | — | `X-Relay-Key` matching the relay's `--connect-key`. |
| `--state` | `RTA_TUNNEL_STATE` | user config dir + `RTA Excel Filler/mcp-tunnel.json` | Credential state file. |
| `--mcp-path` | `RTA_TUNNEL_MCP_PATH` | `/mcp` | MCP endpoint path appended to the printed public URL. |
| `--reset` | `RTA_TUNNEL_RESET` | `false` | Discard saved credentials and generate new ones (new session id + pairing code). |

## Client configuration

Register the shared URL as a remote MCP server in the AI client:

- URL: `https://mcp.example.com/mcp`
- Transport: Streamable HTTP
- OAuth: the client discovers the relay's metadata at `https://mcp.example.com/.well-known/oauth-protected-resource/mcp` and `https://mcp.example.com/.well-known/oauth-authorization-server`, registers dynamically, and opens the relay's login page. On that page the user types the pairing code shown on the computer that started the relay session (`XXXX-XXXX`) and approves; the relay matches the code to that connected session. The login page does not list session names or ids. The client stores the resulting token and never needs to change its URL when sessions restart or new sessions appear.

Login page conveniences:

- **No online session yet**: the page refreshes itself every 5 seconds until a connector appears, instead of dead-ending.
- **Stale or expired forms**: an expired consent form is transparently re-issued; an unknown dynamic client id is re-adopted as a public PKCE client bound to the presented redirect URI; pending consents survive relay restarts when a state file is set.
- **Landing page**: opening `https://mcp.example.com/` in a browser shows the same URL and steps instead of a 404, plus the number of connected sessions (never their names).

## Security notes

- Run the relay only with TLS (directly, or via a CDN/reverse proxy that terminates TLS and keeps the origin on loopback/TLS). Connector secrets travel in the WebSocket handshake `Authorization` header.
- Open public relays (`mcp.rtasales.com`) do not set `--connect-key`; private/self-hosted relays should set it (16+ chars, sent as `X-Relay-Key`) so strangers cannot allocate tunnels. Tunnel registrations are rate-limited per client IP (burst 20, 20/min), capped per IP by `--max-tunnels-per-ip` (default 32), and capped globally by `--max-tunnels` (default 1024).
- OAuth endpoints (`POST /register`, `GET/POST /authorize`, `POST /token`) are rate-limited per client IP (burst 120, 120/min). Five wrong pairing codes discard the pending consent request.
- The admin API is disabled unless `--admin-token` is set (24+ chars). The token is required as a Bearer header on every `/admin/api/*` call, never embedded in the dashboard assets or written to logs, and failed auth attempts are rate-limited (burst 10, 10/min per IP). The dashboard page is served with `script-src 'self'`/`default-src 'none'` CSP and no `form-action`, and renders attacker-controlled strings (client names, redirect URIs) with `textContent` only.
- IP/CIDR bans are enforced on connector connects, OAuth endpoints and forwarded `/mcp` requests (including legacy host-per-tunnel hosts); banning also kicks and deletes matching tunnels and revokes their grants. The admin endpoints themselves are exempt from bans but still token-protected and rate-limited.
- The relay stores only the SHA-256 of each tunnel secret and pairing code; tunnel records live in memory (and vanish 10 minutes after going offline). OAuth clients, pending consents, codes and access/refresh tokens are persisted when `--state-file` is set (mode `0600`, atomic rename).
- Authorizing a session always requires its pairing code. The login page never lists connected sessions, tunnel ids or device names — it only shows how many sessions are online. The relay looks up the online session whose stored pairing-code hash matches and binds the issued token to it.
- Requests are size-limited (4 MiB body, 32 concurrent in-flight per tunnel, 32 MiB queued response buffer); exceed them and the relay answers 413/503/502 with a JSON `{"error","message"}` body. Hop-by-hop headers and `Connection`-listed headers are stripped in both directions; `Strict-Transport-Security` is added on HTTPS responses. Client-supplied `Authorization` and `X-Rta-Relay-Session` headers are replaced/consumed by the relay before forwarding.
- The relay token is never sent to the local MCP server; the connector authenticates locally with `--upstream-token` or its own local OAuth token.
- `rta-mcp` disables the MCP SDK's loopback-only Host check when mounted with `RegisterHTTP`, because behind the tunnel the legitimate Host is the public relay host; its OAuth protection middleware still guards the local MCP endpoint.
- The consent/login pages (relay and local MCP server) deliberately omit a `form-action` CSP directive: Chromium applies `form-action` to redirects after a form submission, which blocked the `302` back to the client's `redirect_uri` and made the Approve button appear dead. Everything else stays locked down (`default-src 'none'`, `frame-ancestors 'none'`, `base-uri 'none'`).

## Limitations

- Without a state file (`--state-file`), restarting `rta-relay` drops OAuth clients, consents, codes and issued tokens, so AI clients must repeat the OAuth login (URL stays the same; opening authorize with a stale client id is re-adopted, and the pairing code is always required). Tunnel registrations always live in memory; connectors reconnect automatically with the same credentials. With the state file set (as in `deploy/rta-relay.service`), issued refresh tokens and pending consent pages survive restarts and clients keep working without re-login.
- One active connector per session id; a second connection replaces the first.
- Request bodies are buffered before forwarding; request streaming and upstream WebSocket upgrades are not supported.
- Changing the secret of an existing session id while the relay retains the old record is rejected (`403`); use `--reset` for a new id.
- Edge timeouts (Cloudflare's 100 s read timeout by default) apply to long tool calls that send nothing.

## Local testing

```sh
# Terminal 1 — relay on loopback (plain HTTP is allowed for loopback)
rta-relay --listen 127.0.0.1:8790 --public-host mcp.test

# Terminal 2 — connector for a local MCP server
rta-tunnel --relay http://127.0.0.1:8790 --upstream http://127.0.0.1:8788 --state ./tmp/mcp-tunnel.json

# Terminal 3 — the shared MCP URL (returns 401 + OAuth metadata hint until authorized)
curl -sS -i -X POST http://127.0.0.1:8790/mcp \
  -H 'Host: mcp.test' \
  -H 'Content-Type: application/json' \
  -H 'Accept: application/json, text/event-stream' \
  -d '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}'
```

Run the tests with `go test -race ./internal/mcptunnel ./cmd/rta-relay ./cmd/rta-tunnel ./internal/mcpserver`.
