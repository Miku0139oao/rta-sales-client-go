---
name: RTA Relay Admin Console
description: The category-standard relay admin console — cool neutral canvas, white surfaces, one signal blue, state colour only for state, done at Stripe / Linear / Vercel craft.
colors:
  canvas: "#f6f7f9"
  surface: "#ffffff"
  surface-alt: "#f9fafb"
  surface-sunken: "#f3f4f6"
  hairline: "#e5e7eb"
  hairline-strong: "#d1d5db"
  ink: "#111827"
  ink-muted: "#4b5563"
  ink-subtle: "#6b7280"
  ink-faint: "#9ca3af"
  neutral-wash: "#f3f4f6"
  neutral-ink: "#4b5563"
  accent: "#2563eb"
  accent-ink: "#1d4ed8"
  accent-wash: "#eff6ff"
  accent-line: "#bfdbfe"
  accent-fill: "#2563eb"
  accent-fill-hover: "#1d4ed8"
  ok: "#059669"
  ok-ink: "#047857"
  ok-wash: "#ecfdf5"
  ok-line: "#a7f3d0"
  warn-ink: "#b45309"
  warn-wash: "#fffbeb"
  warn-line: "#fde68a"
  danger: "#dc2626"
  danger-ink: "#b91c1c"
  danger-wash: "#fef2f2"
  danger-line: "#fecaca"
  danger-fill: "#dc2626"
  danger-fill-hover: "#b91c1c"
typography:
  display:
    fontFamily: '-apple-system, BlinkMacSystemFont, "Segoe UI", "Noto Sans TC", "PingFang TC", "Microsoft JhengHei", Roboto, "Helvetica Neue", Arial, sans-serif'
    fontSize: "28px"
    fontWeight: 700
    lineHeight: 1.25
    letterSpacing: "-0.02em"
  title:
    fontFamily: '-apple-system, BlinkMacSystemFont, "Segoe UI", "Noto Sans TC", "PingFang TC", "Microsoft JhengHei", Roboto, "Helvetica Neue", Arial, sans-serif'
    fontSize: "24px"
    fontWeight: 700
    lineHeight: 1.25
    letterSpacing: "-0.015em"
  heading:
    fontFamily: '-apple-system, BlinkMacSystemFont, "Segoe UI", "Noto Sans TC", "PingFang TC", "Microsoft JhengHei", Roboto, "Helvetica Neue", Arial, sans-serif'
    fontSize: "18px"
    fontWeight: 600
    lineHeight: 1.35
    letterSpacing: "-0.01em"
  body:
    fontFamily: '-apple-system, BlinkMacSystemFont, "Segoe UI", "Noto Sans TC", "PingFang TC", "Microsoft JhengHei", Roboto, "Helvetica Neue", Arial, sans-serif'
    fontSize: "14px"
    fontWeight: 400
    lineHeight: 1.5
  control:
    fontFamily: '-apple-system, BlinkMacSystemFont, "Segoe UI", "Noto Sans TC", "PingFang TC", "Microsoft JhengHei", Roboto, "Helvetica Neue", Arial, sans-serif'
    fontSize: "13.5px"
    fontWeight: 400
    lineHeight: 1.4
  label:
    fontFamily: '-apple-system, BlinkMacSystemFont, "Segoe UI", "Noto Sans TC", "PingFang TC", "Microsoft JhengHei", Roboto, "Helvetica Neue", Arial, sans-serif'
    fontSize: "13px"
    fontWeight: 600
    lineHeight: 1
  caption:
    fontFamily: '-apple-system, BlinkMacSystemFont, "Segoe UI", "Noto Sans TC", "PingFang TC", "Microsoft JhengHei", Roboto, "Helvetica Neue", Arial, sans-serif'
    fontSize: "12.5px"
    fontWeight: 400
    lineHeight: 1.45
  mono:
    fontFamily: 'ui-monospace, SFMono-Regular, "SF Mono", Menlo, Consolas, "Liberation Mono", monospace'
    fontSize: "12.5px"
    fontWeight: 400
    lineHeight: 1.45
rounded:
  xs: "4px"
  sm: "6px"
  md: "8px"
  popover: "10px"
  lg: "12px"
  dialog: "14px"
  xl: "16px"
  full: "999px"
spacing:
  xs: "4px"
  sm: "8px"
  md: "12px"
  lg: "16px"
  xl: "20px"
  2xl: "24px"
  3xl: "32px"
  4xl: "56px"
components:
  button-primary:
    backgroundColor: "{colors.accent-fill}"
    textColor: "#ffffff"
    typography: "{typography.label}"
    rounded: "{rounded.md}"
    padding: "0 12px"
    height: "34px"
  button-primary-hover:
    backgroundColor: "{colors.accent-fill-hover}"
    textColor: "#ffffff"
  button-secondary:
    backgroundColor: "{colors.surface}"
    textColor: "{colors.ink}"
    typography: "{typography.label}"
    rounded: "{rounded.md}"
    padding: "0 12px"
    height: "34px"
  button-secondary-hover:
    backgroundColor: "{colors.surface-alt}"
    textColor: "{colors.ink}"
  button-danger:
    backgroundColor: "{colors.surface}"
    textColor: "{colors.danger-ink}"
    typography: "{typography.label}"
    rounded: "{rounded.md}"
    padding: "0 12px"
    height: "34px"
  button-danger-hover:
    backgroundColor: "{colors.danger-wash}"
    textColor: "{colors.danger-ink}"
  button-danger-solid:
    backgroundColor: "{colors.danger-fill}"
    textColor: "#ffffff"
    typography: "{typography.label}"
    rounded: "{rounded.md}"
    padding: "0 12px"
    height: "34px"
  button-danger-solid-hover:
    backgroundColor: "{colors.danger-fill-hover}"
    textColor: "#ffffff"
  button-ghost:
    backgroundColor: "transparent"
    textColor: "{colors.ink-muted}"
    typography: "{typography.label}"
    rounded: "{rounded.md}"
    padding: "0 12px"
    height: "34px"
  button-ghost-hover:
    backgroundColor: "{colors.surface-sunken}"
    textColor: "{colors.ink}"
  button-small:
    rounded: "{rounded.sm}"
    padding: "0 9px"
    height: "28px"
  button-icon-only:
    rounded: "{rounded.md}"
    padding: "0"
    width: "32px"
    height: "32px"
  button-icon-only-small:
    rounded: "{rounded.sm}"
    width: "28px"
    height: "28px"
  button-block:
    width: "100%"
    rounded: "{rounded.md}"
    height: "38px"
  input:
    backgroundColor: "{colors.surface}"
    textColor: "{colors.ink}"
    typography: "{typography.control}"
    rounded: "{rounded.md}"
    padding: "0 10px"
    height: "36px"
  field-label:
    textColor: "{colors.ink-muted}"
    typography: "{typography.caption}"
  switch:
    backgroundColor: "{colors.surface-sunken}"
    rounded: "{rounded.full}"
    width: "34px"
    height: "20px"
  switch-checked:
    backgroundColor: "{colors.accent}"
  segmented:
    backgroundColor: "{colors.surface-sunken}"
    rounded: "{rounded.md}"
    padding: "3px"
  segmented-item:
    textColor: "{colors.ink-muted}"
    rounded: "{rounded.sm}"
    padding: "0 12px"
    height: "28px"
  segmented-item-active:
    backgroundColor: "{colors.surface}"
    textColor: "{colors.ink}"
  nav-item:
    backgroundColor: "transparent"
    textColor: "{colors.ink-muted}"
    typography: "{typography.control}"
    rounded: "{rounded.md}"
    padding: "0 10px"
    height: "36px"
  nav-item-hover:
    backgroundColor: "{colors.surface-sunken}"
    textColor: "{colors.ink}"
  nav-item-active:
    backgroundColor: "{colors.accent-wash}"
    textColor: "{colors.accent-ink}"
  badge:
    backgroundColor: "{colors.surface-sunken}"
    textColor: "{colors.ink-muted}"
    rounded: "{rounded.full}"
    padding: "3px 7px"
  badge-danger:
    backgroundColor: "{colors.danger-wash}"
    textColor: "{colors.danger-ink}"
  link:
    textColor: "{colors.accent-ink}"
    typography: "{typography.label}"
  stat-card:
    backgroundColor: "{colors.surface}"
    textColor: "{colors.ink}"
    rounded: "{rounded.lg}"
    padding: "15px 18px 14px"
  stat-value:
    textColor: "{colors.ink}"
    typography: "{typography.display}"
  panel:
    backgroundColor: "{colors.surface}"
    rounded: "{rounded.lg}"
  panel-heading:
    textColor: "{colors.ink}"
    typography: "{typography.heading}"
  table-header-cell:
    backgroundColor: "{colors.surface-alt}"
    textColor: "{colors.ink-subtle}"
    padding: "9px 16px"
  table-cell:
    textColor: "{colors.ink}"
    typography: "{typography.control}"
    padding: "11px 16px"
  pill:
    backgroundColor: "{colors.neutral-wash}"
    textColor: "{colors.neutral-ink}"
    rounded: "{rounded.full}"
    padding: "0 8px"
    height: "22px"
  pill-ok:
    backgroundColor: "{colors.ok-wash}"
    textColor: "{colors.ok-ink}"
  pill-off:
    backgroundColor: "{colors.neutral-wash}"
    textColor: "{colors.neutral-ink}"
  pill-accent:
    backgroundColor: "{colors.accent-wash}"
    textColor: "{colors.accent-ink}"
  pill-info:
    backgroundColor: "{colors.warn-wash}"
    textColor: "{colors.warn-ink}"
  pill-danger:
    backgroundColor: "{colors.danger-wash}"
    textColor: "{colors.danger-ink}"
  row-menu:
    backgroundColor: "{colors.surface}"
    textColor: "{colors.ink}"
    rounded: "{rounded.popover}"
    padding: "4px"
  row-menu-item:
    textColor: "{colors.ink}"
    rounded: "{rounded.sm}"
    padding: "8px 9px"
  row-menu-item-hover:
    backgroundColor: "{colors.surface-sunken}"
    textColor: "{colors.ink}"
  row-menu-item-danger:
    textColor: "{colors.danger-ink}"
  row-menu-item-danger-hover:
    backgroundColor: "{colors.danger-wash}"
    textColor: "{colors.danger-ink}"
  dialog:
    backgroundColor: "{colors.surface}"
    textColor: "{colors.ink}"
    rounded: "{rounded.dialog}"
    padding: "22px"
    width: "min(440px, calc(100vw - 32px))"
  dialog-title:
    textColor: "{colors.ink}"
    typography: "{typography.heading}"
  toast:
    backgroundColor: "{colors.surface}"
    textColor: "{colors.ink}"
    rounded: "{rounded.popover}"
    padding: "10px 13px"
  login-card:
    backgroundColor: "{colors.surface}"
    rounded: "{rounded.xl}"
    padding: "28px"
    width: "min(420px, 100%)"
---

# Design System: RTA Relay Admin Console

## Overview

**Creative North Star: "The Category Standard"**

The relay console is the best-behaved version of the admin category: a sidebar, a title line, stat cards, data tables, a recent-activity panel, a native confirm dialog and toasts — assembled with the restraint of Stripe Dashboard, Linear and Vercel and the familiarity of the category itself. The operator chose this canon on purpose. Nothing on screen is a costume: no themed metaphor, no illustration, no hero, no texture, no second accent. Polish, not novelty, is what separates it from the template it replaced. Familiarity is the point; craft is the difference.

Health, consequence and remedy read in one pass. Cool neutral ground carries white surfaces, one hairline border and one low shadow; a single signal blue marks primary actions, selection and focus; green, amber and red appear only where they mean something — online, warning, danger or banned — and slate says offline. The same grammar (view header, toolbar, table card, row actions, ⋯ menu, confirm dialog, toast) holds for all six views, and on a phone every data table turns into a stack of key/value cards so the operator can disconnect, revoke or ban without pinch-zoom.

Deliberately rejected in the decision round: the themed directions (harbour-manifest stencil plates, patchbay label tape, timetable rack, lexicon page, high-density mosaic, coded record sleeve, darkroom exposure record) and any other costume; also rejected is the sloppy template's noise — extra colours, logos, ornaments, inconsistent spacing. The build ships as three embedded assets (`admin.html`, `admin.css`, `admin.js`; served at `/admin/app.css` and `/admin/app.js`) under a strict CSP: no external fonts, CDNs, images, inline styles or inline scripts, and Traditional Chinese copy throughout.

**Key Characteristics:**
- Cool-neutral canvas (`#f6f7f9`) with white surfaces, a 1px hairline and the smallest shadow that still reads as a card.
- One blue accent (`#2563eb` in light; `#4c8dff` focus and `#8ab4ff` accent text in dark); solid fills stay `#2563eb` / `#dc2626` in both themes so white text keeps AA.
- State colour only for state: green online and approval, amber warning, red danger or banned, slate offline — always with a word or icon.
- One system sans stack (Traditional Chinese + Latin) and one system mono stack with tabular numerals for IDs, IPs, URIs, counts and timestamps.
- Fixed type ramp: 14px body, 18px panel titles, 24px page titles, 28px stat values, a 12–13.5px control and caption cluster.
- 8px spacing grid with a 4px half-step; 232px sidebar; 16px gaps; radii 6 / 8 / 12 with 10, 14 and 16 for overlays and the login card.
- Every abnormal row's remedy is one click away in the row itself, one confirmation from done, reported by a toast.
- Phone is a first-class viewport: at ≤640px tables become stacked key/value cards and touch targets grow to 40–44px.
- No external assets; icons are 24×24 stroked SVG paths drawn from JS path data.

## Colors

A cool-neutral paper-and-ink grid lit by one signal blue; every other hue is a state signal with a job. The frontmatter records the light theme; the dark counterparts (`@media (prefers-color-scheme: dark)` on `:root`) are listed per token below and in the sidecar's `colorMeta.dark`. Dark is not a filter: the surface ladder lifts in four steps (`#0e1116` → `#151a21` → `#1a2029` → `#1f2630`), borders lighten instead of darkening, tinted washes become translucent rgba, shadows deepen to black, and accent and status hues switch to their lighter "ink" variants for text legibility.

### Primary — Signal Blue
- **Accent** (`--accent`, #2563eb, dark #4c8dff): the one accent hue. Focus outline, focus ring, checked switch, focused field border, active nav icon, `::selection`, caret.
- **Accent Ink** (`--accent-ink`, #1d4ed8, dark #8ab4ff): accent-coloured text on light grounds and on the soft wash — links ("查看全部", "全部事件"), the active nav label, the access-token pill, the default activity icon.
- **Accent Wash** (`--accent-wash`, #eff6ff, dark rgba(76,141,255,.14)): active nav background, default activity-icon tile, login radial glow.
- **Accent Line** (`--accent-line`, #bfdbfe, dark rgba(76,141,255,.38)): inset hairline of the accent pill.
- **Accent Fill** (`--accent-fill`, #2563eb) and **Accent Fill Hover** (`--accent-fill-hover`, #1d4ed8): the solid primary button fill, identical in the dark theme so white label text holds 5.17:1 and 6.7:1.

`--accent-hover` (#1d4ed8 light / #6aa1ff dark) is declared in `:root` but no shipped rule reads it; the interactive hover fill is `--accent-fill-hover`.

### Status — Reserved for State
- **OK** (`--ok`, #059669, dark #34d399), **OK Ink** (`--ok-ink`, #047857, dark #6ee7b7), **OK Wash** (`--ok-soft`, #ecfdf5, dark rgba(52,211,153,.12)), **OK Line** (`--ok-border`, #a7f3d0, dark rgba(52,211,153,.32)): online pill, live dot, success toast icon, approval and registration activity tiles.
- **Warn Ink** (`--warn-ink`, #b45309, dark #fcd34d), **Warn Wash** (`--warn-soft`, #fffbeb, dark rgba(251,191,36,.12)), **Warn Line** (`--warn-border`, #fde68a, dark rgba(251,191,36,.32)): the `info` pill (refresh tokens), warning activity tiles, warning dots. There is no solid warn fill and no `--warn` token.
- **Danger** (`--danger`, #dc2626, dark #f87171): danger dots, live-status error dot, danger button hover border. **Danger Ink** (`--danger-ink`, #b91c1c, dark #fca5a5), **Danger Wash** (`--danger-soft`, #fef2f2, dark rgba(248,113,113,.12)), **Danger Line** (`--danger-border`, #fecaca, dark rgba(248,113,113,.32)): error banner, form error, danger pill, danger menu items, outline danger button, error toast border.
- **Danger Fill** (`--danger-fill`, #dc2626) and **Danger Fill Hover** (`--danger-fill-hover`, #b91c1c): solid destructive buttons (ban submit, dialog confirm), identical in both themes; white text holds 4.83:1 and 6.47:1.

### Neutral — Cool Slate
- **Canvas** (`--bg`, #f6f7f9, dark #0e1116): page ground; the only large tinted area.
- **Surface** (`--surface`, #ffffff, dark #151a21): cards, panels, tables, sidebar, login card, inputs, menus, dialog, toasts.
- **Surface Alt** (`--surface-2`, #f9fafb, dark #1a2029): table header row, table row hover, skeleton highlight, control hover fill.
- **Surface Sunken** (`--surface-3`, #f3f4f6, dark #1f2630): segmented track, hover and active fills, code background, empty-state icon tile, unchecked switch track.
- **Hairline** (`--border`, #e5e7eb, dark #262d38) and **Hairline Strong** (`--border-strong`, #d1d5db, dark #333c49): 1px borders; strong is the hover border of inputs, selects and secondary buttons.
- **Ink** (`--ink`, #111827, dark #e6eaf0): headings, values, primary text.
- **Ink Muted** (`--ink-2`, #4b5563, dark #b3bcc9): secondary text, field labels, ghost buttons, login lede, dialog body.
- **Ink Subtle** (`--ink-3`, #6b7280, dark #8a94a3): captions, hints, table headers, placeholders, timestamps.
- **Ink Faint** (`--ink-4`, #9ca3af, dark #667080): non-text only — default 8px dots and the paused live dot.
- **Neutral Wash** (`--neutral-soft`, #f3f4f6, dark rgba(148,163,184,.12)) and **Neutral Ink** (`--neutral-ink`, #4b5563, dark #cbd5e1): the offline pill and neutral activity tiles; the dark theme keeps its own translucent wash instead of reusing `--surface-3`.

### Named Rules
**The One Blue Rule.** There is exactly one accent hue. It marks primary actions (`--accent-fill`), links and accent text (`--accent-ink`), focus (`--accent`), the active nav item and the checked switch. In dark theme accent ink, focus and selection tones lighten to `#4c8dff` / `#8ab4ff`; the solid fills do not change. Nothing else in any view is blue.

**The State Means Something Rule.** Green, amber and red appear only as state — online, warning or pending, danger, banned, failure — and always alongside a word or an icon; offline is slate neutral. Decorative use of a status hue is a bug.

**The Solid Fill Rule.** White text sits only on `#2563eb`, `#1d4ed8`, `#dc2626` or `#b91c1c` fills (5.17:1, 6.7:1, 4.83:1, 6.47:1), and those fills are identical in light and dark. Never put white text on a wash or a lighter tint, and never darken a fill token in dark mode.

## Typography

**Display / Body / Label-Mono Fonts:** One system sans stack — `-apple-system, BlinkMacSystemFont, "Segoe UI", "Noto Sans TC", "PingFang TC", "Microsoft JhengHei", Roboto, "Helvetica Neue", Arial, sans-serif` — renders Traditional Chinese and Latin in the same voice and is the only sans. One system mono stack — `ui-monospace, SFMono-Regular, "SF Mono", Menlo, Consolas, "Liberation Mono", monospace` — is reserved for identifiers and data (session IDs, IPs, URIs, client IDs, inline code). No webfonts and no external requests: the CSP forbids them and the CSS relies on OS fonts, which keeps the console native and the embedded file small.

### Hierarchy
- **Display** (700, 28px, line-height 1.25, tracking -0.02em): stat-card values only; drops to 24px at ≤920px. Tabular numerals.
- **Title** (700, 24px, line-height 1.25, tracking -0.015em): the one `<h1>` per view. The login card uses 22px / 700 / -0.01em for its own h1.
- **Heading** (600, 18px, line-height 1.35, tracking -0.01em): panel titles (`上線中的 Sessions`, `最近事件`, `自啟動累計`) and confirm-dialog titles.
- **Body** (400, 14px, line-height 1.5): base text. View subtitles are 13.5px ink-subtle, max 72ch; the login lede is 13.5px ink-muted, max 64ch.
- **Control** (400, 13.5px, line-height 1.4): table body text, row titles (13.5px / 600), inputs and selects (13.5px desktop, 14px / 40px tall on phones). Table header cells are 12px / 600 with 0.01em tracking, ink-subtle on surface-alt; sub-headers 11px / 500.
- **Label** (600, 13px, line-height 1): button labels; small buttons 12.5px; field labels 12.5px / 600 ink-muted; stat labels 13px / 500 ink-subtle; pills 12px / 600; sidebar badges 11.5px / 600 tabular.
- **Caption** (400, 12.5px, line-height 1.45): hints, cell subtitles, toolbar counts, activity meta; timestamps 12px; the `.small` utility is 12.5px.
- **Mono** (400, 12.5px, mono stack): IDs, IPs, URIs, short fingerprints and inline `<code>` (12.5px mono on surface-sunken, 4px radius, 1px 5px padding, ink-muted).

### Named Rules
**The One Stack Rule.** Two families, both system: the sans stack for everything readable, the mono stack with tabular numerals for identifiers and data. No display face, no webfont, no third family.

**The Tabular Rule.** Every number that can change under the 5-second poll — stat values, stat denominators, badges, counter values, toolbar counts, timestamps — carries `font-variant-numeric: tabular-nums` so digits never jitter.

**The No-Eyebrow Rule.** Hierarchy comes from size and weight (600 / 700 at tight negative tracking), never from uppercase tracked kickers, overlines or eyebrow labels above a title. Headings are plain nouns in the operator's language (`總覽`, `Sessions`, `封鎖名單`).

## Layout

The shell is a fixed 232px sidebar rail (`--sidebar-w`) of white surface with a 1px hairline on its right edge; the main column is offset by 232px and its `<main>` is capped at 1280px with 24px 32px 56px padding. The view header holds the 24px title and a ≤72ch subtitle on the left and two actions on the right: secondary `重新整理` (icon + label) and ghost `登出`.

The overview has a fixed reading order: a four-column stat row (16px gaps, 20px bottom margin), then a two-column grid `minmax(0, 1fr) 360px` with a 16px gap and top alignment. The left column stacks the "上線中的 Sessions" panel (open table, up to six online rows) above the "自啟動累計" panel (two-column counter grid, 11 counters); the right column is the "最近事件" activity panel (up to six events). The other five views share one layout: view header → toolbar (search plus segmented filter or event-type select, right-aligned count) → table card. Bans inserts a panel ban form above the table. Vertical rhythm is 16px between blocks (12px on phones).

- **Spacing rhythm:** 8px grid with a 4px half-step; observed steps 4, 8, 12, 16, 20, 24, 32, 56. Panel head 14px 18px; stat card 15px 18px 14px; table cells 11px 16px (headers 9px 16px); activity rows 12px 18px; toolbar gaps 10px, bottom margin 14px; main 24px 32px 56px desktop, 18px 16px 48px at ≤920px.
- **Widths:** main 1280px max; events panel 360px; search 240px basis, 360px max; login card `min(420px, 100%)`; dialog `min(440px, calc(100vw - 32px))`; row menu 188–280px; toast `min(380px, calc(100vw - 32px))`, full width inside 12px margins on phones.
- **Content measures:** subtitle 72ch, lede 64ch, empty-state hint 48ch; host-controlled strings wrap anywhere.
- **Breakpoints:** ≤1100px the overview two-column grid collapses to one, events panel ordered second; ≤920px the sidebar becomes a sticky top bar — brand and live/switch row on top, a horizontally scrolling tab nav (42px tall, 2px accent underline on the active tab, hidden scrollbar) below; stats go two-up, stat values 24px, the main offset is removed, and table min-widths still scroll inside `.table-wrap`; ≤640px `.rtable` tables become stacked key/value cards (see Components), header actions become two equal full-width buttons, segmented buttons 36px, menu items 44px min-height, toasts stretch edge to edge; ≤380px stats go single-column.

### Named Rules
**The Answer-First Rule.** The overview order never changes: health and online count (stat row), who is online and cumulative counters (left), what just happened (right), and each abnormal row's remedy in its own actions cell. Anything that pushes the stat row or the online table below the fold is a regression.

**The 232 Rail Rule.** Navigation is the same six items in the same order (總覽, Sessions, OAuth 用戶端, 授權 Token, 封鎖名單, 事件紀錄) at every width: a 232px rail on desktop, a horizontal tab bar under the brand at ≤920px. Live-update status and the auto-refresh switch always sit at the foot of the rail and at the top-right of the phone bar.

**The 44 at 640 Rule.** Below 640px tables never scroll sideways — `.rtable` rows become cards — and every control grows to a finger target: buttons 40px, small and icon-only buttons 44px, inputs and selects 40px with 14px text, segmented buttons 36px, menu items 44px min-height, row-action gaps 8px.

## Elevation & Depth

The system is flat by default and layered by tone: a cool canvas, white cards separated by one hairline border and `shadow-sm`. Depth increases only for surfaces that float above the page — the row menu and toasts (`shadow-md`), then the confirm dialog (`shadow-lg`). There is no glass, no blur, no coloured shadow, and no gradient other than the faint accent wash behind the login card. In dark theme the four-step surface ladder carries most of the separation and the shadows deepen to pure black.

**Shadow Vocabulary**
- `--shadow-sm` — `0 1px 2px rgba(16, 24, 40, .05)` (dark `0 1px 2px rgba(0, 0, 0, .35)`): resting cards, panels, stat cards, buttons, badges, and the phone top bar.
- `--shadow-md` — `0 4px 12px rgba(16, 24, 40, .08), 0 1px 3px rgba(16, 24, 40, .06)` (dark `0 8px 24px rgba(0, 0, 0, .45)`): row menu, toasts, login card, skip link.
- `--shadow-lg` — `0 16px 40px rgba(16, 24, 40, .18), 0 2px 6px rgba(16, 24, 40, .08)` (dark `0 16px 48px rgba(0, 0, 0, .6)`): confirm dialog only.
- `--ring` — `0 0 0 3px rgba(37, 99, 235, .22)` (dark `0 0 0 3px rgba(76, 141, 255, .32)`): focus and selected ring on inputs, selects, buttons, switches and segmented buttons, paired with the accent border. The global `:focus-visible` alternative is `outline: 2px solid var(--accent); outline-offset: 2px; border-radius: 4px`.
- `--backdrop` — `rgba(15, 23, 42, .45)` (dark `rgba(2, 6, 12, .65)`): `dialog::backdrop`.
- Inset hairline — `box-shadow: inset 0 0 0 1px var(--<tone>-border)` on tinted pills (ok, accent, info, danger).
- Selection — `::selection` uses `rgba(37, 99, 235, .18)` (dark `rgba(76, 141, 255, .3)`).

### Named Rules
**The Hairline Plus Haze Rule.** A resting card is one hairline (`--border`) plus `shadow-sm` — never a heavy drop shadow, never a borderless floating card. If a component is not an overlay, it gets `sm` at most.

**The Three Floaters Rule.** Only three things float above the page: the row menu (fixed, right-aligned to its trigger, md), the toast stack (bottom-right, md) and the confirm dialog (native `<dialog>` plus backdrop, lg). Each has its own entrance animation, and none uses `backdrop-filter`.

## Shapes

Hairline rectangles with soft corners; everything in the console is a rounded rectangle, a pill or a circle dot.

- **Radii:** 4px — `:focus-visible` clip radius and inline `<code>`; 6px (`--r-sm`) — small buttons, segmented items, row-menu items, skeletons; 8px (`--r-md`) — standard buttons, inputs, selects, nav items, segmented track, form errors, brand logo tile (30px logo → 8px, 26px on phone → 7px); 10px — row menu, toast, empty-state icon tile; 12px (`--r-lg`) — panels, table cards, stat cards, error banner; 14px — confirm dialog; 16px — login card; 999px — pills, badges, switches, dots. Large radii belong to big quiet objects: the bigger the surface, the softer the corner, capped at 16px except pills and dots.
- **Borders:** always 1px. `--border` resting; `--border-strong` on hover for inputs, selects and secondary buttons; `--accent` when focused; `--danger-line` for outline danger buttons and error toasts. Tinted pills add a 1px inset ring in their tone's line colour; offline and neutral pills have no ring.
- **Logo tiles:** white relay glyph on solid accent, rounded square — 30px in the sidebar (8px radius), 26px on the phone bar (7px), 34px on the login card (9px).
- **Icon tiles:** activity icons are 30px tinted squares with a 9px radius; empty-state icons are 36px surface-sunken squares with a 10px radius.
- **Icons:** 24×24 viewBox stroke icons drawn in JS from path data — `stroke="currentColor"`, `stroke-width="1.8"`, round caps and joins, no fills. Rendered at 14–18px in controls, 15px in activity tiles, 16–18px in empty states, 18px in nav and toasts. No glyph icons, no icon fonts, no raster images.

### Named Rules
**The Soft Corner Rule.** Controls use 8px (6px when small), cards and panels 12px, overlays 10px (menu, toast) or 14px (dialog), the login card 16px. Nothing is square except the phone tab bar; nothing exceeds 16px except pills, badges, switches and dots (999px).

**The Stroked Icon Rule.** Every icon is a 1.8-stroke outline path on a 24×24 grid inheriting `currentColor`; filled, duotone and emoji-style icons are off-system. Icon-only buttons always carry an `aria-label` and the SVG is `aria-hidden="true"`.

## Components

### Buttons
Quiet, compact, hairline-bordered rectangles; the primary fill is the only solid colour in a toolbar.
- **Shape and size:** 34px tall, 0 12px padding, 8px radius, `600 13px/1` label, 6px icon gap, 1px border, `shadow-sm`; transitions on background, border, colour and shadow at 150ms ease. `small` is 28px tall, 0 9px padding, 6px radius, 12.5px label, 5px gap. `icon-only` is 32px wide (small 28px). `block` is full-width, 38px tall (login submit).
- **Variants:** `primary` — accent-fill background, white label, hover and active accent-fill-hover; `secondary` (default, `.btn`) — surface on hairline, ink label, hover surface-alt plus hairline-strong, active surface-sunken; `ghost` — transparent, ink-muted label, hover surface-sunken and ink; `danger` outline — surface, danger-line border, danger-ink label, hover danger-wash and danger border; `danger solid` — danger-fill background, white label, hover and active danger-fill-hover.
- **States:** hover per variant; focus-visible removes the outline and applies `box-shadow: var(--ring)` with `border-color: var(--accent)`; disabled or `.disabled` is opacity .55 with pointer-events none; `.busy` rotates the leading icon (spin 0.8s linear infinite) and disables the button.
- **Phone (≤640px):** buttons become 40px tall; small buttons 44px tall with 0 14px padding, 13px label and 8px radius; icon-only 40px (small icon-only 44px); row-action gap 8px; header actions become two equal-width buttons, and ghost header actions regain surface, border and `shadow-sm` so they read as buttons.

### Inputs, selects and search
- **Inputs and selects:** 36px tall, 0 10px padding, 13.5px / 1.4 text, 8px radius, surface on hairline; placeholder ink-subtle; hover border-strong; focus (and focus-visible) removes the outline, sets `border-color: var(--accent)` and `box-shadow: var(--ring)`; 150ms transitions.
- **Search:** `type="search"` with a 16px search icon at left 10px and 33px left padding, wrapped in `.search` (flex 1 1 240px, max-width 360px; a full row on phones with 12px icon inset and 36px padding). Pressing `/` outside a typing target focuses the visible view's search.
- **Select:** native `<select>` with `appearance: none`, 0 32px 0 11px padding and an absolutely positioned chevron at right 9px.
- **Field label:** 12.5px / 600 ink-muted, 6px bottom margin. **Form error:** danger-wash, 1px danger-line, danger-ink, 13px, 9px 11px padding, 8px radius, 14px top margin.
- **Token field (login):** 40px tall, 14px text, 40px right padding for the inline ghost icon-only eye toggle (32px, inset 4px).
- **Phone:** inputs, selects and ban inputs are 40px tall with 14px text.

### Switch and segmented control
- **Switch:** 34×20px track, 999px radius, 1px hairline-strong border on surface-sunken; a 14px knob inset 2px with a 1px shadow slides 14px when checked; the checked track is accent (`#2563eb` light, `#4c8dff` dark) with a white knob; focus-visible gets the ring; 150ms transitions. The dark unchecked knob is `#cbd5e1`.
- **Segmented:** surface-sunken track with 3px padding and 8px radius; buttons 28px tall, 0 12px padding, 6px radius, 12.5px / 500 ink-muted; pressed (`aria-pressed="true"`) is surface, ink, 600 weight, `shadow-sm` plus a 1px `rgba(16, 24, 40, .04)` ring; hover ink; focus-visible ring. Phone: 36px tall, 0 14px padding.

### Login screen and card
Centered on the canvas over a faint radial accent-wash glow (`radial-gradient(600px 300px at 50% 0%, var(--accent-wash), transparent 70%)`). The card is `min(420px, 100%)`, surface, hairline, 16px radius, `shadow-md`, 28px padding (22px on phones). Brand row: 34px accent logo tile, "RTA Relay" 14px / 700 and "管理後台 · mcp.rtasales.com" 12px ink-subtle. `h1` is 22px / 700 / -0.01em; the lede is 13.5px ink-muted, ≤64ch, 20px bottom margin. Submit is a full-width primary block button ("登入", "登入中…" while disabled).

### App shell and sidebar navigation
- **Sidebar:** fixed 232px rail (z-index 30), surface, 1px right hairline, padding 16px 12px 12px, full viewport height, flex column. Brand: 30px logo tile, "RTA Relay" 14px / 700 plus "管理後台" 11.5px ink-subtle, 16px bottom padding.
- **Nav items:** 36px tall, 0 10px padding, 8px radius, 10px gap, 13.5px / 500 ink-muted, 18px icon, 2px between items; hover surface-sunken and ink; active accent-wash background with accent-ink text at 600 weight and `aria-current="page"`. Count badges: `min-width: 20px`, 3px 7px padding, 999px, 11.5px / 600 tabular, surface-sunken on ink-muted; an active badge flips to surface with `shadow-sm` and accent-ink; a danger badge is danger-wash on danger-ink (surface on danger-ink when active). Badges hide at zero.
- **Footer:** live-status line — 7px dot and 12px ink-subtle text; the online dot pulses 2.6s ease-in-out with a 4px green halo, paused is ink-faint and error is danger, neither animating — above the "自動更新" switch row (12px ink-subtle label).
- **Phone (≤920px):** sticky top bar in a two-row grid — brand left, live dot and switch right, then a horizontally scrolling tab row (42px items, 13px, 2px transparent bottom border, active border accent, no fill, badges 18px min); live text is visually hidden; the bar takes `shadow-sm` and a bottom hairline; main loses its left offset.
- **Skip link:** "跳至主要內容" fixed above the viewport, drops to 12px from top on focus; surface, hairline, 8px radius, `shadow-md`, 8px 12px padding, 13px / 600.

### View header, error banner and toolbars
- **View header:** flex between the title block and `.head-actions` (8px gap), 20px bottom margin (16px on phones); subtitle 13.5px ink-subtle.
- **Error banner:** danger-wash, danger-line, 12px radius, 10px 12px padding, 13px danger-ink, 10px gap, alert icon, message wrapped anywhere, ghost small "關閉" dismiss; `role="alert"`; 18px bottom margin.
- **Toolbar:** flex wrap, 10px gap, 14px bottom margin; `.toolbar-count` right-aligned 12.5px ink-subtle tabular with `aria-live="polite"`, text such as "顯示 3 / 3 個".

### Stat cards
Four-up grid (`repeat(4, minmax(0, 1fr))`, 16px gap, 20px bottom margin): surface, hairline, 12px radius, `shadow-sm`, 15px 18px 14px padding, 2px row gap. Label 13px / 500 ink-subtle; value 28px / 700 / -0.02em tabular in ink with a 15px / 500 ink-subtle denominator (`/ 3`); hint 12.5px ink-subtle, single line with ellipsis. Placeholder value "—" while loading. Phone: two columns, 12px gap, 14px bottom margin, 13px 14px 12px padding, 24px value; ≤380px one column.

### Panels, tables and the `.rtable` phone layout
- **Panel:** surface, hairline, 12px radius, `shadow-sm`; head 14px 18px padding with a bottom hairline, 18px / 600 title, optional 12.5px muted meta, optional right-aligned accent-ink 13px / 600 link ("查看全部"), 12px gap. Phone head 12px 14px and wraps.
- **Table card:** a panel without a head that clips a table (`overflow: hidden`, 12px radius); `.table-wrap` scrolls horizontally on mid widths; column sets declare min-widths 600 (overview), 640 (mid), 760 (wide), 980 (xl).
- **Desktop table:** `border-collapse: collapse`, 13.5px text. Header cells: surface-alt fill, 9px 16px padding, 12px / 600 ink-subtle, 0.01em tracking, bottom hairline; sub-headers 11px / 500. Body cells: 11px 16px padding, top hairline, middle aligned; row hover surface-alt at 120ms. Title cell: 13.5px / 600 ink title over a 12px ink-subtle sub (mono for IDs, wrapped anywhere); URI lists stack with 2px gaps and show the first two plus "+N 個回呼 URI". Numeric cells are tabular. Time cells are two lines — relative time ("剛剛", "5 分鐘前") over a short zh-TW stamp (`1/1 下午09:24`) — with the full timestamp in `title`. The actions cell (`td.col-actions`) is 1% wide, right-aligned, nowrap: e.g. ghost small "中斷" (power icon) plus a ghost small icon-only "⋯" trigger (32px, `aria-haspopup="menu"`, `aria-expanded`).
- **`.rtable` at ≤640px:** thead hidden; each `<tr>` becomes a card (12px 14px padding, top hairline); the first cell (`.row-title`) sits on top; every `data-label` cell becomes a flex key/value row — label via `::before` at 12.5px ink-subtle, value right-aligned inside `.cell-val`; `回呼 URI` and `訊息` cells stack the label above a left-aligned value; the actions cell becomes a left-aligned row of 44px targets; skeleton rows hide their last cell; empty rows span the card. Every data table carries `.rtable`, and rows are built in JS with `el()` / `textContent` only.

### Row actions and the row menu (signature)
Every abnormal row carries its remedy in place: `中斷` directly on connected sessions, and a `⋯` trigger opening a fixed-position menu with the rest (撤銷授權, 封鎖 IP <address>, 刪除 Session; for clients: 撤銷授權, 刪除用戶端; for bans: 解除封鎖 directly). The menu is surface, hairline, 10px radius, `shadow-md`, 4px padding, 188–280px wide, with a 120ms ease-out entrance (opacity plus a 3px rise). Items: 8px 9px padding, 6px radius, 13px / 500 ink, 8px gap, 15px icon; hover and focus-visible surface-sunken; danger items are danger-ink with a danger-wash hover. It opens aligned to the trigger's right edge, flips above when it would overflow the viewport, focuses the first item, moves with ArrowUp / ArrowDown (wrapping), closes on Escape (returning focus to the trigger), outside pointerdown, scroll and resize, and repositions across the 5-second re-render while preserving keyboard focus. Phone: items are 44px min-height with 10px 12px padding and 14px text.

### Confirm dialog (signature)
Destructive actions open the native `<dialog>` with `showModal()`: width `min(440px, calc(100vw - 32px))`, 22px padding, surface, 14px radius, `shadow-lg`, backdrop `--backdrop`, 160ms ease-out entrance (fade, 6px rise, scale .98). Title 18px / 600, wrapped anywhere; body 13.5px ink-muted at 1.6 line-height starting 8px below. Actions are right-aligned with 8px gaps and a 20px top margin: secondary "取消" and a solid danger confirm whose label is the verb ("刪除 Session", "撤銷授權", "封鎖 IP"); non-destructive confirmations swap the confirm to primary. Clicking the backdrop cancels. The title names the object being acted on and the body states the consequence in one or two sentences.

### Toasts (signature)
Feedback appears bottom-right (20px inset, 8px stack gap, z-index 70, pointer-events none on the stack): surface, hairline, 10px radius, `shadow-md`, 10px 13px padding, 13px / 1.45, `max-width: min(380px, calc(100vw - 32px))`, a 16px icon — check in ok for success, alert in danger for error, where error toasts also take a danger-line border — and text wrapped anywhere. Entrance 180ms ease-out (fade plus 6px rise); success dismisses after 4.2s, errors after 6s, with a 220ms fade-out. Success is `role="status"`, errors `role="alert"`. Phone: the stack spans the width inside 12px margins.

### Bans form, activity list, counters, empty states and skeletons
- **Ban form:** a panel with 16px 18px padding, 16px bottom margin, flex wrap aligned to the field bottoms, 12px gaps; two grow fields (IP/CIDR, optional reason) and a 36px solid danger submit "封鎖" with the ban icon. Phone: 14px padding, full-width submit.
- **Activity list:** rows 12px 18px with top hairlines (none on the first); a 30px tinted icon tile (9px radius, 15px icon) in the tone's wash and ink — accent by default, plus ok, warn, danger, neutral; 13.5px / 600 title; 12.5px ink-subtle single-line meta (`client · tunnel · ip`); 12px ink-subtle relative time at right with the full timestamp in `title`. Empty line: 22px 18px, 13px ink-subtle.
- **Counter grid:** two columns, 28px column gap, 4px 18px 14px padding; rows are `dt` 13.5px ink-muted and `dd` 13.5px / 600 ink tabular between 9px-padded hairlines, the first two rows without a top border. Phone: 18px column gap, 14px side padding.
- **Empty states:** centered stack, 34px 16px padding; 36px surface-sunken icon tile (10px radius); 13.5px / 600 ink title; 12.5px ink-subtle hint ≤48ch. "Nothing exists yet" tells the operator how items appear; "no rows match filters" tells them to clear the search or switch the filter.
- **Skeletons:** 11px bars with a 6px radius in a surface-sunken → surface-alt → surface-sunken gradient (400% width) shimmering at 1.6s ease infinite; widths 52 / 96 / 148px; three skeleton rows in the overview sessions table, four in every other table; the events list shows "載入中…". Load failures replace tables with an alert empty state ("無法載入資料") and keep the banner.

### Accessibility
Global `:focus-visible` is a 2px accent outline at 2px offset; controls that manage focus themselves (buttons, inputs, switches, segmented items) use the ring plus accent border instead. Skip link to `#main`; landmarks (`aside`, `nav`, `main`), `aria-labelledby` on views and the dialog, `aria-live` on counts, the banner and toasts, visually hidden labels on icon-only controls and search, `aria-pressed` on segmented toggles, `aria-haspopup` / `aria-expanded` on menu triggers, and roles `menu`, `menuitem`, `status` and `alert`. `prefers-reduced-motion: reduce` collapses every animation and transition to 0.001ms once and stops the live-dot pulse and the skeleton shimmer.

## Do's and Don'ts

### Do:
- **Do** ground every view on canvas `#f6f7f9` (dark `#0e1116`) with `#ffffff` (dark `#151a21`) cards, a 1px `#e5e7eb` (dark `#262d38`) hairline and `shadow-sm`; reserve `shadow-md` for menu, toast and login card and `shadow-lg` for the confirm dialog.
- **Do** keep one accent hue — `#2563eb` in light; `#4c8dff` for focus and the switch, `#8ab4ff` for accent text in dark — for links, focus, active nav, the checked switch and primary actions.
- **Do** use solid `#2563eb` / `#dc2626` (hover `#1d4ed8` / `#b91c1c`) with `#ffffff` text, identical in both themes; they hold 5.17 / 4.83 / 6.7 / 6.47:1.
- **Do** use green, amber and red only for state, always with a word or icon; offline is slate neutral.
- **Do** set identifiers, IPs, URIs, counters and timestamps in the mono stack or `tabular-nums`, and keep every heading in the single system sans stack.
- **Do** hold the type ramp: 14px body, 13.5px controls, 18px panel and dialog headings, 24px page titles, 28px stat values (24px at ≤920px), 12–12.5px captions.
- **Do** give every data table the `.rtable` treatment so it becomes stacked key/value cards at ≤640px, and grow controls to 40–44px on phones.
- **Do** put each abnormal row's remedy in its own actions cell or ⋯ menu, confirm destructive actions in the native `<dialog>` with the verb on the OK button, and report the outcome with a toast.
- **Do** draw icons as 24×24 stroke paths (stroke-width 1.8, round caps) in JS, and label every icon-only button.
- **Do** respect `prefers-reduced-motion`, keep `:focus-visible` and the skip link, and render every API string through `textContent`.

### Don't:
- **Don't** introduce a second accent hue, decorative gradients (the login screen's faint radial accent wash is the only one; the skeleton shimmer is a loading affordance), textures, illustrations or themed metaphors.
- **Don't** put white text on a wash or on any fill lighter than `#2563eb` / `#dc2626`, and don't change the solid fills in dark theme.
- **Don't** add uppercase tracked kickers, overlines or eyebrow labels above headings.
- **Don't** use glyph icons, emoji, icon fonts, raster images, external fonts, CDNs, inline `<style>`, `style=` attributes or inline scripts — the CSP is `default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'` and the console ships as three embedded files.
- **Don't** use `backdrop-filter`, coloured or heavy shadows, or radii above 16px other than the 999px pill, badge, switch or dot.
- **Don't** hide an abnormal row's remedy behind navigation: disconnect, revoke and ban stay one click from the row and one confirmation from done.
- **Don't** signal state by colour alone — pills carry text (上線 / 離線), event rows carry a label beside the tone dot, counts carry numerals.
- **Don't** drop the `.rtable` class from a data table, and don't shrink phone touch targets below 40px.
- **Don't** add looping or scroll-driven motion beyond the 2.6s live-dot pulse and the 1.6s skeleton shimmer; state transitions stay at 150ms.
