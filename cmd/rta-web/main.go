package main

import (
	"context"
	"log"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/Miku0139oao/rta-sales-client-go/desktop"
)

func main() {
	listen := os.Getenv("RTA_WEB_LISTEN")
	if listen == "" {
		listen = "127.0.0.1:8787"
	}
	static := os.Getenv("RTA_WEB_STATIC")
	if static == "" {
		static = "/srv/pre-rtasales"
	}
	server := desktop.NewWebServer()
	defer server.Close()
	server.Static = static
	for _, value := range strings.Split(os.Getenv("RTA_WEB_TRUSTED_PROXY_CIDRS"), ",") {
		if strings.TrimSpace(value) == "" {
			continue
		}
		prefix, err := netip.ParsePrefix(strings.TrimSpace(value))
		if err != nil {
			log.Fatal("RTA_WEB_TRUSTED_PROXY_CIDRS contains an invalid network")
		}
		server.TrustedProxies = append(server.TrustedProxies, prefix)
	}
	httpServer := &http.Server{
		Addr:              listen,
		Handler:           server.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       2 * time.Minute,
		// Bounds the whole response write, so a client that requests a large
		// upstream reply and stops reading cannot pin a relay slot forever.
		WriteTimeout: 2 * time.Minute,
		IdleTimeout:  120 * time.Second,
	}
	if host, _, err := net.SplitHostPort(listen); err == nil && !isLoopbackHost(host) {
		log.Printf("warning: RTA_WEB_LISTEN=%s is not loopback; place the relay behind HTTPS", listen)
	}
	stop, unsubscribe := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer unsubscribe()
	go func() {
		<-stop.Done()
		_ = server.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(ctx)
	}()
	log.Printf("rta-web listening on %s static=%s", listen, static)
	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

func isLoopbackHost(host string) bool {
	if host == "" || host == "localhost" || host == "127.0.0.1" || host == "::1" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
