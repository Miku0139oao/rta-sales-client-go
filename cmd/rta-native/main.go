package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/Miku0139oao/rta-sales-client-go/desktop"
	"github.com/Miku0139oao/rta-sales-client-go/internal/mcpserver"
	"github.com/Miku0139oao/rta-sales-client-go/internal/nativeui"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type mygoDialogAdapter struct {
	parent func() *mygo.Window
}

func (d mygoDialogAdapter) OpenFile(_ context.Context, opts desktop.FileDialogOptions) (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:      d.parent(),
		Title:       opts.Title,
		DefaultPath: opts.DefaultDirectory,
		Filters:     convertFilters(opts.Filters),
	})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}

func (d mygoDialogAdapter) OpenDirectory(_ context.Context, opts desktop.FileDialogOptions) (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:      d.parent(),
		Title:       opts.Title,
		DefaultPath: opts.DefaultDirectory,
		Directory:   true,
	})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}

func (d mygoDialogAdapter) SaveFile(_ context.Context, opts desktop.FileDialogOptions) (string, error) {
	defaultPath := opts.DefaultFilename
	if opts.DefaultDirectory != "" && opts.DefaultFilename != "" {
		defaultPath = filepath.Join(opts.DefaultDirectory, opts.DefaultFilename)
	}
	return mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent:      d.parent(),
		Title:       opts.Title,
		DefaultPath: defaultPath,
		Filters:     convertFilters(opts.Filters),
	})
}

func convertFilters(filters []desktop.FileDialogFilter) []mygo.FileFilter {
	out := make([]mygo.FileFilter, 0, len(filters))
	for _, f := range filters {
		parts := strings.Split(f.Pattern, ";")
		exts := make([]string, 0, len(parts))
		for _, p := range parts {
			p = strings.TrimSpace(p)
			p = strings.TrimPrefix(p, "*.")
			p = strings.TrimPrefix(p, ".")
			if p != "" {
				exts = append(exts, p)
			}
		}
		out = append(out, mygo.FileFilter{Name: f.DisplayName, Extensions: exts})
	}
	return out
}

func main() {
	if handled, code := dispatchPortableUpdateHelper(os.Args[1:]); handled {
		os.Exit(code)
	}

	mcpStdio := flag.Bool("mcp", false, "Run headless MCP server over stdio instead of opening a window")
	mcpHTTP := flag.Bool("mcp-http", false, "Start local Streamable HTTP MCP server alongside the native UI")
	mcpAddr := flag.String("mcp-addr", "127.0.0.1:8788", "Listen address when --mcp-http is enabled")
	relayURL := flag.String("relay-url", os.Getenv("RTA_RELAY_URL"), "Optional Relay Server origin URL to route RTA requests through")
	dataDir := flag.String("data-dir", "", "Override application data directory")
	flag.Parse()

	if *mcpStdio {
		runHeadlessMCP(*dataDir, *relayURL)
		return
	}

	if !mygo.App.RequestSingleInstanceLock() {
		return
	}

	var mainWin *mygo.Window
	var uiState *nativeui.State

	desktopApp, err := desktop.NewHeadlessApp(desktop.HeadlessOptions{
		Root: *dataDir,
		Dialogs: mygoDialogAdapter{
			parent: func() *mygo.Window { return mainWin },
		},
		OnEvent: func(name string, payload any) {
			if uiState != nil {
				uiState.OnBackendEvent(name, payload)
			}
		},
		RuntimeLabel:   "MyGo Native UI",
		RuntimeVersion: "mygo-v0.11.1",
		RelayURL:       *relayURL,
		EnableUpdates:  true,
	})
	if err != nil {
		log.Fatalf("RTA Sales Analyzer startup failed: %v", err)
	}
	// Signed portable builds support explicit self-update; dev/unsigned builds
	// honestly report installation as unsupported.
	desktop.ConfigureNativeUpdateLifecycle(desktopApp, func() {
		mygo.App.Quit()
	})

	mcpSrv, err := mcpserver.New(desktopApp)
	if err != nil {
		log.Fatalf("MCP server init failed: %v", err)
	}

	uiState = nativeui.New(desktopApp, nativeui.Options{
		SystemDarkFn: mygo.Theme.IsDark,
		SetThemeFn: func(theme string) {
			source := mygo.ThemeSystem
			switch theme {
			case "light":
				source = mygo.ThemeLight
			case "dark":
				source = mygo.ThemeDark
			}
			mygo.Theme.SetSource(source)
		},
		MCPServer: mcpSrv,
	})

	mygo.App.SetName("RTA 銷售分析")
	mygo.App.OnSecondInstance(func(_ []string, _ string) {
		if mainWin != nil {
			mainWin.Restore()
			mainWin.Focus()
		}
	})

	appCtx, cancelApp := context.WithCancel(context.Background())
	desktop.Start(desktopApp, appCtx)

	uiState.SyncNativeTheme() // before the window shows, so its title bar matches
	mygo.App.WhenReady(func() {
		mainWin = mygo.NewWindow(mygo.WindowOptions{
			Title:           "RTA 銷售分析",
			Width:           1400,
			Height:          880,
			MinWidth:        1024,
			MinHeight:       680,
			StateKey:        "main",
			BackgroundColor: "light-dark(#F2F5F8, #14181D)",
			Content:         ui.View(uiState.View),
		})
		uiState.SetWindow(mainWin)
		uiState.LoadInitial()
		if *mcpHTTP {
			uiState.StartMCPHTTP(*mcpAddr)
		}
	})

	mygo.App.OnQuit(func() {
		uiState.Close()
		cancelApp()
		desktop.Stop(desktopApp)
	})

	if err := mygo.App.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "RTA Sales Analyzer stopped:", err)
		os.Exit(1)
	}
}

func runHeadlessMCP(dataDir, relayURL string) {
	app, err := desktop.NewHeadlessApp(desktop.HeadlessOptions{
		Root:           dataDir,
		RuntimeLabel:   "RTA Sales Analyzer MCP Server (stdio)",
		RuntimeVersion: "mcp",
		RelayURL:       relayURL,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "rta-native --mcp startup failed:", err)
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	desktop.Start(app, ctx)
	defer desktop.Stop(app)

	srv, err := mcpserver.New(app)
	if err != nil {
		fmt.Fprintln(os.Stderr, "rta-native --mcp init failed:", err)
		os.Exit(1)
	}
	if err := srv.RunStdio(ctx); err != nil && err != context.Canceled {
		fmt.Fprintln(os.Stderr, "rta-native --mcp error:", err)
		os.Exit(1)
	}
}
