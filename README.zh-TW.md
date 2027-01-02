# RTA 銷售分析

[English](README.md) | 繁體中文

**RTA 銷售分析**（英文名稱：**RTA Sales Analyzer**）是一套桌面應用程式，用於檢視門店銷售、匯出分析報告，以及將每日數字填入公司既有的 Excel 活頁簿。網頁版見 [rtasales.com](https://rtasales.com)。目前桌面版僅發行 Windows 64 位元免安裝版，不再發行 Linux 與 macOS 桌面版。

桌面 UI 已改用純 Go 原生桌面框架 **MyGo**（`cmd/rta-native`、`github.com/egoist/mygo v0.11.1`，由 `mygo.json` 設定），自行繪製原生視窗，**不需要 WebView2 Runtime**。視窗標題與產品名稱為 **RTA 銷售分析**，發行檔案為 Windows 64 位元免安裝版 `RTA-Excel-Filler-portable.exe`。

本程式可：

1. **登入 RTA**，並自動處理驗證碼（可直連 RTA 或經由 Relay Server 轉發）
2. **分析門店銷售**，涵蓋期間比較、門店、分類（L1–L5）、商品明細、週比較與本機歷史
3. **匯出報告**：桌面原生版支援 AI Markdown（`.md`）、JSON（`.json`）與 Excel（`.xlsx`）；**CJK PDF 報告（匯出 PDF）** 目前於網頁版（[rtasales.com](https://rtasales.com)）本機瀏覽器產生
4. **將當日銷售金額與交易次數**填入公司既有的 `.xlsx` 活頁簿，且**永遠不會修改原始檔案**
5. **透過 MCP 提供 AI 代理存取**（stdio、支援 OAuth 2.1 的 Streamable HTTP，或公開 **MCP Relay** 對外通道），並支援**內建或外接 RTA Relay Server**

---

## 原生桌面介面（MyGo）

遷移至 MyGo 後，Windows 免安裝版（`RTA-Excel-Filler-portable.exe`）由 `scripts/build-desktop.ps1` 執行 `go tool mygo build` 建置自 `cmd/rta-native`，**不需要 WebView2 Runtime**。

左側導覽包含六個頁面：

- **銷售分析** — 執行月比較或日期區間分析，檢視總覽（KPI 卡片、期間長條圖、熱銷商品）、門店比較、類別（L1–L5）、可搜尋分頁的商品明細、週比較與本機歷史；支援匯出 `.md`、`.json`、`.xlsx`。
- **Excel 填表** — 掃描、預覽、重試失敗列，並另存新的 `.xlsx` 副本寫入銷售金額（L 欄）與交易次數（AB 欄）。
- **帳號管理** — 新增、編輯、測試登入、啟用／停用、調整優先順序（**上移 / 下移**）及刪除存放於 Windows 認證管理員的 RTA 帳號。
- **貨號群組** — 管理商品貨號群組（`man-code`），支援匯入／匯出 JSON。
- **Relay** — 啟動／停止 **MCP Relay（本機 MCP 對外通道）**，透過 outbound WebSocket 將本機 HTTP MCP 伺服器發佈於共用公開網址 `https://mcp.rtasales.com/mcp`（公開 Relay 免 Connect Key；最多可同時綁定 8 個 Session，各自有獨立配對碼，含即時連線狀態、重新產生／移除與公開 MCP URL）；下方亦保留次要的**本機內建 RTA 中繼伺服器（網頁版用）**（`desktop.NewWebServer()`，預設 `127.0.0.1:8787`）、遠端 Relay 健康檢查與客戶端 RTA 路由開關。
- **設定** — 切換語言（**繁體中文 / English**）與主題（**跟隨系統 / 淺色 / 深色**）、調整查詢上限與本機對應檔、設定並啟停 HTTP MCP 伺服器（含 **對外 URL（選填）** 與啟動自動開啟）、檢視資料夾與版本，以及確認後清除本機資料。

上方標題列會顯示 Relay 連線狀態標籤、即時切換本機 HTTP MCP 的 **MCP 開關**，以及快速語言／主題切換鈕。同時僅允許執行一個視窗（重複啟動會自動切回並聚焦既有視窗）。

舊版 Wails 原始碼仍保留於 `cmd/rta-excel-filler` 與 `desktop/frontend`（亦用於建置網頁版）。

---

## 更新資訊改用 GitHub Pages

新版本從固定的 [Pages 更新資訊](https://miku0139oao.github.io/rta-sales-client-go/updates/latest.json) 取得版本與更新日誌；執行檔／checksum 仍由 GitHub Releases 提供。不需使用者登入 GitHub、提供 token 或另設更新伺服器。啟動檢查使用一小時的已驗證快取與有限退避；手動檢查要求重新驗證，下載仍需明確同意。

**0.4.8 與更早使用 GitHub API 的客戶端，需要一次手動升級至支援 Pages 的發行版。** 舊程式不會自動得知新端點，且可能受 API 限流影響。請先完成工作、關閉程式、保留備份，再以相同路徑和檔名替換，以保留設定。詳見 [更新安全與部署](docs/portable-updates.md)。

---

## 版本摘要

### v0.4.16（目前正式版）

桌面版換成全新的原生介面：查詢流程、商品詳情、貨號群組和深色模式都重新設計，大型報表的切換與篩選更快，也能讓 AI 助理查詢銷售。

**從 0.4.15 或更早版本升級需要手動下載一次**，因為程式改由 Konjacraft LLC 簽章，舊版的自動更新會拒絕新的發行者。關閉程式後以新檔取代舊檔即可，帳號與貨號群組會保留。

[v0.4.16 改版資訊](docs/releases/v0.4.16.zh-TW.md) · [更新安全與部署](docs/portable-updates.md)。

### v0.4.15

網頁版以 Web Worker／Go WebAssembly 在瀏覽器執行查詢排程、OCR、報表運算及 Excel 填入，PDF（含 CJK 字型）也在本機產生。伺服器只中繼固定白名單的 RTA 連線，短期登入 Cookie 保存在記憶體；活頁簿與報表不會上傳到伺服器保存。最近完整報表及明細使用 IndexedDB，舊 localStorage 報表會於成功提交後遷移。保存失敗會保留上一份完整報表並顯示提示。

密碼預設只保留本次頁面；使用者可明確勾選「在此瀏覽器記住密碼」，保存內容未加密。舊版已記住的密碼只載入本次頁面，需重新勾選才能繼續保存。設定頁提供確認後清除此應用程式的帳號、登入狀態、報表、歷史及設定；已下載檔案不受影響。

手機版採用觸控友善導覽與分頁商品卡片，並支援完整表格與欄位匯出。舊版只存摘要的報表，若明細已過期，需要重新查詢一次。

[v0.4.15 改版資訊](docs/releases/v0.4.15.zh-TW.md) · [本機報表儲存方式](docs/browser-report-cache.md) · [驗證與發布紀錄](docs/releases/v0.4.15.validation.md)。

### 過往重點版本

- **v0.4.14** — 跨頁工作進度、只重試失敗工作、查詢範圍與資料時間、可搜尋調整欄位的表格、本機歷史比較（最多 20 份）、常用查詢／匯出流程及 ZIP 打包匯出。[改版資訊](docs/releases/v0.4.14.zh-TW.md) · [流程與儲存](docs/report-workflows.md)。
- **v0.4.13** — 免安裝版支援一般本機資料夾原地更新，保留私有暫存、簽章、版本、雜湊、鎖與備份回復。[改版資訊](docs/releases/v0.4.13.zh-TW.md)。
- **v0.4.12** — 更新前檢查執行檔與上層資料夾權限，不符合時顯示中文處理方式與手動下載入口。[改版資訊](docs/releases/v0.4.12.zh-TW.md)。
- **v0.4.11** — 分類占比以同期間篩選後各分類淨銷售額總和為分母；分析表匯出 Excel／TSV 分離金額與占比欄位；桌面端以未加密 gzip JSON（`sales-report.json.gz`）保存完成報表，並僅記住活頁簿路徑與工作表。[改版資訊](docs/releases/v0.4.11.zh-TW.md)。
- **v0.4.9** — 版本與更新日誌改從 GitHub Pages `latest.json` 讀取。[改版資訊](docs/releases/v0.4.9.zh-TW.md)。
- **v0.4.8** — 全螢幕更新卡片置中對齊與更新日誌檢視。[改版資訊](docs/releases/v0.4.8.zh-TW.md)。
- **v0.4.7** — 重新設計更新介面與確認視窗。[改版資訊](docs/releases/v0.4.7.zh-TW.md)。
- **v0.4.6** — 導入 GitHub Releases 簽章免安裝版更新（含備份與重啟；當時以舊版 Wails 隔離簽章測試配對驗證）。[改版資訊](docs/releases/v0.4.6.zh-TW.md)。

---

## 執行階段架構

互動式架構圖整理了本專案的主要活頁簿處理路徑、外部 RTA 相依服務，以及呈現層、機密儲存、使用者檔案與 HTTPS 信任邊界。

[![RTA 銷售分析執行階段架構](docs/images/rta-sales-runtime-architecture-preview.png)](https://miku0139oao.github.io/rta-sales-client-go/)

[開啟互動式執行階段架構圖](https://miku0139oao.github.io/rta-sales-client-go/)

---

## 電腦需要什麼

- **Windows 10 或 11（64 位元）** 免安裝桌面版（**不需要 WebView2 Runtime**），或以現代瀏覽器開啟網頁版
- 可直連 RTA 或連線至已設定 Relay Server 的網路
- 一組（或多組）具有所需門店權限的 **RTA 帳號密碼**

---

## 怎麼安裝

1. 至 [Releases](https://github.com/Miku0139oao/rta-sales-client-go/releases) 下載最新版本。
2. 將 **`RTA-Excel-Filler-portable.exe`** 存入可寫入的本機資料夾。確認數位簽章有效，不要略過簽章無效警告。
3. 雙擊執行檔即可開啟 **RTA 銷售分析**，不需安裝。

同一時間僅能開啟一個視窗。若啟動後沒有反應，請先檢查工作列是否已在執行。

畫面教學（無須聲音，字幕即可；對應 0.4.4 的篩選與匯出）：

[使用教學影片](https://github.com/Miku0139oao/rta-sales-client-go/releases/download/v0.4.4/RTA-Sales-Analyzer-tutorial.mp4)

逐步文字說明（較詳細）：[使用教學](docs/tutorial.zh-TW.md)

### 發行檔案

| 檔案 | 用途 |
| --- | --- |
| `RTA-Excel-Filler-portable.exe` | Windows 64 位元免安裝版（MyGo 原生介面，透過 `scripts/build-desktop.ps1` / `go tool mygo build` 建置），不需要 WebView2 |
| `SHA256SUMS.txt` | 供資訊人員以 SHA-256 核對檔案是否遭竄改；一般使用可略過 |

發佈工作流程只將未簽章的 Windows 免安裝檔暫存為 **草稿**，不會公開發佈。正式簽章發佈須明確執行本機 `scripts/publish-portable.ps1` 驗證；詳見[更新安全與限制](docs/portable-updates.md)。已簽章的 Windows 免安裝版支援透過 GitHub Pages 更新資訊與簽章 Release 檔案進行原地自動更新；開發版或未簽章版本會停用安裝並提示原因。更新前請先完成並匯出重要工作。

---

## 第一次使用：先加帳號

於左側選 **「帳號管理」**，再按右上角 **「新增帳號」**。

請填寫以下欄位：

- **顯示名稱**：供自己辨識的名稱，例如「主帳號」、「北區」
- **RTA 帳號**：RTA 登入帳號
- **密碼**：RTA 登入密碼

儲存並啟用後，可按該列右側的 **「測試登入」**。程式會實際登入 RTA，確認帳號、密碼、驗證碼與授權門店數皆正常。  
未啟用的帳號不會用於「銷售分析」與「Excel 填表」。

![帳號頁](docs/images/account-pool-desktop-verified.png)

### 有多個帳號時

清單 **由上到下為優先順序**。  
同一間門店若有兩本帳號皆可存取，程式會使用較上方的帳號。

以每列右側的 **上移 / 下移** 調整順序。

帳號與密碼存放於 **Windows 認證管理員**（`RTA Excel Filler/profile/<id>`），不會以明文儲存於設定檔中。  
刪除一筆帳號時，對應憑證與加密 Cookie 檔會一併刪除。

---

## 銷售分析

適用於檢視月份或指定區間銷售、比較門店／分類／商品表現，以及匯出分析報告。

1. 於左側選 **「銷售分析」**。
2. 選擇已啟用的帳號，或維持 **「全部啟用帳號（自動路由）」** 依優先序自動查詢。
3. 點選門店按鈕挑選門店（不勾選即為全部授權門店）。
4. 選擇分析期間：
   - **月比較**（`YYYY-MM`）：執行標準五期比較
   - **日期區間**（`YYYY-MM-DD ~ YYYY-MM-DD`）：自行指定起迄日
5. 按 **「執行分析」** 等待查詢完成；若部分門店失敗，可按 **「重試失敗」**。

![銷售分析概覽](docs/images/sales-analysis-overview.png)

### 月比較的期間

選 8 月時，程式會一次查詢五段時間：

| 名稱 | 說明 |
| --- | --- |
| 本期 | 所選的月份 |
| 上期 | 上個月 |
| 前期 | 再上個月 |
| 去年同期 | 去年的同一個月份 |
| 去年下月 | 去年的下一個月（用於準備接下來要補貨或主推的商品） |

若所選月份尚未結束，前四段會計算至「與今天同一日」為止，以便公平比較。「去年下月」仍為完整一個月。

### 查詢完成後可檢視的分頁

- **總覽**：淨銷售額、銷售額、退貨、淨數量、交易筆數、客單價、期間淨銷售額長條圖與熱銷商品排行（依金額前 25 項）
- **門店比較**：各店淨銷售額、銷售額、退貨額、淨數量、交易筆數與客單價
- **類別**：支援 **L1–L5** 類別階層切換，顯示淨銷售額、佔比（同期間篩選後各分類總和）與淨數量
- **商品明細**：每頁 50 筆分頁，支援關鍵字搜尋（貨號／品名／品牌／分類）、排序（**金額 / 數量 / 貨號**）以及排除零元贈品／印花
- **週比較**：報表包含週資料時，比較本週與上週、平日與假日及客數
- **歷史**：管理本機儲存的歷史報表摘要（完整報表可按 **「儲存到歷史」**，亦可刪除舊紀錄）

交易筆數與客單價為「全店」數字；篩選單一分類或商品時不會顯示該細項的交易筆數。

### 匯出報告與匯出 PDF

在 **MyGo 原生桌面版** 中，報表分頁上方提供以下匯出按鈕：

- **匯出 AI Markdown (`.md`)**：可直接丟給 AI 工具產出摘要與建議
- **匯出 JSON (`.json`)**：結構化 JSON 摘要資料
- **匯出 Excel (`.xlsx`)**：多工作表分析活頁簿

選擇匯出資料夾後即會產生檔案；若檔名重複會自動加上數字編號，**不會覆蓋既有檔案**。

> **匯出 PDF 說明：** 含中文字型（CJK）的 **「匯出 PDF」** 目前於 **網頁版**（[rtasales.com](https://rtasales.com)）在瀏覽器本機產生；MyGo 原生桌面版的純 Go CJK PDF 匯出預計於後續版本移植。

---

## 把數字填進 Excel

適用於公司每日填寫的活頁簿。  
程式只會寫入兩個欄位，而且 **一定另存新檔，原本的 Excel 不會被修改**。

公司檔預設工作表名稱為 `Dairly`（此拼法為原檔既有寫法，並非文件誤植）：

| 欄 | 內容 |
| --- | --- |
| C | 門店編號 |
| F | 日期 |
| L | 當天銷售金額（銷售減退貨） |
| AB | 當天交易次數 |

### 三個步驟

**1. 選擇範圍**

- 按 **「開啟 Excel (.xlsx)」**，或將 `.xlsx` 檔案放入視窗中（僅支援 `.xlsx`，不支援舊的 `.xls`）
- 選取工作表、起／迄日期（變更後可按 **「重新掃描」**）
- 核對掃描摘要：符合列數、門店數、查詢工作與可用帳號
- 按 **「開始分析」**

![選擇 Excel 範圍](docs/images/excel-range-desktop.png)

**2. 檢查結果**

可使用 **全部 / 將變更 / 無變更 / 問題/失敗** 切換篩選：

- **將變更**：準備寫入新數字
- **無變更**：與 RTA 一致，無須修改
- **問題 / 失敗**：此列暫不寫入，請依訊息處理或勾選略過

![檢查 Excel 結果](docs/images/excel-results-desktop.png)

**3. 另存新檔**

分析完成並確認無誤後，按 **「另存並寫入」** 並指定新檔位置。  
完成卡片會顯示另存副本路徑與 **檔案名稱**，並提供 **「開啟檔案」** 與 **「開啟資料夾」**。

![寫入完成](docs/images/excel-success-desktop.png)

### 寫入前請注意

- **來源檔永遠不會被覆蓋。**
- 儲存格內若已有不同數字，須先勾選 **「覆寫不同值」**，否則會列為問題列。
- 儲存格內若為公式，程式不會修改。
- 查詢中途有失敗項目時，可按 **「重試失敗項目」**。
- 尚未查詢完成的結果不能存檔。
- 若要略過問題列並只寫入其餘列，請勾選 **「略過問題列並寫入其餘」**。

C 欄若不是 RTA 門店編號，請到 **「設定」** 指定本機對應檔（JSON 或 CSV）。請勿將含有真實門店編號的對應檔傳給他人。

---

## 貨號群組

於左側選 **「貨號群組」** 管理用於重點追蹤的商品貨號群組（`man-code`）：

- 新增、編輯與刪除群組
- 貨號可每行一筆，或以逗號分隔
- 支援 **匯入 JSON** 與 **匯出 JSON** 備份（本機儲存於 `mancodes.json`）

---

## MCP 伺服器（Model Context Protocol）

`internal/mcpserver` 透過 [Model Context Protocol](https://modelcontextprotocol.io) 開放桌面版後端能力，讓 AI 代理可直接使用你設定的 RTA 帳號查詢銷售報表、檢索商品明細、填寫 Excel 活頁簿及管理貨號群組。

HTTP 模式現已實作 **MCP 授權規格（OAuth 2.1）**，可直接連線至標準第三方遠端 AI 用戶端（ChatGPT 連接器、Claude 連接器、Microsoft Copilot Studio、GitHub Copilot／VS Code、Cursor）。

### 啟動方式

| 模式 | 指令／介面 | 預設端點 |
| --- | --- | --- |
| **獨立 stdio 模式** | `rta-mcp`（或 `rta-mcp --transport stdio`） | stdin / stdout |
| **獨立 Streamable HTTP 模式** | `rta-mcp --transport http --addr 127.0.0.1:8788 --path /mcp --auth-token <token> --public-url https://rta.example.com` | `http://127.0.0.1:8788/mcp`（含 `/healthz` 與 OAuth 2.1 端點） |
| **原生執行檔 stdio 模式** | `RTA-Excel-Filler-portable.exe --mcp`（或 `rta-native --mcp`） | stdin / stdout |
| **原生執行檔＋HTTP 側掛模式** | `RTA-Excel-Filler-portable.exe --mcp-http --mcp-addr 127.0.0.1:8788` | `http://127.0.0.1:8788/mcp` |
| **MyGo 介面即時開關** | 切換標題列右側的 **MCP 開關**，或於 **「設定 → MCP 伺服器」** 啟停（含 **對外 URL（選填）** 與啟動自動開啟） | 預設 `127.0.0.1:8788/mcp` |
| **MyGo 介面 MCP Relay** | 開啟 **「Relay → MCP Relay（本機 MCP 對外通道）」**，保留預設的公開 Relay URL 並按 **「啟動 MCP Relay」**（會自動開啟本機 HTTP MCP 伺服器） | `https://mcp.rtasales.com/mcp`（共用；登入輸入 Session 配對碼） |
| **CLI MCP Relay 通道** | 啟動 `rta-mcp --transport http` 搭配 `rta-tunnel --relay https://mcp.rtasales.com`（詳見 [docs/public-mcp-relay.md](docs/public-mcp-relay.md)） | `https://mcp.rtasales.com/mcp`（共用；會印出 Session 配對碼） |

`rta-mcp` 常用參數：

- `--transport`：`stdio`（預設）或 `http`
- `--addr`：HTTP 監聽位址（預設 `127.0.0.1:8788`）
- `--path`：HTTP 端點路徑（預設 `/mcp`）
- `--auth-token`：選填 HTTP 靜態 Bearer Token（預設讀取環境變數 `RTA_MCP_TOKEN`）；設定時亦會作為 OAuth 授權同意頁的 PIN
- `--public-url`：選填對外 origin（僅含通訊協定與主機，例如 `https://rta.example.com`，不可包含路徑；預設讀取環境變數 `RTA_MCP_PUBLIC_URL`）。部署於 HTTPS 反向代理後方時設定，確保 OAuth metadata 與重導位址正確；**使用 MCP Relay 通道時為選填**，因為 Relay 會自動轉發公開 `Host`、`X-Forwarded-Proto: https`、`X-Forwarded-Host` 與 `X-Forwarded-For`
- `--relay-url`：選填 Relay Server 來源 URL（預設讀取環境變數 `RTA_RELAY_URL`）
- `--data-dir`：覆寫應用程式資料夾路徑

`rta-native` 亦支援 `--mcp`、`--mcp-http`、`--mcp-addr`、`--relay-url`（環境變數 `RTA_RELAY_URL`）與 `--data-dir`。在 MyGo 原生介面中，**「設定 → MCP 伺服器」** 新增 **「對外 URL（選填）」** 欄位與自動啟動勾選框（啟用後程式啟動時會自動開啟 HTTP MCP 伺服器），標題列也提供即時 **MCP 開關**。

### 遠端 OAuth 2.1 授權

HTTP 模式下，`rta-mcp` 與 MyGo 原生介面內建的 HTTP MCP 伺服器皆已實作 MCP 授權規格（OAuth 2.1）：

- **401 回應**：未授權或 Token 無效的 `/mcp` 請求會回傳 `401 Unauthorized`，並在 `WWW-Authenticate` 標頭附上 `resource_metadata` 指向受保護資源中繼資料 URL。
- **探索端點（Discovery）**：`/.well-known/oauth-protected-resource`、`/.well-known/oauth-protected-resource/mcp`（若自訂 `--path` 則對應其路徑）、`/.well-known/oauth-authorization-server`、`/.well-known/openid-configuration`。
- **動態用戶端註冊（DCR）**：`POST /register`，供遠端用戶端自動註冊。
- **授權端點**：`GET` / `POST /authorize`，提供雙語（繁體中文／English）授權同意頁面。
- **Token 端點**：`POST /token`，支援 **Authorization Code + PKCE（強制 `S256`）** 與 **Refresh Token 輪替（rotation）**。
- **Token 效期**：Access Token 有效 **1 小時**；Refresh Token 有效 **30 天**。
- **靜態 Token 兼作 PIN 與 API Key**：設定靜態 Token（`--auth-token`、`RTA_MCP_TOKEN` 或設定頁）後，OAuth 同意頁會要求輸入該 Token 作為 **PIN**；同時該靜態 Token 仍可直接作為 API Key（`Authorization: Bearer <token>`）供需要手動標頭或 API Key 的用戶端使用。

> **遠端連線需 HTTPS 對外 URL：** 遠端 AI 服務（Microsoft Copilot Studio、ChatGPT、Claude 網頁／連接器等）需要 **HTTPS 對外 URL**。**建議方式**是使用內建的 **MCP Relay 通道**（`rta-relay` + `rta-tunnel`，或 MyGo 桌面版的 **Relay** 頁面），可直接發佈於共用的 `https://mcp.rtasales.com/mcp`，**無需開埠或架設反向代理**。若已有自架 HTTPS 反向代理（如 Caddy／nginx）或 Cloudflare Tunnel，仍可將 `--public-url` / `RTA_MCP_PUBLIC_URL`（或設定頁的 **「對外 URL（選填）」**）設為該對外 origin。本機 **stdio** 用戶端（Claude Desktop、Claude Code 等）**不需要** HTTPS 或 OAuth，維持使用 `rta-mcp` 或 `RTA-Excel-Filler-portable.exe --mcp` 即可。

### 客戶端設定範例

**stdio 模式（建議本機桌面 AI 客戶端使用，不需 OAuth）：**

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

或改用獨立 `rta-mcp` 執行檔（可選填 Relay URL）：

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

**透過 MCP Relay 通道對外公開本機 MCP（建議供雲端 AI 用戶端使用，免開埠免反向代理）：**

- **(A) MyGo 原生介面（最簡單，內建連線器）：**
  1. *(選填)* 於 **「設定 → MCP 伺服器」** 確認本機 HTTP 監聽位址（預設 `127.0.0.1:8788`），並設定靜態 Bearer Token（兼作 OAuth 同意頁 PIN 與 API Key）。
  2. 切換至左側 **「Relay → MCP Relay（本機 MCP 對外通道）」**。
  3. **Relay Server URL** 已預設填入公開 Relay `https://mcp.rtasales.com`，不需要 **Connect Key**（只有自架且設定 `--connect-key` 的 Relay 才需要）。
  4. 點擊 **「啟動 MCP Relay」**（會自動開啟本機 HTTP MCP 伺服器）。狀態顯示為 **「已連線」** 後，卡片會顯示共用的 **公開 MCP URL** `https://mcp.rtasales.com/mcp` 與每個 Session 各自的配對碼；在 AI 用戶端的 OAuth 登入頁輸入該配對碼即可授權（登入頁不會顯示裝置名稱或 Session 清單）。
- **(B) CLI 指令（`rta-mcp` HTTP + `rta-tunnel`）：**

```powershell
# 選填靜態 Token（兼作 OAuth 同意頁 PIN 與 API Key）：
$env:RTA_MCP_TOKEN = "replace-with-a-strong-random-token"
# 在 rta-tunnel 後方時 --public-url 為選填；Relay 會轉發公開 Host 與 X-Forwarded-Proto=https。
.\rta-mcp.exe --transport http --addr 127.0.0.1:8788 --path /mcp
```

於另一個終端機啟動 `rta-tunnel`（`rta-relay` 部署方式見 [docs/public-mcp-relay.md](docs/public-mcp-relay.md)）：

```powershell
.\rta-tunnel.exe --relay https://mcp.rtasales.com --upstream http://127.0.0.1:8788
# 只有自架且設定 --connect-key 的 Relay 才需要加上 --connect-key
```

`rta-tunnel` 會印出 Session 配對碼與 `public MCP URL: https://mcp.rtasales.com/mcp`。將該 URL 貼到雲端 AI 服務設定中，並在其 OAuth 登入頁輸入配對碼：

- **Microsoft Copilot Studio：**
  1. 新增 MCP 連接器，傳輸方式選擇 **Streamable HTTP**，URL 填入通道網址 `https://mcp.rtasales.com/mcp`。
  2. 驗證方式選擇 **OAuth**（自動探索；若有設定靜態 Token，於授權同意頁輸入作為 PIN），或選擇 **API Key** 驗證並以 `Authorization` 標頭傳送靜態 Token（`Bearer <token>`）。
- **ChatGPT（Connectors／自訂連接器）：**
  1. 在 ChatGPT 設定中新增自訂 MCP 連接器，URL 填入 `https://mcp.rtasales.com/mcp`。
  2. 驗證方式維持 **OAuth**（透過 `/.well-known/oauth-protected-resource/mcp` 與 `POST /register` 自動探索）。
  3. 依瀏覽器指引完成授權同意頁；若有設定靜態 Token，請輸入該 Token 作為 PIN。
- **Claude（自訂連接器與 Claude Desktop / Claude Code）：**
  - *遠端自訂連接器（Claude 網頁／桌面版）：* 新增自訂連接器，URL 填入 `https://mcp.rtasales.com/mcp` 並使用 OAuth 自動探索，於同意頁完成授權（有設定靜態 Token 時需輸入 PIN）。
  - *本機 stdio（Claude Desktop / Claude Code）：* 直接使用上方 `stdio` JSON 設定（`rta-mcp` 或 `RTA-Excel-Filler-portable.exe --mcp`），不需 OAuth 或對外 URL。

*（替代方案：若改由自架 HTTPS 反向代理轉發 `http://127.0.0.1:8788` 而非使用 MCP Relay，請加上 `--public-url https://rta.example.com` 或設定 `RTA_MCP_PUBLIC_URL`，並將 `https://mcp.rtasales.com/mcp` 改為 `https://<host>/mcp`。）*

- **GitHub Copilot（VS Code，`.vscode/mcp.json`）：**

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

- **Cursor（`~/.cursor/mcp.json` 或 `.cursor/mcp.json`）：**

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

若僅於本機測試 `http://127.0.0.1:8788/mcp`，可將 `https://<host>/mcp` 改為 `http://127.0.0.1:8788/mcp`（並省略 `--public-url` / `RTA_MCP_PUBLIC_URL`）。

### 可用工具、資源與提示

**工具（20 項）：**

| 類別 | 工具名稱 |
| --- | --- |
| 執行環境與帳號 | `check_runtime`、`list_profiles`、`list_stores` |
| 銷售分析 | `run_sales_analysis`、`retry_sales_analysis`、`cancel_sales_analysis`、`get_last_sales_report`、`get_sales_report_memo`、`get_sales_analysis_items`、`export_sales_report`（`md`、`json` 或 `xlsx`）、`clear_sales_analysis` |
| Excel 活頁簿填表 | `scan_workbook`、`analyze_workbook`、`retry_failed_workbook`、`apply_workbook` |
| 貨號群組 | `list_man_code_groups`、`save_man_code_group`、`delete_man_code_group`、`replace_man_code_codes` |
| 歷史紀錄 | `list_report_history` |

**資源（2 項）：**

- `rta://report/latest/summary`（`text/markdown`）：目前或最近快取的銷售報表 Markdown 摘要
- `rta://profiles`（`application/json`）：已設定帳號的安全中繼資料

**提示（1 項）：**

- `sales_analysis_briefing`：根據最新銷售報表產生主管簡報（選填參數：`focus`）

### MCP 安全性說明

- **絕不回傳憑證內容**：`list_profiles` 與 `rta://profiles` 僅回傳安全中繼資料，不會暴露 RTA 登入帳號或密碼。
- **不提供清除全部資料工具**：`ClearLocalData` 刻意不開放給 MCP。
- **輸出路徑絕不覆蓋來源或既有檔案**：`apply_workbook` 必須指定與來源檔不同的 `.xlsx` 輸出路徑；`export_sales_report` 寫檔時自動避免同名覆蓋。
- **HTTP OAuth 2.1 與 Token 驗證**：`/mcp` 接受 OAuth 2.1 Access Token（1 小時效期，由 Authorization Code + PKCE `S256` 核發，搭配 30 天輪替式 Refresh Token）；若已設定靜態 Token（`--auth-token`、`RTA_MCP_TOKEN` 或設定頁），亦可直接以 `Authorization: Bearer <token>` 驗證（常數時間比對），且 `/authorize` 同意頁會要求輸入該 Token 作為 PIN。`rta-mcp` **在未提供 Token 時會拒絕綁定非 loopback 位址**；對外開放時務必置於 HTTPS 反向代理後方並設定 `--public-url` / `RTA_MCP_PUBLIC_URL`（使用 MCP Relay 時為選填）。
- **MCP Relay 通道安全性**：公開 Relay 以 OAuth Token 驗證 MCP 用戶端，Token 綁定於由配對碼比對出的 Session；登入頁不會列出 Session 名稱或通道 ID。請妥善保管各 Session 的配對碼，外洩時可按 **「重新產生」**（或 `rta-tunnel --reset`）更換。`rta-relay` 必須啟用 TLS；私有／自架 Relay 建議設定 `--connect-key`（公開的 `mcp.rtasales.com` 不設定）；連線器與 OAuth 流量皆以客戶端 IP 做速率限制；詳見 [docs/public-mcp-relay.md](docs/public-mcp-relay.md)。

---

## Relay 功能（MCP Relay 與 RTA 網頁版中繼）

本專案包含**兩套用途不同的 Relay 功能**：

1. **MCP Relay（本機 MCP 對外通道）** — `rta-relay`（`cmd/rta-relay`）＋ `rta-tunnel`（`cmd/rta-tunnel`），或 MyGo **Relay** 頁面內建的連線器。透過 outbound WebSocket 將本機 HTTP MCP 伺服器發佈於共用的 `https://mcp.rtasales.com/mcp`（自架 Relay 則為 `https://<public-host>/mcp`），讓雲端 AI 用戶端無需開埠或架設反向代理即可連線。
2. **RTA 網頁版中繼（RTA web relay）** — `rta-web`（`cmd/rta-web`）或內建 `desktop.NewWebServer()`（`/api/rta/*`）。僅轉發白名單內的 RTA 請求，並以短期記憶體 Session 與 Cookie 管理連線狀態，供網頁版（與選用的桌面版／MCP 客戶端路由）使用，**不會**儲存報表、帳號密碼或活頁簿。

---

### 1. MCP Relay（本機 MCP 對外通道）

所有已連線的 Session 共用同一個公開 HTTPS MCP 網址 `https://<public-host>/mcp`（`mcp.rtasales.com` 即 `https://mcp.rtasales.com/mcp`）。Relay 在根目錄提供 MCP OAuth 端點（`/mcp`、`/authorize`、`/token`、`/register`、`/.well-known/*`）。登入時使用者只需輸入 Session 的配對碼（`XXXX-XXXX`），Relay 會自動比對到線上的 Session，並把核發的 Token 綁定到該 Session；登入頁不會列出任何 Session 名稱或 ID。連線器以 `--upstream-token` 或自動取得的本機 OAuth Token 向本機 MCP 伺服器驗證，Relay Token 不會傳到本機伺服器。

```text
雲端 AI 用戶端 ──HTTPS──▶ CDN（TLS 終止） ──HTTPS/HTTP──▶ rta-relay
   https://mcp.rtasales.com/mcp                               │  outbound WebSocket (wss)
                                                               ▼
                                   rta-tunnel / MyGo UI ──HTTP──▶ rta-mcp (127.0.0.1:8788)
```

#### 方式 A — MyGo 原生介面（Relay 頁面）

**「Relay」** 頁面第一張卡片為 **「MCP Relay（本機 MCP 對外通道）」**：

1. **Relay Server URL** 預設為公開 Relay `https://mcp.rtasales.com`（免 Connect Key；只有自架且設定 `--connect-key` 的 Relay 才需要）。
2. 點擊 **「啟動 MCP Relay」**；啟動時會自動以 **「設定」** 頁的位址與 Token 開啟本機 HTTP MCP 伺服器。
3. 狀態標籤與上方 KPI 卡片會即時顯示（**未啟動** → **連線中…** → **已連線**）。連線成功後會顯示共用的 **公開 MCP URL** `https://mcp.rtasales.com/mcp`，以及每個已綁定 Session 的卡片（各自有配對碼、**重新產生**與**移除**按鈕；最多 8 個 Session，按 **「新增 Session」** 可再綁定一組新配對碼）。
4. 在 AI 用戶端的 OAuth 登入頁輸入要連線之 Session 的配對碼後按核准（登入頁不顯示裝置名稱或 Session 清單）。

#### 方式 B — 獨立 CLI（`rta-tunnel`）

```powershell
# 啟動本機 HTTP MCP 伺服器（在 rta-tunnel 後方時 --public-url 為選填）
.\rta-mcp.exe --transport http --addr 127.0.0.1:8788 --path /mcp

# 於另一個終端機主動向外連線至公開 Relay（預設上游 http://127.0.0.1:8788）
.\rta-tunnel.exe --relay https://mcp.rtasales.com --upstream http://127.0.0.1:8788
```

首次執行時，`rta-tunnel` 會自動產生 DNS 安全的通道 ID 與 256 位元密鑰，寫入狀態檔（`mcp-tunnel.json`，權限 `0600`，預設位於 `<user config dir>/RTA Excel Filler/mcp-tunnel.json`），並印出 Session 配對碼與 `public MCP URL: https://mcp.rtasales.com/mcp`。加上 `--reset` 可丟棄既有憑證並註冊新 Session（產生新配對碼；共用 MCP URL 不變）。

#### 架設 `rta-relay`

`rta-relay`（`cmd/rta-relay`）支援 **Cloudflare 代理 DNS ＋ `--cdn cloudflare`**（建議；Relay 主機只需一筆代理的 `A`／`AAAA` 記錄，不需要萬用字元），或使用**憑證直接終止 TLS**（`--tls-cert`／`--tls-key`）。`mcp.rtasales.com` 是開放給所有使用者的公開 Relay（不設 `--connect-key`）；私有／自架 Relay 才建議設定 `--connect-key`（16 字元以上，透過 `X-Relay-Key` 驗證）。連線器與 OAuth 端點皆以客戶端 IP 做速率限制，並以 `--max-tunnels-per-ip`（預設 32）限制單一 IP 的通道數。

Relay 主機（例如 `https://mcp.rtasales.com`）的控制端點：

| 方法 | 路徑 | 用途 |
| --- | --- | --- |
| `GET` | `/api/health` | 健康檢查（`{"ok":true,"tunnels":N,"connected":M}`） |
| `GET` | `/api/tunnels/{id}/connect` | 供連線器建立 WebSocket 連線（`Authorization: Bearer <secret>`，選填 `X-Relay-Key`） |

完整參數、環境變數、Cloudflare／TLS 部署範例、安全性說明與本機測試流程請見 [docs/public-mcp-relay.md](docs/public-mcp-relay.md)。

---

### 2. RTA 網頁版中繼（供網頁版與客戶端路由使用）

RTA 網頁版中繼（`desktop.NewWebServer()`，`/api/rta/*`）僅轉發白名單內的 RTA 請求，並以短期記憶體 Session 與 Cookie 管理連線狀態。在 MyGo **「Relay」** 頁面中位於 MCP Relay 下方作為次要卡片。

#### 架設 RTA 網頁版中繼

**方式 A — 直接在 MyGo 桌面版啟動內建 RTA Relay：**

1. 切換至左側 **「Relay」** 頁面，捲動至 **「本機內建 RTA 中繼伺服器（網頁版用）」**。
2. 輸入 **監聽位址**（預設 `127.0.0.1:8787`）與選填的 **靜態網頁目錄**（留空即僅提供 `/api` 中繼）。
3. 點擊 **「啟動 Relay」**；上方 **「本機 RTA Relay」** KPI 卡片會顯示 **「運作中」** 與監聽位址。
4. 可按 **「連線至此本機 Relay」** 讓本機桌面版也經由此中繼連線，或按 **「停止 Relay」** 關閉。

**方式 B — 獨立執行 `cmd/rta-web`：**

```powershell
$env:RTA_WEB_LISTEN = "127.0.0.1:8787"
$env:RTA_WEB_STATIC = "/srv/pre-rtasales" # 選填靜態網頁目錄
# 位於反向代理後方時，可設定信任的代理 CIDR（逗號分隔）：
# $env:RTA_WEB_TRUSTED_PROXY_CIDRS = "127.0.0.1/32"
go run ./cmd/rta-web
```

**RTA 網頁版中繼 HTTP 端點：**

| 方法 | 路徑 | 用途 |
| --- | --- | --- |
| `GET` | `/api/health` | 健康檢查（`{"ok":true}`） |
| `GET` | `/api/rta/challenge` | 取得 Proof-of-Work 挑戰（預設 22 個前導零位元，有效期 2 分鐘） |
| `POST` | `/api/rta/session` | 提交 PoW 解以建立 Session（或更新既有 Cookie） |
| `DELETE` | `/api/rta/session` | 關閉目前 Relay Session |
| `POST` | `/api/rta/request` | 於指定 Lane 轉發單筆白名單 RTA 請求 |
| `DELETE` | `/api/rta/lane/{id}` | 關閉並清除單一 Lane 的 Cookie |

#### 讓桌面版 UI 與 MCP 經由 RTA Relay Server 連線

- **MyGo 介面**：在 **「Relay → 連線到 Relay Server（客戶端路由）」** 勾選 **「透過 Relay Server 連線 RTA」**，填入 Relay URL（如 `https://rtasales.com` 或 `http://127.0.0.1:8787`），按 **「套用並儲存」**，並可按 **「測試連線」** 檢查 `/api/health`。
- **命令列／環境變數**：啟動 `rta-native`／`RTA-Excel-Filler-portable.exe` 或 `rta-mcp` 時加上 `--relay-url https://...` 或設定環境變數 `RTA_RELAY_URL`。
- 留空 URL（或取消勾選）即切回 **直連 RTA**，並立即清除快取的查詢 Session。
- 客戶端會自動解算 Proof-of-Work 挑戰、維護 Session Cookie，並在過期時自動重新建立 Session 重送一次。

#### 連線拓樸與容量限制

```text
[MyGo 桌面版 / rta-mcp / 瀏覽器 WASM]
        │  （留空 URL ＝ 直連 RTA）
        ▼  （非本機請走 HTTPS；自動 PoW ＋ Session Cookie）
[RTA 網頁版中繼：內建或 rta-web]
        │  （白名單 RTA 請求 ＋ 短期記憶體 Lane Cookie）
        ▼
[上游 RTA]
```

- 記憶體上限：最多 **64** 個並行 Session、每 Session 最多 **160** 條 Lane、**32** 個並行轉發槽位、閒置 TTL **2 小時**，並依來源 IP 進行建立頻率限制（突發 10、每分鐘補充 10）。
- 非本機 loopback 位址務必置於 **HTTPS 反向代理** 後方（非本機連線會啟用 `Secure` Cookie 與同源檢查）。

---

## 設定

於左側選 **「設定」**。

| 項目 | 說明 |
| --- | --- |
| 主題、語言 | **跟隨系統 / 淺色 / 深色** 與 **繁體中文 / English**，一經變更即生效 |
| 單次最大工作數 | `1–100000`，預設 `2000`；日期區間與門店數過大時會在此上限停止 |
| 查詢並發數 | `1–512`，預設 `160`；網路不穩時可改為 `32` 或 `8` |
| 本機對應檔 | 僅在 Excel C 欄門店編號與 RTA 不一致時需要指定（JSON / CSV） |
| MCP 伺服器 | HTTP 監聽位址（預設 `127.0.0.1:8788`）、**對外 URL（選填）**（僅自架 HTTPS 反向代理時需要；使用 MCP Relay 時為選填）、選填 Bearer Token（兼作 API Key 與 OAuth 同意頁 PIN）、啟停與啟動自動開啟開關。於 **「Relay」** 頁啟動 **MCP Relay** 時也會自動啟動此伺服器（標題列亦提供即時 **MCP 開關**） |
| 本機資料 | 顯示資料夾路徑與版本；提供 **開啟資料夾** 與確認後 **清除本機資料** |

變更工作數、並發數、對應檔或 MCP 位址後，請按 **「儲存設定」**。

---

## 常見問題

**程式無法開啟，或視窗閃一下即關閉**  
桌面版以 MyGo 原生介面自行繪製視窗，**不需要 WebView2**。請確認執行檔位於可寫入的本機資料夾、數位簽章有效，且沒有其他同一程式的視窗正在執行。若電腦沒有支援 Direct3D 11 的顯示驅動程式，更新 Windows 或顯示驅動程式通常可解決啟動問題。

**同時開啟兩個視窗時，後者會立即關閉**  
此為預期行為，同時僅能執行一個執行個體，並會聚焦既有視窗。

**測試帳號失敗，持續提示驗證碼錯誤**  
請間隔一分鐘後再試一次「測試登入」。若仍失敗，請確認密碼正確，並於瀏覽器測試能否登入 RTA。

**銷售分析顯示沒有門店**  
請到 **「帳號管理」** 確認此帳號已啟用且最近一次測試成功；部分帳號本身沒有門店權限。

**PDF 匯出在哪裡？**  
MyGo 原生桌面版支援匯出 Markdown（`.md`）、JSON（`.json`）與 Excel（`.xlsx`）。含 CJK 字型的「匯出 PDF」目前於網頁版（[rtasales.com](https://rtasales.com)）瀏覽器本機提供，原生桌面版預計於後續版本移植。

**Excel 許多列顯示「找不到門市對照」**  
C 欄編號與 RTA 門店編號不一致。請核對來源檔，或到 **「設定」** 指定對應檔。

**另存時提示來源檔已被修改**  
分析開始後請勿開啟 Excel 修改該來源檔，請重新掃描並再次分析。

**密碼是否安全？**  
帳號與密碼交由 **Windows 認證管理員** 保管；但銷售報表快取 `sales-report.json.gz` 只有壓縮、**沒有加密**，請將該資料夾視為敏感業務資料保管。

---

## 帳號資料存在哪裡

本機資料存放於作業系統的使用者設定資料夾（沿用舊名稱 `RTA Excel Filler`，以相容既有資料）：

`%APPDATA%\RTA Excel Filler`  
（通常為 `C:\Users\<你的使用者名稱>\AppData\Roaming\RTA Excel Filler`）

主要檔案如下：

- `profiles.json` — 非機密帳號中繼資料（顯示名稱、啟用狀態、優先序）
- `mancodes.json` — 貨號群組清單
- `cookies\<profileID>.bin` — 加密後的登入 Cookie（Windows DPAPI）
- `sales-report.json.gz` — 最近一次完成的銷售報表（gzip 壓縮，**未加密**）
- `workbook-session.json` — 最近開啟的活頁簿路徑與工作表（不含活頁簿內容與預覽）
- `report-history-v1\` — 本機儲存的歷史報表摘要
- `native-ui-settings.json` — MyGo 原生 UI 設定（主題、語言、查詢、MCP、MCP Relay 通道 ID／密鑰與 RTA Relay 設定）
- `mcp-tunnel.json` — CLI `rta-tunnel` 憑證狀態檔（保存通道 ID／密鑰，權限 `0600`）

RTA 登入帳號與密碼存放於 **Windows 認證管理員**（`RTA Excel Filler/profile/<profileID>`），不會寫入上述檔案。

若要清除所有本機應用程式資料，請直接使用 **「設定 → 清除本機資料」**（確認後會清除帳號、憑證、Cookie、報表快取、活頁簿工作階段、歷史紀錄與貨號群組，不影響已匯出檔案與來源活頁簿）。亦可先在 **「帳號管理」** 刪除全部帳號、完全關閉程式後，再手動刪除該資料夾。

---

## 給工程師

命令列、Go library 與從原始碼編譯的說明，請見 [DEVELOPMENT.zh-TW.md](DEVELOPMENT.zh-TW.md)。

主要進入點與套件：

- `cmd/rta-native` — MyGo 原生桌面應用程式（`RTA-Excel-Filler-portable.exe`、`mygo.json`、`scripts/build-desktop.ps1`）
- `cmd/rta-mcp` — 獨立 MCP 伺服器（`stdio` / Streamable `http`）
- `cmd/rta-relay` — 公開 MCP 通道中繼伺服器（`rta-relay`）
- `cmd/rta-tunnel` — 本機 outbound WebSocket MCP 通道連線器（`rta-tunnel`）
- `cmd/rta-web` — 獨立 RTA 網頁版中繼伺服器（`desktop.NewWebServer()`，`/api/rta/*`）
- `cmd/rta-browser` 與 `desktop/frontend` — Go WebAssembly 網頁版（[rtasales.com](https://rtasales.com)）
- `cmd/rta-excel-filler` — 舊版 Wails 桌面版原始碼（與網頁前端併存保留）
- `internal/mcpserver` — MCP 工具、資源與提示實作
- `internal/mcptunnel` — MCP Relay WebSocket 通道協定、伺服器與用戶端實作
- `internal/nativeui` — 純 Go MyGo 原生介面頁面
- `internal/reportexport` — Markdown、JSON、TSV 與 Excel 報表匯出實作
- `docs/public-mcp-relay.md` — MCP Relay 部署、參數、安全性與測試指南
