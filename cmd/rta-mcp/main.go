package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Miku0139oao/rta-sales-client-go/desktop"
	"github.com/Miku0139oao/rta-sales-client-go/internal/mcpserver"
)

func main() {
	transport := flag.String("transport", "stdio", "MCP transport: stdio or http")
	addr := flag.String("addr", "127.0.0.1:8788", "Listen address for --transport=http")
	path := flag.String("path", "/mcp", "HTTP endpoint path for --transport=http")
	dataDir := flag.String("data-dir", "", "Override application data directory")
	relayURL := flag.String("relay-url", os.Getenv("RTA_RELAY_URL"), "Optional Relay Server origin URL to route RTA requests through")
	authToken := flag.String("auth-token", os.Getenv("RTA_MCP_TOKEN"), "Optional bearer token for --transport=http (also used as the OAuth consent PIN)")
	publicURL := flag.String("public-url", os.Getenv("RTA_MCP_PUBLIC_URL"), "Optional external origin (https://host) used in OAuth metadata behind a reverse proxy or tunnel")
	flag.Parse()

	publicOrigin, err := mcpserver.NormalizeMCPPublicURL(*publicURL)
	if err != nil {
		fmt.Fprintln(os.Stderr, "rta-mcp:", err)
		os.Exit(2)
	}

	app, err := desktop.NewHeadlessApp(desktop.HeadlessOptions{
		Root:           *dataDir,
		RuntimeLabel:   "RTA Sales Analyzer MCP Server",
		RuntimeVersion: "mcp",
		RelayURL:       *relayURL,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "rta-mcp startup failed:", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	desktop.Start(app, ctx)
	defer desktop.Stop(app)

	srv, err := mcpserver.New(app)
	if err != nil {
		fmt.Fprintln(os.Stderr, "rta-mcp init failed:", err)
		os.Exit(1)
	}

	switch *transport {
	case "stdio":
		if err := srv.RunStdio(ctx); err != nil && err != context.Canceled {
			fmt.Fprintln(os.Stderr, "rta-mcp stdio error:", err)
			os.Exit(1)
		}
	case "http":
		logger := log.New(os.Stderr, "rta-mcp: ", log.LstdFlags)
		if host, _, err := net.SplitHostPort(*addr); err == nil && !isLoopbackHost(host) {
			if *authToken == "" {
				logger.Fatal("refusing to bind non-loopback address without --auth-token or RTA_MCP_TOKEN")
			}
			logger.Printf("warning: binding non-loopback address %s; place behind HTTPS", *addr)
		}
		mux := http.NewServeMux()
		srv.RegisterHTTP(mux, *path, mcpserver.HTTPOptions{
			AuthToken: *authToken,
			PublicURL: publicOrigin,
		})
		mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"ok":true}`))
		})
		httpServer := &http.Server{
			Addr:              *addr,
			Handler:           mux,
			ReadHeaderTimeout: 10 * time.Second,
			IdleTimeout:       120 * time.Second,
		}
		go func() {
			<-ctx.Done()
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = httpServer.Shutdown(shutdownCtx)
		}()
		logger.Printf("listening on http://%s%s", *addr, *path)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Fatal(err)
		}
	default:
		fmt.Fprintf(os.Stderr, "unsupported transport %q (use stdio or http)\n", *transport)
		os.Exit(2)
	}
}

func isLoopbackHost(host string) bool {
	if host == "" || host == "localhost" || host == "127.0.0.1" || host == "::1" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
