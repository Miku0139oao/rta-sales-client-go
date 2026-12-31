package rtasales

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

func TestCIPinsPatchedGoInsteadOfGoModPatchZero(t *testing.T) {
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("locate test file")
	}
	raw, err := os.ReadFile(filepath.Join(filepath.Dir(thisFile), "..", ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	mod, err := os.ReadFile(filepath.Join(filepath.Dir(thisFile), "..", "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	goDirective := regexp.MustCompile(`(?m)^go (\d+)\.(\d+)\.(\d+)`).FindStringSubmatch(string(mod))
	if goDirective == nil {
		t.Fatal("go.mod must pin a full patch toolchain so stdlib CVEs stay closed")
	}
	goVersion := goDirective[1] + "." + goDirective[2] + "." + goDirective[3]
	if strings.Contains(text, "go-version-file:") {
		t.Fatal("ci.yml must pin a patched toolchain instead of trusting go-version-file")
	}
	if !strings.Contains(text, `GO_VERSION: "`+goVersion+`"`) {
		t.Fatalf("ci.yml must pin GO_VERSION: %q so it matches go.mod", goVersion)
	}
	job := regexp.MustCompile(`(?ms)^  vulnerability-scan:\s*\n(.*?)(?:^  [a-zA-Z0-9_-]+:|\z)`).FindStringSubmatch(text)
	if len(job) != 2 || strings.Contains(job[1], "github.event_name != 'pull_request'") {
		t.Fatal("ci.yml vulnerability scan must run on pull requests")
	}
}
