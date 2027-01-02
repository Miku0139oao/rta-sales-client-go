# RTA 銷售分析 (RTA Sales Analyzer)

English | [繁體中文](README.zh-TW.md)

**RTA 銷售分析** (English name: **RTA Sales Analyzer**) is a desktop application for reviewing store sales, exporting reports, and writing daily figures into the company's Excel workbook. A live web edition is at [rtasales.com](https://rtasales.com). Current desktop releases are Windows 64-bit portable-only; Linux and macOS desktop builds are no longer published.

The desktop UI is built with **MyGo**, a pure-Go native desktop framework (`cmd/rta-native`, `github.com/egoist/mygo v0.11.1`, configured by `mygo.json`). It renders natively without **WebView2**. The Start menu / window title is **RTA 銷售分析**, and the distributed file is `RTA-Excel-Filler-portable.exe` (Windows 64-bit, no installer).

The application can:

1. **Sign in to RTA** and handle the captcha automatically (directly or through a Relay Server)
2. **Analyze store sales** across periods, stores, categories (L1–L5), line-item products, weekly comparisons, and local history
3. **Export reports** as AI-ready Markdown (`.md`), JSON (`.json`), and Excel (`.xlsx`) in the native desktop app; **CJK PDF reports** are exported locally in the browser via the web edition ([rtasales.com](https://rtasales.com))
4. **Write daily sales amount and transaction count** into the company's existing `.xlsx` workbook without ever modifying the source file
5. **Expose backend workflows to AI agents via MCP** (stdio, Streamable HTTP with OAuth 2.1, or public **MCP Relay** tunnel) and **host or route through an RTA Relay Server**

---

## Native desktop UI (MyGo)

Starting from the MyGo migration, the Windows portable app (`RTA-Excel-Filler-portable.exe`) is built from `cmd/rta-native` with `go tool mygo build` via `scripts/build-desktop.ps1` and requires **no WebView2 runtime**.

The sidebar provides six pages:

- **Sales Analysis** — Run month comparisons or date ranges, inspect Overview (with KPI cards, period chart, and top products), Stores, Categories (L1–L5), searchable/paginated Products, Weekly comparison, and saved History; export `.md`, `.json`, or `.xlsx`.
- **Excel Fill** — Scan, preview, retry failed rows, and save a new `.xlsx` copy with updated sales amount (column L) and transaction count (column AB).
- **Accounts** — Add, edit, test sign-in, enable/disable, reorder priority (**Move up** / **Move down**), and delete RTA accounts stored in Windows Credential Manager.
- **Item Codes** — Manage item-code (`man-code`) groups and import/export JSON catalogs.
- **Relay** — Start/stop **MCP Relay (Public Tunnel for Local MCP)** to publish the local HTTP MCP server at the shared public URL `https://mcp.rtasales.com/mcp` over outbound WebSockets (the open public relay needs no Connect Key; up to 8 sessions, each with its own pairing code, live status, regenerate/remove, and copyable Public MCP URL); below it, manage the secondary **Local Built-in RTA Relay Server (for the web app)** (`desktop.NewWebServer()`, default `127.0.0.1:8787`), test remote Relay health, and toggle RTA client routing.
- **Settings** — Switch UI language (**繁體中文 / English**) and theme (**System / Light / Dark**), configure query limits and local mapping, configure and start/stop the HTTP MCP server (including **Public URL (optional)** and auto-start), view data folder and version, and clear local data with confirmation.

The header bar displays the active Relay status badges, a live **MCP** toggle switch for the local HTTP MCP server, and quick language/theme buttons. Only one window instance can run at a time (second launches focus the existing window).

Legacy Wails source remains in `cmd/rta-excel-filler` and `desktop/frontend` (which also builds the web edition).

---

## Update metadata migration

New builds read version and changelog metadata from a fixed [GitHub Pages manifest](https://miku0139oao.github.io/rta-sales-client-go/updates/latest.json); verified executable/checksum downloads remain on GitHub Releases. No user login, GitHub token, or separate update server is required. Startup checks use a one-hour validated cache and bounded retry backoff; manual checks request revalidation. Downloads still require explicit consent.

**0.4.8 and earlier API-based clients need a one-time manual upgrade to a Pages-enabled release.** Finish work, close the app, keep a backup, then replace it at the same path and filename. Old clients cannot learn this endpoint automatically and may encounter GitHub API rate limits. See [update safety and deployment](docs/portable-updates.md).

---

## Release highlights

### v0.4.16 (current stable)

The desktop app has a new native interface: the query flow, product details, item-code groups and dark mode are redesigned, large reports switch and filter faster, and AI assistants can query your sales.

**Upgrading from 0.4.15 or earlier needs one manual download.** Releases are now signed by Konjacraft LLC, and older versions refuse updates from a different publisher. Close the app and replace the old file with the new one; accounts and item-code groups are kept.

[v0.4.16 release notes (Traditional Chinese)](docs/releases/v0.4.16.zh-TW.md) · [Update safety and deployment](docs/portable-updates.md).

### v0.4.15

The web edition runs query scheduling, embedded OCR, report calculations and Excel filling in a Web Worker using Go WebAssembly. PDF generation (with CJK support) also runs locally in the browser. The server relays only allowlisted RTA requests and keeps short-lived login cookies in memory; workbooks and reports are not uploaded for server storage. Completed reports use IndexedDB. Legacy localStorage reports migrate only after a successful commit, and failed saves keep the previous completed report.

Passwords stay in page memory by default. Users may explicitly enable “Remember password on this browser”; saved passwords are not encrypted. Previously saved passwords are used only for the current page until the user opts in again. Settings offers a confirmed action to clear this application’s accounts, login state, reports, history and settings without removing downloaded files.

Mobile analysis uses touch-friendly navigation and paginated product cards, with full-table and full-column export options. Old summary-only reports whose server details have expired need one new query.

[v0.4.15 release notes (Traditional Chinese)](docs/releases/v0.4.15.zh-TW.md) · [Browser report storage](docs/browser-report-cache.md) · [Validation and publication](docs/releases/v0.4.15.validation.md).

### Earlier milestones

- **v0.4.14** — Cross-page task progress, failed-job-only retry, report scope/freshness, searchable configurable tables, local history comparison (up to 20 summaries), saved one-click query/export workflows, and ZIP bundles. [Release notes](docs/releases/v0.4.14.zh-TW.md) · [Workflows and storage](docs/report-workflows.md).
- **v0.4.13** — Portable updates support ordinary local installation folders, preserving private staging, signed publisher/version/hash checks, locks, and backup recovery. [Release notes](docs/releases/v0.4.13.zh-TW.md).
- **v0.4.12** — Pre-flight executable and ancestor-folder permission checks with localized recovery instructions and manual download fallback. [Release notes](docs/releases/v0.4.12.zh-TW.md).
- **v0.4.11** — Category share denominator based on filtered same-period category net sales, separate amount/share columns in analysis Excel/TSV exports, unencrypted gzip-compressed desktop report cache (`sales-report.json.gz`), and workbook session restore (path and sheet only). [Release notes](docs/releases/v0.4.11.zh-TW.md).
- **v0.4.9** — Version metadata and changelogs moved to GitHub Pages manifest (`latest.json`). [Release notes](docs/releases/v0.4.9.zh-TW.md).
- **v0.4.8** — Fullscreen update/Settings alignment and in-app changelog viewer. [Release notes](docs/releases/v0.4.8.zh-TW.md).
- **v0.4.7** — Redesigned update controls and confirmation dialog. [Release notes](docs/releases/v0.4.7.zh-TW.md).
- **v0.4.6** — Initial GitHub Releases signed portable self-update support (with backup and restart; validated at that time on the earlier Wails portable fixture pair). [Release notes](docs/releases/v0.4.6.zh-TW.md).

---

## Runtime architecture

Explore the repository's high-level runtime architecture, primary workbook path, external RTA dependencies, and trust boundaries.

[![RTA Sales Analyzer runtime architecture](docs/images/rta-sales-runtime-architecture-preview.png)](https://miku0139oao.github.io/rta-sales-client-go/)

[Open the interactive runtime architecture diagram (Traditional Chinese)](https://miku0139oao.github.io/rta-sales-client-go/)

---

## Requirements

- **Windows 10 or 11 (64-bit)** for the supported desktop portable executable (**no WebView2 runtime required**), or a current browser for the web edition
- A network connection that can reach RTA directly or via a configured Relay Server
- One or more RTA accounts with access to the stores you need to review

---

## Install

1. Download the latest files from [Releases](https://github.com/Miku0139oao/rta-sales-client-go/releases).
2. Save **`RTA-Excel-Filler-portable.exe`** in a writable local folder. Verify its digital signature; do not bypass an invalid-signature warning.
3. Double-click the executable to launch **RTA 銷售分析**.

Only one window may run at a time. If a launch appears to do nothing, check the taskbar; the application may already be open.

A silent walkthrough with captions (recorded on v0.4.4 filters and export):

[Tutorial video](https://github.com/Miku0139oao/rta-sales-client-go/releases/download/v0.4.4/RTA-Sales-Analyzer-tutorial.mp4)

A longer written guide (Traditional Chinese): [docs/tutorial.zh-TW.md](docs/tutorial.zh-TW.md)

### Release files

| File | When to use it |
| --- | --- |
| `RTA-Excel-Filler-portable.exe` | Windows 64-bit portable executable (MyGo native UI; built via `go tool mygo build` and `scripts/build-desktop.ps1`). No installer and no WebView2 needed |
| `SHA256SUMS.txt` | Used by IT to verify file integrity with SHA-256. Everyday users may ignore it |

The release workflow stages unsigned Windows portable artifacts as a **draft only**. Signed publication requires explicit local validation with `scripts/publish-portable.ps1`; see [portable update safety and limitations](docs/portable-updates.md). Signed Windows portable builds include self-update lifecycle support via the GitHub Pages manifest and verified GitHub Release assets; development or unsigned builds report installation as unsupported. Always finish and export your work before updating.

---

## First launch: add an account

Open **Accounts** on the left, then choose **Add account**.

Complete the following fields:

- **Display name** — a label for your own use, such as “Main” or “North”
- **RTA account** — the RTA login
- **Password** — the RTA password

Enable the account and click **Test** on the row to verify sign-in, captcha handling, and authorized store count.  
Disabled accounts are ignored by Sales analysis and Excel fill.

![Accounts](docs/images/account-pool-desktop-verified.png)

### If you have more than one account

The list order is the priority, from top to bottom.  
If two enabled accounts can access the same store, the account higher in the list is used.

Use **Up / Down** (**Move up** / **Move down**) on each row to change the order.

Passwords and login names are stored in **Windows Credential Manager** (`RTA Excel Filler/profile/<id>`). They are not stored as plain text in profile files.  
Deleting an account also deletes its saved credentials and encrypted cookie file.

---

## Sales analysis

Use this page to review a month or custom date range, inspect store/category/product performance, and export reports.

1. Open **Sales Analysis**.
2. Select an enabled account, or keep **All enabled accounts (auto)** to route automatically by priority.
3. Click the store selector button to pick specific stores (or leave unselected for all authorized stores).
4. Choose a period:
   - **Month** (`YYYY-MM`): runs the standard 5-period month comparison
   - **Date range** (`YYYY-MM-DD ~ YYYY-MM-DD`): queries your chosen start and end dates
5. Click **Run analysis** and wait for the query to finish. If some stores fail, click **Retry failed**.

![Sales analysis overview](docs/images/sales-analysis-overview.png)

### What a month comparison includes

If you select August, the application loads five periods:

| Label | Meaning |
| --- | --- |
| Current | The month you selected |
| Previous | The month before that |
| Two periods ago | The month before previous |
| Same month last year | August of the previous year |
| Following month last year | September of the previous year (useful for restock or promotion planning) |

If the selected month is still in progress, the first four periods end on today's day of the month, so the comparison remains aligned. Last year's following month is always the full month.

### After the query (tabs)

- **Overview** — Net sales, sales amount, returns, net quantity, transactions, basket value, net sales by period bar chart, and top products (by amount, top 25)
- **Stores** — Each store's sales, returns, net quantity, transactions, and basket value
- **Categories** — Category hierarchy selector (**L1–L5**) with net sales, share (of filtered same-period category net sales), and net quantity
- **Products** — Paginated line items (50 rows/page) with keyword search (code/name/brand/category), sort (**Amount / Qty / Code**), and toggles to exclude $0 gifts or stamps
- **Weekly** — Weekly sales and customer counts (this week vs. last week, weekday vs. weekend) when present in the report
- **History** — Saved local report summaries (click **Save to history** on a complete report, or delete entries)

Transactions and basket value are whole-store figures. If you filter to a single category or product, those two numbers are omitted because the source has no figure at that grain.

### Exporting reports

In the **MyGo native desktop app**, the export strip above the report tabs supports:

- **Export Markdown (`.md`)** — AI-ready summary briefing you can drop into any AI tool
- **Export JSON (`.json`)** — Structured briefing JSON
- **Export Excel (`.xlsx`)** — Multi-sheet analysis workbook export

Choose a destination folder. Existing files are **never overwritten** (a numeric suffix is added if the name already exists).

> **PDF export note:** CJK PDF report generation (`匯出 PDF`) is currently performed locally in the browser in the **web edition** ([rtasales.com](https://rtasales.com)). In the MyGo native desktop app, pure-Go CJK PDF export is planned for a follow-up update.

---

## Fill numbers into Excel

Use this page for the company's daily workbook.  
The application writes only two columns, and it **always saves a new file. The original Excel file is never changed.**

The default sheet name is `Dairly` (that spelling is used in the actual workbook):

| Column | Contents |
| --- | --- |
| C | Store id |
| F | Date |
| L | That day's sales amount (sales less returns) |
| AB | That day's transaction count |

### Three steps

**1. Select the range**

- Click **Open Excel (`.xlsx`)**, or drop an `.xlsx` file onto the window (`.xls` is not supported)
- Select the sheet and inclusive **From / To** dates (click **Rescan** after changing them if needed)
- Review the scan summary: rows, stores, jobs, and available accounts
- Click **Start analysis**

![Select Excel range](docs/images/excel-range-desktop.png)

**2. Review the results**

Filter rows with **All / Change / Same / Issues**:

- **Change** — a new number will be written
- **Same** — already matches RTA
- **Issues / failed** — this row will not be written until you resolve or skip it

![Review Excel results](docs/images/excel-results-desktop.png)

**3. Save a copy**

When the analysis is complete and the preview is correct, click **Save and write** and choose where the new file should be saved.  
The completion bar displays the saved copy path with the **file name**, and provides **Open file** and **Show in folder**.

![Save finished](docs/images/excel-success-desktop.png)

### Before you write

- **The source file is never overwritten.**
- If a cell already contains a different number, turn on **Overwrite differing**, or those rows remain issues.
- Formula cells are left unchanged.
- If some queries fail, use **Retry failed**.
- An unfinished analysis cannot be saved.
- To skip issue rows and write the rest, turn on **Skip issues** before saving.

If column C is not an RTA store id, set a local mapping file (JSON or CSV) in **Settings**. Do not share a mapping that contains real store codes.

---

## Item code groups

Open **Item Codes** to manage groups of item codes (`man-codes`) used for focused sales analysis.

- Create, edit, and delete named groups
- Enter item codes one per line or separated by commas
- Use **Import JSON** and **Export JSON** to back up or share group definitions (stored locally in `mancodes.json`)

---

## MCP server (Model Context Protocol)

`internal/mcpserver` exposes the desktop backend over the [Model Context Protocol](https://modelcontextprotocol.io) so AI assistants and agents can query sales reports, inspect line items, fill Excel workbooks, and manage item-code groups using your configured accounts.

HTTP mode now implements **MCP authorization (OAuth 2.1)** so standard remote third-party AI clients (ChatGPT connectors, Claude connectors, Microsoft Copilot Studio, GitHub Copilot in VS Code, Cursor) can connect cleanly.

### Ways to start the MCP server

| Mode | Command / UI | Default endpoint |
| --- | --- | --- |
| **Standalone stdio** | `rta-mcp` (or `rta-mcp --transport stdio`) | stdin / stdout |
| **Standalone Streamable HTTP** | `rta-mcp --transport http --addr 127.0.0.1:8788 --path /mcp --auth-token <token> --public-url https://rta.example.com` | `http://127.0.0.1:8788/mcp` (plus `/healthz` and OAuth 2.1 endpoints) |
| **Native app headless stdio** | `RTA-Excel-Filler-portable.exe --mcp` (or `rta-native --mcp`) | stdin / stdout |
| **Native app + HTTP sidecar** | `RTA-Excel-Filler-portable.exe --mcp-http --mcp-addr 127.0.0.1:8788` | `http://127.0.0.1:8788/mcp` |
| **Native UI toggle** | Flip the **MCP** switch in the MyGo header bar, or start/stop in **Settings → MCP Server** (includes **Public URL (optional)** and auto-start on launch) | Uses configured address (default `127.0.0.1:8788/mcp`) |
| **Native UI MCP Relay** | Open **Relay → MCP Relay (Public Tunnel for Local MCP)**, keep the pre-filled public relay URL, and click **Start MCP Relay** (auto-starts local HTTP MCP server) | `https://mcp.rtasales.com/mcp` (shared; login uses the session pairing code) |
| **CLI MCP Relay tunnel** | Run `rta-mcp --transport http` alongside `rta-tunnel --relay https://mcp.rtasales.com` (see [docs/public-mcp-relay.md](docs/public-mcp-relay.md)) | `https://mcp.rtasales.com/mcp` (shared; prints a session pairing code) |

Common flags supported by `rta-mcp`:

- `--transport` — `stdio` (default) or `http`
- `--addr` — listen address for HTTP mode (default `127.0.0.1:8788`)
- `--path` — HTTP endpoint path (default `/mcp`)
- `--auth-token` — optional static bearer token for HTTP mode (defaults to env `RTA_MCP_TOKEN`); also required as the PIN on the OAuth consent page when set
- `--public-url` — optional external origin only, e.g. `https://rta.example.com` (no path; defaults to env `RTA_MCP_PUBLIC_URL`). Set this behind an HTTPS reverse proxy so OAuth metadata and redirects advertise the public origin; **optional behind the MCP Relay tunnel**, because the relay forwards public `Host`, `X-Forwarded-Proto: https`, `X-Forwarded-Host`, and `X-Forwarded-For` automatically
- `--relay-url` — optional Relay Server origin URL (defaults to env `RTA_RELAY_URL`)
- `--data-dir` — override the application data directory

`rta-native` also accepts `--mcp`, `--mcp-http`, `--mcp-addr`, `--relay-url` (env `RTA_RELAY_URL`), and `--data-dir`. In the MyGo native UI, **Settings → MCP Server** provides the **Public URL (optional)** field and the auto-start checkbox (when enabled, the HTTP MCP server starts automatically on launch), while the header bar **MCP** switch toggles it on/off at any time.

### Remote OAuth 2.1 authorization

When running in HTTP mode, `rta-mcp` and the MyGo native UI HTTP server implement the MCP authorization specification (OAuth 2.1):

- **401 challenges** — Unauthenticated or invalid requests to `/mcp` return `401 Unauthorized` with a `WWW-Authenticate` header containing `resource_metadata` pointing to the protected resource metadata URL.
- **Discovery endpoints** — `/.well-known/oauth-protected-resource`, `/.well-known/oauth-protected-resource/mcp` (matches `--path` when customized), `/.well-known/oauth-authorization-server`, and `/.well-known/openid-configuration`.
- **Dynamic Client Registration** — `POST /register` for remote clients that register themselves automatically.
- **Authorization endpoint** — `GET` / `POST /authorize` with a bilingual consent page (Traditional Chinese / English).
- **Token endpoint** — `POST /token` supporting **Authorization Code + PKCE (`S256` required)** and **refresh token rotation**.
- **Token lifetimes** — Access tokens are valid for **1 hour**; refresh tokens are valid for **30 days**.
- **Static token as PIN and API key** — When a static token is configured (`--auth-token`, `RTA_MCP_TOKEN`, or Settings), the consent page asks you to enter it as a **PIN** before issuing tokens. The same static token also continues to work directly as an API key (`Authorization: Bearer <token>`) for clients that send manual headers or API keys.

> **HTTPS requirement for remote clients:** Remote AI services (Microsoft Copilot Studio, ChatGPT, Claude web connectors, etc.) require an **HTTPS public URL**. The **recommended** approach is the built-in **MCP Relay tunnel** (`rta-relay` + `rta-tunnel`, or the MyGo **Relay** page), which publishes the local MCP server at the shared `https://mcp.rtasales.com/mcp` URL with **no inbound ports or reverse proxy required**. If you already run your own HTTPS reverse proxy (e.g. Caddy/nginx) or Cloudflare Tunnel, set `--public-url` / `RTA_MCP_PUBLIC_URL` (or **Public URL (optional)** in Settings) to that external origin. Local **stdio** clients (such as Claude Desktop and Claude Code) do **not** need HTTPS or OAuth—keep using `rta-mcp` or `RTA-Excel-Filler-portable.exe --mcp` over stdio.

### Client configuration examples

**stdio (recommended for local desktop AI clients, no OAuth required):**

```json
{
  "mcpServers": {
    "rta-sales": {
      "command": "C:\\path\\to\\RTA-Excel-Filler-portable.exe",
      "args": ["--mcp"]
    }
  }
}
```

Or using the standalone `rta-mcp` binary (with optional Relay routing):

```json
{
  "mcpServers": {
    "rta-sales": {
      "command": "C:\\path\\to\\rta-mcp.exe",
      "args": ["--transport", "stdio"],
      "env": {
        "RTA_RELAY_URL": "https://rtasales.com"
      }
    }
  }
}
```

**Expose local MCP via MCP Relay tunnel (recommended for cloud AI clients — no inbound ports or reverse proxy):**

- **(A) MyGo native UI (easiest, in-process connector):**
  1. *(Optional)* In **Settings → MCP Server**, verify the local HTTP listen address (default `127.0.0.1:8788`) and set a static Bearer Token (used as the OAuth consent PIN and API key).
  2. Open **Relay → MCP Relay (Public Tunnel for Local MCP)**.
  3. The **Relay Server URL** is pre-filled with the hosted public relay `https://mcp.rtasales.com`; no **Connect Key** is needed (only self-hosted relays that set `--connect-key` require one).
  4. Click **Start MCP Relay** (automatically starts the local HTTP MCP server). Once the status shows **Connected**, the card shows the shared **Public MCP URL** `https://mcp.rtasales.com/mcp` and a pairing code for each bound session; enter that pairing code on the AI client's OAuth login page (the login page never lists device names).
- **(B) CLI (`rta-mcp` HTTP + `rta-tunnel`):**

```powershell
# Optional static token (acts as OAuth consent PIN and API key):
$env:RTA_MCP_TOKEN = "replace-with-a-strong-random-token"
# --public-url is optional behind rta-tunnel; the relay forwards Host and X-Forwarded-Proto=https.
.\rta-mcp.exe --transport http --addr 127.0.0.1:8788 --path /mcp
```

In a second terminal, start `rta-tunnel` (see [docs/public-mcp-relay.md](docs/public-mcp-relay.md) for deploying `rta-relay`):

```powershell
.\rta-tunnel.exe --relay https://mcp.rtasales.com --upstream http://127.0.0.1:8788
# add --connect-key only for a self-hosted relay that sets --connect-key
```

`rta-tunnel` prints a session pairing code and `public MCP URL: https://mcp.rtasales.com/mcp`. Paste that URL into your cloud AI client and enter the pairing code on its OAuth login page:

- **Microsoft Copilot Studio:**
  1. Add an MCP connector using **Streamable HTTP** with the tunnel URL `https://mcp.rtasales.com/mcp`.
  2. Use **OAuth** (auto-discovery; enter the static token as the consent PIN if configured), or choose **API key** authentication sending the static token in the `Authorization` header (`Bearer <token>`).
- **ChatGPT (Connectors / custom connector):**
  1. Add a custom MCP connector in ChatGPT settings and set the server URL to `https://mcp.rtasales.com/mcp`.
  2. Leave authentication on **OAuth** (auto-discovery via `/.well-known/oauth-protected-resource/mcp` and `POST /register`).
  3. Complete the browser consent page; if a static token is configured, enter it as the PIN.
- **Claude (custom connector & Claude Desktop / Claude Code):**
  - *Remote custom connector (Claude web/desktop):* Add a custom connector with URL `https://mcp.rtasales.com/mcp` using OAuth auto-discovery, then approve in the consent page (enter the static token PIN if configured).
  - *Local stdio (Claude Desktop / Claude Code):* Use the `stdio` JSON snippet above with `rta-mcp` or `RTA-Excel-Filler-portable.exe --mcp` (no OAuth or public URL needed).

*(Alternative: if you expose `http://127.0.0.1:8788` behind your own HTTPS reverse proxy instead of MCP Relay, pass `--public-url https://rta.example.com` or set `RTA_MCP_PUBLIC_URL`, and replace `https://mcp.rtasales.com/mcp` with `https://<host>/mcp`.)*

- **GitHub Copilot in VS Code (`.vscode/mcp.json`):**

```json
{
  "servers": {
    "rta-sales": {
      "type": "http",
      "url": "https://<host>/mcp",
      "headers": {
        "Authorization": "Bearer replace-with-a-strong-random-token"
      }
    }
  }
}
```

- **Cursor (`~/.cursor/mcp.json` or `.cursor/mcp.json`):**

```json
{
  "mcpServers": {
    "rta-sales": {
      "url": "https://<host>/mcp",
      "headers": {
        "Authorization": "Bearer replace-with-a-strong-random-token"
      }
    }
  }
}
```

For local testing against `http://127.0.0.1:8788/mcp`, replace `https://<host>/mcp` with `http://127.0.0.1:8788/mcp` (and omit `--public-url` / `RTA_MCP_PUBLIC_URL`).

### Available tools, resources, and prompt

**Tools (20):**

| Area | Tools |
| --- | --- |
| Runtime & accounts | `check_runtime`, `list_profiles`, `list_stores` |
| Sales analysis | `run_sales_analysis`, `retry_sales_analysis`, `cancel_sales_analysis`, `get_last_sales_report`, `get_sales_report_memo`, `get_sales_analysis_items`, `export_sales_report` (`md`, `json`, or `xlsx`), `clear_sales_analysis` |
| Excel workbook fill | `scan_workbook`, `analyze_workbook`, `retry_failed_workbook`, `apply_workbook` |
| Item-code groups | `list_man_code_groups`, `save_man_code_group`, `delete_man_code_group`, `replace_man_code_codes` |
| History | `list_report_history` |

**Resources (2):**

- `rta://report/latest/summary` (`text/markdown`) — Markdown summary of the current or last cached sales report
- `rta://profiles` (`application/json`) — safe metadata for configured account profiles

**Prompt (1):**

- `sales_analysis_briefing` — generates an executive briefing from the latest report (optional argument: `focus`)

### MCP security notes

- **No credential values exposed:** `list_profiles` and `rta://profiles` return safe metadata only; RTA login names and passwords are never returned.
- **No destructive wipe tool:** `ClearLocalData` is intentionally **not** exposed over MCP.
- **No overwriting source or existing files:** `apply_workbook` requires a new `.xlsx` `outputPath` different from the source workbook; `export_sales_report` creates a unique filename when writing to disk and never overwrites existing files.
- **HTTP OAuth 2.1 & bearer token auth:** Requests to `/mcp` accept either an OAuth 2.1 access token (1-hour TTL, issued via Authorization Code + PKCE `S256` with 30-day rotating refresh tokens) or, when a static token is set (`--auth-token`, `RTA_MCP_TOKEN`, or Settings), `Authorization: Bearer <token>` directly (constant-time comparison). When set, the static token is also required as a PIN on the `/authorize` consent page. `rta-mcp` **refuses to bind a non-loopback address without a token**; place any remote HTTP listener behind HTTPS and set `--public-url` / `RTA_MCP_PUBLIC_URL` (optional when behind MCP Relay).
- **MCP Relay tunnel security:** The public relay authenticates MCP clients with OAuth tokens bound to the session matched by its pairing code; the login page never lists session names or ids. Keep each session's pairing code private and use **Regenerate** (or `rta-tunnel --reset`) if it leaks. Run `rta-relay` over TLS; private/self-hosted relays should set `--connect-key` (the hosted public relay at `mcp.rtasales.com` does not), and the relay rate-limits connector and OAuth traffic per client IP; see [docs/public-mcp-relay.md](docs/public-mcp-relay.md).

---

## Relay features (MCP Relay vs. RTA web relay)

This project includes **two separate relay features** for different purposes:

1. **MCP Relay (public tunnel)** — `rta-relay` (`cmd/rta-relay`) + `rta-tunnel` (`cmd/rta-tunnel`) or the built-in connector in the MyGo **Relay** page. Exposes the local HTTP MCP server to cloud AI clients at the shared `https://mcp.rtasales.com/mcp` (or a self-hosted relay's `https://<public-host>/mcp`) over outbound WebSockets, without opening inbound ports or configuring a reverse proxy.
2. **RTA web relay** — `rta-web` (`cmd/rta-web`) or the built-in `desktop.NewWebServer()` (`/api/rta/*`). Relays only allowlisted RTA requests with short-lived in-memory sessions and cookies for the web app (and optional desktop/MCP client routing). It has **no** report storage, credential repository, workbook access, or business-operation RPCs.

---

### 1. MCP Relay (public tunnel for local MCP)

Each connected session is published at the same shared HTTPS MCP URL `https://<public-host>/mcp` (for `mcp.rtasales.com`: `https://mcp.rtasales.com/mcp`). The relay hosts the MCP OAuth endpoints at the root (`/mcp`, `/authorize`, `/token`, `/register`, `/.well-known/*`). At login the user only enters the session's pairing code (`XXXX-XXXX`); the relay matches it to an online session and binds the issued token to that session. Connected session names and ids are never listed on the login page. The connector supplies the local MCP credential (`--upstream-token` or automatic local OAuth), so the relay token never reaches the local server.

```text
Cloud AI client ──HTTPS──▶ CDN (TLS edge) ──HTTPS/HTTP──▶ rta-relay
   https://mcp.rtasales.com/mcp                              │  outbound WebSocket (wss)
                                                              ▼
                                  rta-tunnel / MyGo UI ──HTTP──▶ rta-mcp (127.0.0.1:8788)
```

#### Option A — MyGo native UI (Relay page)

The first card on the **Relay** page is **MCP Relay (Public Tunnel for Local MCP)**:

1. The **Relay Server URL** defaults to the hosted public relay `https://mcp.rtasales.com` (no Connect Key needed; only self-hosted relays that set `--connect-key` require one).
2. Click **Start MCP Relay**. Starting the tunnel automatically starts the local HTTP MCP server using the address and token from **Settings**.
3. Status pills and the top KPI cards update live (**Stopped** → **Connecting…** → **Connected**). Once connected, the card shows the shared **Public MCP URL** `https://mcp.rtasales.com/mcp` and one session card per bound session with its pairing code, **Regenerate**, and **Remove** controls (up to 8 sessions; **Add session** binds another tunnel with its own pairing code).
4. On the AI client's OAuth login page, enter the pairing code of the session to connect and approve (the login page shows no device names or session list).

#### Option B — Standalone CLI (`rta-tunnel`)

```powershell
# Start local MCP HTTP server (--public-url is optional behind rta-tunnel)
.\rta-mcp.exe --transport http --addr 127.0.0.1:8788 --path /mcp

# In another terminal, dial out to the public relay (default upstream http://127.0.0.1:8788)
.\rta-tunnel.exe --relay https://mcp.rtasales.com --upstream http://127.0.0.1:8788
```

On first run, `rta-tunnel` auto-generates a DNS-safe tunnel ID and 256-bit secret, saves them to the state file (`mcp-tunnel.json`, mode `0600`, default `<user config dir>/RTA Excel Filler/mcp-tunnel.json`), and prints the session pairing code and `public MCP URL: https://mcp.rtasales.com/mcp`. Use `--reset` to discard saved credentials and register a new session (new pairing code; the shared MCP URL does not change).

#### Hosting `rta-relay`

`rta-relay` (`cmd/rta-relay`) can be deployed behind **Cloudflare proxied DNS + `--cdn cloudflare`** (recommended; one proxied `A`/`AAAA` record for the relay host, no wildcard needed) or with **direct TLS** (`--tls-cert` / `--tls-key`). The hosted relay at `mcp.rtasales.com` is open to all users (no `--connect-key`); for a private/self-hosted relay, set `--connect-key` (16+ characters, sent as `X-Relay-Key`). Connector and OAuth endpoints are rate-limited per client IP and `--max-tunnels-per-ip` (default 32) caps tunnels per IP.

Control endpoints on the relay's own host (e.g. `https://mcp.rtasales.com`):

| Method | Path | Purpose |
| --- | --- | --- |
| `GET` | `/api/health` | Health probe (`{"ok":true,"tunnels":N,"connected":M}`) |
| `GET` | `/api/tunnels/{id}/connect` | WebSocket upgrade for connectors (`Authorization: Bearer <secret>`, optional `X-Relay-Key`) |

For all flags, environment variables, Cloudflare/TLS deployment examples, security notes, and local testing, see [docs/public-mcp-relay.md](docs/public-mcp-relay.md).

---

### 2. RTA web relay (for the web app & client routing)

The RTA web relay (`desktop.NewWebServer()`, `/api/rta/*`) forwards only allowlisted RTA requests with short-lived in-memory sessions and cookies. It is shown below MCP Relay as secondary cards on the MyGo **Relay** page.

#### Hosting an RTA web relay

**Option A — Built-in RTA Relay in the MyGo desktop UI:**

1. Open the **Relay** page and scroll to **Local Built-in RTA Relay Server (for the web app)**.
2. Enter a **Listen Address** (default `127.0.0.1:8787`) and an optional **Static Web Dir** (leave blank for API relay only).
3. Click **Start Relay**. The **Local RTA Relay** KPI card shows **Running** and its listen address.
4. Click **Use this local Relay** to route this desktop app's own queries through it, or **Stop Relay** to shut it down.

**Option B — Standalone `cmd/rta-web` binary:**

```powershell
$env:RTA_WEB_LISTEN = "127.0.0.1:8787"
$env:RTA_WEB_STATIC = "/srv/pre-rtasales" # optional static web bundle directory
# Optional comma-separated CIDR list for X-Forwarded-For behind a reverse proxy:
# $env:RTA_WEB_TRUSTED_PROXY_CIDRS = "127.0.0.1/32"
go run ./cmd/rta-web
```

**RTA web relay HTTP endpoints:**

| Method | Path | Purpose |
| --- | --- | --- |
| `GET` | `/api/health` | Health probe (`{"ok":true}`) |
| `GET` | `/api/rta/challenge` | Issue a proof-of-work challenge (default 22 leading zero bits, 2 min TTL) |
| `POST` | `/api/rta/session` | Redeem a PoW solution (or refresh an existing session cookie) |
| `DELETE` | `/api/rta/session` | Close the current relay session |
| `POST` | `/api/rta/request` | Forward one allowlisted RTA request on a lane |
| `DELETE` | `/api/rta/lane/{id}` | Close and drop cookies for a single lane |

#### Routing desktop UI and MCP clients through an RTA Relay Server

- **In the MyGo UI:** Open **Relay → Connect to Relay Server**, enable **Route RTA requests through Relay Server**, enter the Relay origin URL (e.g. `https://rtasales.com` or `http://127.0.0.1:8787`), click **Apply & Save**, and optionally click **Test Health**.
- **Via CLI / environment:** Pass `--relay-url https://...` or set `RTA_RELAY_URL` when launching `rta-native` / `RTA-Excel-Filler-portable.exe` or `rta-mcp`.
- Leaving the Relay URL empty (or unchecking the option) switches immediately back to **direct RTA** connections and clears cached query sessions.
- The Go relay client automatically solves the proof-of-work challenge, maintains the session cookie jar, and transparently refreshes expired sessions once per request.

#### Topology & limits

```text
[MyGo UI / rta-mcp / Browser WASM]
        │  (empty URL = direct to RTA)
        ▼  (HTTPS when non-loopback; auto PoW + session cookie)
[RTA web relay: UI built-in or rta-web]
        │  (allowlisted RTA requests + per-lane cookies in memory)
        ▼
[Upstream RTA]
```

- Pool limits: up to **64** concurrent sessions, **160** lanes per session, **32** concurrent relay request slots, **2-hour** idle session TTL, and per-IP creation rate limiting (burst 10, refill 10/min).
- Non-loopback listeners should **always** be placed behind an HTTPS reverse proxy (same-origin checks and `Secure` cookies apply off-loopback).

---

## Settings

Open **Settings**.

| Setting | Typical use |
| --- | --- |
| Theme & language | **System / Light / Dark** and **繁體中文 / English**. Applies immediately |
| Max jobs per run | `1–100000`, default `2000`. Wide date ranges combined with many stores stop at this limit |
| Query concurrency | `1–512`, default `160`. If the network is unstable, try `32` or `8` |
| Local mapping | Optional JSON/CSV file, needed only if Excel column C codes differ from RTA store IDs |
| MCP Server | HTTP listen address (default `127.0.0.1:8788`), **Public URL (optional)** (needed only behind your own HTTPS reverse proxy; optional behind MCP Relay), optional Bearer Token (API key / OAuth consent PIN), Start/Stop, and auto-start toggle. Starting **MCP Relay** on the **Relay** page also starts this server automatically (header bar has an **MCP** on/off switch) |
| Local Data | Shows data directory path and current version; **Open folder** and confirmed **Clear local data** |

After changing workload, mapping, or MCP address settings, click **Save settings**.

---

## Frequently asked questions

**The application will not start, or the window flashes and disappears**  
The native desktop app renders directly with MyGo and does **not** need WebView2. Confirm that the executable is in a writable local folder, has a valid digital signature, and that no other copy is already running. On machines without a Direct3D 11 capable graphics driver, updating Windows or the graphics driver resolves most startup failures.

**A second window closes immediately**  
This is expected. Only one instance can run; the existing window is restored and focused.

**Account testing keeps failing on the captcha**  
Wait one minute and test again. If it still fails, confirm the password and try signing in to RTA in a browser.

**Sales analysis reports that there are no stores**  
On **Accounts**, confirm that the profile is enabled and that the last test succeeded. Some logins genuinely have no store access.

**Where is PDF export?**  
The MyGo native app exports Markdown (`.md`), JSON (`.json`), and Excel (`.xlsx`). CJK PDF export currently runs locally in the browser on the web edition ([rtasales.com](https://rtasales.com)), and pure-Go PDF export for the desktop app is planned as a follow-up.

**Many Excel rows report that the store could not be mapped**  
Column C does not match an RTA store id. Correct the workbook, or configure a mapping file in **Settings**.

**Save reports that the source file changed**  
Do not edit the source workbook in Excel after analysis starts. Rescan and analyze again.

**Are passwords stored securely?**  
Login names and passwords are stored in **Windows Credential Manager**. Sales report caches are different: `sales-report.json.gz` is compressed but **not encrypted** on disk. Treat the data folder as sensitive business data.

---

## Data location

Application data lives in the OS user config directory (keeping the folder name `RTA Excel Filler` so existing data continues to load):

`%APPDATA%\RTA Excel Filler`  
(typically `C:\Users\<your user name>\AppData\Roaming\RTA Excel Filler`)

Key files stored here:

- `profiles.json` — non-sensitive account metadata (display name, enabled, priority)
- `mancodes.json` — item-code groups
- `cookies\<profileID>.bin` — encrypted login cookies (Windows DPAPI)
- `sales-report.json.gz` — last completed sales report (gzip-compressed, **not encrypted**)
- `workbook-session.json` — last workbook path and sheet selection (not workbook contents or previews)
- `report-history-v1\` — saved historical report summaries
- `native-ui-settings.json` — MyGo native UI preferences (theme, language, query, MCP, MCP Relay tunnel ID/secret, and RTA Relay settings)
- `mcp-tunnel.json` — CLI `rta-tunnel` state file storing the persisted tunnel ID/secret (mode `0600`)

RTA login names and passwords live in **Windows Credential Manager** under `RTA Excel Filler/profile/<profileID>`, not in these files.

To clear all local application data, use **Settings → Clear local data** (after confirmation it removes accounts, credentials, cookies, report cache, workbook session, history, and item-code groups without touching exported files or source workbooks). You can also delete each account on **Accounts**, close the app completely, and remove the folder manually.

---

## For developers

CLI usage, Go library documentation, and build instructions are in [DEVELOPMENT.md](DEVELOPMENT.md).

Key entry points in this repository:

- `cmd/rta-native` — MyGo native desktop app (`RTA-Excel-Filler-portable.exe`, `mygo.json`, `scripts/build-desktop.ps1`)
- `cmd/rta-mcp` — standalone MCP server (`stdio` / Streamable `http`)
- `cmd/rta-relay` — public MCP tunnel relay server (`rta-relay`)
- `cmd/rta-tunnel` — local outbound WebSocket connector for MCP Relay (`rta-tunnel`)
- `cmd/rta-web` — standalone RTA web relay server (`desktop.NewWebServer()`, `/api/rta/*`)
- `cmd/rta-browser` & `desktop/frontend` — Go WebAssembly web edition ([rtasales.com](https://rtasales.com))
- `cmd/rta-excel-filler` — legacy Wails desktop source (retained alongside the web frontend)
- `internal/mcpserver` — MCP tools, resources, and prompt definitions
- `internal/mcptunnel` — MCP Relay WebSocket tunnel protocol, server, and client implementation
- `internal/nativeui` — pure-Go MyGo UI pages
- `internal/reportexport` — Markdown, JSON, TSV, and Excel report export logic
- `docs/public-mcp-relay.md` — MCP Relay deployment, flags, security, and testing guide
