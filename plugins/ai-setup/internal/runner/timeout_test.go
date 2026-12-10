package runner

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestRunOneTimeoutKillsGroup(t *testing.T) {
	spec := scriptSpec(t, "sleep.sh")
	spec.Timeout = time.Second

	start := time.Now()
	got := RunOne(context.Background(), spec)
	elapsed := time.Since(start)

	if elapsed >= 3*time.Second {
		t.Errorf("elapsed = %.1fs, want < 3s", elapsed.Seconds())
	}
	assertErrorResult(t, spec, got)
	if !strings.Contains(got.Summary, "timeout after 1s") {
		t.Errorf("summary = %q, want it to contain %q", got.Summary, "timeout after 1s")
	}
}

func TestRunOneDefaultTimeout60(t *testing.T) {
	cases := []struct {
		name string
		spec Spec
		want time.Duration
	}{
		{"unset", Spec{}, 60 * time.Second},
		{"from manifest", Spec{Timeout: 5 * time.Second}, 5 * time.Second},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.spec.timeout(); got != c.want {
				t.Errorf("timeout() = %v, want %v", got, c.want)
			}
		})
	}
}
