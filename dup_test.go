package ytlarn_test

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// jscpdVersion is pinned so every machine and CI run checks the same way.
const jscpdVersion = "5.4.3"

// TestNoDuplicateCode runs jscpd (settings in .jscpd.json) on every
// `go test ./...`. Any copied block fails the test and is listed, so it is
// noticed and merged while the change is still fresh.
func TestNoDuplicateCode(t *testing.T) {
	if os.Getenv("YTL_SKIP_JSCPD") == "1" {
		t.Skip("YTL_SKIP_JSCPD=1")
	}
	npx, err := exec.LookPath("npx")
	if err != nil {
		t.Fatal("jscpd needs Node.js (npx); install it, or set YTL_SKIP_JSCPD=1 to skip this check")
	}
	out, err := exec.Command(npx, "-y", "jscpd@"+jscpdVersion, "-c", ".jscpd.json", ".").CombinedOutput()
	report := string(out)
	if err != nil {
		var clones []string
		for _, line := range strings.Split(report, "\n") {
			l := strings.TrimSpace(line)
			if strings.HasPrefix(l, "Clone found") || strings.HasPrefix(l, "- ") || strings.HasSuffix(l, "]") || strings.HasPrefix(l, "ERROR") {
				clones = append(clones, l)
			}
		}
		if len(clones) == 0 {
			clones = []string{report}
		}
		t.Fatalf("duplicated code; merge each pair below into one function:\n%s", strings.Join(clones, "\n"))
	}
	if !strings.Contains(report, "Found 0 clones") {
		t.Fatalf("jscpd did not report its result:\n%s", report)
	}
}
