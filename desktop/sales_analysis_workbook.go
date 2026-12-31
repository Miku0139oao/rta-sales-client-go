package desktop

import (
	"encoding/base64"
	"errors"
	"path/filepath"
	"strings"

	"github.com/Miku0139oao/rta-sales-client-go/internal/analysiscore"
)

const maxAnalysisTableCells = 500000

type AnalysisTableColumn = analysiscore.AnalysisTableColumn
type AnalysisTableSheet = analysiscore.AnalysisTableSheet
type AnalysisWorkbookRequest = analysiscore.AnalysisWorkbookRequest

// BuildSalesAnalysisWorkbook renders only the supplied screen snapshot. It never queries RTA.
func (a *App) BuildSalesAnalysisWorkbook(request AnalysisWorkbookRequest) (string, error) {
	releaseAdmission, admissionErr := a.admitWork()
	if admissionErr != nil {
		return "", admissionErr
	}
	defer releaseAdmission()
	data, err := buildAnalysisWorkbook(request)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(data), nil
}

// ExportSalesAnalysisWorkbook uses a native directory choice and never overwrites a file.
func (a *App) ExportSalesAnalysisWorkbook(request AnalysisWorkbookRequest) (string, error) {
	releaseAdmission, admissionErr := a.admitWork()
	if admissionErr != nil {
		return "", admissionErr
	}
	defer releaseAdmission()
	name := strings.TrimSpace(request.Filename)
	if name == "" || len(name) > 180 || strings.ContainsAny(name, `/\:*?"<>|`) || filepath.Base(name) != name || !strings.EqualFold(filepath.Ext(name), ".xlsx") {
		return "", errors.New("invalid workbook filename")
	}
	data, err := buildAnalysisWorkbook(request)
	if err != nil {
		return "", err
	}
	directory, err := a.ChooseSalesAnalysisPDFDirectory()
	if err != nil || directory == "" {
		return "", err
	}
	return writeUniquePDF(directory, name, data)
}

func buildAnalysisWorkbook(request AnalysisWorkbookRequest) ([]byte, error) {
	return analysiscore.BuildWorkbook(request)
}
