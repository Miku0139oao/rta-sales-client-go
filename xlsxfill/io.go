package xlsxfill

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
)

// WorkbookLimits bounds the compressed input, expanded archive and worksheet
// row numbers before Excelize constructs a worksheet in memory. Zero fields
// use platform defaults; limits cannot exceed those defaults.
type WorkbookLimits struct {
	CompressedBytes int64
	UnzipBytes      int64
	MaxRows         int
	MaxColumns      int
}

// DesktopWorkbookLimits returns the native workbook resource budget.
func DesktopWorkbookLimits() WorkbookLimits {
	return WorkbookLimits{CompressedBytes: 128 << 20, UnzipBytes: 256 << 20, MaxRows: 200000, MaxColumns: 256}

}

// WebWorkbookLimits returns the smaller browser workbook resource budget.
func WebWorkbookLimits() WorkbookLimits {
	return WorkbookLimits{CompressedBytes: 32 << 20, UnzipBytes: 128 << 20, MaxRows: 200000, MaxColumns: 256}
}

func normalizeWorkbookLimits(limits WorkbookLimits) (WorkbookLimits, error) {
	defaults := DesktopWorkbookLimits()
	if runtime.GOOS == "js" {
		defaults = WebWorkbookLimits()
	}
	if limits.CompressedBytes == 0 {
		limits.CompressedBytes = defaults.CompressedBytes
	}
	if limits.UnzipBytes == 0 {
		limits.UnzipBytes = defaults.UnzipBytes
	}
	if limits.MaxRows == 0 {
		limits.MaxRows = defaults.MaxRows
	}
	if limits.MaxColumns == 0 {
		limits.MaxColumns = defaults.MaxColumns
	}
	if limits.CompressedBytes < 1 || limits.CompressedBytes > defaults.CompressedBytes ||
		limits.UnzipBytes < 1 || limits.UnzipBytes > defaults.UnzipBytes ||
		limits.MaxRows < 1 || limits.MaxRows > defaults.MaxRows ||
		limits.MaxColumns < 1 || limits.MaxColumns > defaults.MaxColumns {
		return WorkbookLimits{}, errors.New("invalid workbook resource limits")
	}
	return limits, nil
}

type memoryWorkbookSource struct {
	data   []byte
	limits WorkbookLimits
}

func readWorkbookSource(ctx context.Context, reader io.Reader, limits WorkbookLimits) (*memoryWorkbookSource, error) {
	limits, err := normalizeWorkbookLimits(limits)
	if err != nil {
		return nil, err
	}
	if reader == nil {
		return nil, errors.New("workbook reader is required")
	}
	data, err := io.ReadAll(io.LimitReader(contextReader{ctx: ctx, reader: reader}, limits.CompressedBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, errors.New("workbook is empty")
	}
	if int64(len(data)) > limits.CompressedBytes {
		return nil, fmt.Errorf("workbook exceeds compressed size limit of %d bytes", limits.CompressedBytes)
	}
	return &memoryWorkbookSource{data: data, limits: limits}, nil
}

func (source *memoryWorkbookSource) fingerprint() SourceFingerprint {
	hash := sha256.Sum256(source.data)
	return SourceFingerprint{SHA256: hex.EncodeToString(hash[:]), Size: int64(len(source.data))}
}

func (source *memoryWorkbookSource) open(ctx context.Context) (*excelize.File, error) {
	if err := validateWorkbookArchive(ctx, source.data, source.limits); err != nil {
		return nil, err
	}
	// Keep all expanded XML in bounded memory. In particular, a browser must
	// never reach Excelize's os.CreateTemp fallback for a large worksheet.
	return excelize.OpenReader(contextReader{ctx: ctx, reader: bytes.NewReader(source.data)}, excelize.Options{
		RawCellValue: true, UnzipSizeLimit: source.limits.UnzipBytes, UnzipXMLSizeLimit: source.limits.UnzipBytes,
	})
}

func openWorkbookPath(ctx context.Context, path string, limits WorkbookLimits) (*excelize.File, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	limits, err = normalizeWorkbookLimits(limits)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() <= 0 {
		return nil, errors.New("workbook is not a readable file")
	}
	if info.Size() > limits.CompressedBytes {
		return nil, fmt.Errorf("workbook exceeds compressed size limit of %d bytes", limits.CompressedBytes)
	}
	source, err := readWorkbookSource(ctx, file, limits)
	if err != nil {
		return nil, err
	}
	return source.open(ctx)
}

// validateWorkbookArchive checks real row/cell coordinates independently of
// the optional dimension declaration. A forged low dimension must not let a
// sparse row force Excelize to allocate a million-element worksheet.
// validArchiveEntryName rejects absolute paths, parent references and drive
// letters, so an entry can never escape the directory it is extracted into.
func validArchiveEntryName(name string) bool {
	if name == "" || strings.ContainsRune(name, 0) {
		return false
	}
	normalized := strings.ReplaceAll(name, `\`, "/")
	if strings.HasPrefix(normalized, "/") || strings.Contains(normalized, ":") {
		return false
	}
	for _, segment := range strings.Split(normalized, "/") {
		if segment == ".." {
			return false
		}
	}
	return filepath.IsLocal(filepath.FromSlash(normalized))
}

func validateWorkbookArchive(ctx context.Context, data []byte, limits WorkbookLimits) error {
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return fmt.Errorf("read workbook archive: %w", err)
	}
	var expanded uint64
	for _, entry := range archive.File {
		if err := ctx.Err(); err != nil {
			return err
		}
		if entry.UncompressedSize64 > uint64(limits.UnzipBytes)-expanded {
			return fmt.Errorf("workbook exceeds expanded size limit of %d bytes", limits.UnzipBytes)
		}
		// Workbook output is a zip we hand back, so a traversal entry must be
		// rejected here rather than re-emitted for a downstream extractor.
		if !validArchiveEntryName(entry.Name) {
			return fmt.Errorf("workbook contains an unsafe archive entry: %q", entry.Name)
		}
		expanded += entry.UncompressedSize64
		member, err := entry.Open()
		if err != nil {
			return fmt.Errorf("open workbook archive member: %w", err)
		}
		reader := contextReader{ctx: ctx, reader: io.LimitReader(member, int64(entry.UncompressedSize64)+1)}
		if strings.HasPrefix(entry.Name, "xl/worksheets/") && strings.HasSuffix(entry.Name, ".xml") {
			err = validateWorksheetCoordinates(reader, limits.MaxRows, limits.MaxColumns)
		} else {
			_, err = io.Copy(io.Discard, reader)
		}
		closeErr := member.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}

func validateWorksheetCoordinates(reader io.Reader, maxRows, maxColumns int) error {
	decoder := xml.NewDecoder(reader)
	implicitRow := 0
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fmt.Errorf("read worksheet XML: %w", err)
		}
		start, ok := token.(xml.StartElement)
		if !ok {
			continue
		}
		switch start.Name.Local {
		case "row":
			implicitRow++
			for _, attribute := range start.Attr {
				if attribute.Name.Local == "r" {
					implicitRow, err = strconv.Atoi(attribute.Value)
					if err != nil || implicitRow < 1 {
						return errors.New("worksheet has an invalid row number")
					}
				}
			}
			if implicitRow > maxRows {
				return fmt.Errorf("worksheet covers more than %d rows", maxRows)
			}
		case "c", "dimension":
			for _, attribute := range start.Attr {
				if (start.Name.Local == "c" && attribute.Name.Local == "r") ||
					(start.Name.Local == "dimension" && attribute.Name.Local == "ref") {
					for _, cell := range strings.Split(attribute.Value, ":") {
						column, row, parseErr := excelize.CellNameToCoordinates(cell)
						if parseErr != nil {
							return fmt.Errorf("invalid worksheet coordinate: %w", parseErr)
						}
						if row > maxRows {
							return fmt.Errorf("worksheet covers more than %d rows", maxRows)
						}
						// Excelize materialises every column up to the highest
						// reference in a row, so a single XFD anchor turns a
						// few bytes into 16384 cells per row. Bound the column
						// too or a tiny file exhausts memory.
						if column > maxColumns {
							return fmt.Errorf("worksheet covers more than %d columns", maxColumns)
						}
					}
				}
			}
		}
	}
}

// ScanReader scans a bounded in-memory workbook without filesystem access.
func ScanReader(ctx context.Context, reader io.Reader, sheet string, from, to time.Time, limits WorkbookLimits) (WorkbookScan, error) {
	source, err := readWorkbookSource(ctx, reader, limits)
	if err != nil {
		return WorkbookScan{}, err
	}
	book, err := source.open(ctx)
	if err != nil {
		return WorkbookScan{}, err
	}
	defer func() { _ = book.Close() }()
	return scanWorkbook(ctx, book, sheet, from, to, source.limits.MaxRows)
}

// AnalyzeReader returns the same plan as Analyze using immutable workbook bytes.
// InputPath is optional display metadata and is never opened by this method.
func AnalyzeReader(ctx context.Context, provider SalesProvider, reader io.Reader, request BatchRequest, limits WorkbookLimits) (Plan, error) {
	source, err := readWorkbookSource(ctx, reader, limits)
	if err != nil {
		return Plan{}, err
	}
	return analyzeWithSource(ctx, provider, request, source)
}

// ApplyWriter rechecks source bytes against the analyzed SHA256/size before
// emitting a workbook. The caller publishes the output only after success.
func ApplyWriter(ctx context.Context, plan Plan, reader io.Reader, output io.Writer, request ApplyRequest) (Report, error) {
	if plan.state == nil {
		return Report{}, errors.New("plan was not produced by Analyze")
	}
	if output == nil {
		return Report{}, errors.New("workbook writer is required")
	}
	state := plan.state
	state.mu.Lock()
	defer state.mu.Unlock()
	state.rebuildReportLocked()
	report := state.report
	if state.executing {
		return report, &PlanBusyError{}
	}
	if err := ctx.Err(); err != nil {
		return report, err
	}
	if !state.complete {
		return report, &IncompletePlanError{}
	}
	if len(report.Issues) > 0 && !request.AllowPartial {
		return report, &ValidationError{IssueCount: len(report.Issues)}
	}
	source, err := readWorkbookSource(ctx, reader, state.limits)
	if err != nil {
		return report, err
	}
	actual := source.fingerprint()
	if actual.SHA256 != state.fingerprint.SHA256 || actual.Size != state.fingerprint.Size {
		return report, &SourceChangedError{Expected: state.fingerprint, Actual: actual}
	}
	book, err := source.open(ctx)
	if err != nil {
		return report, err
	}
	defer func() { _ = book.Close() }()
	if err := applyWorkbookUpdates(ctx, book, state, request); err != nil {
		return report, err
	}
	if err := book.Write(contextWriter{ctx: ctx, writer: output}); err != nil {
		return report, fmt.Errorf("serialize output workbook: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return report, err
	}
	report.WroteWorkbook = true
	return report, nil
}
