package desktop

import (
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	salesReportCacheFile    = "sales-report.json.gz"
	workbookSessionFile     = "workbook-session.json"
	salesReportCacheVersion = 1
	workbookSessionVersion  = 1
	// Packed article rows for many stores can reach tens of megabytes once
	// decompressed; anything beyond this is treated as corrupt.
	maximumSalesReportBytes     = 256 << 20
	maximumWorkbookSessionBytes = 64 << 10
)

// reportCacheStore persists the last finished sales report and the last
// scanned workbook under the per-user application directory so the operator
// returns to the same screen after restarting the desktop app.
type reportCacheStore struct {
	root     string
	writeMu  sync.Mutex
	stateMu  sync.Mutex
	inflight int
	closed   bool
	idle     chan struct{}
	queue    []reportCacheCommand
	writing  bool
}

type reportCacheCommand struct {
	document *salesReportDocument
	done     chan error
}

func newReportCacheStore(root string) (*reportCacheStore, error) {
	if strings.TrimSpace(root) == "" {
		return nil, errors.New("report cache root is required")
	}
	absolute, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("resolve report cache root: %w", err)
	}
	return &reportCacheStore{root: absolute}, nil
}

func (s *reportCacheStore) beginPersist() bool {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	if s.closed {
		return false
	}
	if s.inflight == 0 {
		s.idle = make(chan struct{})
	}
	s.inflight++
	return true
}

func (s *reportCacheStore) endPersist() {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	s.inflight--
	if s.inflight == 0 {
		close(s.idle)
	}
}

// A single writer orders snapshots and clears. Consecutive pending snapshots
// coalesce, but a clear is an ordering barrier that is never coalesced away.
func (s *reportCacheStore) enqueueSalesReport(document salesReportDocument) {
	s.enqueueReportCommand(reportCacheCommand{document: &document})
}

func (s *reportCacheStore) enqueueClearSalesReport() <-chan error {
	done := make(chan error, 1)
	s.enqueueReportCommand(reportCacheCommand{done: done})
	return done
}

func (s *reportCacheStore) enqueueReportCommand(command reportCacheCommand) {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	if s.closed {
		if command.done != nil {
			command.done <- errors.New("report cache is closed")
			close(command.done)
		}
		return
	}
	if command.document != nil && len(s.queue) > 0 && s.queue[len(s.queue)-1].document != nil {
		s.queue[len(s.queue)-1] = command
		return
	}
	if s.inflight == 0 {
		s.idle = make(chan struct{})
	}
	s.inflight++
	s.queue = append(s.queue, command)
	if !s.writing {
		s.writing = true
		go s.runReportWriter()
	}
}

func (s *reportCacheStore) runReportWriter() {
	for {
		s.stateMu.Lock()
		if len(s.queue) == 0 {
			s.writing = false
			s.stateMu.Unlock()
			return
		}
		command := s.queue[0]
		s.queue[0] = reportCacheCommand{}
		s.queue = s.queue[1:]
		s.stateMu.Unlock()
		var err error
		if command.document != nil {
			err = s.saveSalesReport(*command.document)
		} else {
			err = s.removeSalesReport()
		}
		if command.done != nil {
			command.done <- err
			close(command.done)
		}
		s.endPersist()
	}
}

func (s *reportCacheStore) close() {
	s.stateMu.Lock()
	s.closed = true
	if s.inflight == 0 {
		s.stateMu.Unlock()
		return
	}
	idle := s.idle
	s.stateMu.Unlock()
	<-idle
}

type salesReportDocument struct {
	Version   int                                 `json:"version"`
	SavedAt   time.Time                           `json:"savedAt"`
	ProfileID string                              `json:"profileId,omitempty"`
	Result    SalesAnalysisResult                 `json:"result"`
	Packed    map[string]SalesAnalysisPackedItems `json:"packed"`
}

type workbookSessionDocument struct {
	Version   int       `json:"version"`
	SavedAt   time.Time `json:"savedAt"`
	InputPath string    `json:"inputPath"`
	SheetName string    `json:"sheetName,omitempty"`
}

func (s *reportCacheStore) salesReportPath() string {
	return filepath.Join(s.root, salesReportCacheFile)
}

func (s *reportCacheStore) workbookSessionPath() string {
	return filepath.Join(s.root, workbookSessionFile)
}

func (s *reportCacheStore) saveSalesReport(document salesReportDocument) error {
	document.Version = salesReportCacheVersion
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return writeReplaceFileWith(s.salesReportPath(), ".sales-report-*.tmp", "sales report cache", func(writer io.Writer) error {
		compressor := gzip.NewWriter(writer)
		if err := encodeSalesReportDocument(compressor, document); err != nil {
			return fmt.Errorf("encode sales report cache: %w", err)
		}
		if err := compressor.Close(); err != nil {
			return fmt.Errorf("compress sales report cache: %w", err)
		}
		return nil
	})
}

// encodeSalesReportDocument streams the cache document into writer so packed
// article rows are compressed straight to disk instead of passing through an
// in-memory JSON document and compressed buffer first.
func encodeSalesReportDocument(writer io.Writer, document salesReportDocument) error {
	header, err := json.Marshal(struct {
		Version   int                 `json:"version"`
		SavedAt   time.Time           `json:"savedAt"`
		ProfileID string              `json:"profileId,omitempty"`
		Result    SalesAnalysisResult `json:"result"`
	}{
		Version:   document.Version,
		SavedAt:   document.SavedAt,
		ProfileID: document.ProfileID,
		Result:    document.Result,
	})
	if err != nil {
		return err
	}
	if len(header) == 0 || header[len(header)-1] != '}' {
		return errors.New("sales report header did not encode as an object")
	}
	if _, err := writer.Write(header[:len(header)-1]); err != nil {
		return err
	}
	if document.Packed == nil {
		_, err = io.WriteString(writer, `,"packed":null}`+"\n")
		return err
	}
	if _, err := io.WriteString(writer, `,"packed":{`); err != nil {
		return err
	}
	keys := make([]string, 0, len(document.Packed))
	for key := range document.Packed {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for index, key := range keys {
		if index > 0 {
			if _, err := writer.Write([]byte{','}); err != nil {
				return err
			}
		}
		encodedKey, err := json.Marshal(key)
		if err != nil {
			return err
		}
		if _, err := writer.Write(encodedKey); err != nil {
			return err
		}
		if _, err := writer.Write([]byte{':'}); err != nil {
			return err
		}
		if err := document.Packed[key].WriteJSON(writer); err != nil {
			return err
		}
	}
	_, err = io.WriteString(writer, "}}\n")
	return err
}

// loadSalesReport returns ok=false when no usable cache exists. Corrupt or
// outdated files are removed so a broken cache never blocks the next launch.
func (s *reportCacheStore) loadSalesReport() (salesReportDocument, bool, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	path := s.salesReportPath()
	file, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return salesReportDocument{}, false, nil
		}
		return salesReportDocument{}, false, fmt.Errorf("open sales report cache: %w", err)
	}
	document, err := decodeSalesReport(file)
	// Close before Remove: Windows refuses to delete a file that still has an
	// open handle, so an unusable cache would otherwise survive the next launch.
	closeErr := file.Close()
	if err != nil {
		_ = os.Remove(path)
		return salesReportDocument{}, false, nil
	}
	if closeErr != nil {
		return salesReportDocument{}, false, fmt.Errorf("close sales report cache: %w", closeErr)
	}
	return document, true, nil
}

func decodeSalesReport(reader io.Reader) (salesReportDocument, error) {
	decompressor, err := gzip.NewReader(reader)
	if err != nil {
		return salesReportDocument{}, err
	}
	defer func() { _ = decompressor.Close() }()
	limited := &io.LimitedReader{R: decompressor, N: maximumSalesReportBytes + 1}
	var document salesReportDocument
	if err := json.NewDecoder(limited).Decode(&document); err != nil {
		return salesReportDocument{}, err
	}
	if limited.N <= 0 {
		return salesReportDocument{}, errors.New("sales report cache exceeds the size limit")
	}
	if document.Version != salesReportCacheVersion {
		return salesReportDocument{}, fmt.Errorf("unsupported sales report cache version %d", document.Version)
	}
	if strings.TrimSpace(document.Result.OperationID) == "" || document.Result.Pending {
		return salesReportDocument{}, errors.New("sales report cache is incomplete")
	}
	if document.Packed == nil {
		document.Packed = make(map[string]SalesAnalysisPackedItems)
	}
	return document, nil
}

func (s *reportCacheStore) clearSalesReport() error {
	return <-s.enqueueClearSalesReport()
}

func (s *reportCacheStore) removeSalesReport() error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if err := os.Remove(s.salesReportPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove sales report cache: %w", err)
	}
	return nil
}

func (s *reportCacheStore) saveWorkbookSession(inputPath, sheetName string) error {
	document := workbookSessionDocument{
		Version: workbookSessionVersion, SavedAt: time.Now(),
		InputPath: strings.TrimSpace(inputPath), SheetName: strings.TrimSpace(sheetName),
	}
	data, err := json.MarshalIndent(document, "", "  ")
	if err != nil {
		return fmt.Errorf("encode workbook session: %w", err)
	}
	data = append(data, '\n')
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return writeReplaceFile(s.workbookSessionPath(), data, ".workbook-session-*.tmp", "workbook session")
}

func (s *reportCacheStore) loadWorkbookSession() (workbookSessionDocument, bool, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	path := s.workbookSessionPath()
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return workbookSessionDocument{}, false, nil
		}
		return workbookSessionDocument{}, false, fmt.Errorf("read workbook session: %w", err)
	}
	var document workbookSessionDocument
	if len(data) > maximumWorkbookSessionBytes || json.Unmarshal(data, &document) != nil ||
		document.Version != workbookSessionVersion || strings.TrimSpace(document.InputPath) == "" {
		_ = os.Remove(path)
		return workbookSessionDocument{}, false, nil
	}
	return document, true, nil
}

func (s *reportCacheStore) clearWorkbookSession() error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if err := os.Remove(s.workbookSessionPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove workbook session: %w", err)
	}
	return nil
}

// waitIdle blocks until background writes finish or the timeout elapses.
func (s *reportCacheStore) waitIdle(timeout time.Duration) {
	s.stateMu.Lock()
	if s.inflight == 0 {
		s.stateMu.Unlock()
		return
	}
	idle := s.idle
	s.stateMu.Unlock()
	select {
	case <-idle:
	case <-time.After(timeout):
	}
}
