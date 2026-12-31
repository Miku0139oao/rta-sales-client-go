package mcpserver

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Miku0139oao/rta-sales-client-go/desktop"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestMCPServerToolsResourcesPromptsAndAuth(t *testing.T) {
	ctx := context.Background()
	tmpDir := t.TempDir()
	app, err := desktop.NewHeadlessApp(desktop.HeadlessOptions{
		Root:           tmpDir,
		RuntimeLabel:   "test-mcp",
		RuntimeVersion: "0.0.1-test",
	})
	if err != nil {
		t.Fatalf("NewHeadlessApp: %v", err)
	}
	desktop.Start(app, ctx)
	defer desktop.Stop(app)

	srv, err := New(app)
	if err != nil {
		t.Fatalf("mcpserver.New: %v", err)
	}

	t1, t2 := mcp.NewInMemoryTransports()
	if _, err := srv.MCPServer().Connect(ctx, t1, nil); err != nil {
		t.Fatalf("server connect: %v", err)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1.0.0"}, nil)
	cs, err := client.Connect(ctx, t2, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	defer cs.Close()

	// Verify key tools exist.
	toolNames := map[string]bool{}
	for tool, err := range cs.Tools(ctx, nil) {
		if err != nil {
			t.Fatalf("list tools: %v", err)
		}
		toolNames[tool.Name] = true
	}
	for _, want := range []string{
		"check_runtime", "list_profiles", "list_stores",
		"run_sales_analysis", "get_last_sales_report", "get_sales_report_memo",
		"get_sales_analysis_items", "export_sales_report",
		"scan_workbook", "analyze_workbook", "apply_workbook",
		"list_man_code_groups", "save_man_code_group", "delete_man_code_group",
		"list_report_history",
	} {
		if !toolNames[want] {
			t.Errorf("missing expected MCP tool %q", want)
		}
	}

	// Call check_runtime.
	rtRes, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "check_runtime"})
	if err != nil || rtRes.IsError {
		t.Fatalf("check_runtime failed: res=%+v err=%v", rtRes, err)
	}
	if !strings.Contains(rtRes.Content[0].(*mcp.TextContent).Text, "test-mcp") {
		t.Errorf("unexpected check_runtime output: %+v", rtRes.Content[0])
	}

	// Call list_profiles.
	profRes, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_profiles"})
	if err != nil || profRes.IsError {
		t.Fatalf("list_profiles failed: res=%+v err=%v", profRes, err)
	}

	// Man-code group CRUD through MCP.
	saveRes, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name: "save_man_code_group",
		Arguments: map[string]any{
			"name": "Core",
			"raw":  "12345\n67890",
		},
	})
	if err != nil || saveRes.IsError {
		var msg string
		if len(saveRes.Content) > 0 {
			if tc, ok := saveRes.Content[0].(*mcp.TextContent); ok {
				msg = tc.Text
			}
		}
		t.Fatalf("save_man_code_group failed: msg=%q res=%+v err=%v", msg, saveRes, err)
	}
	listRes, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_man_code_groups"})
	if err != nil || listRes.IsError {
		t.Fatalf("list_man_code_groups failed: res=%+v err=%v", listRes, err)
	}
	if !strings.Contains(listRes.Content[0].(*mcp.TextContent).Text, "Core") {
		t.Errorf("expected Core group in output: %s", listRes.Content[0].(*mcp.TextContent).Text)
	}

	// Read resources.
	res, err := cs.ReadResource(ctx, &mcp.ReadResourceParams{URI: "rta://report/latest/summary"})
	if err != nil {
		t.Fatalf("ReadResource summary: %v", err)
	}
	if len(res.Contents) == 0 || !strings.Contains(res.Contents[0].Text, "No completed sales report") {
		t.Errorf("unexpected resource content: %+v", res.Contents)
	}

	// Prompt.
	prompt, err := cs.GetPrompt(ctx, &mcp.GetPromptParams{
		Name:      "sales_analysis_briefing",
		Arguments: map[string]string{"focus": "YoY growth"},
	})
	if err != nil {
		t.Fatalf("GetPrompt: %v", err)
	}
	if len(prompt.Messages) == 0 || !strings.Contains(prompt.Messages[0].Content.(*mcp.TextContent).Text, "YoY growth") {
		t.Errorf("unexpected prompt result: %+v", prompt)
	}

	// Verify Bearer auth guard on Streamable HTTP handler.
	httpSrv := httptest.NewServer(srv.HTTPHandler("secret-token"))
	defer httpSrv.Close()

	resp, err := http.Post(httpSrv.URL, "application/json", strings.NewReader(`{}`))
	if err != nil {
		t.Fatalf("POST without auth: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("expected 401 without bearer token, got %d", resp.StatusCode)
	}

	req, _ := http.NewRequest(http.MethodPost, httpSrv.URL, strings.NewReader(`{}`))
	req.Header.Set("Authorization", "Bearer secret-token")
	req.Header.Set("Content-Type", "application/json")
	resp2, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST with auth: %v", err)
	}
	resp2.Body.Close()
	if resp2.StatusCode == http.StatusUnauthorized {
		t.Errorf("expected auth to pass with valid bearer token, got 401")
	}
}
