# 實作狀態：前端運算＋最小 RTA 中繼

更新日期：2026-11-05。分支 `release/v0.4.10`，基底 `2be8bf7`。

**已部署到 https://rtasales.com（2026-11-05 03:10 CST）。工作樹仍未 commit、未 push，也沒有建立版本標籤或 GitHub Release。**

部署前的伺服器備份在 `/srv/backup-rtasales/`：`pre-rtasales-20261105-030754.tar.gz`（舊靜態站）、`rta-web-20261105-030754`（舊 binary）、`rta-web.service-20261105-030754`（舊 unit）。回復方式：解開 tar 覆蓋 `/srv/pre-rtasales`、把舊 binary 裝回 `/usr/local/bin/rta-web`、還原 unit 後 `systemctl daemon-reload && systemctl restart rta-web`。

## 這輪完成的事

原本交接列的 P0／P1 全部處理完，並補上整合驗證：

- **P0 門店錯標**：`internal/analysiscore/packed.go` 的 `appendStore` 改為先完整驗證整間門店的列，全部通過才寫入 rows／字典／store index。失敗門店不再留下半套資料，也不會讓後續門店被編到錯的索引。同時刪掉 `desktop/sales_analysis_items.go` 裡已無人呼叫的舊 builder，避免兩邊分歧。
- **P1 WASM 可重建**：`scripts/build-web-wasm.mjs` 會先清除 Go module cache 帶來的唯讀屬性，重建後把 `wasm_exec.js` 權限調回 644，並產出 `rta-browser.wasm.gz`。`vite.config.ts` 一併 emit gzip sidecar，Go 靜態伺服器本來就支援 `.gz` negotiation。
- **P1 Playwright**：harness 路由改成 `/\/src\/main\.ts(?:\?.*)?$/`（Vite 會加 `?t=`）；mock 的 `ListProfiles` 改回傳複本，避免頁面拿到 mock 正在改的陣列而出現 `each_key_duplicate`；每次儲存給不同 profile id。5 項真瀏覽器案例全過，含真 Go WASM 產生 ZIP。
- **P1 BrowserApp 測試**：新增 `internal/browserapp/app_test.go`，覆蓋 pending→單一最終事件、子集門店不混入未選門店、busy 立即拒絕、取消後重跑、重試只補失敗門店、未設定帳號的 profile 在「全部」時跳過、清除停止進行中工作、明細未知 operation／period、檔案數量上限。
- **模擬門店**：抽到 `internal/analysiscore/simulate.go`，桌面改為 alias，瀏覽器 app 也接上，兩邊不再各有一套。
- **gzip 建置鏈**：build script 產 `.gz`、Vite emit、文件更新。

## 另外修的整合缺陷

- **Enter 在對話框無法提交**：Material Web 按鈕雖是 form-associated，但瀏覽器只對「原生 submit 按鈕」做隱式提交。新增 `SubmitBridge.svelte`（1px、`tabindex="-1"`、`aria-hidden`）放進每個對話框表單，Enter 與滑鼠各只提交一次；`modal.ts` 的自動聚焦也排除它。順手移除 `AnalysisPage` 匯出按鈕上重複的 `onclick`。
- **Web 重新載入後 memo／字型子集缺少商品明細**：`hydrateCachedReport` 會在建立 memo／glyph 前補齊缺少（或被截斷）的 packed 明細；`hydrateSavedReport` 也改以「列數是否達到 itemCount」判斷完整度，而非只看 batch 是否存在。
- **x/crypto 模組漏洞**：`GO-2026-5932`，已升到修正版 `v0.58.1-0.20261009181718-2f1f834330b2`；`govulncheck` 現在 0 reachable、0 module。

## 驗證結果（全部實際跑過）

| 項目 | 結果 |
|---|---|
| `go test ./...` | 全過（10 個套件） |
| `go test -race ./...`（WSL archlinux） | 全過 |
| `go vet ./...` | 通過 |
| `govulncheck ./...` | No vulnerabilities found |
| `bun run verify`（lint/check/test/native build/web build/audit） | 通過；svelte-check 0 errors 0 warnings；385 tests |
| `bun run test:browser` | 5/5 通過（含真 WASM worker 產出 ZIP、無 `/api` 請求） |
| 正式建置 × 真中繼（`RTA_PROD_SMOKE=1`） | 2/2：CSP 下 WASM 產生 ZIP、session 端點 200、無 4xx/5xx |
| 部署後線上驗證（`RTA_LIVE_BASE=https://rtasales.com`） | 通過：App 完整渲染、WASM 產生 ZIP、session 200、HttpOnly cookie 不可見 |
| 線上 gzip 傳輸 | 生效，21.6 MB → 5.3 MB |
| `bun run audit:dependencies` | 通過，僅 deepmerge 已補丁公告例外 |
| `node scripts/build-web-wasm.mjs` ×2 | 可重複執行，無 EPERM |

## 尚未驗證（不要當成已驗收）

- **真實 RTA 登入**：本輪沒有用正式帳密登入，端到端 Cookie 流程只有 relay 層與模擬測試。
- **Windows 原生打包**：`scripts/build-desktop.ps1` 與 Wails 打包屬 CI `desktop-windows` job，本機未執行。
- **Playwright 只在 Windows Edge 跑過**，CI 的 Linux Chromium 尚未跑。
- **PDF 罕見字回退**：覆蓋清單與回退邏輯有測試，但沒有用真實罕見字商品做視覺比對。
- **儲存額滿／IndexedDB 封鎖**：有單元測試模擬，未在真實瀏覽器配額下驗證。

## 檔案概況

82 個已追蹤檔案修改、38 個新增（`internal/analysiscore/`、`internal/browserapp/`、`cmd/rta-browser/`、`rtasales/relay_transport.go`、`xlsxfill/io.go`、前端 worker／storage／icons／font 等）。`.web-assets/`、`dist*/`、`test-results/` 都是 ignored 產物。
