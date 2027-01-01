---
version: 1
slug: "internal-mcptunnel-admin-assets-admin-html"
primary_target: "internal/mcptunnel/admin_assets/admin.html"
related_targets: []
---

# Relay admin console (/admin)

- **Mode:** Operate
- **Audience:** the single operator (owner) of the public MCP relay `mcp.rtasales.com`. Desktop browser primary; phone must be comfortable for every job.
- **Jobs (confirmed):** ① confirm relay health and who is online, ② manage OAuth client authorizations, ③ incident response — disconnect a session, revoke grants, ban an IP/CIDR, ④ audit what happened.
- **Constraints:** served from embedded static assets (`admin.html`, `app.css`, `app.js`) under strict CSP (`default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; img-src 'self' data:; base-uri 'none'; form-action 'none'; frame-ancestors 'none'`); no inline scripts/styles/`style=` attributes; no external fonts or CDN; light + dark via `prefers-color-scheme`; Traditional Chinese copy; attacker-controlled strings rendered via `textContent` only; existing `/admin/api/*` contract unchanged.
- **Decision round:** round key `b1cbb91aa460d3bb683d18a094ad43c7`; the operator deliberately chose the canon, "The category standard" (the 4th card), over the four non-declined directions.
- **Quality bar (chosen by the user):** Stripe Dashboard, Linear, Vercel — the category standard executed at that craft level; conventions embraced without irony or smuggled quirk.

## Direction contract

**THESIS:** The relay console as the best-behaved version of the admin category: a calm sidebar-and-table workspace where status, consequence and remedy read in one pass. It refuses the sloppy template's noise and refuses any themed costume; familiarity is the point and polish is the difference.

**OWN-WORLD:** Cool neutral ground (#f6f7f9 light / #0e1116 dark) with white surfaces, one hairline border and a soft low shadow; a single blue accent for primary actions, selection and focus (solid fills #2563eb / #dc2626 in both themes so white button text stays AA); state colour only where it means something (green online, amber warning, red danger/banned, slate offline). One system sans stack; fixed rem scale with ≥1.25 steps (14px body, 18px section titles, 24px page title); tabular numerals; 8px spacing grid; 8–12px radii. Only standard controls: sidebar nav, top bar, cards, tables, pills, menus, dialogs, toasts; row actions grow to 44px tap targets on phones.

**STORY:** Within one viewport the operator knows the relay is up, which sessions are online and whether anything needs attention; every abnormal row offers its remedy (disconnect, revoke, ban) where the problem is, one confirmation away, with immediate feedback; clients, grants, bans and audit events are one sidebar click away in the same grammar.

**FIRST VIEWPORT:** 1440×900: a fixed 232px white sidebar (brand mark, six nav items with live counts, live-update status at the foot); a header line with "總覽" title, subtitle and secondary 重新整理 / 登出; a row of four white metric cards (上線 Sessions 2/3, 已授權 Token 3/5, OAuth 用戶端 4, 封鎖名單 1); below, a two-column split — left: "上線中的 Sessions" table with status pill, mono IP, grant counts and row actions (中斷 / ⋯), above a two-column "自啟動累計" panel; right: "最近事件" activity list with tone icon, meta and relative time. Row actions are the primary actions in the viewport.

**FORM:** Canon standing exit — the category standard chosen on purpose; round seed:44731f73fbdf5200.

**FINISH:** "unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance"
