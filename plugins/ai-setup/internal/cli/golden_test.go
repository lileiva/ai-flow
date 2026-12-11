package cli_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

const sourceDateEpoch = "SOURCE_DATE_EPOCH"

// generatedAt runs an offline audit of an empty repo with env and returns
// the report's generatedAt.
func generatedAt(t *testing.T, env ...string) string {
	t.Helper()
	var report struct {
		GeneratedAt string `json:"generatedAt"`
	}
	b := auditWithEnv(t, t.TempDir(), env, "--offline")
	if err := json.Unmarshal(b, &report); err != nil {
		t.Fatalf("report = %q, want JSON: %v", b, err)
	}
	return report.GeneratedAt
}

func TestGeneratedAtFromSourceDateEpoch(t *testing.T) {
	if got := generatedAt(t, sourceDateEpoch+"=0"); got != "1970-01-01T00:00:00Z" {
		t.Errorf("generatedAt = %q, want %q", got, "1970-01-01T00:00:00Z")
	}
}

func TestGeneratedAtDefaultsToNowUTC(t *testing.T) {
	before := time.Now().UTC().Truncate(time.Second)
	got := generatedAt(t, sourceDateEpoch+"=")
	after := time.Now().UTC()

	at, err := time.Parse(time.RFC3339, got)
	if err != nil || !strings.HasSuffix(got, "Z") {
		t.Fatalf("generatedAt = %q, want RFC 3339 in UTC: %v", got, err)
	}
	if at.Before(before) || at.After(after) {
		t.Errorf("generatedAt = %q, want the run time, between %s and %s", got, before.Format(time.RFC3339), after.Format(time.RFC3339))
	}
}

func TestGeneratedAtInvalidSourceDateEpochExits2(t *testing.T) {
	for _, value := range []string{"yesterday", "1.5", "-1", "253402300800"} {
		t.Run(value, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "r.json")
			got := runIn(t, t.TempDir(), []string{sourceDateEpoch + "=" + value}, "audit", t.TempDir(), "--offline", "--json", out)

			assertExit2(t, got, sourceDateEpoch)
			if !strings.Contains(got.stderr, value) {
				t.Errorf("stderr = %q, want it to quote %q", got.stderr, value)
			}
			if _, err := os.Stat(out); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("report %s: err = %v, want no report written", out, err)
			}
		})
	}
}

func TestGeneratedAtLatestSourceDateEpoch(t *testing.T) {
	if got := generatedAt(t, sourceDateEpoch+"=253402300799"); got != "9999-12-31T23:59:59Z" {
		t.Errorf("generatedAt = %q, want %q", got, "9999-12-31T23:59:59Z")
	}
}

var update = flag.Bool("update", false, "rewrite the golden reports in testdata/golden from the current audit")

const (
	goldenRepo   = "testdata/golden/repo"
	goldenReport = "testdata/golden/report.json"
)

func TestGoldenReportByteEqual(t *testing.T) {
	got := auditWithEnv(t, copyFixture(t, goldenRepo), []string{sourceDateEpoch + "=0"}, "--offline")

	if *update {
		if err := os.WriteFile(goldenReport, got, 0o644); err != nil {
			t.Fatalf("updating %s: %v", goldenReport, err)
		}
	}
	want, err := os.ReadFile(goldenReport)
	if err != nil {
		t.Fatalf("reading %s (run with -update to create it): %v", goldenReport, err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("audit of %s differs from %s (run with -update after reviewing):\n%s", goldenRepo, goldenReport, got)
	}
}

var generatedAtLine = regexp.MustCompile(`"generatedAt": "[^"]*"`)

func TestTwoRunsIdenticalExceptGeneratedAt(t *testing.T) {
	now := []string{sourceDateEpoch + "="}
	first := auditWithEnv(t, copyFixture(t, goldenRepo), now, "--offline")
	second := auditWithEnv(t, copyFixture(t, goldenRepo), now, "--offline")

	if !generatedAtLine.Match(first) {
		t.Fatalf("report has no generatedAt line:\n%s", first)
	}
	first = generatedAtLine.ReplaceAll(first, nil)
	second = generatedAtLine.ReplaceAll(second, nil)
	if !bytes.Equal(first, second) {
		t.Errorf("two audits of copies of %s differ beyond generatedAt:\n%s\n---\n%s", goldenRepo, first, second)
	}
}
