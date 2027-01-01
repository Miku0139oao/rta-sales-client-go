# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

- **Primary (confirmed 2027-01-01):** the single operator of the public MCP relay at `mcp.rtasales.com` — the project owner running the relay. Opens `/admin` from a desktop browser and must also be able to operate comfortably on a phone.
- **Indirect:** AI clients (ChatGPT, Claude, Microsoft Copilot, …) and desktop-app / `rta-tunnel` connectors that use the relay; they never see the admin surface.

## Product Purpose

The relay (`rta-relay`) exposes each user's local RTA MCP server to cloud AI clients through one shared public HTTPS endpoint (`https://mcp.rtasales.com/mcp`) without opening inbound ports. The admin dashboard at `/admin` is the operator's control room for that host: confirm the relay is healthy and which sessions are online, manage OAuth clients and token grants, cut off or ban abusers, and audit what happened. Success means the operator can answer "is it healthy, who is connected, what happened, and can I stop this now" within seconds, on desktop or phone.

## Positioning

An open public relay where authorization is gated by a per-session pairing code the desktop app already shows — no session list is ever exposed publicly. The admin surface is a private, token-protected operator tool, not a multi-tenant SaaS console.

## Operating Context

- Single admin token (`RTA_RELAY_ADMIN_TOKEN`, 24+ chars), pasted once per browser tab; kept in `sessionStorage` only.
- Used ad hoc: a quick glance (health / online sessions), occasional authorization cleanup, and incident response (disconnect a session, revoke a client, ban an IP/CIDR) — often from a phone.
- Data refreshes every 5 s; bans and audit events persist in `admin-state.json`; counters reset on relay restart.
- Named in the operator's four core jobs (confirmed 2027-01-01): ① confirm relay health and who is online, ② manage AI client authorizations, ③ incident response — disconnect and ban, ④ audit what happened.

## Capabilities and Constraints

- Served by the Go relay as three embedded static assets (`admin.html`, `admin.css`, `admin.js`) under a strict CSP: `default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; img-src 'self' data:; base-uri 'none'; form-action 'none'; frame-ancestors 'none'`. No inline scripts, inline styles or inline `style=` attributes; inline SVG markup in HTML is not allowed by this build's conventions (icons are drawn in JS).
- No external fonts, CDNs, images or build step: everything is hand-written, offline-capable and embedded in the binary.
- Admin JSON API under `/admin/api/*` with Bearer auth; events never contain tokens, pairing codes or secrets; attacker-controlled strings (client names, redirect URIs) must render safely via `textContent`.
- Light and dark (`prefers-color-scheme`) themes; Traditional Chinese UI copy.
- Existing API contract and admin capabilities must keep working: overview counters, tunnels (disconnect / delete), clients (revoke / delete), grants (revoke by client/tunnel), bans (IP/CIDR add / remove), events (filterable audit log).

## Brand Commitments

- Product name **RTA Relay**; Traditional Chinese interface copy (the operator's language).
- Part of the RTA desktop app family — the admin page should feel like the same product family, not a stranger's template (inferred from the product name; no formal brand guidelines exist in the repo).
- **Standing preference (confirmed 2027-01-01):** for the relay admin console the operator deliberately chose the category-standard admin pattern (sidebar, cards, tables, dialogs) over themed directions; execute familiar conventions at top craft without irony or smuggled quirk. Quality bar named by the operator: **Stripe Dashboard, Linear, Vercel**.

## Evidence on Hand

- Backend and API: `internal/mcptunnel/admin.go`, `internal/mcptunnel/relay.go`, `internal/mcptunnel/oauth.go`.
- API and security documentation: `docs/public-mcp-relay.md` (section "Admin dashboard").
- Current dashboard implementation (to be replaced): `internal/mcptunnel/admin_assets/admin.{html,css,js}`.
- No real production data may be embedded; demo data is synthetic.

## Product Principles

1. **Answer first.** Health, online sessions and anything requiring action are visible before any click.
2. **Fast when it's urgent.** Disconnect / revoke / ban are reachable in one step from the row showing the problem, with confirmation and clear feedback.
3. **Nothing leaks.** The UI never shows secrets; the page assumes every string from the API may be hostile.
4. **Phone is not an afterthought.** Every job works at ~390 px wide without pinch-zoom.
5. **One operator, low ceremony.** No roles, no onboarding tours, no dashboards-within-dashboards.

## Accessibility & Inclusion

- Keyboard operable (focus-visible rings, native controls), semantic tables/labels, `prefers-reduced-motion` respected.
- Text contrast meets WCAG AA in both light and dark themes.
