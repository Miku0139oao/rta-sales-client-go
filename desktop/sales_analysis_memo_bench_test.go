package desktop

import "testing"

func memoBenchApp(rows int) *App {
	packed := map[string]SalesAnalysisPackedItems{}
	result := SalesAnalysisResult{OperationID: "op"}
	for _, key := range []string{"current", "previous", "previous2", "yearAgo", "yearAgoNext"} {
		period := syntheticPackedPeriod(rows, 50, 3000)
		period.Key = key
		packed[key] = packSalesAnalysisItems(period)
		period.Items = nil
		result.Periods = append(result.Periods, period)
	}
	return &App{salesResult: &result, salesPacked: packed}
}

// BenchmarkReportMemo is the summary recomputed after every filter change.
func BenchmarkReportMemo(b *testing.B) {
	app := memoBenchApp(150_000)
	for name, request := range map[string]SalesAnalysisReportMemoRequest{
		"all":    {OperationID: "op"},
		"search": {OperationID: "op", Search: "item 1"},
		"gifts":  {OperationID: "op", ExcludeZeroGifts: true, ExcludeStamps: true},
	} {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := app.GetSalesAnalysisReportMemo(request); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
