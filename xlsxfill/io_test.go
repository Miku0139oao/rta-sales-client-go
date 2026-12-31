package xlsxfill

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	rtasales "github.com/Miku0139oao/rta-sales-client-go/rtasales"
	"github.com/xuri/excelize/v2"
)

func TestReaderWriterMatchesPathWorkflowAndPreservesWorkbook(t *testing.T) {
	ctx := context.Background()
	input := filepath.Join(t.TempDir(), "input.xlsx")
	output := filepath.Join(t.TempDir(), "output.xlsx")
	date := time.Date(2026, time.August, 13, 0, 0, 0, 0, time.Local)
	createTestWorkbook(t, input, date)
	data, err := os.ReadFile(input)
	if err != nil {
		t.Fatal(err)
	}
	nativeScan, err := ScanWorkbookContext(ctx, input, "", date, date)
	if err != nil {
		t.Fatal(err)
	}
	webScan, err := ScanReader(ctx, bytes.NewReader(data), "", date, date, WebWorkbookLimits())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(nativeScan, webScan) {
		t.Fatalf("reader scan differs from native: native=%+v reader=%+v", nativeScan, webScan)
	}
	request := BatchRequest{InputPath: input, From: date, To: date, Overwrite: true}
	native, err := Analyze(ctx, &batchTestProvider{}, request)
	if err != nil {
		t.Fatal(err)
	}
	request.InputPath = "browser:opaque-file-id"
	web, err := AnalyzeReader(ctx, &batchTestProvider{}, bytes.NewReader(data), request, WebWorkbookLimits())
	if err != nil {
		t.Fatal(err)
	}
	if native.Source.SHA256 != web.Source.SHA256 || native.Source.Size != web.Source.Size ||
		!reflect.DeepEqual(native.Rows, web.Rows) || !reflect.DeepEqual(native.Report, web.Report) {
		t.Fatal("reader analysis differs from native analysis")
	}
	nativeReport, err := Apply(ctx, native, ApplyRequest{OutputPath: output, ForceRecalculate: true})
	if err != nil {
		t.Fatal(err)
	}
	var buffer bytes.Buffer
	webReport, err := ApplyWriter(ctx, web, bytes.NewReader(data), &buffer, ApplyRequest{ForceRecalculate: true})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(nativeReport, webReport) {
		t.Fatalf("reader apply report differs: native=%+v reader=%+v", nativeReport, webReport)
	}
	nativeData, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(unzipWorkbook(t, nativeData), unzipWorkbook(t, buffer.Bytes())) {
		t.Fatal("path/reader output workbook members differ, including formulas/styles/calculation settings")
	}
	book, err := excelize.OpenReader(bytes.NewReader(buffer.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = book.Close() }()
	if formula, err := book.GetCellFormula(DefaultSheetName, "M2"); err != nil || formula != "=L2" {
		t.Fatalf("formula was not preserved: %q %v", formula, err)
	}
}

func TestApplyWriterRejectsChangedSourceWithoutWriting(t *testing.T) {
	input := filepath.Join(t.TempDir(), "source.xlsx")
	date := time.Date(2026, time.August, 13, 0, 0, 0, 0, time.Local)
	createBatchWorkbook(t, input, []batchWorkbookRow{{store: "A", date: date}})
	data, err := os.ReadFile(input)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := AnalyzeReader(context.Background(), &batchTestProvider{}, bytes.NewReader(data),
		BatchRequest{From: date, To: date}, WebWorkbookLimits())
	if err != nil {
		t.Fatal(err)
	}
	changed := append(append([]byte(nil), data...), 0)
	var output bytes.Buffer
	_, err = ApplyWriter(context.Background(), plan, bytes.NewReader(changed), &output, ApplyRequest{})
	var sourceChanged *SourceChangedError
	if !errors.As(err, &sourceChanged) || output.Len() != 0 {
		t.Fatalf("changed source was not rejected before publication: err=%v bytes=%d", err, output.Len())
	}
}

func TestWorkbookReaderRejectsArchiveAndSparseRowLimitsBeforeQuery(t *testing.T) {
	ctx := context.Background()
	large := zipWorkbook(t, map[string][]byte{"xl/worksheets/sheet1.xml": []byte(strings.Repeat(" ", 8192))})
	if len(large) >= 1024 {
		t.Fatal("test fixture must be highly compressed")
	}
	_, err := ScanReader(ctx, bytes.NewReader(large), "", time.Time{}, time.Time{},
		WorkbookLimits{CompressedBytes: 1024, UnzipBytes: 4096, MaxRows: 200000})
	if err == nil || !strings.Contains(err.Error(), "expanded size limit") {
		t.Fatalf("expanded archive not bounded: %v", err)
	}
	_, err = ScanReader(ctx, bytes.NewReader(large), "", time.Time{}, time.Time{},
		WorkbookLimits{CompressedBytes: int64(len(large) - 1), UnzipBytes: 4096})
	if err == nil || !strings.Contains(err.Error(), "compressed size limit") {
		t.Fatalf("compressed archive not bounded: %v", err)
	}
	for name, sheet := range map[string]string{
		"low dimension, high row": `<worksheet><dimension ref="A1"/><sheetData><row r="200001"><c r="C200001"/></row></sheetData></worksheet>`,
		"low row, high cell":      `<worksheet><dimension ref="A1"/><sheetData><row r="2"><c r="C200001"/></row></sheetData></worksheet>`,
		"high dimension":          `<worksheet><dimension ref="A1:AB200001"/><sheetData/></worksheet>`,
	} {
		t.Run(name, func(t *testing.T) {
			data := zipWorkbook(t, map[string][]byte{"xl/worksheets/sheet1.xml": []byte(sheet)})
			provider := &batchTestProvider{}
			date := time.Date(2026, time.August, 13, 0, 0, 0, 0, time.Local)
			_, err := AnalyzeReader(ctx, provider, bytes.NewReader(data), BatchRequest{From: date, To: date}, WebWorkbookLimits())
			if err == nil || !strings.Contains(err.Error(), "more than 200000 rows") || len(provider.Calls()) != 0 {
				t.Fatalf("sparse rows were not rejected before queries: err=%v calls=%d", err, len(provider.Calls()))
			}
		})
	}
	for name, sheet := range map[string]string{
		// Excelize materialises every column up to the highest cell reference
		// in a row, so one far-right anchor per row expands a tiny file into
		// gigabytes. These must be rejected before any provider call.
		"far right cell":      `<worksheet><dimension ref="A1"/><sheetData><row r="2"><c r="XFD2"/></row></sheetData></worksheet>`,
		"far right dimension": `<worksheet><dimension ref="A1:XFD2"/><sheetData/></worksheet>`,
	} {
		t.Run(name, func(t *testing.T) {
			data := zipWorkbook(t, map[string][]byte{"xl/worksheets/sheet1.xml": []byte(sheet)})
			provider := &batchTestProvider{}
			date := time.Date(2026, time.August, 13, 0, 0, 0, 0, time.Local)
			_, err := AnalyzeReader(ctx, provider, bytes.NewReader(data), BatchRequest{From: date, To: date}, WebWorkbookLimits())
			if err == nil || !strings.Contains(err.Error(), "columns") || len(provider.Calls()) != 0 {
				t.Fatalf("wide columns were not rejected before queries: err=%v calls=%d", err, len(provider.Calls()))
			}
		})
	}
}

func TestWorkbookReaderHonorsCancellationDuringInputAndRetry(t *testing.T) {
	input := filepath.Join(t.TempDir(), "source.xlsx")
	date := time.Date(2026, time.August, 13, 0, 0, 0, 0, time.Local)
	createBatchWorkbook(t, input, []batchWorkbookRow{{store: "A", date: date}})
	data, err := os.ReadFile(input)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	reader := &cancelWorkbookReader{reader: bytes.NewReader(data), cancel: cancel}
	if _, err := ScanReader(ctx, reader, "", time.Time{}, time.Time{}, WebWorkbookLimits()); !errors.Is(err, context.Canceled) {
		t.Fatalf("input cancellation ignored: %v", err)
	}
	ctx, cancel = context.WithCancel(context.Background())
	provider := &batchTestProvider{handler: func(ctx context.Context, _ rtasales.SalesQuery, _ int) (*rtasales.SalesResult, error) {
		cancel()
		return nil, ctx.Err()
	}}
	plan, err := AnalyzeReader(ctx, provider, bytes.NewReader(data), BatchRequest{From: date, To: date}, WebWorkbookLimits())
	if !errors.Is(err, context.Canceled) || plan.Complete {
		t.Fatalf("analysis cancellation lost resumable state: complete=%v err=%v", plan.Complete, err)
	}
	provider.handler = nil
	resumed, err := RetryFailed(context.Background(), plan)
	if err != nil || !resumed.Complete {
		t.Fatalf("reader plan could not resume: complete=%v err=%v", resumed.Complete, err)
	}
}

func TestLoadStoreMapReaderRejectsOversizedAndTrailingJSON(t *testing.T) {
	if _, err := LoadStoreMapReader(strings.NewReader(strings.Repeat(" ", (1<<20)+1)), "json"); err == nil {
		t.Fatal("oversized mapping accepted")
	}
	if _, err := LoadStoreMapReader(strings.NewReader(`{"A":"B"} {"C":"D"}`), ".json"); err == nil {
		t.Fatal("trailing JSON mapping accepted")
	}
	mapping, err := LoadStoreMapReader(strings.NewReader("sheet_store_id,rta_business_store_id\nA,B\n"), "csv")
	if err != nil || mapping["A"] != "B" {
		t.Fatalf("valid reader mapping failed: %v %v", mapping, err)
	}
}

func TestReaderWorkbookKeepsLargeXMLInMemory(t *testing.T) {
	input := filepath.Join(t.TempDir(), "large-xml.xlsx")
	date := time.Date(2026, time.August, 13, 0, 0, 0, 0, time.Local)
	createBatchWorkbook(t, input, []batchWorkbookRow{{store: "A", date: date}})
	data, err := os.ReadFile(input)
	if err != nil {
		t.Fatal(err)
	}
	files := unzipWorkbook(t, data)
	// Excelize normally spills worksheet XML above 16 MiB to an os.CreateTemp
	// file. A non-directory temporary path makes any accidental spill fail.
	comment := "<!--" + strings.Repeat("x", 17<<20) + "-->"
	files["xl/worksheets/sheet1.xml"] = bytes.Replace(files["xl/worksheets/sheet1.xml"], []byte("</worksheet>"), []byte(comment+"</worksheet>"), 1)
	data = zipWorkbook(t, files)
	badTemp := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(badTemp, []byte("file"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"TMP", "TEMP", "TMPDIR"} {
		t.Setenv(name, badTemp)
	}
	scan, err := ScanReader(context.Background(), bytes.NewReader(data), "", date, date, WebWorkbookLimits())
	if err != nil || scan.RowCount != 1 {
		t.Fatalf("reader attempted filesystem spill or lost its row: scan=%+v err=%v", scan, err)
	}
}

type cancelWorkbookReader struct {
	reader io.Reader
	cancel context.CancelFunc
}

func (reader *cancelWorkbookReader) Read(buffer []byte) (int, error) {
	n, err := reader.reader.Read(buffer)
	reader.cancel()
	return n, err
}

func zipWorkbook(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var data bytes.Buffer
	writer := zip.NewWriter(&data)
	for name, content := range files {
		file, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write(content); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

func unzipWorkbook(t *testing.T, data []byte) map[string][]byte {
	t.Helper()
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	files := make(map[string][]byte, len(reader.File))
	for _, file := range reader.File {
		entry, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		files[file.Name], err = io.ReadAll(entry)
		_ = entry.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
	return files
}

func TestWorkbookArchiveRejectsTraversalEntries(t *testing.T) {
	for _, name := range []string{"../evil.txt", "xl/../../evil.txt", `/etc/passwd`, `C:/Windows/evil.txt`, `xl\..\..\evil.txt`} {
		t.Run(name, func(t *testing.T) {
			data := zipWorkbook(t, map[string][]byte{
				name:              []byte("payload"),
				"xl/workbook.xml": []byte(`<workbook><sheets><sheet name="S" sheetId="1"/></sheets></workbook>`),
			})
			_, err := ScanReader(context.Background(), bytes.NewReader(data), "", time.Time{}, time.Time{}, WebWorkbookLimits())
			if err == nil || !strings.Contains(err.Error(), "unsafe archive entry") {
				t.Fatalf("traversal entry accepted: %v", err)
			}
		})
	}
	// A normal workbook must still open; it needs the full package skeleton.
	book := excelize.NewFile()
	if err := book.SetCellValue("Sheet1", "A1", "日期"); err != nil {
		t.Fatal(err)
	}
	buffer, err := book.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ScanReader(context.Background(), bytes.NewReader(buffer.Bytes()), "Sheet1", time.Time{}, time.Time{}, WebWorkbookLimits()); err != nil {
		t.Fatalf("benign workbook rejected: %v", err)
	}
}
