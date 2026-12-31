package desktop

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStaticWasmUsesPrecompressedSidecarAndRevalidates(t *testing.T) {
	root := t.TempDir()
	directory := filepath.Join(root, "wasm")
	if err := os.Mkdir(directory, 0700); err != nil {
		t.Fatal(err)
	}
	raw := []byte("\x00asm browser fixture")
	var compressed bytes.Buffer
	writer := gzip.NewWriter(&compressed)
	writer.Write(raw)
	writer.Close()
	if err := os.WriteFile(filepath.Join(directory, "rta-browser.wasm"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "rta-browser.wasm.gz"), compressed.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "wasm_exec.js"), []byte("runtime"), 0600); err != nil {
		t.Fatal(err)
	}
	server := NewWebServer()
	defer server.Close()
	server.Static = root
	handler := server.Handler()
	for _, accept := range []string{"gzip, deflate, br", "GZIP; q=1", "gzip;q=0", "br", ""} {
		request := httptest.NewRequest("GET", "http://localhost/wasm/rta-browser.wasm", nil)
		request.Header.Set("Accept-Encoding", accept)
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		if recorder.Code != 200 || recorder.Header().Get("Content-Type") != "application/wasm" || recorder.Header().Get("Vary") != "Accept-Encoding" || recorder.Header().Get("Cache-Control") != "no-cache" {
			t.Fatalf("accept=%q status=%d headers=%v", accept, recorder.Code, recorder.Header())
		}
		if acceptsGzip(accept) {
			if recorder.Header().Get("Content-Encoding") != "gzip" {
				t.Fatal("missing gzip header")
			}
			reader, err := gzip.NewReader(recorder.Body)
			if err != nil {
				t.Fatal(err)
			}
			decoded, _ := io.ReadAll(reader)
			reader.Close()
			if !bytes.Equal(decoded, raw) {
				t.Fatal("wrong sidecar")
			}
		} else if recorder.Header().Get("Content-Encoding") != "" || !bytes.Equal(recorder.Body.Bytes(), raw) {
			t.Fatal("unacceptable encoding was served")
		}
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest("GET", "http://localhost/wasm/wasm_exec.js", nil))
	if recorder.Header().Get("Cache-Control") != "no-cache" {
		t.Fatal("stable runtime cached permanently")
	}
}

func TestStaticNeverServesDotSegments(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{".git", "assets", ".well-known"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string]string{
		".git/config":   "GIT-SECRET",
		".git/HEAD":     "ref: refs/heads/main",
		".env":          "API_KEY=secret",
		"assets/app.js": "app",
		".well-known/x": "acme",
		"index.html":    "<html>index</html>",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(name)), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	server := NewWebServer()
	defer server.Close()
	server.Static = root
	handler := server.Handler()

	for _, path := range []string{"/.git/config", "/.git/HEAD", "/.env", "/.well-known/x"} {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest("GET", "http://localhost"+path, nil))
		if recorder.Code != 404 {
			t.Fatalf("%s status=%d body=%q, want 404", path, recorder.Code, recorder.Body.String())
		}
		if strings.Contains(recorder.Body.String(), "SECRET") || strings.Contains(recorder.Body.String(), "refs/heads") {
			t.Fatalf("%s leaked file contents", path)
		}
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest("GET", "http://localhost/assets/app.js", nil))
	if recorder.Code != 200 || recorder.Body.String() != "app" {
		t.Fatalf("normal asset blocked: status=%d body=%q", recorder.Code, recorder.Body.String())
	}
}
