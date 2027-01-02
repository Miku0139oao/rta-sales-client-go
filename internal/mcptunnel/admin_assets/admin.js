(() => {
  "use strict";

  // ---- constants ------------------------------------------------------------

  const SVG_NS = "http://www.w3.org/2000/svg";
  const TOKEN_KEY = "rtaRelayAdminToken";
  const REFRESH_MS = 5000;
  const VIEWS = ["overview", "sessions", "clients", "grants", "bans", "events"];
  const VIEW_TITLES = {
    overview: "總覽",
    sessions: "Sessions",
    clients: "OAuth 用戶端",
    grants: "授權 Token",
    bans: "封鎖名單",
    events: "事件紀錄",
  };

  const ICONS = {
    relay: [
      "M12 10a2 2 0 1 0 0 4 2 2 0 0 0 0-4z",
      "M7.05 7.05a7 7 0 0 0 0 9.9",
      "M16.95 16.95a7 7 0 0 0 0-9.9",
      "M4.93 4.93a10 10 0 0 0 0 14.14",
      "M19.07 19.07a10 10 0 0 0 0-14.14",
    ],
    overview: [
      "M4 5.5A1.5 1.5 0 0 1 5.5 4h4A1.5 1.5 0 0 1 11 5.5v4A1.5 1.5 0 0 1 9.5 11h-4A1.5 1.5 0 0 1 4 9.5z",
      "M13 5.5A1.5 1.5 0 0 1 14.5 4h4A1.5 1.5 0 0 1 20 5.5v4a1.5 1.5 0 0 1-1.5 1.5h-4A1.5 1.5 0 0 1 13 9.5z",
      "M4 14.5A1.5 1.5 0 0 1 5.5 13h4a1.5 1.5 0 0 1 1.5 1.5v4A1.5 1.5 0 0 1 9.5 20h-4A1.5 1.5 0 0 1 4 18.5z",
      "M13 14.5a1.5 1.5 0 0 1 1.5-1.5h4a1.5 1.5 0 0 1 1.5 1.5v4a1.5 1.5 0 0 1-1.5 1.5h-4a1.5 1.5 0 0 1-1.5-1.5z",
    ],
    sessions: [
      "M4 5.5A1.5 1.5 0 0 1 5.5 4h13A1.5 1.5 0 0 1 20 5.5v4a1.5 1.5 0 0 1-1.5 1.5h-13A1.5 1.5 0 0 1 4 9.5z",
      "M4 14.5A1.5 1.5 0 0 1 5.5 13h13a1.5 1.5 0 0 1 1.5 1.5v4a1.5 1.5 0 0 1-1.5 1.5h-13A1.5 1.5 0 0 1 4 18.5z",
      "M7.5 7.5h.01",
      "M7.5 16.5h.01",
    ],
    clients: [
      "M10 13a5 5 0 0 0 7.07 0l2-2a5 5 0 0 0-7.07-7.07l-1.1 1.1",
      "M14 11a5 5 0 0 0-7.07 0l-2 2a5 5 0 0 0 7.07 7.07l1.1-1.1",
    ],
    grants: [
      "M12 3l7 3v5c0 4.4-2.9 8-7 10-4.1-2-7-5.6-7-10V6z",
      "M9.2 12l2 2 3.6-3.8",
    ],
    bans: ["M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18z", "M5.7 5.7l12.6 12.6"],
    events: ["M8 6h12", "M8 12h12", "M8 18h12", "M4 6h.01", "M4 12h.01", "M4 18h.01"],
    refresh: [
      "M20 11a8 8 0 0 0-14.6-4.2L4 8",
      "M4 4v4h4",
      "M4 13a8 8 0 0 0 14.6 4.2L20 16",
      "M20 20v-4h-4",
    ],
    logout: ["M15 4h3a1 1 0 0 1 1 1v14a1 1 0 0 1-1 1h-3", "M10 8l-4 4 4 4", "M6 12h10"],
    search: ["M11 4a7 7 0 1 0 0 14 7 7 0 0 0 0-14z", "M20 20l-3.6-3.6"],
    chevron: ["M6 9l6 6 6-6"],
    more: ["M5 12h.01", "M12 12h.01", "M19 12h.01"],
    trash: [
      "M4 7h16",
      "M10 11v6",
      "M14 11v6",
      "M6 7l1 12a1 1 0 0 0 1 1h8a1 1 0 0 0 1-1l1-12",
      "M9 7V5a1 1 0 0 1 1-1h4a1 1 0 0 1 1 1v2",
    ],
    power: ["M12 4v8", "M7.5 6.5a7 7 0 1 0 9 0"],
    eye: [
      "M2.5 12S6 5.5 12 5.5 21.5 12 21.5 12 18 18.5 12 18.5 2.5 12 2.5 12z",
      "M12 9.5a2.5 2.5 0 1 0 0 5 2.5 2.5 0 0 0 0-5z",
    ],
    "eye-off": [
      "M4 4l16 16",
      "M10.6 6.1A9.6 9.6 0 0 1 12 6c6 0 9.5 6 9.5 6a17 17 0 0 1-3.1 3.7",
      "M6.3 7.3C3.9 9 2.5 12 2.5 12s3.5 6 9.5 6c1.3 0 2.5-.3 3.6-.7",
    ],
    alert: ["M12 4l9 16H3z", "M12 10v4", "M12 17h.01"],
    check: ["M5 12.5l4.5 4.5L19 7.5"],
    x: ["M6 6l12 12", "M18 6L6 18"],
  };

  const EVENT_LABELS = {
    tunnel_connected: "Session 連線",
    tunnel_disconnected: "Session 斷線",
    client_registered: "註冊 OAuth 用戶端",
    pairing_approved: "配對核准",
    pairing_denied: "配對拒絕",
    pairing_code_rejected: "配對碼錯誤",
    token_issued: "發行 Token",
    token_refreshed: "更新 Token",
    admin_disconnect_tunnel: "管理：中斷 Session",
    admin_delete_tunnel: "管理：刪除 Session",
    admin_ban: "管理：封鎖 IP",
    admin_unban: "管理：解除封鎖",
    admin_revoke: "管理：撤銷授權",
    admin_revoke_client: "管理：撤銷用戶端授權",
    admin_delete_client: "管理：刪除用戶端",
  };

  const EVENT_TONES = {
    tunnel_connected: "ok",
    tunnel_disconnected: "neutral",
    client_registered: "ok",
    pairing_approved: "ok",
    pairing_denied: "warn",
    pairing_code_rejected: "warn",
    token_issued: "ok",
    token_refreshed: "ok",
    admin_disconnect_tunnel: "warn",
    admin_delete_tunnel: "danger",
    admin_ban: "danger",
    admin_unban: "ok",
    admin_revoke: "warn",
    admin_revoke_client: "warn",
    admin_delete_client: "danger",
  };

  const EVENT_ICONS = {
    tunnel_connected: "power",
    tunnel_disconnected: "logout",
    client_registered: "clients",
    pairing_approved: "check",
    pairing_denied: "x",
    pairing_code_rejected: "alert",
    token_issued: "grants",
    token_refreshed: "refresh",
    admin_disconnect_tunnel: "power",
    admin_delete_tunnel: "trash",
    admin_ban: "bans",
    admin_unban: "check",
    admin_revoke: "grants",
    admin_revoke_client: "grants",
    admin_delete_client: "trash",
  };

  const COUNTER_LABELS = [
    ["tunnel_connect", "Session 連線次數"],
    ["clients_registered", "註冊 OAuth 用戶端"],
    ["authorize_get", "開啟登入頁"],
    ["authorize_approved", "配對核准"],
    ["authorize_denied", "配對拒絕"],
    ["authorize_code_rejected", "配對碼錯誤"],
    ["token_issued", "Token 發行"],
    ["token_refreshed", "Token 更新"],
    ["mcp_requests", "已驗證 MCP 請求"],
    ["rate_limited", "限流攔截"],
    ["blocked_requests", "封鎖攔截"],
  ];

  const TABLE_COLS = { "tunnels-body": 6, "clients-body": 5, "grants-body": 5, "bans-body": 4, "events-body": 6 };
  const SKELETON_WIDTHS = ["w3", "w2", "w3", "w1", "w2", "w1"];

  const $ = (id) => document.getElementById(id);

  const state = {
    token: "",
    data: null,
    loading: false,
    lastUpdated: null,
    tunnelStatus: "all",
    grantKind: "all",
  };

  let pollTimer = null;
  let menuEl = null;
  let confirmResolve = null;

  // ---- small helpers ----------------------------------------------------------

  function icon(name, size = 16) {
    const svg = document.createElementNS(SVG_NS, "svg");
    svg.setAttribute("viewBox", "0 0 24 24");
    svg.setAttribute("width", String(size));
    svg.setAttribute("height", String(size));
    svg.setAttribute("fill", "none");
    svg.setAttribute("stroke", "currentColor");
    svg.setAttribute("stroke-width", "1.8");
    svg.setAttribute("stroke-linecap", "round");
    svg.setAttribute("stroke-linejoin", "round");
    svg.setAttribute("aria-hidden", "true");
    for (const d of ICONS[name] || []) {
      const path = document.createElementNS(SVG_NS, "path");
      path.setAttribute("d", d);
      svg.append(path);
    }
    return svg;
  }

  function hydrateIcons(root = document) {
    root.querySelectorAll("[data-icon]").forEach((slot) => {
      if (slot.dataset.iconReady) return;
      slot.dataset.iconReady = "1";
      slot.append(icon(slot.dataset.icon, Number(slot.dataset.size) || 16));
    });
  }

  // el() only ever inserts data through textContent/setAttribute, so values
  // controlled by remote clients (names, redirect URIs) can never become markup.
  function el(tag, attrs, children) {
    const node = document.createElement(tag);
    if (attrs) {
      for (const [key, value] of Object.entries(attrs)) {
        if (value === undefined || value === null || value === false) continue;
        if (key === "text") node.textContent = value;
        else if (key === "class") node.className = value;
        else if (key === "dataset") Object.assign(node.dataset, value);
        else if (key === "on") {
          for (const [ev, fn] of Object.entries(value)) node.addEventListener(ev, fn);
        } else node.setAttribute(key, value === true ? "" : String(value));
      }
    }
    appendChildren(node, children);
    return node;
  }

  function appendChildren(node, children) {
    if (children === undefined || children === null) return;
    const list = Array.isArray(children) ? children : [children];
    for (const child of list) {
      if (child === undefined || child === null || child === false) continue;
      node.append(child instanceof Node ? child : document.createTextNode(String(child)));
    }
  }

  function setToken(value) {
    state.token = value || "";
    try {
      if (state.token) sessionStorage.setItem(TOKEN_KEY, state.token);
      else sessionStorage.removeItem(TOKEN_KEY);
    } catch (_) {}
  }

  function storedToken() {
    try {
      return sessionStorage.getItem(TOKEN_KEY) || "";
    } catch (_) {
      return "";
    }
  }

  function fmtAbsolute(iso) {
    if (!iso) return "—";
    const date = new Date(iso);
    if (isNaN(date.getTime())) return String(iso);
    return date.toLocaleString();
  }

  function fmtShort(iso) {
    if (!iso) return "";
    const date = new Date(iso);
    if (isNaN(date.getTime())) return "";
    try {
      return date.toLocaleString("zh-TW", { month: "numeric", day: "numeric", hour: "2-digit", minute: "2-digit" });
    } catch (_) {
      return date.toLocaleString();
    }
  }

  function relTime(iso) {
    if (!iso) return "—";
    const date = new Date(iso);
    if (isNaN(date.getTime())) return String(iso);
    const diff = (Date.now() - date.getTime()) / 1000;
    if (diff < 0) {
      const ahead = -diff;
      if (ahead < 60) return "不到 1 分鐘後";
      if (ahead < 3600) return Math.round(ahead / 60) + " 分鐘後";
      if (ahead < 7200) return "1 小時後";
      if (ahead < 86400) return Math.round(ahead / 3600) + " 小時後";
      if (ahead < 86400 * 30) return Math.round(ahead / 86400) + " 天後";
      return fmtShort(iso);
    }
    if (diff < 45) return "剛剛";
    if (diff < 90) return "1 分鐘前";
    if (diff < 3600) return Math.round(diff / 60) + " 分鐘前";
    if (diff < 7200) return "1 小時前";
    if (diff < 86400) return Math.round(diff / 3600) + " 小時前";
    if (diff < 86400 * 2) return "昨天";
    if (diff < 86400 * 30) return Math.round(diff / 86400) + " 天前";
    return fmtShort(iso);
  }

  function fmtDuration(seconds) {
    seconds = Math.max(0, Math.floor(seconds || 0));
    const days = Math.floor(seconds / 86400);
    const hours = Math.floor((seconds % 86400) / 3600);
    const minutes = Math.floor((seconds % 3600) / 60);
    const secs = seconds % 60;
    if (days) return days + " 天 " + hours + " 小時";
    if (hours) return hours + " 小時 " + minutes + " 分";
    if (minutes) return minutes + " 分 " + secs + " 秒";
    return secs + " 秒";
  }

  function eventLabel(type) {
    return EVENT_LABELS[type] || type;
  }

  function timeCell(iso, label) {
    return el("td", { class: "cell-time", "data-label": label || null }, [
      el("div", { class: "cell-val" }, [
        el("div", { text: relTime(iso), title: fmtAbsolute(iso) }),
        el("div", { class: "cell-sub num", text: fmtShort(iso) }),
      ]),
    ]);
  }

  // A labelled cell whose value is wrapped so the table can become a stack of
  // key/value rows on narrow screens (the label is shown through ::before).
  function labeledTd(label, children, attrs) {
    return el("td", Object.assign({ "data-label": label }, attrs || {}), [el("div", { class: "cell-val" }, children)]);
  }

  function emptyRow(colspan, iconName, title, hint) {
    return el("tr", null, [
      el("td", { colspan, class: "empty-cell" }, [
        el("div", { class: "empty-state" }, [
          el("span", { class: "empty-icon" }, [icon(iconName, 18)]),
          el("strong", { text: title }),
          hint ? el("span", { text: hint }) : null,
        ]),
      ]),
    ]);
  }

  function setStat(id, main, total) {
    const node = $(id);
    if (total === undefined) {
      node.textContent = String(main);
      return;
    }
    node.replaceChildren(document.createTextNode(String(main) + " "), el("small", { text: "/ " + total }));
  }

  // ---- API --------------------------------------------------------------------

  async function api(path, options = {}) {
    const headers = { Authorization: "Bearer " + state.token };
    let body;
    if (options.body !== undefined) {
      headers["Content-Type"] = "application/json";
      body = JSON.stringify(options.body);
    }
    const resp = await fetch(path, { method: options.method || "GET", headers, body, cache: "no-store" });
    let data = null;
    try {
      data = await resp.json();
    } catch (_) {}
    if (resp.status === 401) {
      const err = new Error("unauthorized");
      err.unauthorized = true;
      throw err;
    }
    if (!resp.ok) {
      const msg = (data && (data.message || data.error_description || data.error)) || "HTTP " + resp.status;
      const err = new Error(msg);
      err.status = resp.status;
      throw err;
    }
    return data;
  }

  // ---- shell: login / app / polling -------------------------------------------

  function viewFromHash() {
    const name = location.hash.replace(/^#\/?/, "").split(/[?/]/)[0];
    return VIEWS.includes(name) ? name : "overview";
  }

  function activateView() {
    const view = viewFromHash();
    document.querySelectorAll(".view").forEach((section) => {
      section.hidden = section.dataset.view !== view;
    });
    document.querySelectorAll(".nav-item").forEach((link) => {
      const active = link.dataset.nav === view;
      link.classList.toggle("active", active);
      if (active) link.setAttribute("aria-current", "page");
      else link.removeAttribute("aria-current");
    });
    document.title = VIEW_TITLES[view] + " · RTA Relay 管理後台";
    closeMenu();
  }

  function showLogin(message) {
    $("app").hidden = true;
    $("login-panel").hidden = false;
    $("login-error").hidden = !message;
    $("login-error").textContent = message || "";
    $("login-submit").disabled = false;
    $("login-submit").textContent = "登入";
    $("token-input").focus();
  }

  function showApp() {
    $("login-panel").hidden = true;
    $("app").hidden = false;
    activateView();
    startPolling();
    if (!state.data) refresh();
    else renderAll();
  }

  function logout(message) {
    setToken("");
    state.data = null;
    state.lastUpdated = null;
    stopPolling();
    closeMenu();
    closeConfirm(false);
    showLogin(message || "");
  }

  function showBanner(message) {
    $("error-text").textContent = message;
    $("error-banner").hidden = false;
  }

  function hideBanner() {
    $("error-banner").hidden = true;
  }

  function updateLive(kind) {
    const dot = $("live-dot");
    dot.classList.remove("paused", "error");
    const auto = $("auto-refresh").checked;
    const stamp = state.lastUpdated
      ? state.lastUpdated.toLocaleTimeString("zh-TW", { hour12: false })
      : "";
    if (kind === "error") {
      dot.classList.add("error");
      $("live-text").textContent = "更新失敗，稍後重試";
    } else if (!auto) {
      dot.classList.add("paused");
      $("live-text").textContent = stamp ? "已暫停自動更新 · " + stamp : "已暫停自動更新";
    } else {
      $("live-text").textContent = stamp ? "即時更新 · " + stamp : "即時更新";
    }
  }

  function startPolling() {
    stopPolling();
    pollTimer = setInterval(() => {
      if (!state.token) return;
      if (!$("auto-refresh").checked) return;
      if (document.hidden) return;
      refresh();
    }, REFRESH_MS);
  }

  function stopPolling() {
    if (pollTimer) {
      clearInterval(pollTimer);
      pollTimer = null;
    }
  }

  function refreshButtons() {
    return document.querySelectorAll("#refresh-btn, [data-refresh]");
  }

  function setRefreshing(busy) {
    refreshButtons().forEach((btn) => {
      btn.disabled = busy;
      btn.classList.toggle("busy", busy);
    });
  }

  async function refresh() {
    if (!state.token || state.loading) return state.data ? "ok" : "busy";
    state.loading = true;
    setRefreshing(true);
    try {
      const [overview, tunnels, clients, grants, bans, events] = await Promise.all([
        api("/admin/api/overview"),
        api("/admin/api/tunnels"),
        api("/admin/api/clients"),
        api("/admin/api/grants"),
        api("/admin/api/bans"),
        api("/admin/api/events?limit=200"),
      ]);
      state.data = {
        overview,
        tunnels: tunnels.tunnels || [],
        clients: clients.clients || [],
        grants: grants.grants || [],
        bans: bans.bans || [],
        events: events.events || [],
      };
      state.lastUpdated = new Date();
      hideBanner();
      renderAll();
      updateLive("ok");
      return "ok";
    } catch (err) {
      if (err.unauthorized) {
        logout("Token 不正確或已失效，請重新輸入。");
        return "unauthorized";
      }
      showBanner("更新失敗：" + err.message);
      updateLive("error");
      if (!state.data) renderLoadError();
      return "error";
    } finally {
      state.loading = false;
      setRefreshing(false);
    }
  }

  // ---- render: overview -------------------------------------------------------

  function renderSkeletons() {
    const colsMap = Object.assign({ "overview-sessions": 6 }, TABLE_COLS);
    for (const [id, cols] of Object.entries(colsMap)) {
      const body = $(id);
      if (!body) continue;
      body.replaceChildren();
      const rowCount = id === "overview-sessions" ? 3 : 4;
      for (let r = 0; r < rowCount; r++) {
        const cells = [];
        for (let c = 0; c < cols; c++) {
          const width = c === cols - 1 ? "w1" : SKELETON_WIDTHS[(r + c) % SKELETON_WIDTHS.length];
          cells.push(el("td", null, [el("span", { class: "skel " + width })]));
        }
        body.append(el("tr", { class: "skel-row" }, cells));
      }
    }
    $("overview-events").replaceChildren(el("li", { class: "empty-line", text: "載入中…" }));
    $("overview-counters").replaceChildren();
  }

  function renderLoadError() {
    const colsMap = Object.assign({ "overview-sessions": 6 }, TABLE_COLS);
    for (const [id, cols] of Object.entries(colsMap)) {
      const body = $(id);
      if (!body) continue;
      body.replaceChildren(emptyRow(cols, "alert", "無法載入資料", "請確認與 relay 的連線，然後按「重新整理」再試一次。"));
    }
    $("overview-events").replaceChildren(el("li", { class: "empty-line", text: "無法載入事件紀錄。" }));
    $("overview-counters").replaceChildren();
  }

  function tunnelActions(t) {
    return el("div", { class: "row-actions" }, [
      t.connected
        ? el("button", { type: "button", class: "btn ghost small", dataset: { action: "tunnel-disconnect", id: t.id } }, [icon("power", 14), "中斷"])
        : null,
      el(
        "button",
        {
          type: "button",
          class: "btn ghost small icon-only",
          "aria-label": "「" + (t.name || t.id) + "」的更多操作",
          "aria-haspopup": "menu",
          "aria-expanded": "false",
          dataset: { menu: "tunnel", id: t.id },
        },
        [icon("more", 16)]
      ),
    ]);
  }

  function tunnelRow(t) {
    return el("tr", { class: "row" }, [
      el("td", { class: "row-title" }, [
        el("div", { class: "cell-title", text: t.name || "未命名 session" }),
        el("div", { class: "cell-sub mono", text: t.id }),
      ]),
      labeledTd("狀態", [
        el("span", { class: "pill " + (t.connected ? "ok" : "off") }, [
          el("span", { class: "dot", "aria-hidden": "true" }),
          t.connected ? "上線" : "離線",
        ]),
      ]),
      labeledTd("來源 IP", [el("span", { class: "mono", text: t.ownerIp || "—" })]),
      labeledTd("授權", (t.accessGrants || 0) + " / " + (t.refreshGrants || 0), { class: "num" }),
      timeCell(t.lastSeen, "最後活動"),
      el("td", { class: "col-actions" }, [tunnelActions(t)]),
    ]);
  }

  function renderOverview(d) {
    const o = d.overview;
    setStat("stat-sessions", o.tunnels.connected, o.tunnels.total);
    setStat("stat-grants", o.oauth.accessGrants, o.oauth.refreshGrants);
    setStat("stat-clients", o.oauth.clients);
    $("stat-clients-hint").textContent = "等待授權 " + o.oauth.consents + " · 授權碼 " + o.oauth.codes;
    setStat("stat-bans", o.bans);
    $("overview-uptime").textContent = "已運行 " + fmtDuration(o.uptimeSeconds) + " · 自 " + fmtAbsolute(o.startedAt);

    const sessionsBody = $("overview-sessions");
    sessionsBody.replaceChildren();
    const online = d.tunnels.filter((t) => t.connected);
    if (!online.length) {
      sessionsBody.append(
        emptyRow(6, "sessions", "目前沒有上線的 session", "啟動桌面 App 的 MCP Relay 頁，或執行 rta-tunnel 後，session 會自動出現在這裡。")
      );
    } else {
      for (const t of online.slice(0, 6)) sessionsBody.append(tunnelRow(t));
    }

    const eventsList = $("overview-events");
    eventsList.replaceChildren();
    if (!d.events.length) {
      eventsList.append(el("li", { class: "empty-line", text: "尚無事件紀錄。" }));
    } else {
      for (const e of d.events.slice(0, 6)) {
        const metaParts = [];
        if (e.clientName || e.clientId) metaParts.push(e.clientName || e.clientId);
        if (e.tunnelId) metaParts.push(e.tunnelId);
        if (e.ip) metaParts.push(e.ip);
        const tone = EVENT_TONES[e.type] || "neutral";
        eventsList.append(
          el("li", null, [
            el("span", { class: "activity-icon " + tone, "aria-hidden": "true" }, [icon(EVENT_ICONS[e.type] || "events", 15)]),
            el("div", { class: "activity-main" }, [
              el("span", { class: "activity-title", text: eventLabel(e.type) }),
              metaParts.length ? el("span", { class: "activity-meta", text: metaParts.join(" · ") }) : null,
            ]),
            el("span", { class: "activity-time", text: relTime(e.time), title: fmtAbsolute(e.time) }),
          ])
        );
      }
    }

    const counters = $("overview-counters");
    counters.replaceChildren();
    for (const [key, label] of COUNTER_LABELS) {
      counters.append(
        el("div", { class: "counter-row" }, [
          el("dt", { text: label }),
          el("dd", { text: String((o.counters && o.counters[key]) || 0) }),
        ])
      );
    }
  }

  // ---- render: sessions -------------------------------------------------------

  function renderTunnels() {
    if (!state.data) return;
    const all = state.data.tunnels;
    const query = $("tunnel-search").value.trim().toLowerCase();
    const status = state.tunnelStatus;
    const rows = all.filter((t) => {
      if (status === "online" && !t.connected) return false;
      if (status === "offline" && t.connected) return false;
      if (!query) return true;
      return [t.id, t.name, t.ownerIp].some((v) => (v || "").toLowerCase().includes(query));
    });
    $("tunnel-count").textContent = "顯示 " + rows.length + " / " + all.length + " 個";

    const body = $("tunnels-body");
    body.replaceChildren();
    if (!all.length) {
      body.append(emptyRow(6, "sessions", "還沒有任何 session 連上 relay", "在桌面 App 的 MCP Relay 頁啟動 relay，或執行 rta-tunnel，session 會自動出現在這裡。"));
      return;
    }
    if (!rows.length) {
      body.append(emptyRow(6, "search", "沒有符合篩選條件的 session", "試著清除搜尋字串或切換狀態篩選。"));
      return;
    }
    for (const t of rows) body.append(tunnelRow(t));
  }

  // ---- render: clients --------------------------------------------------------

  function renderClients() {
    if (!state.data) return;
    const all = state.data.clients;
    const query = $("client-search").value.trim().toLowerCase();
    const rows = all.filter((c) => {
      if (!query) return true;
      return [c.id, c.name].concat(c.redirectUris || []).some((v) => (v || "").toLowerCase().includes(query));
    });
    $("client-count").textContent = "顯示 " + rows.length + " / " + all.length + " 個";

    const body = $("clients-body");
    body.replaceChildren();
    if (!all.length) {
      body.append(emptyRow(5, "clients", "尚無 OAuth 用戶端", "AI 用戶端第一次連線時會自動註冊並出現在這裡。"));
      return;
    }
    if (!rows.length) {
      body.append(emptyRow(5, "search", "沒有符合篩選條件的用戶端", "試著清除搜尋字串。"));
      return;
    }
    for (const c of rows) {
      const uris = c.redirectUris || [];
      const uriNodes = uris.slice(0, 2).map((uri) => el("div", { class: "mono cell-sub", text: uri, title: uri }));
      if (uris.length > 2) uriNodes.push(el("div", { class: "cell-sub", text: "+" + (uris.length - 2) + " 個回呼 URI" }));
      if (!uriNodes.length) uriNodes.push(el("div", { class: "cell-sub", text: "—" }));
      body.append(
        el("tr", { class: "row" }, [
          el("td", { class: "row-title" }, [
            el("div", { class: "cell-title", text: c.name || "未命名用戶端" }),
            el("div", { class: "cell-sub mono", text: c.id }),
          ]),
          labeledTd("回呼 URI", [el("div", { class: "uri-list" }, uriNodes)]),
          labeledTd("授權", (c.accessGrants || 0) + " / " + (c.refreshGrants || 0), { class: "num" }),
          timeCell(c.created, "註冊時間"),
          el("td", { class: "col-actions" }, [
            el(
              "button",
              {
                type: "button",
                class: "btn ghost small icon-only",
                "aria-label": "「" + (c.name || c.id) + "」的更多操作",
                "aria-haspopup": "menu",
                "aria-expanded": "false",
                dataset: { menu: "client", id: c.id },
              },
              [icon("more", 16)]
            ),
          ]),
        ])
      );
    }
  }

  // ---- render: grants ---------------------------------------------------------

  function renderGrants() {
    if (!state.data) return;
    const all = state.data.grants;
    const query = $("grant-search").value.trim().toLowerCase();
    const kind = state.grantKind;
    const rows = all.filter((g) => {
      if (kind !== "all" && g.kind !== kind) return false;
      if (!query) return true;
      return [g.clientName, g.clientId, g.tunnelId, g.scope, g.id].some((v) => (v || "").toLowerCase().includes(query));
    });
    $("grant-count").textContent = "顯示 " + rows.length + " / " + all.length + " 個授權";

    const body = $("grants-body");
    body.replaceChildren();
    if (!all.length) {
      body.append(emptyRow(5, "grants", "目前沒有任何已授權的 token", "在 AI 用戶端完成配對碼授權後，access / refresh token 會出現在這裡。"));
      return;
    }
    if (!rows.length) {
      body.append(emptyRow(5, "search", "沒有符合篩選條件的授權", "試著清除搜尋字串或切換類型。"));
      return;
    }
    for (const g of rows) {
      body.append(
        el("tr", { class: "row" }, [
          el("td", { class: "row-title" }, [el("span", { class: "pill " + (g.kind === "access" ? "accent" : "info"), text: g.kind })]),
          labeledTd("用戶端", [
            el("div", { class: "cell-title", text: g.clientName || "未命名用戶端" }),
            el("div", { class: "cell-sub mono", text: g.clientId }),
          ]),
          labeledTd("Session", [el("span", { class: "mono", text: g.tunnelId || "—" })]),
          labeledTd("Scope", g.scope || "—"),
          timeCell(g.expires, "到期"),
        ])
      );
    }
  }

  // ---- render: bans -----------------------------------------------------------

  function renderBans() {
    if (!state.data) return;
    const all = state.data.bans;
    const body = $("bans-body");
    body.replaceChildren();
    if (!all.length) {
      body.append(emptyRow(4, "bans", "封鎖名單是空的", "在上方輸入 IP 或 CIDR 即可封鎖。被封鎖的來源無法建立 session、使用 OAuth 或呼叫 MCP。"));
      return;
    }
    for (const b of all) {
      body.append(
        el("tr", { class: "row" }, [
          el("td", { class: "row-title" }, [el("span", { class: "mono", text: b.target })]),
          labeledTd("原因", b.reason || "—"),
          timeCell(b.created, "封鎖時間"),
          el("td", { class: "col-actions" }, [
            el("button", { type: "button", class: "btn ghost small", dataset: { action: "unban", target: b.target } }, [icon("check", 14), "解除封鎖"]),
          ]),
        ])
      );
    }
  }

  // ---- render: events ---------------------------------------------------------

  function renderEvents() {
    if (!state.data) return;
    const all = state.data.events;
    const type = $("event-type").value;
    const query = $("event-search").value.trim().toLowerCase();
    const rows = all.filter((e) => {
      if (type && e.type !== type) return false;
      if (!query) return true;
      return [eventLabel(e.type), e.type, e.ip, e.tunnelId, e.clientId, e.clientName, e.message].some((v) =>
        (v || "").toLowerCase().includes(query)
      );
    });
    $("event-count").textContent = "顯示 " + rows.length + " / " + all.length + " 筆";

    const body = $("events-body");
    body.replaceChildren();
    if (!all.length) {
      body.append(emptyRow(6, "events", "尚無事件紀錄", "連線、配對與管理操作發生時會記錄在這裡。"));
      return;
    }
    if (!rows.length) {
      body.append(emptyRow(6, "search", "沒有符合篩選條件的事件", "試著清除搜尋字串或切換事件類型。"));
      return;
    }
    for (const e of rows) {
      const client = e.clientName ? e.clientName + (e.clientId ? " (" + e.clientId + ")" : "") : e.clientId;
      body.append(
        el("tr", { class: "row" }, [
          timeCell(e.time),
          labeledTd("事件", [
            el("span", { class: "activity-title" }, [
              el("span", { class: "dot " + (EVENT_TONES[e.type] || "neutral"), "aria-hidden": "true", title: e.type }),
              " ",
              eventLabel(e.type),
            ]),
          ], { class: "nowrap" }),
          labeledTd("IP", [el("span", { class: "mono", text: e.ip || "—" })], { class: "nowrap" }),
          labeledTd("Session", [el("span", { class: "mono", text: e.tunnelId || "—" })], { class: "nowrap" }),
          labeledTd("用戶端", [
            el("div", { text: e.clientName || client || "—" }),
            e.clientName && e.clientId ? el("div", { class: "cell-sub mono", text: e.clientId }) : null,
          ]),
          labeledTd("訊息", e.message || "—"),
        ])
      );
    }
  }

  // ---- render: shared ---------------------------------------------------------

  function setBadge(id, count) {
    const node = $(id);
    node.hidden = !count || count <= 0;
    node.textContent = String(count || 0);
  }

  function renderAll() {
    if (!state.data) return;
    const d = state.data;
    // Background refreshes rebuild the tables; keep the keyboard focus and any
    // open row menu attached to the equivalent fresh node instead of dropping them.
    const activeKey = focusKey(document.activeElement);
    const menuKey = menuEl ? focusKey(menuEl._anchor) : null;
    setBadge("badge-sessions", d.overview.tunnels.connected);
    setBadge("badge-clients", d.clients.length);
    setBadge("badge-bans", d.bans.length);
    renderOverview(d);
    renderTunnels();
    renderClients();
    renderGrants();
    renderBans();
    renderEvents();
    if (menuKey && menuEl) {
      const anchor = anchorFor(menuKey);
      if (anchor) {
        if (menuEl._anchor !== anchor) {
          if (menuEl._anchor) menuEl._anchor.setAttribute("aria-expanded", "false");
          menuEl._anchor = anchor;
          anchor.setAttribute("aria-expanded", "true");
        }
        positionMenu(menuEl, anchor);
      } else {
        closeMenu();
      }
    }
    if (!menuEl && activeKey) {
      const target = anchorFor(activeKey);
      if (target && target !== document.activeElement && typeof target.focus === "function") {
        target.focus({ preventScroll: true });
      }
    }
  }

  function cssEscape(value) {
    const text = String(value == null ? "" : value);
    if (window.CSS && typeof window.CSS.escape === "function") return window.CSS.escape(text);
    return text.replace(/["\\]/g, "\\$&");
  }

  function anchorSelector(key) {
    if (key.menu) return { sel: '[data-menu="' + cssEscape(key.menu) + '"][data-id="' + cssEscape(key.id || "") + '"]' };
    if (key.action) {
      if (key.target !== undefined) return { sel: '[data-action="' + cssEscape(key.action) + '"][data-target="' + cssEscape(key.target || "") + '"]' };
      return { sel: '[data-action="' + cssEscape(key.action) + '"][data-id="' + cssEscape(key.id || "") + '"]' };
    }
    if (key.id) return { sel: "#" + cssEscape(key.id) };
    return null;
  }

  function focusKey(node) {
    if (!node || node === document.body || !(node instanceof Element)) return null;
    if (node.id) return { id: node.id };
    const d = node.dataset || {};
    if (d.menu) return { menu: d.menu, id: d.id || "" };
    if (d.action) return { action: d.action, id: d.id || "", target: d.target };
    return null;
  }

  function anchorFor(key) {
    if (!key) return null;
    if (key.id && !key.menu && !key.action) return document.getElementById(key.id);
    const desc = anchorSelector(key);
    if (!desc) return null;
    try {
      // Rows exist in both the overview and the dedicated view; only the visible
      // view holds the live control the operator is focused on.
      const view = document.querySelector(".view:not([hidden])");
      return (view || document).querySelector(desc.sel);
    } catch (_) {
      return null;
    }
  }

  // ---- row action menu --------------------------------------------------------

  function closeMenu(refocus = false) {
    if (!menuEl) return;
    const anchor = menuEl._anchor;
    menuEl.remove();
    menuEl = null;
    if (anchor) {
      anchor.setAttribute("aria-expanded", "false");
      if (refocus && document.contains(anchor)) anchor.focus();
    }
  }

  function openMenu(anchor, items) {
    closeMenu();
    if (!items.length) return;
    const menu = el(
      "div",
      { class: "menu", role: "menu" },
      items.map((item) =>
        el(
          "button",
          {
            type: "button",
            role: "menuitem",
            class: item.danger ? "danger" : null,
            on: {
              click: () => {
                closeMenu();
                item.run();
              },
            },
          },
          [icon(item.icon, 15), el("span", { text: item.label })]
        )
      )
    );
    menu.style.visibility = "hidden";
    document.body.append(menu);
    positionMenu(menu, anchor);
    menu.style.visibility = "";
    menu._anchor = anchor;
    menuEl = menu;
    anchor.setAttribute("aria-expanded", "true");
    const first = menu.querySelector("button");
    if (first) first.focus();
  }

  function positionMenu(menu, anchor) {
    if (!anchor || !document.contains(anchor)) return;
    const rect = anchor.getBoundingClientRect();
    const menuWidth = menu.offsetWidth;
    const menuHeight = menu.offsetHeight;
    let left = Math.min(rect.right - menuWidth, window.innerWidth - menuWidth - 8);
    left = Math.max(8, left);
    let top = rect.bottom + 6;
    if (top + menuHeight > window.innerHeight - 8) top = Math.max(8, rect.top - menuHeight - 6);
    menu.style.left = left + "px";
    menu.style.top = top + "px";
  }

  function findTunnel(id) {
    return state.data ? state.data.tunnels.find((t) => t.id === id) : null;
  }

  function findClient(id) {
    return state.data ? state.data.clients.find((c) => c.id === id) : null;
  }

  function tunnelMenuItems(t) {
    const items = [];
    if ((t.accessGrants || 0) + (t.refreshGrants || 0) > 0) {
      items.push({ label: "撤銷授權", icon: "grants", run: () => revokeTunnel(t) });
    }
    if (t.ownerIp && t.ownerIp !== "unknown") {
      items.push({ label: "封鎖 IP " + t.ownerIp, icon: "bans", danger: true, run: () => banIp(t.ownerIp, "從 session 列表封鎖") });
    }
    items.push({ label: "刪除 Session", icon: "trash", danger: true, run: () => deleteTunnel(t) });
    return items;
  }

  function clientMenuItems(c) {
    return [
      { label: "撤銷授權", icon: "grants", run: () => revokeClient(c) },
      { label: "刪除用戶端", icon: "trash", danger: true, run: () => deleteClient(c) },
    ];
  }

  // ---- confirm dialog ---------------------------------------------------------

  function confirmDialog({ title, body, okLabel, danger = true }) {
    return new Promise((resolve) => {
      const dialog = $("confirm-dialog");
      $("confirm-title").textContent = title;
      $("confirm-body").textContent = body;
      const ok = $("confirm-ok");
      ok.textContent = okLabel || "確認";
      ok.className = "btn " + (danger ? "danger solid" : "primary");
      confirmResolve = resolve;
      dialog.returnValue = "";
      dialog.showModal();
    });
  }

  function closeConfirm(result) {
    const dialog = $("confirm-dialog");
    if (dialog.open) dialog.close(result ? "confirm" : "cancel");
    else if (confirmResolve) {
      const resolve = confirmResolve;
      confirmResolve = null;
      resolve(false);
    }
  }

  // ---- toasts -----------------------------------------------------------------

  function toast(message, kind = "success") {
    const node = el("div", { class: "toast " + kind, role: kind === "error" ? "alert" : "status" }, [
      icon(kind === "error" ? "alert" : "check", 16),
      el("span", { text: message }),
    ]);
    $("toasts").append(node);
    setTimeout(() => {
      node.classList.add("out");
      setTimeout(() => node.remove(), 240);
    }, kind === "error" ? 6000 : 4200);
  }

  // ---- mutations --------------------------------------------------------------

  function revokeSummary(r) {
    if (!r) return "";
    const parts = [];
    if (r.accessRevoked) parts.push("access " + r.accessRevoked);
    if (r.refreshRevoked) parts.push("refresh " + r.refreshRevoked);
    if (r.authCodesRevoked) parts.push("待用授權碼 " + r.authCodesRevoked);
    return parts.length ? "（" + parts.join("、") + "）" : "";
  }

  async function runAction(fn, message) {
    try {
      const result = await fn();
      toast(typeof message === "function" ? message(result) : message, "success");
      refresh();
      return true;
    } catch (err) {
      if (!err.unauthorized) toast("操作失敗：" + err.message, "error");
      return false;
    }
  }

  function disconnectTunnel(id) {
    runAction(
      () => api("/admin/api/tunnels/" + encodeURIComponent(id) + "/disconnect", { method: "POST", body: {} }),
      "已中斷 " + id + "，連線器可能會自動重連。"
    );
  }

  async function deleteTunnel(t) {
    const ok = await confirmDialog({
      title: "刪除這個 session？",
      body:
        "會中斷「" + (t.name || t.id) + "」的連線，並撤銷它的所有 token 與待用授權碼。若連線器仍在執行，可能會自動重新註冊。",
      okLabel: "刪除 Session",
    });
    if (!ok) return;
    await runAction(
      () => api("/admin/api/tunnels/" + encodeURIComponent(t.id) + "/delete", { method: "POST", body: {} }),
      (r) => "已刪除 session " + t.id + revokeSummary(r)
    );
  }

  async function revokeTunnel(t) {
    const ok = await confirmDialog({
      title: "撤銷這個 session 的授權？",
      body:
        "綁定 session " + t.id + " 的所有 access / refresh token 與待用授權碼會立即失效，AI 用戶端需要使用配對碼重新授權。",
      okLabel: "撤銷授權",
    });
    if (!ok) return;
    await runAction(
      () => api("/admin/api/revoke", { method: "POST", body: { tunnelId: t.id } }),
      (r) => "已撤銷授權" + revokeSummary(r)
    );
  }

  async function banIp(ip, reason) {
    const ok = await confirmDialog({
      title: "封鎖 " + ip + "？",
      body:
        "會立即中斷並刪除這個 IP 的所有 session、撤銷其授權，之後拒絕此 IP 的 session 連線、OAuth 與 MCP 請求。之後可以在封鎖名單解除。",
      okLabel: "封鎖 IP",
    });
    if (!ok) return false;
    return runAction(
      () => api("/admin/api/bans", { method: "POST", body: { target: ip, reason: reason || "" } }),
      (r) =>
        "已封鎖 " + r.ban.target + "：中斷 " + r.kicked + " 個連線、刪除 " + r.tunnelsRemoved + " 個 session" + revokeSummary(r)
    );
  }

  function unban(target) {
    runAction(() => api("/admin/api/unban", { method: "POST", body: { target } }), "已解除封鎖 " + target);
  }

  async function revokeClient(c) {
    const name = c.name || c.id;
    const ok = await confirmDialog({
      title: "撤銷「" + name + "」的所有授權？",
      body: "這個用戶端的 access / refresh token 與待用授權碼會立即失效，之後需要重新用配對碼授權。用戶端註冊會保留。",
      okLabel: "撤銷授權",
    });
    if (!ok) return;
    await runAction(
      () => api("/admin/api/clients/" + encodeURIComponent(c.id) + "/revoke", { method: "POST", body: {} }),
      (r) => "已撤銷「" + name + "」的授權" + revokeSummary(r)
    );
  }

  async function deleteClient(c) {
    const name = c.name || c.id;
    const ok = await confirmDialog({
      title: "刪除用戶端「" + name + "」？",
      body: "會同時移除註冊、所有 token 與待用的同意請求。這個用戶端之後必須重新註冊才能再連線。",
      okLabel: "刪除用戶端",
    });
    if (!ok) return;
    await runAction(
      () => api("/admin/api/clients/" + encodeURIComponent(c.id) + "/delete", { method: "POST", body: {} }),
      (r) => "已刪除用戶端「" + name + "」" + revokeSummary(r)
    );
  }

  // ---- wiring -----------------------------------------------------------------

  function populateEventTypes() {
    const select = $("event-type");
    select.replaceChildren(el("option", { value: "", text: "全部事件" }));
    for (const [value, label] of Object.entries(EVENT_LABELS)) {
      select.append(el("option", { value, text: label }));
    }
  }

  function renderToggleIcon(visible) {
    const btn = $("toggle-token");
    btn.replaceChildren(icon(visible ? "eye-off" : "eye", 18));
    btn.setAttribute("aria-label", visible ? "隱藏 token" : "顯示 token");
    btn.setAttribute("aria-pressed", visible ? "true" : "false");
  }

  function isTypingTarget(target) {
    if (!target) return false;
    const tag = target.tagName;
    return tag === "INPUT" || tag === "SELECT" || tag === "TEXTAREA" || target.isContentEditable;
  }

  function bind() {
    hydrateIcons();
    renderToggleIcon(false);
    populateEventTypes();

    $("toggle-token").addEventListener("click", () => {
      const input = $("token-input");
      const show = input.type === "password";
      input.type = show ? "text" : "password";
      renderToggleIcon(show);
      input.focus();
    });

    $("login-form").addEventListener("submit", async (ev) => {
      ev.preventDefault();
      const value = $("token-input").value.trim();
      if (!value || state.loading) return;
      setToken(value);
      $("login-submit").disabled = true;
      $("login-submit").textContent = "登入中…";
      const result = await refresh();
      if (result === "ok") {
        $("token-input").value = "";
        showApp();
      } else if (result !== "unauthorized") {
        logout("登入失敗：" + ($("error-text").textContent || "無法連線"));
      }
    });

    document.querySelectorAll("#logout-btn, [data-logout]").forEach((btn) => {
      btn.addEventListener("click", () => logout(""));
    });
    refreshButtons().forEach((btn) => {
      btn.addEventListener("click", () => refresh());
    });
    $("error-dismiss").addEventListener("click", hideBanner);
    $("auto-refresh").addEventListener("change", () => {
      updateLive("ok");
      if ($("auto-refresh").checked && state.token && !state.data) refresh();
    });

    window.addEventListener("hashchange", activateView);

    document.addEventListener("visibilitychange", () => {
      if (!document.hidden && state.token && $("auto-refresh").checked && !state.loading) refresh();
    });

    $("tunnel-search").addEventListener("input", renderTunnels);
    $("client-search").addEventListener("input", renderClients);
    $("grant-search").addEventListener("input", renderGrants);
    $("event-search").addEventListener("input", renderEvents);
    $("event-type").addEventListener("change", renderEvents);

    $("tunnel-status-group").addEventListener("click", (ev) => {
      const btn = ev.target.closest("button[data-tunnel-status]");
      if (!btn) return;
      state.tunnelStatus = btn.dataset.tunnelStatus;
      for (const b of $("tunnel-status-group").querySelectorAll("button")) {
        b.setAttribute("aria-pressed", b === btn ? "true" : "false");
      }
      renderTunnels();
    });

    $("grant-kind-group").addEventListener("click", (ev) => {
      const btn = ev.target.closest("button[data-grant-kind]");
      if (!btn) return;
      state.grantKind = btn.dataset.grantKind;
      for (const b of $("grant-kind-group").querySelectorAll("button")) {
        b.setAttribute("aria-pressed", b === btn ? "true" : "false");
      }
      renderGrants();
    });

    $("ban-form").addEventListener("submit", async (ev) => {
      ev.preventDefault();
      const target = $("ban-target").value.trim();
      const reason = $("ban-reason").value.trim();
      if (!target) return;
      const done = await banIp(target, reason);
      if (done) {
        $("ban-target").value = "";
        $("ban-reason").value = "";
      }
    });

    $("main").addEventListener("click", (ev) => {
      const menuBtn = ev.target.closest("[data-menu]");
      if (menuBtn) {
        if (menuEl && menuEl._anchor === menuBtn) {
          closeMenu();
          return;
        }
        const kind = menuBtn.dataset.menu;
        const id = menuBtn.dataset.id;
        if (kind === "tunnel") {
          const t = findTunnel(id);
          if (t) openMenu(menuBtn, tunnelMenuItems(t));
        } else if (kind === "client") {
          const c = findClient(id);
          if (c) openMenu(menuBtn, clientMenuItems(c));
        }
        return;
      }
      const actionBtn = ev.target.closest("[data-action]");
      if (!actionBtn) return;
      if (actionBtn.dataset.action === "tunnel-disconnect") disconnectTunnel(actionBtn.dataset.id);
      else if (actionBtn.dataset.action === "unban") unban(actionBtn.dataset.target);
    });

    document.addEventListener("pointerdown", (ev) => {
      if (!menuEl) return;
      if (menuEl.contains(ev.target)) return;
      if (ev.target.closest && ev.target.closest("[data-menu]")) return;
      closeMenu();
    });

    window.addEventListener("scroll", () => closeMenu(), true);
    window.addEventListener("resize", () => closeMenu());

    document.addEventListener("keydown", (ev) => {
      if (menuEl) {
        if (ev.key === "Escape") {
          ev.preventDefault();
          closeMenu(true);
          return;
        }
        if (ev.key === "ArrowDown" || ev.key === "ArrowUp") {
          ev.preventDefault();
          const buttons = Array.from(menuEl.querySelectorAll("button"));
          const index = buttons.indexOf(document.activeElement);
          const next = ev.key === "ArrowDown" ? (index + 1) % buttons.length : (index - 1 + buttons.length) % buttons.length;
          buttons[next].focus();
          return;
        }
      }
      if (ev.key === "/" && !isTypingTarget(ev.target) && !$("app").hidden) {
        const search = document.querySelector(".view:not([hidden]) input[type=search]");
        if (search) {
          ev.preventDefault();
          search.focus();
        }
      }
    });

    const dialog = $("confirm-dialog");
    $("confirm-ok").addEventListener("click", () => dialog.close("confirm"));
    $("confirm-cancel").addEventListener("click", () => dialog.close("cancel"));
    dialog.addEventListener("click", (ev) => {
      if (ev.target === dialog) dialog.close("cancel");
    });
    dialog.addEventListener("close", () => {
      const resolve = confirmResolve;
      confirmResolve = null;
      if (resolve) resolve(dialog.returnValue === "confirm");
    });
  }

  function boot() {
    bind();
    renderSkeletons();
    activateView();
    const saved = storedToken();
    if (saved) {
      state.token = saved;
      showApp();
      refresh();
    } else {
      showLogin("");
    }
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", boot);
  } else {
    boot();
  }
})();
