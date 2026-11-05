// Package browserapp is the in-memory application hosted inside the browser's
// Go WebAssembly worker. It deliberately has no desktop or filesystem imports.
package browserapp

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	core "github.com/Miku0139oao/rta-sales-client-go/internal/analysiscore"
	"github.com/Miku0139oao/rta-sales-client-go/rtasales"
	"github.com/Miku0139oao/rta-sales-client-go/xlsxfill"
)

type Secret struct {
	Account  string `json:"account"`
	Password string `json:"password"`
}
type Config struct {
	Profiles []core.Profile    `json:"profiles"`
	Secrets  map[string]Secret `json:"secrets"`
}
type Client interface {
	Stores(context.Context) ([]rtasales.Store, error)
	Sales(context.Context, rtasales.SalesQuery) (*rtasales.SalesResult, error)
}
type ClientFactory func(profileID string, secret Secret) (Client, error)

var errNoCredentials = errors.New("credentials are required")

// maximumBrowserFiles bounds the worker-side file map. It matches the number of
// files one workbook flow needs (source, mapping, two reruns) with headroom.
const maximumBrowserFiles = 4

type Event func(name string, payload any)
type operation struct {
	id         string
	ctx        context.Context
	cancel     context.CancelFunc
	done       chan struct{}
	cancelling bool
}
type App struct {
	mu           sync.Mutex
	profiles     []core.Profile
	secrets      map[string]Secret
	clients      map[string]Client
	lanes        map[string][]Client
	factory      ClientFactory
	emit         Event
	active       *operation
	result       *core.SalesAnalysisResult
	packed       map[string]core.SalesAnalysisPackedItems
	lastRequest  core.SalesAnalysisRequest
	lastOutcomes [][]core.Outcome
	plan         xlsxfill.Plan
	planID       string
	planInput    string
	files        map[string][]byte
	fileNames    map[string]string
	fileOrder    []string
}

func New(factory ClientFactory, event Event) *App {
	if event == nil {
		event = func(string, any) {}
	}
	return &App{factory: factory, emit: event, clients: map[string]Client{}, lanes: map[string][]Client{}, secrets: map[string]Secret{}, files: map[string][]byte{}, fileNames: map[string]string{}, fileOrder: nil}
}

// relayLaneFor derives a stable relay lane from a profile ID. The lane must be
// URL-safe and bounded, and reusing it means a rebuilt client reuses the same
// server-side lane instead of consuming a new one.
func relayLaneFor(profileID string) string {
	var builder strings.Builder
	builder.WriteString("p-")
	for _, character := range profileID {
		if character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z' || character >= '0' && character <= '9' || character == '-' || character == '_' {
			builder.WriteRune(character)
		} else {
			builder.WriteByte('-')
		}
	}
	lane := builder.String()
	if len(lane) > 96 {
		lane = lane[:96]
	}
	if len(lane) < 3 {
		return "p-rta"
	}
	return lane
}

func NewRelay(baseURL string, event Event) *App {
	return New(func(profileID string, secret Secret) (Client, error) {
		// One stable lane per profile: rebuilding a client must reuse the same
		// relay lane, otherwise every credential change leaves the server
		// holding another lane until the 160-lane cap bricks the session.
		transport, err := rtasales.NewRelayTransport(baseURL, relayLaneFor(profileID), nil)
		if err != nil {
			return nil, err
		}
		return rtasales.NewClient(rtasales.Config{Account: secret.Account, Password: secret.Password, HTTPClient: &http.Client{Transport: transport, Timeout: 60 * time.Second}, CaptchaSolvers: []rtasales.CaptchaSolver{rtasales.NewEmbeddedOCRSolver(rtasales.EmbeddedOCRConfig{})}})
	}, event)
}
func newID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	b[6] = (b[6] & 15) | 64
	b[8] = (b[8] & 63) | 128
	h := hex.EncodeToString(b[:])
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

func (a *App) Configure(config Config) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.active != nil {
		return errors.New("another account or workbook operation is already running")
	}
	for id, old := range a.secrets {
		if next, ok := config.Secrets[id]; !ok || next != old {
			delete(a.clients, id)
			delete(a.lanes, id)
		}
	}
	a.profiles = append([]core.Profile(nil), config.Profiles...)
	a.secrets = make(map[string]Secret, len(config.Secrets))
	for id, s := range config.Secrets {
		a.secrets[id] = s
	}
	sort.SliceStable(a.profiles, func(i, j int) bool { return a.profiles[i].Priority < a.profiles[j].Priority })
	return nil
}
func (a *App) begin(id string) (*operation, error) {
	deadline := time.NewTimer(15 * time.Second)
	defer deadline.Stop()
	for {
		a.mu.Lock()
		if a.active == nil {
			ctx, cancel := context.WithCancel(context.Background())
			op := &operation{id: id, ctx: ctx, cancel: cancel, done: make(chan struct{})}
			a.active = op
			a.mu.Unlock()
			return op, nil
		}
		previous := a.active
		if !previous.cancelling {
			a.mu.Unlock()
			return nil, errors.New("another account or workbook operation is already running")
		}
		a.mu.Unlock()
		select {
		case <-previous.done:
		case <-deadline.C:
			return nil, errors.New("cancelled operation is still stopping")
		}
	}
}
func (a *App) finish(op *operation) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.active == op {
		op.cancel()
		a.active = nil
		close(op.done)
	}
}
func (a *App) Cancel(id string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.active != nil && (id == "" || id == a.active.id) {
		a.active.cancelling = true
		a.active.cancel()
	}
}
func (a *App) client(profile core.Profile) (Client, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if c := a.clients[profile.ID]; c != nil {
		return c, nil
	}
	s, ok := a.secrets[profile.ID]
	if !ok || s.Account == "" || s.Password == "" {
		return nil, errNoCredentials
	}
	c, err := a.factory(profile.ID, s)
	if err == nil {
		a.clients[profile.ID] = c
	}
	return c, err
}

type route struct {
	store   rtasales.Store
	profile core.Profile
	client  Client
	// query may wrap client with store simulation; client stays the raw
	// transport used for store discovery and per-account lanes.
	query core.StoreClient
}

// routes resolves the authorized stores for a profile selection. A specific
// profile must have credentials; selecting "all" skips unconfigured profiles
// instead of failing the whole run, matching the desktop app.
func (a *App) routes(ctx context.Context, profileID string, simulateStoreCount int) ([]route, error) {
	a.mu.Lock()
	profiles := append([]core.Profile(nil), a.profiles...)
	a.mu.Unlock()
	var out []route
	seen := map[string]bool{}
	for _, p := range profiles {
		if profileID != "" {
			if p.ID != profileID {
				continue
			}
			// Desktop rejects a disabled profile outright; matching that here
			// keeps the browser from silently running with one.
			if !p.Enabled {
				return nil, errors.New("profile must be enabled before running sales analysis")
			}
		} else if !p.Enabled {
			continue
		}
		c, err := a.client(p)
		if err != nil {
			if profileID == "" && errors.Is(err, errNoCredentials) {
				continue
			}
			return nil, err
		}
		client := core.MaybeSimulate(c, simulateStoreCount)
		stores, err := client.Stores(ctx)
		if err != nil {
			return nil, err
		}
		for _, s := range stores {
			if !seen[s.BusinessID] {
				seen[s.BusinessID] = true
				out = append(out, route{store: s, profile: p, client: c, query: client})
			}
		}
	}
	if len(out) == 0 {
		return nil, errors.New("no enabled credentialed profiles or authorized stores")
	}
	return out, nil
}
func (a *App) Stores(profileID string) ([]core.SalesAnalysisStore, error) {
	return a.StoresWithSimulation(profileID, 0)
}

// StoresWithSimulation mirrors the desktop selector, where a simulated store
// count expands the route list. Without it the browser UI can never show the
// cloned sim stores its own analysis path is written to handle.
func (a *App) StoresWithSimulation(profileID string, simulateStoreCount int) ([]core.SalesAnalysisStore, error) {
	op, err := a.begin(newID())
	if err != nil {
		return nil, err
	}
	defer a.finish(op)
	routes, err := a.routes(op.ctx, profileID, simulateStoreCount)
	if err != nil {
		return nil, err
	}
	out := make([]core.SalesAnalysisStore, 0, len(routes))
	for _, r := range routes {
		out = append(out, core.SalesAnalysisStore{BusinessID: r.store.BusinessID, Label: r.store.Label, ProfileID: r.profile.ID, Profile: r.profile.DisplayName})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].BusinessID < out[j].BusinessID })
	return out, nil
}
func (a *App) TestProfile(id string) (core.ProfileTestResult, error) {
	stores, err := a.Stores(id)
	if err != nil {
		return core.ProfileTestResult{}, err
	}
	return core.ProfileTestResult{ProfileID: id, OK: true, Success: true, StoreCount: len(stores)}, nil
}

// Run publishes the current Article view first. Remaining comparison/trend jobs
// continue on the same owned context, and publish exactly one final update.
func (a *App) Run(request core.SalesAnalysisRequest, retry bool) (core.SalesAnalysisResult, error) {
	periods, err := core.NormalizePeriods(request)
	if err != nil {
		return core.SalesAnalysisResult{}, err
	}
	if request.Concurrency == 0 {
		request.Concurrency = xlsxfill.DefaultConcurrency
	}
	if request.Concurrency < 1 || request.Concurrency > xlsxfill.MaximumConcurrency {
		return core.SalesAnalysisResult{}, errors.New("analysis concurrency is out of range")
	}
	if len(request.StoreIDs) == 0 || len(request.StoreIDs) > 2000 {
		return core.SalesAnalysisResult{}, errors.New("at least one storeId is required (maximum 2000)")
	}
	id := newID()
	var previous [][]core.Outcome
	if retry {
		a.mu.Lock()
		if a.result != nil {
			id = a.result.OperationID
		}
		previous = a.lastOutcomes
		a.mu.Unlock()
	}
	op, err := a.begin(id)
	if err != nil {
		return core.SalesAnalysisResult{}, err
	}
	owned := false
	defer func() {
		if !owned {
			a.finish(op)
		}
	}()
	routes, err := a.routes(op.ctx, request.ProfileID, request.SimulateStoreCount)
	if err != nil {
		return core.SalesAnalysisResult{}, err
	}
	byID := map[string]route{}
	for _, r := range routes {
		byID[r.store.BusinessID] = r
	}
	selected := make([]route, 0, len(request.StoreIDs))
	seen := map[string]bool{}
	for _, id := range request.StoreIDs {
		if seen[id] {
			continue
		}
		r, ok := byID[id]
		if !ok {
			return core.SalesAnalysisResult{}, fmt.Errorf("store %q is not authorized", id)
		}
		selected = append(selected, r)
		seen[id] = true
	}
	// Each store uses its own cookie lane, bounded by the configured concurrency.
	// A Client serializes its lane's HTTP and controls retries itself.
	a.mu.Lock()
	lanes := a.lanes
	a.mu.Unlock()
	for i := range selected {
		r := &selected[i]
		if _, _, simulated := core.ResolveSimulatedStore(r.store.BusinessID); simulated {
			// Simulated stores reuse their source client; giving each clone its
			// own session would multiply RTA logins instead of measuring load.
			r.query = core.MaybeSimulate(r.client, request.SimulateStoreCount)
			continue
		}
		pool := lanes[r.profile.ID]
		if len(pool) < request.Concurrency {
			a.mu.Lock()
			secret := a.secrets[r.profile.ID]
			a.mu.Unlock()
			c, e := a.factory(r.profile.ID, secret)
			if e != nil {
				return core.SalesAnalysisResult{}, e
			}
			pool = append(pool, c)
			lanes[r.profile.ID] = pool
		}
		r.client = pool[i%len(pool)]
		// Simulated clones keep the shared query wrapper so their IDs still
		// resolve to the authorized store before hitting RTA.
		r.query = core.MaybeSimulate(r.client, request.SimulateStoreCount)
	}
	values := make([][]core.Outcome, len(periods))
	for i, p := range periods {
		n := len(selected)
		if p.IncludeTrend {
			n++
		}
		values[i] = make([]core.Outcome, n)
		if retry && i < len(previous) {
			copy(values[i], previous[i])
		}
	}
	primary := 0
	for i, p := range periods {
		if p.Key == "current" {
			primary = i
			break
		}
	}
	started := time.Now()
	var completed atomic.Int64
	total := 0
	for _, v := range values {
		total += len(v)
	}
	stores := make([]rtasales.Store, len(selected))
	for i, r := range selected {
		stores[i] = r.store
	}
	build := func(indexes []int, pending bool) core.SalesAnalysisResult {
		result := core.SalesAnalysisResult{OperationID: id, SelectedStores: len(selected), Pending: pending, Complete: !pending, Periods: []core.SalesAnalysisPeriodResult{}, Issues: []core.SalesAnalysisIssue{}}
		packed := map[string]core.SalesAnalysisPackedItems{}
		for _, i := range indexes {
			p, batch := core.BuildPeriod(periods[i], stores, values[i])
			result.Periods = append(result.Periods, p)
			result.Issues = append(result.Issues, p.Issues...)
			packed[p.Key] = batch
		}
		first := result.Periods[0]
		result.From = first.From
		result.To = first.To
		result.Stores = first.Stores
		result.Totals = first.Totals
		result.SuccessfulStores = first.SuccessfulStores
		result.Complete = result.Complete && len(result.Issues) == 0
		result.QueryDurationMS = time.Since(started).Milliseconds()
		if !pending {
			result.Weeks = core.BuildWeeks(periods, values, primary, len(selected))
		}
		result = core.Slim(result)
		a.mu.Lock()
		if a.active == op && op.ctx.Err() == nil {
			a.result = &result
			a.packed = packed
			a.lastRequest = request
			a.lastOutcomes = values
		}
		a.mu.Unlock()
		return result
	}
	queryArticles := func(pi int) {
		var wg sync.WaitGroup
		sem := make(chan struct{}, request.Concurrency)
		for si, r := range selected {
			if retry && values[pi][si].Result != nil && values[pi][si].Err == nil {
				completed.Add(1)
				continue
			}
			wg.Add(1)
			go func(si int, r route) {
				defer wg.Done()
				select {
				case sem <- struct{}{}:
				case <-op.ctx.Done():
					values[pi][si].Err = op.ctx.Err()
					return
				}
				defer func() { <-sem }()
				res, e := r.query.Sales(op.ctx, rtasales.SalesQuery{BusinessStoreID: r.store.BusinessID, StartDate: periods[pi].From, EndDate: periods[pi].To, SkipTrend: true, Compact: true})
				values[pi][si] = core.Outcome{Result: res, Err: e}
				count := int(completed.Add(1))
				status := "success"
				if e != nil {
					status = "failed"
				}
				a.emit("rta:sales-analysis-progress", core.SalesAnalysisProgress{OperationID: id, Current: count, Total: total, StoreID: r.store.BusinessID, StoreLabel: r.store.Label, PeriodKey: periods[pi].Key, PeriodLabel: periods[pi].Label, Status: status})
			}(si, r)
		}
		wg.Wait()
	}
	queryArticles(primary)
	if op.ctx.Err() != nil {
		return core.SalesAnalysisResult{}, op.ctx.Err()
	}
	pending := len(periods) > 1 || periods[primary].IncludeTrend
	initial := build([]int{primary}, pending)
	if !pending {
		return initial, nil
	}
	owned = true
	go func() {
		defer a.finish(op)
		for pi, p := range periods {
			if pi != primary {
				queryArticles(pi)
			}
			if op.ctx.Err() != nil {
				return
			}
			if p.IncludeTrend {
				at := len(selected)
				if !retry || values[pi][at].Result == nil || values[pi][at].Err != nil {
					var results []*rtasales.SalesResult
					var trendErr error
					// Subset totals must never include stores outside the selection.
					for _, r := range selected {
						res, e := r.query.Sales(op.ctx, rtasales.SalesQuery{BusinessStoreID: r.store.BusinessID, StartDate: p.From, EndDate: p.To, SkipArticle: true})
						if e != nil {
							trendErr = e
							break
						}
						results = append(results, res)
					}
					values[pi][at] = core.Outcome{Result: core.MergeTrends(results), Err: trendErr}
				}
				count := int(completed.Add(1))
				a.emit("rta:sales-analysis-progress", core.SalesAnalysisProgress{OperationID: id, Current: count, Total: total, PeriodKey: p.Key, Status: "success"})
			}
		}
		if op.ctx.Err() != nil {
			return
		}
		indexes := []int{primary}
		for i := range periods {
			if i != primary {
				indexes = append(indexes, i)
			}
		}
		result := build(indexes, false)
		a.emit("rta:sales-analysis-update", result)
	}()
	return initial, nil
}
func (a *App) Retry() (core.SalesAnalysisResult, error) {
	a.mu.Lock()
	request := a.lastRequest
	a.mu.Unlock()
	return a.Run(request, true)
}
func (a *App) Items(request core.SalesAnalysisItemsRequest) (core.SalesAnalysisPackedItems, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.result == nil || a.result.OperationID != request.OperationID {
		return core.SalesAnalysisPackedItems{}, errors.New("sales analysis result is no longer available")
	}
	batch, ok := a.packed[request.PeriodKey]
	if !ok {
		return core.SalesAnalysisPackedItems{}, errors.New("report details are not ready")
	}
	if request.StoreID != "" {
		var stores []core.SalesAnalysisStoreSummary
		for _, p := range a.result.Periods {
			if p.Key == request.PeriodKey {
				stores = p.Stores
			}
		}
		batch = core.FilterItems(batch, stores, request.StoreID)
	}
	return batch, nil
}
func (a *App) ClearReport() {
	a.Cancel("")
	a.mu.Lock()
	a.result = nil
	a.packed = nil
	a.lastOutcomes = nil
	a.mu.Unlock()
}

func (a *App) PutFile(id, name string, data []byte) error {
	if id == "" || len(data) == 0 || len(data) > 32<<20 {
		return errors.New("file exceeds browser limit")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.active != nil {
		return errors.New("operation is running")
	}
	if len(a.files) >= maximumBrowserFiles {
		// Evict only the oldest entry this call can spare. Clearing the whole
		// map discarded a workbook and mapping file the user was still editing
		// and surfaced as "source file is no longer available".
		a.evictOldestFileLocked(id)
		if len(a.files) >= maximumBrowserFiles {
			return errors.New("too many files are open; remove one before importing another")
		}
	}
	a.files[id] = bytes.Clone(data)
	a.fileNames[id] = name
	a.fileOrder = append(a.fileOrder, id)
	return nil
}

// evictOldestFileLocked drops the least recently imported file that is not
// `keep`. Callers hold a.mu.
func (a *App) evictOldestFileLocked(keep string) {
	for index, id := range a.fileOrder {
		if id == keep {
			continue
		}
		delete(a.files, id)
		delete(a.fileNames, id)
		a.fileOrder = append(a.fileOrder[:index], a.fileOrder[index+1:]...)
		return
	}
}
func (a *App) file(id string) ([]byte, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	data, ok := a.files[id]
	if !ok {
		return nil, errors.New("source file is no longer available; select it again")
	}
	return data, nil
}
func optionalRange(from, to, date string) (time.Time, time.Time, error) {
	if from == "" {
		from = date
	}
	if to == "" {
		to = from
	}
	if from == "" {
		return time.Time{}, time.Time{}, nil
	}
	f, e := time.Parse("2006-01-02", from)
	if e != nil {
		return f, time.Time{}, e
	}
	t, e := time.Parse("2006-01-02", to)
	if e == nil && t.Before(f) {
		e = errors.New("to must not precede from")
	}
	return f, t, e
}
func (a *App) Scan(request core.ScanWorkbookRequest) (core.WorkbookScan, error) {
	data, err := a.file(request.InputPath)
	if err != nil {
		return core.WorkbookScan{}, err
	}
	from, to, err := optionalRange(request.From, request.To, request.Date)
	if err != nil {
		return core.WorkbookScan{}, err
	}
	sheet := request.SheetName
	if sheet == "" {
		sheet = request.Sheet
	}
	op, err := a.begin(newID())
	if err != nil {
		return core.WorkbookScan{}, err
	}
	defer a.finish(op)
	scan, err := xlsxfill.ScanReader(op.ctx, bytes.NewReader(data), sheet, from, to, xlsxfill.WebWorkbookLimits())
	if err != nil {
		return core.WorkbookScan{}, err
	}
	out := core.WorkbookScan{InputPath: request.InputPath, FileName: a.fileNames[request.InputPath], SheetName: scan.Sheet, DateMin: scan.DateMin, DateMax: scan.DateMax, Rows: scan.RowCount, Stores: scan.StoreCount, Jobs: scan.JobCount, RowCount: scan.RowCount, StoreCount: scan.StoreCount, JobCount: scan.JobCount, Dates: core.InclusiveDates(scan.DateMin, scan.DateMax)}
	for _, name := range scan.Sheets {
		s := core.SheetSummary{Name: name}
		if name == scan.Sheet {
			s.DateMin = scan.DateMin
			s.DateMax = scan.DateMax
			s.Rows = scan.RowCount
		}
		out.Sheets = append(out.Sheets, s)
	}
	for _, issue := range scan.Issues {
		out.Warnings = append(out.Warnings, issue.Code)
	}
	a.mu.Lock()
	for _, p := range a.profiles {
		if p.Enabled {
			out.Accounts++
		}
	}
	a.mu.Unlock()
	out.AvailableProfiles = out.Accounts
	return out, nil
}
func (a *App) Analyze(request core.AnalyzeRequest) (core.AnalysisResult, error) {
	data, err := a.file(request.InputPath)
	if err != nil {
		return core.AnalysisResult{}, err
	}
	from, to, err := optionalRange(request.From, request.To, request.Date)
	if err != nil {
		return core.AnalysisResult{}, err
	}
	if from.IsZero() {
		return core.AnalysisResult{}, errors.New("from is required")
	}
	op, err := a.begin(newID())
	if err != nil {
		return core.AnalysisResult{}, err
	}
	defer a.finish(op)
	routes, err := a.routes(op.ctx, request.ProfileID, 0)
	if err != nil {
		return core.AnalysisResult{}, err
	}
	providerRoutes := map[string]xlsxfill.ProviderRoute{}
	ids := make([]string, 0, len(routes))
	for _, r := range routes {
		providerRoutes[r.store.BusinessID] = xlsxfill.ProviderRoute{Provider: r.client, Profile: r.profile.DisplayName}
		ids = append(ids, r.store.BusinessID)
	}
	provider, err := xlsxfill.NewProfiledProviderRouter(providerRoutes)
	if err != nil {
		return core.AnalysisResult{}, err
	}
	var mapper xlsxfill.StoreMapper = xlsxfill.IdentityStoreMap{}
	if request.UseLocalMapping && request.MappingPath != "" {
		mapping, err := a.file(request.MappingPath)
		if err != nil {
			return core.AnalysisResult{}, err
		}
		format := "json"
		if strings.HasSuffix(strings.ToLower(a.fileNames[request.MappingPath]), ".csv") {
			format = "csv"
		}
		mapper, err = xlsxfill.LoadStoreMapReader(bytes.NewReader(mapping), format)
		if err != nil {
			return core.AnalysisResult{}, err
		}
	}
	sheet := request.SheetName
	if sheet == "" {
		sheet = request.Sheet
	}
	maxJobs := request.MaxJobs
	if maxJobs == 0 {
		maxJobs = request.MaxQueries
	}
	plan, err := xlsxfill.AnalyzeReader(op.ctx, provider, bytes.NewReader(data), xlsxfill.BatchRequest{InputPath: request.InputPath, SheetName: sheet, From: from, To: to, Mapper: mapper, AllowedBusinessStoreIDs: ids, Overwrite: request.Overwrite, MaxJobs: maxJobs, Concurrency: request.AccountConcurrency, Progress: func(event xlsxfill.ProgressEvent) {
		a.emit("rta:progress", core.ProgressEvent{OperationID: op.id, Stage: "query", Current: event.CompletedJobs, Total: event.TotalJobs, Date: event.Date, StoreID: event.StoreID, Profile: event.Profile, Attempt: event.Attempt, Status: event.Status})
	}}, xlsxfill.WebWorkbookLimits())
	if err != nil && !errors.Is(err, context.Canceled) {
		return core.AnalysisResult{}, err
	}
	a.mu.Lock()
	a.plan = plan
	a.planID = op.id
	a.planInput = request.InputPath
	a.mu.Unlock()
	return core.WorkbookPreview(plan, op.id), nil
}
func (a *App) RetryWorkbook(id string) (core.AnalysisResult, error) {
	a.mu.Lock()
	plan := a.plan
	valid := id == a.planID
	a.mu.Unlock()
	if !valid {
		return core.AnalysisResult{}, errors.New("workbook operation is no longer available")
	}
	op, err := a.begin(id)
	if err != nil {
		return core.AnalysisResult{}, err
	}
	defer a.finish(op)
	updated, err := xlsxfill.RetryFailed(op.ctx, plan)
	if err != nil && !errors.Is(err, context.Canceled) {
		return core.AnalysisResult{}, err
	}
	a.mu.Lock()
	a.plan = updated
	a.mu.Unlock()
	return core.WorkbookPreview(updated, id), nil
}
func (a *App) Apply(request core.ApplyRequest) (core.ApplyResult, []byte, error) {
	a.mu.Lock()
	plan, id, input := a.plan, a.planID, a.planInput
	a.mu.Unlock()
	if request.OperationID != id {
		return core.ApplyResult{}, nil, errors.New("workbook operation is no longer available")
	}
	data, err := a.file(input)
	if err != nil {
		return core.ApplyResult{}, nil, err
	}
	op, err := a.begin(id)
	if err != nil {
		return core.ApplyResult{}, nil, err
	}
	defer a.finish(op)
	var output bytes.Buffer
	report, err := xlsxfill.ApplyWriter(op.ctx, plan, bytes.NewReader(data), &output, xlsxfill.ApplyRequest{AllowPartial: request.AllowPartial || request.KeepIssueOriginal, ForceRecalculate: true})
	if err != nil {
		return core.ApplyResult{}, nil, err
	}
	// ProblemCount and SkippedRows mirror the desktop result: the Excel page
	// renders skippedRows, so leaving them zero claims a partial apply skipped
	// nothing.
	problemCount := core.ProblemCount(report)
	return core.ApplyResult{OperationID: id, OutputPath: request.OutputPath, Complete: report.Complete, ChangedCellCount: report.StagedCells, ChangedCells: report.StagedCells, WroteWorkbook: report.WroteWorkbook, ProblemCount: problemCount, SkippedRows: problemCount}, output.Bytes(), nil
}
