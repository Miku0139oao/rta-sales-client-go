package desktop

import (
	"context"
	"errors"
	"strings"

	"github.com/Miku0139oao/rta-sales-client-go/securestore"
)

// FileDialogFilter restricts files shown by a native file dialog.
type FileDialogFilter struct {
	DisplayName string
	Pattern     string
}

// FileDialogOptions describes a file or directory dialog request.
type FileDialogOptions struct {
	Title            string
	DefaultDirectory string
	DefaultFilename  string
	Filters          []FileDialogFilter
}

// DialogHandler adapts OS file dialogs for non-Wails hosts (such as MyGo native UI).
type DialogHandler interface {
	OpenFile(ctx context.Context, options FileDialogOptions) (string, error)
	OpenDirectory(ctx context.Context, options FileDialogOptions) (string, error)
	SaveFile(ctx context.Context, options FileDialogOptions) (string, error)
}

// HeadlessOptions configures NewHeadlessApp.
type HeadlessOptions struct {
	// Root overrides the default OS application data directory when non-empty.
	Root string
	// Dialogs handles file/directory pickers. Nil disables interactive dialogs.
	Dialogs DialogHandler
	// OnEvent receives backend progress and status events (such as rta:progress).
	OnEvent func(name string, payload any)
	// RuntimeLabel describes the host runtime returned by CheckRuntime.
	RuntimeLabel string
	// RuntimeVersion describes the host runtime version returned by CheckRuntime.
	RuntimeVersion string
	// EnableUpdates enables portable auto-update checks on supported builds.
	EnableUpdates bool
	// RelayURL optionally routes all RTA requests through the given Relay Server.
	RelayURL string
}

// NewHeadlessApp creates a desktop App wired to the OS credential store,
// cookie store, repositories, and xlsxfill engine without depending on Wails.
func NewHeadlessApp(opts HeadlessOptions) (*App, error) {
	native, err := securestore.NewNative(opts.Root)
	if err != nil {
		return nil, err
	}
	profiles, err := NewFileProfileRepository(native.Root)
	if err != nil {
		return nil, err
	}
	mancodes, err := NewFileManCodeRepository(native.Root)
	if err != nil {
		return nil, err
	}
	reportCache, err := newReportCacheStore(native.Root)
	if err != nil {
		return nil, err
	}
	var dialogs dialogService = noopDialogService{}
	if opts.Dialogs != nil {
		dialogs = dialogHandlerAdapter{handler: opts.Dialogs}
	}
	var events eventSink = noopEventSink{}
	if opts.OnEvent != nil {
		events = funcEventSink{fn: opts.OnEvent}
	}
	label := strings.TrimSpace(opts.RuntimeLabel)
	if label == "" {
		label = "headless"
	}
	relayPool := newRelayClientPool()
	if strings.TrimSpace(opts.RelayURL) != "" {
		clean, err := ValidateRelayURL(opts.RelayURL)
		if err != nil {
			return nil, err
		}
		relayPool.SetBaseURL(clean)
	}
	app, err := newApp(appDependencies{
		profiles:    profiles,
		mancodes:    mancodes,
		credentials: native.Credentials,
		cookies:     nativeCookieStore{native: native},
		clients:     rtaClientFactory{relay: relayPool},
		engine:      newXLSXEngine(),
		dialogs:     dialogs,
		events:      events,
		runtime: staticRuntimeChecker{
			status: RuntimeStatus{
				Available: true,
				Version:   strings.TrimSpace(opts.RuntimeVersion),
				Message:   label,
			},
		},
		reportCache: reportCache,
		relayPool:   relayPool,
	})
	if err != nil {
		return nil, err
	}
	if opts.EnableUpdates {
		enableNativeUpdates(app)
	}
	return app, nil
}

// DataRoot returns the on-disk application data directory used by a,
// or "" if no report cache / root is configured. It is a package function
// rather than a method on App so Wails does not bind it as a frontend endpoint.
func DataRoot(a *App) string {
	if a == nil || a.reportCache == nil {
		return ""
	}
	return a.reportCache.root
}

// SaveWorkbookToPath validates and exports an analyzed workbook copy without
// opening a native dialog or overwriting the source file.
func (a *App) SaveWorkbookToPath(operationID, outputPath string) (string, error) {
	releaseAdmission, admissionErr := a.admitWork()
	if admissionErr != nil {
		return "", admissionErr
	}
	defer releaseAdmission()
	outputPath = strings.TrimSpace(outputPath)
	if outputPath == "" {
		return "", errors.New("output path is required")
	}
	a.operationMu.Lock()
	active := a.active
	if active == nil || active.id != operationID || active.plan == nil {
		a.operationMu.Unlock()
		return "", errors.New("analysis session is not available")
	}
	if active.running {
		a.operationMu.Unlock()
		return "", errors.New("analysis is still running")
	}
	sourcePath := active.inputPath
	a.operationMu.Unlock()
	if err := validateOutputPath(sourcePath, outputPath); err != nil {
		return "", err
	}
	return outputPath, nil
}

// WriteSalesAnalysisWorkbookToPath renders a workbook from the supplied table
// snapshot and writes it to directory/filename without overwriting existing files.
func (a *App) WriteSalesAnalysisWorkbookToPath(directory string, request AnalysisWorkbookRequest) (string, error) {
	releaseAdmission, admissionErr := a.admitWork()
	if admissionErr != nil {
		return "", admissionErr
	}
	defer releaseAdmission()
	dir, err := validPDFDirectory(directory)
	if err != nil {
		return "", err
	}
	name, err := validWorkbookExportFilename(request.Filename)
	if err != nil {
		return "", err
	}
	data, err := buildAnalysisWorkbook(request)
	if err != nil {
		return "", err
	}
	return writeUniquePDF(dir, name, data)
}

func validWorkbookExportFilename(value string) (string, error) {
	name := strings.TrimSpace(value)
	if name == "" || len(name) > 180 || strings.ContainsAny(name, `/\:*?"<>|`) || !hasXLSXExt(name) {
		return "", errors.New("invalid workbook filename")
	}
	return name, nil
}

func hasXLSXExt(name string) bool {
	return len(name) > 5 && strings.EqualFold(name[len(name)-5:], ".xlsx")
}

// ExportSalesAnalysisTextToPath validates and writes a Markdown or JSON report
// file without opening a native dialog or overwriting an existing file.
func (a *App) ExportSalesAnalysisTextToPath(directory, filename string, data []byte) (string, error) {
	releaseAdmission, admissionErr := a.admitWork()
	if admissionErr != nil {
		return "", admissionErr
	}
	defer releaseAdmission()
	dir, err := validPDFDirectory(directory)
	if err != nil {
		return "", err
	}
	name, err := validTextExportFilename(filename)
	if err != nil {
		return "", err
	}
	if len(data) == 0 || len(data) > maxSalesAnalysisTextBytes {
		return "", errors.New("generated analysis export is empty or too large")
	}
	return writeUniquePDF(dir, name, data)
}

var errHeadlessDialogsUnavailable = errors.New("interactive file dialogs are unavailable in headless mode")

type noopDialogService struct{}

func (noopDialogService) OpenFile(context.Context, fileDialogOptions) (string, error) {
	return "", errHeadlessDialogsUnavailable
}

func (noopDialogService) OpenDirectory(context.Context, fileDialogOptions) (string, error) {
	return "", errHeadlessDialogsUnavailable
}

func (noopDialogService) SaveFile(context.Context, fileDialogOptions) (string, error) {
	return "", errHeadlessDialogsUnavailable
}

type dialogHandlerAdapter struct {
	handler DialogHandler
}

func (d dialogHandlerAdapter) OpenFile(ctx context.Context, opts fileDialogOptions) (string, error) {
	return d.handler.OpenFile(ctx, toExportedDialogOptions(opts))
}

func (d dialogHandlerAdapter) OpenDirectory(ctx context.Context, opts fileDialogOptions) (string, error) {
	return d.handler.OpenDirectory(ctx, toExportedDialogOptions(opts))
}

func (d dialogHandlerAdapter) SaveFile(ctx context.Context, opts fileDialogOptions) (string, error) {
	return d.handler.SaveFile(ctx, toExportedDialogOptions(opts))
}

func toExportedDialogOptions(opts fileDialogOptions) FileDialogOptions {
	filters := make([]FileDialogFilter, len(opts.Filters))
	for i, f := range opts.Filters {
		filters[i] = FileDialogFilter{DisplayName: f.DisplayName, Pattern: f.Pattern}
	}
	return FileDialogOptions{
		Title:            opts.Title,
		DefaultDirectory: opts.DefaultDirectory,
		DefaultFilename:  opts.DefaultFilename,
		Filters:          filters,
	}
}

type noopEventSink struct{}

func (noopEventSink) Emit(context.Context, string, any) {}

type funcEventSink struct {
	fn func(name string, payload any)
}

func (s funcEventSink) Emit(_ context.Context, name string, payload any) {
	s.fn(name, payload)
}

type staticRuntimeChecker struct {
	status RuntimeStatus
}

func (c staticRuntimeChecker) Check() RuntimeStatus {
	return c.status
}
