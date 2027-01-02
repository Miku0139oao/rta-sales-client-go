# 開發說明

[English](DEVELOPMENT.md) | 繁體中文

一般使用請看 [README.zh-TW.md](README.zh-TW.md)。這份文件給要改程式、跑命令列、或把套件嵌進別的 Go 專案的人。

Windows 桌面程式的產品名稱、捷徑、開始功能表名稱都是 **RTA 銷售分析**；英文介面稱為 **RTA Sales Analyzer**。執行檔還是 `RTA-Excel-Filler.exe`，舊檔名沒改，是為了少動安裝與 CI。視窗標題是 **RTA 銷售分析**。

同一個 repo 裡還有：

- 命令列：`go run ./cmd/rta-xlsx-fill`，不開視窗，做同一件填 Excel 的事
- Go library：給別的程式呼叫

## Pages 更新資訊

新原生版固定從 `https://miku0139oao.github.io/rta-sales-client-go/updates/latest.json` 取得版本與更新日誌；執行檔及 SHA256SUMS 仍由 GitHub Releases 提供。程式不含 GitHub token、不要求登入、不回退 GitHub API，也不需要另設伺服器。啟動檢查使用一小時的已驗證公開資訊快取與持久化指數退避；手動檢查要求 HTTP 重新驗證，但仍遵守最長一小時的伺服器重試提示。取消不算失敗、沒有自動重試計時器，下載仍需明確同意。

快取位於 `%APPDATA%/RTA-Excel-Filler/updates-v1.json`，不含候選 ID 或秘密；讀取有大小與格式驗證，寫入失敗改用記憶體。Pages workflow 每次都 checkout main，在 Windows 以 Actions token 解析最新正式版本，驗證兩個資產的摘要／大小、checksum、可信簽章／參考發行者及 PE 版本／AMD64，重新核對最新版本與資產身分後才上傳完整 docs 並由 Ubuntu 部署。失敗不覆蓋既有 Pages；建置 release workflow 仍只產生草稿。

離線驗證：`pwsh -NoProfile -File scripts/test-update-manifest.ps1`（PowerShell 7.5+）。合併及人工核對後才可執行 `gh workflow run pages.yml --repo Miku0139oao/rta-sales-client-go --ref main`。0.4.8 與更早的 API 客戶端需要一次手動升級；詳見 [更新安全與部署](docs/portable-updates.md)。

## 原生報表與活頁簿還原

原生桌面後端將工作階段檔案存於 `securestore.Native.Root`，Windows 預設為 `%APPDATA%\RTA Excel Filler`。此位置與上面的更新資訊快取目錄不同；網頁版不使用這份原生快取。

- `sales-report.json.gz`（格式版本 1）：包含最後完成的銷售結果、封裝商品明細、帳號識別碼及保存時間。內容為 gzip 壓縮 JSON，**沒有加密**，應視為敏感業務資料，不能與密碼保管機制混為一談。
- `workbook-session.json`（格式版本 1）：只有活頁簿路徑、工作表及保存時間，不含活頁簿內容或先前的分析／寫入結果。還原時先確認檔案存在，再由前端重新掃描。
- 報表讀取限制為解壓後 256 MiB JSON；活頁簿工作階段超過 64 KiB 會被拒絕。無效、不相容或未完成的文件會被忽略並嘗試刪除。報表先關閉檔案再刪除，以符合 Windows 的檔案鎖定限制。
- 完成報表在 `salesResultMu` 保護下擷取快照，再非同步寫入。寫入與明確清除共用寫入鎖。快取生命週期追蹤在 `close()` 後拒絕新背景寫入並等待已接受的工作；正式關閉路徑則使用 `waitIdle(2 * time.Second)`。有限等待不保證資料一定落盤；應用程式呼叫端目前忽略持久化錯誤，重要結果仍需匯出。

測試位於 `desktop/report_cache_test.go`。發布前還需實測原生重啟、清除／重新查詢、帳號異動、活頁簿遺失／變更、損壞快取及寫入中關閉。還原報表應持續標明為已保存的查詢資料，而不是即時 RTA 資料。手動移除快取前請先關閉程式，避免背景寫入重新建立檔案。

## 命令列怎麼叫

根目錄放 `.env`（Git 會忽略）：

```dotenv
RTA_ACCOUNT=你的帳號
RTA_PASSWORD=你的密碼
RTA_COOKIE_FILE=.rta-sales.cookies.json
```

先不要加 `-write`，只看它打算改什麼：

```powershell
go run ./cmd/rta-xlsx-fill -input "C:\path\來源.xlsx" -date 2026-08-13
```

一整段日期用 `-from`、`-to`，不要跟 `-date` 一起用。確認沒問題再另存：

```powershell
go run ./cmd/rta-xlsx-fill `
  -input "C:\path\來源.xlsx" `
  -output "C:\path\來源.filled.xlsx" `
  -date 2026-08-13 `
  -write
```

常用的還有：`-sheet`（預設 `Dairly`）、`-overwrite`、`-allow-partial`、`-max-jobs`（預設 2000）、`-concurrency`（預設 160）、`-mapping`、`-timeout 20m`。`-row` 只拿來查某一列，不能跟 `-write` 一起。

螢幕上會印 JSON。`matched_rows` 是符合日期的列，`selected_rows` 是這本帳號有權的，`skipped_store_rows` 是別人的店。一個授權門店都對不上就會失敗，不會默默存一份沒改過的檔。報告裡沒有帳密和銷售數字。

核對安裝檔雜湊：

```powershell
(Get-FileHash -Algorithm SHA256 .\RTA-Excel-Filler-portable.exe).Hash.ToLowerInvariant()
Get-Content .\SHA256SUMS.txt
```

## 在自己的 Go 程式裡怎麼叫

Go 1.26.10 以上：

```bash
go get github.com/Miku0139oao/rta-sales-client-go@latest
```

帳密用環境變數。一個 `Client` 對應一本帳號，第一次查詢時才會登入，cookie 過期會自己再登。

```go
import rtasales "github.com/Miku0139oao/rta-sales-client-go/rtasales"

client, err := rtasales.NewClient(rtasales.Config{
	Account:    os.Getenv("RTA_ACCOUNT"),
	Password:   os.Getenv("RTA_PASSWORD"),
	CookieFile: "state/rta.cookies.json",
	CaptchaSolvers: []rtasales.CaptchaSolver{
		rtasales.NewEmbeddedOCRSolver(rtasales.EmbeddedOCRConfig{}),
	},
})
stores, err := client.Stores(ctx)
result, err := client.Sales(ctx, rtasales.SalesQuery{
	BusinessStoreID: stores[0].BusinessID,
	StartDate:       day,
	EndDate:         day,
})
```

店一定要用 `Stores` 回傳的完整 `BusinessID`，不要拿店名去對。日期用畫面上的年月日，套件不會先轉時區。權限改了就 `RefreshStores`。

`SalesQuery` 還能帶 `ItemCodes`（SKU／ManCode）或 `SkipTrend`（只要商品明細、不要再打一槍全店 Trend View）。`TotalAmount` 是 Article View，可以跟商品篩選走；`TrendGrossSaleAmount` 跟 `TotalTransactionCount` 是 Trend View 全店數字，跨日會加總。

填 Excel 用兩段：先 `xlsxfill.Analyze`（不改檔），必要時 `RetryFailed`，最後 `Apply` 寫到另一個路徑。來源中間被改過，Apply 會拒絕。暫時性的網路／408／429／5xx 會隔 1 秒、3 秒再試；沒資料、沒權限、格式不對不會重試。

```go
plan, err := xlsxfill.Analyze(ctx, client, xlsxfill.BatchRequest{
	InputPath:               `C:\reports\august.xlsx`,
	From:                    from,
	To:                      to,
	AllowedBusinessStoreIDs: allowedStoreIDs,
	MaxJobs:                 2000,
	Concurrency:             160,
})
report, err := xlsxfill.Apply(ctx, plan, xlsxfill.ApplyRequest{
	OutputPath: `C:\reports\august.filled.xlsx`,
})
```

`Config` 裡比較常動的是 `PageConcurrency`（預設 16）跟 `LoginAttempts`（預設 4，最多 10）。`PageConcurrency` 是 Article View 第一頁之後啟動的分頁 worker 數；同一個 `Client` 的 HTTP 仍會序列化，多出來的 worker 是排隊而不是真並行。桌面分析若要真正並行，會再開額外的 Client。Cookie 請優先用 `CookieStore`；`CookieFile` 是明文 JSON，Windows 上 `chmod 0600` 沒有實際限制。兩者只能選一個。不同帳號請用不同 Client、不同 cookie 路徑。

`Sales` 沒有整體逾時，請用呼叫端的 `ctx` 限制最長時間。Article View 失敗時會取消進行中的 Trend View。驗證碼圖片遇到暫時性 429／5xx／逾時會重試；登入提交失敗則改抓新驗證碼，不會重送同一組 `verifyCodeFlag`。

驗證碼預設用內建 OCR，一般 CPU 就好，不用裝 Tesseract。看不懂的圖它不會硬送，會換一張或交給你串的下一個 solver（例如 `NewTwoCaptchaSolver`）。錯誤用 `errors.As` 看 `AuthError`、`CaptchaError`、`UpstreamError` 那些。任何一分頁失敗，整次查詢就失敗。

內建 OCR 是模板比對。要再訓練：

```
go run ./cmd/rta-ocr-train capture -dir samples -count 60
go run ./cmd/rta-ocr-train propose -dir samples
# 檔名就是答案，看圖改錯的；看不懂的 unnamed-*.bin 也要手標
go run ./cmd/rta-ocr-train gen -dir samples
go run ./cmd/rta-ocr-train eval -dir samples
go test ./rtasales/
```

`gen` 會覆寫 `rtasales/embedded_ocr_trained.go`。樣本目錄不要提交。

## 開發環境

改桌面版請用 Windows。library 測試在 Linux CI 也能跑。

要裝的：

- Go 1.27.3 或更新（CI 使用 1.27.3，govulncheck 才不會掃到已修的標準庫漏洞；MyGo CLI 已以 `go tool mygo` 釘在 `go.mod`）
- [Bun 1.3.14](https://bun.sh)（frontend 指定 Bun，別改用 npm；只有網頁版／舊 Wails frontend 需要）
- Git、PowerShell

桌面版採用 [MyGo](https://github.com/egoist/mygo) 原生介面（`github.com/egoist/mygo v0.11.1`），Windows 以 Direct3D 11 直接繪製，不再需要 WebView2。MyGo CLI 是 `go.mod` 裡的 Go tool，直接 `go tool mygo build` 或 `go tool mygo dev` 即可，不用另外安裝。

不需要 GPU、CGO、Tesseract。測試都是假圖跟本機 HTTP，不會真的打 RTA。

目錄大概是：根目錄是 library（`mygo.json` 設定 MyGo 應用程式）；`cmd/rta-native` 是桌面進入點（MyGo 原生介面，也支援 `--mcp` stdio 模式）；`cmd/rta-mcp` 是獨立 MCP 伺服器；`cmd/rta-web` 是 Relay 伺服器；`cmd/rta-excel-filler` 是舊 Wails 進入點；`desktop/frontend` 是 Svelte（網頁版）；`cmd/rta-xlsx-fill` 是命令列；`scripts` 是本機腳本。

## 從原始碼編出來

先 clone，在 repo 根目錄做事。

```powershell
git clone https://github.com/Miku0139oao/rta-sales-client-go.git
cd rta-sales-client-go

# 只有網頁版／舊 Wails frontend 需要建 Svelte：
cd desktop\frontend
bun install --frozen-lockfile
cd ..\..
```

編譯前跑一次檢查：

```powershell
./scripts/verify.ps1
```

會跑 Go 測試（含 race）、vet、build，再跑 frontend 的檢查、測試跟 `vite build`。改一點小東西、不想等 race：

```powershell
./scripts/verify.ps1 -SkipRace
```

只編命令列：

```powershell
go build -o rta-xlsx-fill.exe ./cmd/rta-xlsx-fill
.\rta-xlsx-fill.exe -input "C:\path\來源.xlsx" -date 2026-08-13
```

或直接 `go run ./cmd/rta-xlsx-fill ...`。

開發桌面版（MyGo dev 會在 Go 變更時重新建置並重開原生視窗）：

```powershell
./scripts/dev.ps1
```

只建置 Windows 免安裝版：

```powershell
./scripts/build-desktop.ps1
```

完成後看 `release\`。腳本執行 `go tool mygo build -platform windows/amd64 -skip-installer`，由 `mygo.json` 內嵌圖示、manifest 與版本資源，透過 `MYGO_LDFLAGS` 將 `wails.json` productVersion 注入 `internal/buildinfo.Version`、核對 Windows 資源版本，建置並在簽章工具可用時簽署免安裝檔，最後只對本次輸出計算 SHA256。正式簽章建置使用 `-RequireSign`；一般 `go build` 版本為 `dev`，無法更新。CI 未簽章檔只暫存為草稿。正式發佈須在乾淨 checkout 明確執行 `scripts/publish-portable.ps1 -Tag vX.Y.Z -Commit <完整-sha> -PublisherReference <先前可信免安裝檔>`；它會拒絕修改已公開版本，並重新下載草稿驗證後才發佈。詳見[更新安全與簽章沙箱驗證](docs/portable-updates.md)。不需要 WebView2。

產品版本要同步改 `cmd/rta-excel-filler/wails.json`、`cmd/rta-excel-filler/build/windows/info.json` 與 `mygo.json`（`cmd/rta-excel-filler/installer_meta_test.go` 會檢查）。更改產品名稱要同步改 `wails.json`、`info.json` 與 `mygo.json` 的 `windows.displayName`。

CI 在 Ubuntu 只跑 Go 測試（含 race）與 `go vet`（桌面版已改用 MyGo 原生介面，CI 不再驗 Svelte frontend），在 Windows 再跑一次 Windows 專用測試並呼叫同一個 `build-desktop.ps1`。本機 verify 不含打包跟漏洞掃描。

## 別提交出去的東西

`.env`、cookie、填過正式數字的對照、`*.filled.xlsx`、`cmd/rta-excel-filler/build/bin/`、`build/`（MyGo 建置輸出）。Wails 產生的 `desktop/frontend/src/lib/wails/` 跟 `desktop/frontend/bindings/` 也被忽略。

桌面版帳密不要改成明文檔。log 裡不要出現 cookie、密碼、完整上游回應或 `SaleItem.Raw`。
