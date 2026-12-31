// Package mcpserver exposes the RTA Sales Analyzer desktop backend over the
// Model Context Protocol (MCP) using stdio or local Streamable HTTP.
package mcpserver

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Miku0139oao/rta-sales-client-go/desktop"
	"github.com/Miku0139oao/rta-sales-client-go/internal/analysiscore"
	"github.com/Miku0139oao/rta-sales-client-go/internal/buildinfo"
	"github.com/Miku0139oao/rta-sales-client-go/internal/reportexport"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// ServerName identifies the MCP server implementation.
const ServerName = "rta-sales-analyzer"

// Server wraps a *desktop.App and an MCP *mcp.Server.
type Server struct {
	app *desktop.App
	mcp *mcp.Server
}

// New creates an MCP server wired to app. Account credentials and passwords are
// never exposed by any tool or resource.
func New(app *desktop.App) (*Server, error) {
	if app == nil {
		return nil, errors.New("desktop app is required")
	}
	version := strings.TrimSpace(buildinfo.Version)
	if version == "" {
		version = "dev"
	}
	srv := &Server{
		app: app,
		mcp: mcp.NewServer(&mcp.Implementation{
			Name:    ServerName,
			Version: version,
		}, &mcp.ServerOptions{
			Instructions: "RTA Sales Analyzer MCP server. Use list_profiles and list_stores first, then run_sales_analysis (supports month YYYY-MM comparison or from/to date ranges) or scan_workbook/analyze_workbook for Excel filling. Passwords and login names are never exposed. apply_workbook never overwrites the source file.",
		}),
	}
	srv.registerTools()
	srv.registerResources()
	srv.registerPrompts()
	return srv, nil
}

// MCPServer returns the underlying SDK server.
func (s *Server) MCPServer() *mcp.Server {
	return s.mcp
}

// RunStdio serves MCP over stdin/stdout until ctx is cancelled or EOF.
func (s *Server) RunStdio(ctx context.Context) error {
	return s.mcp.Run(ctx, &mcp.StdioTransport{})
}

// HTTPHandler returns a Streamable HTTP handler. When authToken is non-empty,
// requests must present "Authorization: Bearer <token>".
func (s *Server) HTTPHandler(authToken string) http.Handler {
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return s.mcp
	}, nil)
	token := strings.TrimSpace(authToken)
	if token == "" {
		return handler
	}
	want := "Bearer " + token
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := r.Header.Get("Authorization")
		if len(got) != len(want) || subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 {
			w.Header().Set("WWW-Authenticate", `Bearer realm="rta-mcp"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		handler.ServeHTTP(w, r)
	})
}

func (s *Server) registerTools() {
	type emptyInput struct{}

	mcp.AddTool(s.mcp, &mcp.Tool{
		Name:        "check_runtime",
		Description: "Check backend runtime status and local application data directory.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ emptyInput) (*mcp.CallToolResult, map[string]any, error) {
		status := s.app.CheckRuntime()
		out := map[string]any{
			"available": status.Available,
			"version":   status.Version,
			"message":   status.Message,
			"dataRoot":  desktop.DataRoot(s.app),
		}
		return jsonResult(out), out, nil
	})

	mcp.AddTool(s.mcp, &mcp.Tool{
		Name:        "list_profiles",
		Description: "List configured RTA account profiles (safe metadata only; login names and passwords are never returned).",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ emptyInput) (*mcp.CallToolResult, []desktop.Profile, error) {
		profiles, err := s.app.ListProfiles()
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(profiles), profiles, nil
	})

	type listStoresInput struct {
		ProfileID string `json:"profileId,omitempty" jsonschema:"Optional profile ID. Leave empty to list stores across all enabled profiles."`
	}
	mcp.AddTool(s.mcp, &mcp.Tool{
		Name:        "list_stores",
		Description: "List authorized RTA business stores available for sales analysis.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in listStoresInput) (*mcp.CallToolResult, []desktop.SalesAnalysisStore, error) {
		stores, err := s.app.ListSalesAnalysisStores(desktop.ProfileIDRequest{
			ProfileID: strings.TrimSpace(in.ProfileID),
		})
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(stores), stores, nil
	})

	type runSalesAnalysisInput struct {
		ProfileID   string                                    `json:"profileId,omitempty" jsonschema:"Optional profile ID. Leave empty to auto-route across enabled profiles."`
		StoreIDs    []string                                  `json:"storeIds,omitempty" jsonschema:"Optional list of business store IDs. Leave empty for all authorized stores."`
		Month       string                                    `json:"month,omitempty" jsonschema:"Optional YYYY-MM month to run the standard 5-period comparison (current, previous, previous2, lastYear, lastYearNext)."`
		From        string                                    `json:"from,omitempty" jsonschema:"Start date YYYY-MM-DD (used when month and periods are omitted)."`
		To          string                                    `json:"to,omitempty" jsonschema:"End date YYYY-MM-DD (used when month and periods are omitted)."`
		Periods     []analysiscore.SalesAnalysisPeriodRequest `json:"periods,omitempty" jsonschema:"Optional explicit comparison periods."`
		Concurrency int                                       `json:"concurrency,omitempty" jsonschema:"Optional query concurrency (defaults to backend setting)."`
	}
	mcp.AddTool(s.mcp, &mcp.Tool{
		Name:        "run_sales_analysis",
		Description: "Run RTA sales analysis for a month comparison (YYYY-MM), date range (from/to), or explicit periods. Returns summary totals, period comparisons, store summaries, weeks, and issues.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in runSalesAnalysisInput) (*mcp.CallToolResult, desktop.SalesAnalysisResult, error) {
		req := desktop.SalesAnalysisRequest{
			ProfileID:   strings.TrimSpace(in.ProfileID),
			StoreIDs:    in.StoreIDs,
			From:        strings.TrimSpace(in.From),
			To:          strings.TrimSpace(in.To),
			Periods:     in.Periods,
			Concurrency: in.Concurrency,
		}
		if m := strings.TrimSpace(in.Month); m != "" && len(req.Periods) == 0 {
			year, month, err := parseYearMonth(m)
			if err != nil {
				return nil, desktop.SalesAnalysisResult{}, err
			}
			req.Periods = reportexport.BuildMonthComparisonPeriods(year, month, time.Now())
		}
		res, err := s.app.RunSalesAnalysis(req)
		if err != nil {
			return nil, desktop.SalesAnalysisResult{}, err
		}
		slim := stripItemsFromResult(res)
		return jsonResult(slim), slim, nil
	})

	type operationInput struct {
		OperationID string `json:"operationId" jsonschema:"Operation ID returned by run_sales_analysis or analyze_workbook."`
	}
	mcp.AddTool(s.mcp, &mcp.Tool{
		Name:        "retry_sales_analysis",
		Description: "Retry failed store queries from a previous sales analysis operation.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in operationInput) (*mcp.CallToolResult, desktop.SalesAnalysisResult, error) {
		res, err := s.app.RetrySalesAnalysis(desktop.OperationRequest{OperationID: strings.TrimSpace(in.OperationID)})
		if err != nil {
			return nil, desktop.SalesAnalysisResult{}, err
		}
		slim := stripItemsFromResult(res)
		return jsonResult(slim), slim, nil
	})

	mcp.AddTool(s.mcp, &mcp.Tool{
		Name:        "cancel_sales_analysis",
		Description: "Cancel an in-progress sales analysis operation.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in operationInput) (*mcp.CallToolResult, map[string]any, error) {
		if err := s.app.CancelSalesAnalysis(desktop.OperationRequest{OperationID: strings.TrimSpace(in.OperationID)}); err != nil {
			return nil, nil, err
		}
		out := map[string]any{"cancelled": true, "operationId": in.OperationID}
		return jsonResult(out), out, nil
	})

	mcp.AddTool(s.mcp, &mcp.Tool{
		Name:        "get_last_sales_report",
		Description: "Return the active or cached sales analysis snapshot (metadata, totals, periods, stores, weeks, issues).",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ emptyInput) (*mcp.CallToolResult, desktop.SalesAnalysisSnapshot, error) {
		snap, err := s.app.LoadSalesAnalysisSnapshot()
		if err != nil {
			return nil, desktop.SalesAnalysisSnapshot{}, err
		}
		if snap.Result != nil {
			slim := stripItemsFromResult(*snap.Result)
			snap.Result = &slim
		}
		return jsonResult(snap), snap, nil
	})

	type reportMemoInput struct {
		OperationID      string              `json:"operationId" jsonschema:"Operation ID of the active sales report."`
		StoreID          string              `json:"storeId,omitempty" jsonschema:"Optional business store ID to scope the memo."`
		GroupID          string              `json:"groupId,omitempty" jsonschema:"Optional item-code group ID."`
		CategoryLevel    string              `json:"categoryLevel,omitempty" jsonschema:"Category level: category1, category2, category3, category4, or category5 (default category1)."`
		ExcludeZeroGifts bool                `json:"excludeZeroGifts,omitempty" jsonschema:"Exclude zero-price gifts."`
		ExcludeStamps    bool                `json:"excludeStamps,omitempty" jsonschema:"Exclude stamps/points items."`
		Mode             string              `json:"mode,omitempty" jsonschema:"Report mode (e.g. amount, quantity, focus)."`
		Categories       []string            `json:"categories,omitempty" jsonschema:"Optional category filters."`
		Facets           map[string][]string `json:"facets,omitempty" jsonschema:"Optional facet filters."`
		Search           string              `json:"search,omitempty" jsonschema:"Optional search text."`
	}
	mcp.AddTool(s.mcp, &mcp.Tool{
		Name:        "get_sales_report_memo",
		Description: "Query aggregated totals, top products, category groups, and focus groups from the active sales report.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in reportMemoInput) (*mcp.CallToolResult, desktop.SalesAnalysisReportMemo, error) {
		level := strings.TrimSpace(in.CategoryLevel)
		if level == "" {
			level = "category1"
		}
		memo, err := s.app.GetSalesAnalysisReportMemo(desktop.SalesAnalysisReportMemoRequest{
			OperationID:      strings.TrimSpace(in.OperationID),
			StoreID:          strings.TrimSpace(in.StoreID),
			GroupID:          strings.TrimSpace(in.GroupID),
			CategoryLevel:    level,
			ExcludeZeroGifts: in.ExcludeZeroGifts,
			ExcludeStamps:    in.ExcludeStamps,
			Mode:             strings.TrimSpace(in.Mode),
			Categories:       in.Categories,
			Facets:           in.Facets,
			Search:           in.Search,
		})
		if err != nil {
			return nil, desktop.SalesAnalysisReportMemo{}, err
		}
		return jsonResult(memo), memo, nil
	})

	type getItemsInput struct {
		OperationID      string `json:"operationId" jsonschema:"Operation ID of the active sales report."`
		PeriodKey        string `json:"periodKey,omitempty" jsonschema:"Period key (e.g. current, previous, lastYear). Defaults to current."`
		StoreID          string `json:"storeId,omitempty" jsonschema:"Optional business store ID filter."`
		Search           string `json:"search,omitempty" jsonschema:"Optional keyword filter (code, name, brand, category, store)."`
		Category1        string `json:"category1,omitempty" jsonschema:"Optional category1 exact filter."`
		Category2        string `json:"category2,omitempty" jsonschema:"Optional category2 exact filter."`
		ExcludeZeroGifts bool   `json:"excludeZeroGifts,omitempty" jsonschema:"Exclude zero-price gifts."`
		ExcludeStamps    bool   `json:"excludeStamps,omitempty" jsonschema:"Exclude stamp/points items."`
		SortBy           string `json:"sortBy,omitempty" jsonschema:"Sort field: amount (default), qty, code, name."`
		Ascending        bool   `json:"ascending,omitempty" jsonschema:"Sort ascending instead of descending."`
		Offset           int    `json:"offset,omitempty" jsonschema:"Pagination offset (default 0)."`
		Limit            int    `json:"limit,omitempty" jsonschema:"Pagination limit (default 50, max 500)."`
	}
	mcp.AddTool(s.mcp, &mcp.Tool{
		Name:        "get_sales_analysis_items",
		Description: "Search, sort, and paginate line-item sales records from the active report.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in getItemsInput) (*mcp.CallToolResult, reportexport.UnpackedItemPage, error) {
		periodKey := strings.TrimSpace(in.PeriodKey)
		if periodKey == "" {
			periodKey = "current"
		}
		snap, err := s.app.LoadSalesAnalysisSnapshot()
		if err != nil {
			return nil, reportexport.UnpackedItemPage{}, err
		}
		var stores []analysiscore.SalesAnalysisStoreSummary
		if snap.Result != nil {
			for _, p := range snap.Result.Periods {
				if p.Key == periodKey && len(p.Stores) > 0 {
					stores = p.Stores
					break
				}
			}
			if len(stores) == 0 {
				stores = snap.Result.Stores
			}
		}
		packed, err := s.app.GetSalesAnalysisItems(desktop.SalesAnalysisItemsRequest{
			OperationID: strings.TrimSpace(in.OperationID),
			PeriodKey:   periodKey,
			StoreID:     strings.TrimSpace(in.StoreID),
		})
		if err != nil {
			return nil, reportexport.UnpackedItemPage{}, err
		}
		if strings.TrimSpace(in.StoreID) != "" {
			for _, st := range stores {
				if st.BusinessID == strings.TrimSpace(in.StoreID) {
					stores = []analysiscore.SalesAnalysisStoreSummary{st}
					break
				}
			}
		}
		page := reportexport.UnpackAndFilterItems(packed, stores, reportexport.ItemFilter{
			Search:           in.Search,
			Category1:        in.Category1,
			Category2:        in.Category2,
			StoreID:          in.StoreID,
			ExcludeZeroGifts: in.ExcludeZeroGifts,
			ExcludeStamps:    in.ExcludeStamps,
			SortBy:           in.SortBy,
			Descending:       !in.Ascending,
			Offset:           in.Offset,
			Limit:            in.Limit,
		})
		return jsonResult(page), page, nil
	})

	type exportReportInput struct {
		Format    string `json:"format,omitempty" jsonschema:"Export format: md (default), json, or xlsx."`
		Directory string `json:"directory,omitempty" jsonschema:"Optional output directory. Required for xlsx; for md/json, returns inline text when omitted."`
		Filename  string `json:"filename,omitempty" jsonschema:"Optional output filename."`
		StoreID   string `json:"storeId,omitempty" jsonschema:"Optional store ID to scope the memo inside the export."`
		Title     string `json:"title,omitempty" jsonschema:"Optional report title."`
	}
	mcp.AddTool(s.mcp, &mcp.Tool{
		Name:        "export_sales_report",
		Description: "Export the active/cached sales report as Markdown briefing, JSON briefing, or Excel (.xlsx). Never overwrites existing files.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in exportReportInput) (*mcp.CallToolResult, map[string]any, error) {
		snap, err := s.app.LoadSalesAnalysisSnapshot()
		if err != nil {
			return nil, nil, err
		}
		if snap.Result == nil {
			return nil, nil, errors.New("no completed sales report is loaded; run run_sales_analysis first")
		}
		format := strings.ToLower(strings.TrimSpace(in.Format))
		if format == "" {
			format = "md"
		}
		var memoPtr *analysiscore.SalesAnalysisReportMemo
		if snap.Result.OperationID != "" {
			if memo, err := s.app.GetSalesAnalysisReportMemo(desktop.SalesAnalysisReportMemoRequest{
				OperationID:   snap.Result.OperationID,
				StoreID:       strings.TrimSpace(in.StoreID),
				CategoryLevel: "category1",
			}); err == nil {
				memoPtr = &memo
			}
		}
		opts := reportexport.BriefingOptions{
			Title:   strings.TrimSpace(in.Title),
			StoreID: strings.TrimSpace(in.StoreID),
			Memo:    memoPtr,
		}
		base := fmt.Sprintf("rta-sales-%s-%s", snap.Result.From, snap.Result.To)
		switch format {
		case "md", "markdown":
			md := reportexport.BuildMarkdownBriefing(snap.Result, opts)
			if strings.TrimSpace(in.Directory) == "" {
				out := map[string]any{"format": "md", "content": md}
				return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: md}}}, out, nil
			}
			filename := strings.TrimSpace(in.Filename)
			if filename == "" {
				filename = base + ".md"
			}
			saved, err := s.app.ExportSalesAnalysisTextToPath(in.Directory, filename, []byte(md))
			if err != nil {
				return nil, nil, err
			}
			out := map[string]any{"format": "md", "path": saved}
			return jsonResult(out), out, nil
		case "json":
			data, err := reportexport.BuildJSONBriefing(snap.Result, opts)
			if err != nil {
				return nil, nil, err
			}
			if strings.TrimSpace(in.Directory) == "" {
				out := map[string]any{"format": "json", "content": string(data)}
				return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(data)}}}, out, nil
			}
			filename := strings.TrimSpace(in.Filename)
			if filename == "" {
				filename = base + ".json"
			}
			saved, err := s.app.ExportSalesAnalysisTextToPath(in.Directory, filename, data)
			if err != nil {
				return nil, nil, err
			}
			out := map[string]any{"format": "json", "path": saved}
			return jsonResult(out), out, nil
		case "xlsx", "excel":
			if strings.TrimSpace(in.Directory) == "" {
				return nil, nil, errors.New("directory is required for xlsx export")
			}
			filename := strings.TrimSpace(in.Filename)
			if filename == "" {
				filename = base + ".xlsx"
			}
			wbReq := reportexport.BuildAnalysisWorkbookRequest(filename, snap.Result, memoPtr)
			saved, err := s.app.WriteSalesAnalysisWorkbookToPath(in.Directory, wbReq)
			if err != nil {
				return nil, nil, err
			}
			out := map[string]any{"format": "xlsx", "path": saved}
			return jsonResult(out), out, nil
		default:
			return nil, nil, fmt.Errorf("unsupported export format %q (use md, json, or xlsx)", format)
		}
	})

	mcp.AddTool(s.mcp, &mcp.Tool{
		Name:        "clear_sales_analysis",
		Description: "Clear the in-memory and cached sales analysis report.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in operationInput) (*mcp.CallToolResult, map[string]any, error) {
		if err := s.app.ClearSalesAnalysis(desktop.OperationRequest{OperationID: strings.TrimSpace(in.OperationID)}); err != nil {
			return nil, nil, err
		}
		out := map[string]any{"cleared": true}
		return jsonResult(out), out, nil
	})

	type scanWorkbookInput struct {
		InputPath   string `json:"inputPath" jsonschema:"Absolute path to an existing .xlsx workbook."`
		MappingPath string `json:"mappingPath,omitempty" jsonschema:"Optional JSON/CSV store mapping file path."`
		Sheet       string `json:"sheet,omitempty" jsonschema:"Optional worksheet name (defaults to Dairly or first matching sheet)."`
		From        string `json:"from,omitempty" jsonschema:"Optional start date YYYY-MM-DD."`
		To          string `json:"to,omitempty" jsonschema:"Optional end date YYYY-MM-DD."`
	}
	mcp.AddTool(s.mcp, &mcp.Tool{
		Name:        "scan_workbook",
		Description: "Scan an existing .xlsx daily sales workbook and return its sheets, date bounds, and row/store/job counts.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in scanWorkbookInput) (*mcp.CallToolResult, desktop.WorkbookScan, error) {
		scan, err := s.app.ScanWorkbook(desktop.ScanWorkbookRequest{
			InputPath:   in.InputPath,
			MappingPath: in.MappingPath,
			Sheet:       in.Sheet,
			From:        in.From,
			To:          in.To,
		})
		if err != nil {
			return nil, desktop.WorkbookScan{}, err
		}
		return jsonResult(scan), scan, nil
	})

	type analyzeWorkbookInput struct {
		ProfileID          string `json:"profileId,omitempty" jsonschema:"Optional profile ID. Leave empty to auto-route across enabled profiles."`
		InputPath          string `json:"inputPath" jsonschema:"Absolute path to the source .xlsx workbook."`
		MappingPath        string `json:"mappingPath,omitempty" jsonschema:"Optional JSON/CSV store mapping file path."`
		Sheet              string `json:"sheet,omitempty" jsonschema:"Optional worksheet name."`
		From               string `json:"from" jsonschema:"Start date YYYY-MM-DD."`
		To                 string `json:"to" jsonschema:"End date YYYY-MM-DD."`
		Overwrite          bool   `json:"overwrite,omitempty" jsonschema:"Overwrite differing existing cell values in the output copy."`
		AllowPartial       bool   `json:"allowPartial,omitempty" jsonschema:"Allow skipping issue rows when applying."`
		MaxJobs            int    `json:"maxJobs,omitempty" jsonschema:"Optional max job count limit (defaults to 2000)."`
		AccountConcurrency int    `json:"accountConcurrency,omitempty" jsonschema:"Optional query concurrency."`
	}
	mcp.AddTool(s.mcp, &mcp.Tool{
		Name:        "analyze_workbook",
		Description: "Query RTA for the selected sheet and date range of an .xlsx workbook and return a fill preview without modifying any file.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in analyzeWorkbookInput) (*mcp.CallToolResult, desktop.AnalysisResult, error) {
		res, err := s.app.Analyze(desktop.AnalyzeRequest{
			ProfileID:          in.ProfileID,
			InputPath:          in.InputPath,
			MappingPath:        in.MappingPath,
			UseLocalMapping:    strings.TrimSpace(in.MappingPath) != "",
			Sheet:              in.Sheet,
			From:               in.From,
			To:                 in.To,
			Overwrite:          in.Overwrite,
			AllowPartial:       in.AllowPartial,
			MaxJobs:            in.MaxJobs,
			AccountConcurrency: in.AccountConcurrency,
		})
		if err != nil {
			return nil, desktop.AnalysisResult{}, err
		}
		return jsonResult(res), res, nil
	})

	mcp.AddTool(s.mcp, &mcp.Tool{
		Name:        "retry_failed_workbook",
		Description: "Retry failed RTA queries from an active analyze_workbook operation.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in operationInput) (*mcp.CallToolResult, desktop.AnalysisResult, error) {
		res, err := s.app.RetryFailed(desktop.OperationRequest{OperationID: strings.TrimSpace(in.OperationID)})
		if err != nil {
			return nil, desktop.AnalysisResult{}, err
		}
		return jsonResult(res), res, nil
	})

	type applyWorkbookInput struct {
		OperationID       string `json:"operationId" jsonschema:"Operation ID returned by analyze_workbook."`
		OutputPath        string `json:"outputPath" jsonschema:"Absolute path for the NEW .xlsx output file (must differ from source)."`
		AllowPartial      bool   `json:"allowPartial,omitempty" jsonschema:"Skip issue rows and write valid rows only."`
		KeepIssueOriginal bool   `json:"keepIssueOriginal,omitempty" jsonschema:"Required true when allowPartial is enabled."`
	}
	mcp.AddTool(s.mcp, &mcp.Tool{
		Name:        "apply_workbook",
		Description: "Write the analyzed sales and transaction counts to a NEW .xlsx outputPath. The source workbook is never overwritten.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in applyWorkbookInput) (*mcp.CallToolResult, desktop.ApplyResult, error) {
		res, err := s.app.Apply(desktop.ApplyRequest{
			OperationID:       strings.TrimSpace(in.OperationID),
			OutputPath:        strings.TrimSpace(in.OutputPath),
			AllowPartial:      in.AllowPartial,
			KeepIssueOriginal: in.KeepIssueOriginal,
		})
		if err != nil {
			return nil, desktop.ApplyResult{}, err
		}
		return jsonResult(res), res, nil
	})

	mcp.AddTool(s.mcp, &mcp.Tool{
		Name:        "list_man_code_groups",
		Description: "List configured item-code (man-code) groups.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ emptyInput) (*mcp.CallToolResult, []desktop.ManCodeGroup, error) {
		groups, err := s.app.ListManCodeGroups()
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(groups), groups, nil
	})

	type saveManCodeGroupInput struct {
		ID    string   `json:"id,omitempty" jsonschema:"Existing group ID to update; omit to create a new group."`
		Name  string   `json:"name" jsonschema:"Display name for the item-code group."`
		Codes []string `json:"codes,omitempty" jsonschema:"Optional list of item codes."`
		Raw   string   `json:"raw,omitempty" jsonschema:"Optional newline- or comma-separated item codes."`
	}
	mcp.AddTool(s.mcp, &mcp.Tool{
		Name:        "save_man_code_group",
		Description: "Create or update an item-code (man-code) group.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in saveManCodeGroupInput) (*mcp.CallToolResult, desktop.ManCodeGroup, error) {
		group, err := s.app.SaveManCodeGroup(desktop.SaveManCodeGroupRequest{
			ID:    strings.TrimSpace(in.ID),
			Name:  strings.TrimSpace(in.Name),
			Codes: in.Codes,
			Raw:   in.Raw,
		})
		if err != nil {
			return nil, desktop.ManCodeGroup{}, err
		}
		return jsonResult(group), group, nil
	})

	type deleteIDInput struct {
		ID string `json:"id" jsonschema:"Group ID to delete."`
	}
	mcp.AddTool(s.mcp, &mcp.Tool{
		Name:        "delete_man_code_group",
		Description: "Delete an item-code (man-code) group by ID.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in deleteIDInput) (*mcp.CallToolResult, map[string]any, error) {
		if err := s.app.DeleteManCodeGroup(strings.TrimSpace(in.ID)); err != nil {
			return nil, nil, err
		}
		out := map[string]any{"deleted": true, "id": in.ID}
		return jsonResult(out), out, nil
	})

	type replaceManCodeInput struct {
		ID    string   `json:"id" jsonschema:"Existing group ID."`
		Codes []string `json:"codes,omitempty" jsonschema:"Replacement item codes."`
		Raw   string   `json:"raw,omitempty" jsonschema:"Replacement item codes (newline- or comma-separated)."`
	}
	mcp.AddTool(s.mcp, &mcp.Tool{
		Name:        "replace_man_code_codes",
		Description: "Replace all codes inside an existing item-code (man-code) group.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in replaceManCodeInput) (*mcp.CallToolResult, desktop.ManCodeGroup, error) {
		group, err := s.app.ReplaceManCodeGroupCodes(desktop.ReplaceManCodeGroupCodesRequest{
			ID:    strings.TrimSpace(in.ID),
			Codes: in.Codes,
			Raw:   in.Raw,
		})
		if err != nil {
			return nil, desktop.ManCodeGroup{}, err
		}
		return jsonResult(group), group, nil
	})

	mcp.AddTool(s.mcp, &mcp.Tool{
		Name:        "list_report_history",
		Description: "List saved historical sales report summaries stored locally.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ emptyInput) (*mcp.CallToolResult, []desktop.HistoryReport, error) {
		history, err := s.app.ListReportHistory()
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(history), history, nil
	})
}

func (s *Server) registerResources() {
	s.mcp.AddResource(&mcp.Resource{
		URI:         "rta://report/latest/summary",
		Name:        "Latest Sales Report Summary",
		Description: "Markdown summary of the current or last cached RTA sales report.",
		MIMEType:    "text/markdown",
	}, func(ctx context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		snap, err := s.app.LoadSalesAnalysisSnapshot()
		if err != nil {
			return nil, err
		}
		text := "No completed sales report is cached yet. Run run_sales_analysis first."
		if snap.Result != nil {
			var memoPtr *analysiscore.SalesAnalysisReportMemo
			if snap.Result.OperationID != "" {
				if memo, err := s.app.GetSalesAnalysisReportMemo(desktop.SalesAnalysisReportMemoRequest{
					OperationID:   snap.Result.OperationID,
					CategoryLevel: "category1",
				}); err == nil {
					memoPtr = &memo
				}
			}
			text = reportexport.BuildMarkdownBriefing(snap.Result, reportexport.BriefingOptions{Memo: memoPtr})
		}
		return &mcp.ReadResourceResult{
			Contents: []*mcp.ResourceContents{{
				URI:      req.Params.URI,
				MIMEType: "text/markdown",
				Text:     text,
			}},
		}, nil
	})

	s.mcp.AddResource(&mcp.Resource{
		URI:         "rta://profiles",
		Name:        "RTA Profiles",
		Description: "Safe metadata for configured RTA account profiles (no login names or passwords).",
		MIMEType:    "application/json",
	}, func(ctx context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		profiles, err := s.app.ListProfiles()
		if err != nil {
			return nil, err
		}
		data, err := json.MarshalIndent(profiles, "", "  ")
		if err != nil {
			return nil, err
		}
		return &mcp.ReadResourceResult{
			Contents: []*mcp.ResourceContents{{
				URI:      req.Params.URI,
				MIMEType: "application/json",
				Text:     string(data),
			}},
		}, nil
	})
}

func (s *Server) registerPrompts() {
	s.mcp.AddPrompt(&mcp.Prompt{
		Name:        "sales_analysis_briefing",
		Description: "Generate an executive briefing from the latest RTA sales report.",
		Arguments: []*mcp.PromptArgument{
			{Name: "focus", Description: "Optional focus area (e.g. YoY comparison, top categories, underperforming stores)."},
		},
	}, func(ctx context.Context, req *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
		focus := strings.TrimSpace(req.Params.Arguments["focus"])
		promptText := "Please read the resource rta://report/latest/summary (or call export_sales_report with format='md') and summarize: 1) overall KPIs and MoM/YoY trends, 2) top performing stores and categories, 3) top products, 4) anomalies or failed queries, and 5) actionable recommendations."
		if focus != "" {
			promptText += "\nFocus especially on: " + focus
		}
		return &mcp.GetPromptResult{
			Description: "Executive briefing from the latest RTA sales report",
			Messages: []*mcp.PromptMessage{{
				Role:    "user",
				Content: &mcp.TextContent{Text: promptText},
			}},
		}, nil
	})
}

func stripItemsFromResult(res desktop.SalesAnalysisResult) desktop.SalesAnalysisResult {
	res.Items = nil
	if len(res.Periods) > 0 {
		periods := make([]analysiscore.SalesAnalysisPeriodResult, len(res.Periods))
		copy(periods, res.Periods)
		for i := range periods {
			periods[i].Items = nil
		}
		res.Periods = periods
	}
	return res
}

func jsonResult(v any) *mcp.CallToolResult {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return &mcp.CallToolResult{
			Content: []mcp.Content{&mcp.TextContent{Text: fmt.Sprintf(`{"error":%q}`, err.Error())}},
			IsError: true,
		}
	}
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: string(data)}},
	}
}

func parseYearMonth(value string) (int, time.Month, error) {
	parts := strings.Split(strings.TrimSpace(value), "-")
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("invalid month %q: expected YYYY-MM", value)
	}
	year, err := strconv.Atoi(parts[0])
	if err != nil || year < 2000 || year > 2100 {
		return 0, 0, fmt.Errorf("invalid year in month %q", value)
	}
	monthInt, err := strconv.Atoi(parts[1])
	if err != nil || monthInt < 1 || monthInt > 12 {
		return 0, 0, fmt.Errorf("invalid month number in %q", value)
	}
	return year, time.Month(monthInt), nil
}
