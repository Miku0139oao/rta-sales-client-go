package desktop

import (
	"errors"
	"strings"

	"github.com/Miku0139oao/rta-sales-client-go/internal/analysiscore"
)

// GetSalesAnalysisReportMemo returns ranking and category totals for one
// report without handing out its item rows.
func (a *App) GetSalesAnalysisReportMemo(request SalesAnalysisReportMemoRequest) (SalesAnalysisReportMemo, error) {
	releaseAdmission, admissionErr := a.admitWork()
	if admissionErr != nil {
		return SalesAnalysisReportMemo{}, admissionErr
	}
	defer releaseAdmission()
	operationID := strings.TrimSpace(request.OperationID)
	if operationID == "" {
		return SalesAnalysisReportMemo{}, errors.New("operationId is required")
	}
	catalog := a.listedManCodeGroups()
	a.salesResultMu.Lock()
	defer a.salesResultMu.Unlock()
	if a.salesResult == nil || a.salesResult.OperationID != operationID {
		return SalesAnalysisReportMemo{}, ErrSalesAnalysisExpired
	}
	// Delegate so desktop and browser can never drift on the numbers.
	return analysiscore.BuildMemo(*a.salesResult, a.salesPacked, request, catalog)
}
