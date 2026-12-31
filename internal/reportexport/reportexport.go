// Package reportexport produces Markdown, JSON, TSV, and Excel analysis exports
// from completed sales analysis results without requiring a browser runtime.
package reportexport

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/Miku0139oao/rta-sales-client-go/internal/analysiscore"
)

// BriefingOptions controls Markdown / JSON briefing generation.
type BriefingOptions struct {
	Title          string
	ScopeLabel     string
	StoreID        string
	StoreLabel     string
	MaxItems       int
	MaxCategories  int
	Memo           *analysiscore.SalesAnalysisReportMemo
}

// BuildMarkdownBriefing renders a concise, AI-ready Traditional Chinese/English
// Markdown summary of a completed SalesAnalysisResult.
func BuildMarkdownBriefing(result *analysiscore.SalesAnalysisResult, opts BriefingOptions) string {
	if result == nil {
		return ""
	}
	maxItems := opts.MaxItems
	if maxItems <= 0 {
		maxItems = 20
	}
	maxCats := opts.MaxCategories
	if maxCats <= 0 {
		maxCats = 20
	}

	var b strings.Builder
	title := strings.TrimSpace(opts.Title)
	if title == "" {
		title = fmt.Sprintf("RTA 銷售分析摘要 (%s ~ %s)", result.From, result.To)
	}
	fmt.Fprintf(&b, "# %s\n\n", title)
	fmt.Fprintf(&b, "- 區間：%s ~ %s\n", result.From, result.To)
	fmt.Fprintf(&b, "- 完整度：%s（成功 %d / 選取 %d 間門店）\n", completeLabel(result.Complete), result.SuccessfulStores, result.SelectedStores)
	if strings.TrimSpace(opts.StoreLabel) != "" {
		fmt.Fprintf(&b, "- 檢視門店：%s\n", opts.StoreLabel)
	}
	if strings.TrimSpace(opts.ScopeLabel) != "" {
		fmt.Fprintf(&b, "- 篩選範圍：%s\n", opts.ScopeLabel)
	}
	fmt.Fprintf(&b, "- 查詢耗時：%.2fs\n\n", float64(result.QueryDurationMS)/1000)

	b.WriteString("## 整體彙總\n\n")
	writeTotalsTable(&b, result.Totals)

	if len(result.Periods) > 0 {
		b.WriteString("\n## 期間比較\n\n")
		b.WriteString("| 期間 | 區間 | 淨銷售額 | 銷售額 | 退貨額 | 淨數量 | 交易筆數 | 客單價 | 成功門店 |\n")
		b.WriteString("| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |\n")
		for _, p := range result.Periods {
			tx := "-"
			aov := "-"
			if p.Totals.TransactionCount != nil {
				tx = formatNumber(*p.Totals.TransactionCount)
				if *p.Totals.TransactionCount > 0 {
					aov = formatMoney(p.Totals.NetSalesAmount / *p.Totals.TransactionCount)
				}
			}
			fmt.Fprintf(&b, "| %s | %s ~ %s | %s | %s | %s | %s | %s | %s | %d |\n",
				mdCell(p.Label), p.From, p.To,
				formatMoney(p.Totals.NetSalesAmount),
				formatMoney(p.Totals.SaleAmount),
				formatMoney(p.Totals.ReturnAmount),
				formatNumber(p.Totals.NetQuantity),
				tx, aov, p.SuccessfulStores,
			)
		}
	}

	if len(result.Stores) > 0 {
		b.WriteString("\n## 門店彙總\n\n")
		b.WriteString("| 門店代碼 | 門店名稱 | 淨銷售額 | 銷售額 | 退貨額 | 淨數量 | 交易筆數 | 客單價 |\n")
		b.WriteString("| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |\n")
		for _, s := range result.Stores {
			tx := "-"
			aov := "-"
			if s.Totals.TransactionCount != nil {
				tx = formatNumber(*s.Totals.TransactionCount)
				if *s.Totals.TransactionCount > 0 {
					aov = formatMoney(s.Totals.NetSalesAmount / *s.Totals.TransactionCount)
				}
			}
			fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s | %s | %s |\n",
				mdCell(s.BusinessID), mdCell(s.Label),
				formatMoney(s.Totals.NetSalesAmount),
				formatMoney(s.Totals.SaleAmount),
				formatMoney(s.Totals.ReturnAmount),
				formatNumber(s.Totals.NetQuantity),
				tx, aov,
			)
		}
	}

	if len(result.Weeks) > 0 {
		b.WriteString("\n## 週比較\n\n")
		b.WriteString("| 週區間 | 本期銷售 | 上期銷售 | 平日(本) | 假日(本) | 本期客數 | 上期客數 |\n")
		b.WriteString("| --- | ---: | ---: | ---: | ---: | ---: | ---: |\n")
		for _, w := range result.Weeks {
			fmt.Fprintf(&b, "| %s ~ %s | %s | %s | %s | %s | %s | %s |\n",
				w.From, w.To,
				formatMoney(w.Totals.SalesTW),
				formatMoney(w.Totals.SalesLW),
				formatMoney(w.Totals.WeekdaySalesTW),
				formatMoney(w.Totals.WeekendSalesTW),
				formatNumber(w.Totals.CustomersTW),
				formatNumber(w.Totals.CustomersLW),
			)
		}
	}

	// Include top categories & top items from memo when supplied, otherwise from current period.
	if opts.Memo != nil && len(opts.Memo.Periods) > 0 {
		current := opts.Memo.Periods[0]
		if len(current.AmountGroups) > 0 {
			b.WriteString("\n## 類別排行（依金額）\n\n")
			writeCategoryGroupsTable(&b, current.AmountGroups, maxCats)
		}
		if len(current.TopAmount) > 0 {
			b.WriteString("\n## 商品排行（依金額）\n\n")
			writeRankedItemsTable(&b, current.TopAmount, maxItems)
		}
	} else if len(result.Periods) > 0 {
		current := result.Periods[0]
		if len(current.TopAmount) > 0 {
			b.WriteString("\n## 商品排行（依金額）\n\n")
			writeRankedItemsTable(&b, current.TopAmount, maxItems)
		}
	}

	if len(result.Issues) > 0 {
		b.WriteString("\n## 異常與失敗項目\n\n")
		for _, issue := range result.Issues {
			fmt.Fprintf(&b, "- [%s] %s (%s)：%s\n", issue.PeriodKey, issue.StoreLabel, issue.StoreID, issue.Message)
		}
	}

	return b.String()
}

// BuildJSONBriefing renders a structured JSON briefing suitable for AI tools.
func BuildJSONBriefing(result *analysiscore.SalesAnalysisResult, opts BriefingOptions) ([]byte, error) {
	payload := struct {
		GeneratedAt string                                `json:"generatedAt"`
		Title       string                                `json:"title,omitempty"`
		ScopeLabel  string                                `json:"scopeLabel,omitempty"`
		StoreID     string                                `json:"storeId,omitempty"`
		StoreLabel  string                                `json:"storeLabel,omitempty"`
		Result      *analysiscore.SalesAnalysisResult     `json:"result"`
		Memo        *analysiscore.SalesAnalysisReportMemo `json:"memo,omitempty"`
	}{
		GeneratedAt: time.Now().Format(time.RFC3339),
		Title:       opts.Title,
		ScopeLabel:  opts.ScopeLabel,
		StoreID:     opts.StoreID,
		StoreLabel:  opts.StoreLabel,
		Result:      result,
		Memo:        opts.Memo,
	}
	return json.MarshalIndent(payload, "", "  ")
}

// BuildAnalysisWorkbookRequest converts a SalesAnalysisResult (and optional memo)
// into an AnalysisWorkbookRequest ready for analysiscore.BuildWorkbook.
func BuildAnalysisWorkbookRequest(filename string, result *analysiscore.SalesAnalysisResult, memo *analysiscore.SalesAnalysisReportMemo) analysiscore.AnalysisWorkbookRequest {
	req := analysiscore.AnalysisWorkbookRequest{
		Filename: filename,
		Context: []string{
			fmt.Sprintf("RTA Sales Analysis: %s ~ %s", result.From, result.To),
			fmt.Sprintf("Complete: %t (Successful stores: %d / %d)", result.Complete, result.SuccessfulStores, result.SelectedStores),
			fmt.Sprintf("Exported at: %s", time.Now().Format("2006-01-02 15:04:05")),
		},
	}

	if len(result.Periods) > 0 {
		rows := make([][]any, 0, len(result.Periods))
		for _, p := range result.Periods {
			var tx, aov any
			if p.Totals.TransactionCount != nil {
				tx = *p.Totals.TransactionCount
				if *p.Totals.TransactionCount > 0 {
					aov = p.Totals.NetSalesAmount / *p.Totals.TransactionCount
				}
			}
			rows = append(rows, []any{
				p.Label, p.From, p.To,
				p.Totals.NetSalesAmount,
				p.Totals.SaleAmount,
				p.Totals.ReturnAmount,
				p.Totals.NetQuantity,
				tx, aov,
				float64(p.SuccessfulStores),
			})
		}
		req.Sheets = append(req.Sheets, analysiscore.AnalysisTableSheet{
			Name: "Periods",
			Columns: []analysiscore.AnalysisTableColumn{
				{Label: "Period", Format: "text"},
				{Label: "From", Format: "text"},
				{Label: "To", Format: "text"},
				{Label: "Net Sales", Format: "money"},
				{Label: "Sales", Format: "money"},
				{Label: "Returns", Format: "money"},
				{Label: "Net Qty", Format: "number"},
				{Label: "Transactions", Format: "number"},
				{Label: "Basket Value", Format: "money"},
				{Label: "Stores", Format: "number"},
			},
			Rows: rows,
		})
	}

	if len(result.Stores) > 0 {
		rows := make([][]any, 0, len(result.Stores))
		for _, s := range result.Stores {
			var tx, aov any
			if s.Totals.TransactionCount != nil {
				tx = *s.Totals.TransactionCount
				if *s.Totals.TransactionCount > 0 {
					aov = s.Totals.NetSalesAmount / *s.Totals.TransactionCount
				}
			}
			rows = append(rows, []any{
				s.BusinessID, s.Label,
				s.Totals.NetSalesAmount,
				s.Totals.SaleAmount,
				s.Totals.ReturnAmount,
				s.Totals.NetQuantity,
				tx, aov,
			})
		}
		req.Sheets = append(req.Sheets, analysiscore.AnalysisTableSheet{
			Name: "Stores",
			Columns: []analysiscore.AnalysisTableColumn{
				{Label: "Store ID", Format: "text"},
				{Label: "Store Name", Format: "text"},
				{Label: "Net Sales", Format: "money"},
				{Label: "Sales", Format: "money"},
				{Label: "Returns", Format: "money"},
				{Label: "Net Qty", Format: "number"},
				{Label: "Transactions", Format: "number"},
				{Label: "Basket Value", Format: "money"},
			},
			Rows: rows,
		})
	}

	if len(result.Weeks) > 0 {
		rows := make([][]any, 0, len(result.Weeks))
		for _, w := range result.Weeks {
			rows = append(rows, []any{
				w.From, w.To,
				w.Totals.SalesTW, w.Totals.SalesLW,
				w.Totals.WeekdaySalesTW, w.Totals.WeekendSalesTW,
				w.Totals.CustomersTW, w.Totals.CustomersLW,
			})
		}
		req.Sheets = append(req.Sheets, analysiscore.AnalysisTableSheet{
			Name: "Weeks",
			Columns: []analysiscore.AnalysisTableColumn{
				{Label: "From", Format: "text"},
				{Label: "To", Format: "text"},
				{Label: "Sales TW", Format: "money"},
				{Label: "Sales LW", Format: "money"},
				{Label: "Weekday Sales", Format: "money"},
				{Label: "Weekend Sales", Format: "money"},
				{Label: "Customers TW", Format: "number"},
				{Label: "Customers LW", Format: "number"},
			},
			Rows: rows,
		})
	}

	if memo != nil && len(memo.Periods) > 0 {
		current := memo.Periods[0]
		if len(current.AmountGroups) > 0 {
			var total float64
			for _, g := range current.AmountGroups {
				total += g.Amount
			}
			rows := make([][]any, 0, len(current.AmountGroups))
			for _, g := range current.AmountGroups {
				var share any
				if total != 0 && !math.IsNaN(total) {
					share = g.Amount / total
				}
				rows = append(rows, []any{g.Code, g.Name, g.Amount, share, g.Quantity})
			}
			req.Sheets = append(req.Sheets, analysiscore.AnalysisTableSheet{
				Name: "Categories",
				Columns: []analysiscore.AnalysisTableColumn{
					{Label: "Code", Format: "text"},
					{Label: "Category", Format: "text"},
					{Label: "Net Sales", Format: "money"},
					{Label: "Share", Format: "share"},
					{Label: "Net Qty", Format: "number"},
				},
				Rows: rows,
			})
		}
		if len(current.TopAmount) > 0 {
			rows := make([][]any, 0, len(current.TopAmount))
			for _, item := range current.TopAmount {
				rows = append(rows, []any{item.Code, item.Name, item.Brand, item.Amount, item.Quantity})
			}
			req.Sheets = append(req.Sheets, analysiscore.AnalysisTableSheet{
				Name: "TopProducts",
				Columns: []analysiscore.AnalysisTableColumn{
					{Label: "Article Code", Format: "text"},
					{Label: "Article Name", Format: "text"},
					{Label: "Brand", Format: "text"},
					{Label: "Net Sales", Format: "money"},
					{Label: "Net Qty", Format: "number"},
				},
				Rows: rows,
			})
		}
	}

	if len(req.Sheets) == 0 {
		req.Sheets = append(req.Sheets, analysiscore.AnalysisTableSheet{
			Name:    "Summary",
			Columns: []analysiscore.AnalysisTableColumn{{Label: "Metric", Format: "text"}, {Label: "Value", Format: "money"}},
			Rows: [][]any{
				{"Net Sales", result.Totals.NetSalesAmount},
				{"Sales Amount", result.Totals.SaleAmount},
				{"Return Amount", result.Totals.ReturnAmount},
				{"Net Quantity", result.Totals.NetQuantity},
			},
		})
	}
	return req
}

func writeTotalsTable(b *strings.Builder, totals analysiscore.SalesAnalysisTotals) {
	b.WriteString("| 指標 | 數值 |\n")
	b.WriteString("| --- | ---: |\n")
	fmt.Fprintf(b, "| 淨銷售額 | %s |\n", formatMoney(totals.NetSalesAmount))
	fmt.Fprintf(b, "| 銷售額 | %s |\n", formatMoney(totals.SaleAmount))
	fmt.Fprintf(b, "| 退貨額 | %s |\n", formatMoney(totals.ReturnAmount))
	fmt.Fprintf(b, "| 淨銷售數量 | %s |\n", formatNumber(totals.NetQuantity))
	if totals.TransactionCount != nil {
		fmt.Fprintf(b, "| 交易筆數 | %s |\n", formatNumber(*totals.TransactionCount))
		if *totals.TransactionCount > 0 {
			fmt.Fprintf(b, "| 客單價 | %s |\n", formatMoney(totals.NetSalesAmount / *totals.TransactionCount))
		}
	}
}

func writeCategoryGroupsTable(b *strings.Builder, groups []analysiscore.SalesAnalysisCategoryGroup, limit int) {
	var total float64
	for _, g := range groups {
		total += g.Amount
	}
	b.WriteString("| 代碼 | 類別 | 淨銷售額 | 佔比 | 淨數量 |\n")
	b.WriteString("| --- | --- | ---: | ---: | ---: |\n")
	for i, g := range groups {
		if i >= limit {
			break
		}
		share := "-"
		if total != 0 && !math.IsNaN(total) {
			share = fmt.Sprintf("%.1f%%", g.Amount/total*100)
		}
		fmt.Fprintf(b, "| %s | %s | %s | %s | %s |\n",
			mdCell(g.Code), mdCell(g.Name), formatMoney(g.Amount), share, formatNumber(g.Quantity))
	}
}

func writeRankedItemsTable(b *strings.Builder, items []analysiscore.SalesAnalysisRankedItem, limit int) {
	b.WriteString("| 貨號 | 商品名稱 | 品牌 | 淨銷售額 | 淨數量 |\n")
	b.WriteString("| --- | --- | --- | ---: | ---: |\n")
	for i, item := range items {
		if i >= limit {
			break
		}
		fmt.Fprintf(b, "| %s | %s | %s | %s | %s |\n",
			mdCell(item.Code), mdCell(item.Name), mdCell(item.Brand),
			formatMoney(item.Amount), formatNumber(item.Quantity))
	}
}

func completeLabel(complete bool) string {
	if complete {
		return "完整"
	}
	return "部分失敗"
}

func mdCell(s string) string {
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "|", "\\|")
	return strings.TrimSpace(s)
}

func formatMoney(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "-"
	}
	return fmt.Sprintf("%.2f", v)
}

func formatNumber(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "-"
	}
	if math.Abs(v-math.Round(v)) < 0.001 {
		return fmt.Sprintf("%.0f", v)
	}
	return fmt.Sprintf("%.2f", v)
}
