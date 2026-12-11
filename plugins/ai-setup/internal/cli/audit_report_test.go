package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// auditRaw runs audit on repo with --json into a temporary file and returns
// the report bytes.
func auditRaw(t *testing.T, repo string, args ...string) []byte {
	t.Helper()
	out := filepath.Join(t.TempDir(), "r.json")
	got := runIn(t, t.TempDir(), nil, append([]string{"audit", repo, "--offline", "--json", out}, args...)...)
	if got.exit != 0 {
		t.Fatalf("exit = %d, want 0\nstderr: %s", got.exit, got.stderr)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("reading report: %v", err)
	}
	return b
}

func TestAuditReportHasScore(t *testing.T) {
	var report struct {
		Score *struct {
			Offline *struct {
				Total json.RawMessage `json:"total"`
			} `json:"offline"`
		} `json:"score"`
	}
	b := auditRaw(t, copyFixture(t, failFixtureRepo))
	if err := json.Unmarshal(b, &report); err != nil {
		t.Fatalf("report = %q, want JSON: %v", b, err)
	}

	if report.Score == nil || report.Score.Offline == nil || report.Score.Offline.Total == nil {
		t.Fatalf("score missing from report:\n%s", b)
	}
}
