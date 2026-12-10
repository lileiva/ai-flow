package runner

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
)

const missingBinary = "ai-setup-definitely-missing"

func TestRequiresMissingBinaryUnavailable(t *testing.T) {
	spec := scriptSpec(t, "env.sh")
	spec.Requires = []string{missingBinary}

	got := RunOne(context.Background(), spec)

	if got.Status != model.StatusUnavailable {
		t.Fatalf("status = %q, want %q", got.Status, model.StatusUnavailable)
	}
}

func assertUnavailable(t *testing.T, spec Spec, got model.Result, requirement string) {
	t.Helper()
	if got.Status != model.StatusUnavailable {
		t.Fatalf("status = %q, want %q (summary: %s)", got.Status, model.StatusUnavailable, got.Summary)
	}
	if got.Score != nil {
		t.Errorf("score = %v, want nil", *got.Score)
	}
	if want := "missing requirement: " + requirement; got.Summary != want {
		t.Errorf("summary = %q, want %q", got.Summary, want)
	}
	if _, err := os.Stat(filepath.Join(spec.Repo, "marker")); err == nil {
		t.Errorf("marker exists, want check not executed")
	}
}

func assertRan(t *testing.T, spec Spec, got model.Result) {
	t.Helper()
	if got.Status != model.StatusPass {
		t.Fatalf("status = %q, want %q (summary: %s)", got.Status, model.StatusPass, got.Summary)
	}
	if _, err := os.Stat(filepath.Join(spec.Repo, "marker")); err != nil {
		t.Errorf("marker missing, want check executed: %v", err)
	}
}

func markerSpec(t *testing.T, offline bool, requires ...string) Spec {
	t.Helper()
	spec := scriptSpec(t, "marker.sh")
	spec.Offline = offline
	spec.Requires = requires
	return spec
}

func TestRequiresMissingNotExecuted(t *testing.T) {
	spec := markerSpec(t, false, "sh", missingBinary)

	got := RunOne(context.Background(), spec)

	assertUnavailable(t, spec, got, missingBinary)
}

func TestRequiresNetworkOfflineUnavailable(t *testing.T) {
	spec := markerSpec(t, true, "network")

	got := RunOne(context.Background(), spec)

	assertUnavailable(t, spec, got, "network")
}

func TestRequiresNetworkOnlineRuns(t *testing.T) {
	spec := markerSpec(t, false, "network")

	got := RunOne(context.Background(), spec)

	assertRan(t, spec, got)
}

// stubOnPath puts an executable named name first on the runner's PATH.
func stubOnPath(t *testing.T, name string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestRequiresGhOfflineUnavailable(t *testing.T) {
	stubOnPath(t, "gh")
	spec := markerSpec(t, true, "gh")

	got := RunOne(context.Background(), spec)

	assertUnavailable(t, spec, got, "gh")
}

func TestRequiresGhOnlineRuns(t *testing.T) {
	stubOnPath(t, "gh")
	spec := markerSpec(t, false, "gh")

	got := RunOne(context.Background(), spec)

	assertRan(t, spec, got)
}

func TestRequiresSatisfiedRuns(t *testing.T) {
	spec := markerSpec(t, true, "sh")

	got := RunOne(context.Background(), spec)

	assertRan(t, spec, got)
}

func TestOfflineFlagHelper(t *testing.T) {
	cases := []struct {
		requires []string
		want     bool
	}{
		{nil, true},
		{[]string{"sh", "node"}, true},
		{[]string{"network"}, false},
		{[]string{"gh"}, false},
		{[]string{"git", "gh", "network"}, false},
	}
	for _, c := range cases {
		if got := IsOffline(c.requires); got != c.want {
			t.Errorf("IsOffline(%q) = %v, want %v", c.requires, got, c.want)
		}
	}
}

func TestEnvIsMinimal(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	spec := Spec{CheckID: envDumpCheck, Argv: []string{self}, Repo: t.TempDir(), Self: bin, Offline: true}

	got := RunOne(context.Background(), spec)

	if got.Status != model.StatusPass {
		t.Fatalf("status = %q, want %q (summary: %s)", got.Status, model.StatusPass, got.Summary)
	}
	var keys []string
	for k := range readEnv(t, filepath.Join(spec.Repo, "env.txt")) {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	want := []string{"AI_SETUP_BIN", "AI_SETUP_CHECK_ID", "AI_SETUP_OFFLINE", "AI_SETUP_OPTIONS", "AI_SETUP_REPO", "HOME", "PATH"}
	if !slices.Equal(keys, want) {
		t.Errorf("env keys = %q, want exactly %q", keys, want)
	}
}
