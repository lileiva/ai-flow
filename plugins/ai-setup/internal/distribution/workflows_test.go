package distribution_test

import (
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

const releaseWorkflowFile = "../../../../.github/workflows/ai-setup-release.yml"

type workflow struct {
	On          any               `yaml:"on"`
	Permissions map[string]string `yaml:"permissions"`
	Concurrency struct {
		Group            string `yaml:"group"`
		CancelInProgress bool   `yaml:"cancel-in-progress"`
	} `yaml:"concurrency"`
	Jobs map[string]workflowJob `yaml:"jobs"`
}

type workflowJob struct {
	Name           string            `yaml:"name"`
	RunsOn         string            `yaml:"runs-on"`
	Needs          []string          `yaml:"needs"`
	If             string            `yaml:"if"`
	TimeoutMinutes int               `yaml:"timeout-minutes"`
	Permissions    map[string]string `yaml:"permissions"`
	Env            map[string]string `yaml:"env"`
	Strategy       struct {
		Matrix struct {
			Include []matrixEntry `yaml:"include"`
			OS      []string      `yaml:"os"`
		} `yaml:"matrix"`
	} `yaml:"strategy"`
	Steps []actionStep `yaml:"steps"`
}

func readWorkflow(t *testing.T, path string) workflow {
	t.Helper()
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading workflow: %v", err)
	}
	var w workflow
	if err := yaml.Unmarshal(src, &w); err != nil {
		t.Fatalf("parsing %s: %v", path, err)
	}
	return w
}

// A plain v* tag is ai-flow's: its changelog test expects a root CHANGELOG
// entry for each one, so ai-setup releases only from its own tags.
func TestReleaseTriggerOnlyAISetupTags(t *testing.T) {
	w := readWorkflow(t, releaseWorkflowFile)

	want := map[string]any{"push": map[string]any{"tags": []any{"ai-setup--v*"}}}
	if !reflect.DeepEqual(w.On, want) {
		t.Errorf("on = %v, want %v", w.On, want)
	}
}

// runIndex is the position of the job's first step whose run contains
// command, or -1.
func runIndex(job workflowJob, command string) int {
	return firstStep(job.Steps, func(s actionStep) bool { return strings.Contains(s.Run, command) })
}

const (
	releaseBuild  = "sh scripts/release-build.sh build"
	releaseVerify = "sh scripts/release-build.sh verify"
	releaseCreate = `gh release create "$GITHUB_REF_NAME"`
)

// The committed checksums gate the release twice: right after the build,
// and again on the downloaded artifacts just before they are published.
func TestReleaseVerifyBeforePublish(t *testing.T) {
	w := readWorkflow(t, releaseWorkflowFile)
	build, publish := w.Jobs["build"], w.Jobs["publish"]

	for _, id := range []string{"smoke", darwinSmokeJob} {
		if needs := w.Jobs[id].Needs; !reflect.DeepEqual(needs, []string{"build"}) {
			t.Errorf("%s needs = %v, want [build]", id, needs)
		}
	}
	if want := []string{"build", "smoke", darwinSmokeJob}; !reflect.DeepEqual(publish.Needs, want) {
		t.Errorf("publish needs = %v, want %v", publish.Needs, want)
	}
	if b, v := runIndex(build, releaseBuild), runIndex(build, releaseVerify); b < 0 || v < b {
		t.Errorf("build job: %q at step %d and %q at step %d, want the build followed by verify", releaseBuild, b, releaseVerify, v)
	}
	if v, c := runIndex(publish, releaseVerify), runIndex(publish, releaseCreate); v < 0 || c < v {
		t.Errorf("publish job: %q at step %d and %q at step %d, want verify before the release is created", releaseVerify, v, releaseCreate, c)
	}
	if i := firstStep(publish.Steps, usesAction("actions/setup-go")); i >= 0 {
		t.Errorf("publish job sets up Go at step %d, want none: verify only hashes files", i)
	}
}

// release-build.sh is the only place that knows the build flags, so the
// checksums a developer commits and the assets CI publishes cannot drift.
func TestReleaseBuildsOnlyThroughScript(t *testing.T) {
	w := readWorkflow(t, releaseWorkflowFile)

	for id, job := range w.Jobs {
		for _, s := range job.Steps {
			for _, flag := range []string{"go build", "-ldflags", "-trimpath", "-buildvcs", "-buildid"} {
				if strings.Contains(s.Run, flag) {
					t.Errorf("job %q step %q runs %q, want builds only through scripts/release-build.sh", id, s.Name, flag)
				}
			}
		}
	}
}

// The publish job holds a write token: every action that runs in the
// workflow is pinned to a reviewed commit, and the ones the release needs
// are there.
func TestReleaseAllUsesPinned(t *testing.T) {
	w := readWorkflow(t, releaseWorkflowFile)

	for id, job := range w.Jobs {
		for _, s := range job.Steps {
			if s.Uses != "" && !pinnedUses.MatchString(s.Uses) {
				t.Errorf("job %q uses = %q, want owner/repo@<40 hex commit sha>", id, s.Uses)
			}
		}
	}
	for id, actions := range map[string][]string{
		"build":        {"actions/checkout", "actions/setup-go", "actions/upload-artifact"},
		"smoke":        {"actions/download-artifact"},
		darwinSmokeJob: {"actions/download-artifact"},
		"publish":      {"actions/checkout", "actions/download-artifact"},
	} {
		for _, name := range actions {
			if firstStep(w.Jobs[id].Steps, usesAction(name)) < 0 {
				t.Errorf("job %q does not use %s", id, name)
			}
		}
	}
}

// Only publish writes, and only what creating a release and attesting its
// assets needs; it reads the run's jobs to tell an unstarted darwin_arm64
// smoke from a failed one. build and smoke run with the read-only token.
func TestReleasePermissionsMinimal(t *testing.T) {
	w := readWorkflow(t, releaseWorkflowFile)

	if want := map[string]string{"contents": "read"}; !reflect.DeepEqual(w.Permissions, want) {
		t.Errorf("workflow permissions = %v, want %v", w.Permissions, want)
	}
	want := map[string]map[string]string{
		"build":        nil,
		"smoke":        nil,
		darwinSmokeJob: nil,
		"publish":      {"contents": "write", "id-token": "write", "attestations": "write", "actions": "read"},
	}
	if len(w.Jobs) != len(want) {
		t.Errorf("jobs = %v, want exactly build, smoke, %s and publish", reflect.ValueOf(w.Jobs).MapKeys(), darwinSmokeJob)
	}
	for id, permissions := range want {
		job, ok := w.Jobs[id]
		if !ok {
			t.Errorf("job %q missing", id)
			continue
		}
		if !reflect.DeepEqual(job.Permissions, permissions) {
			t.Errorf("job %q permissions = %v, want %v", id, job.Permissions, permissions)
		}
	}
}

// Each published binary gets a provenance attestation, made from the
// verified assets before the release exists.
func TestReleaseAttestation(t *testing.T) {
	publish := readWorkflow(t, releaseWorkflowFile).Jobs["publish"]

	i := firstStep(publish.Steps, usesAction("actions/attest-build-provenance"))
	if i < 0 {
		t.Fatalf("publish job does not use actions/attest-build-provenance")
	}
	if got := publish.Steps[i].With["subject-path"]; got != "plugins/ai-setup/dist/ai-setup_*" {
		t.Errorf("subject-path = %q, want the five binaries plugins/ai-setup/dist/ai-setup_*", got)
	}
	if v, c := runIndex(publish, releaseVerify), runIndex(publish, releaseCreate); i < v || i > c {
		t.Errorf("attestation at step %d, want it between verify (%d) and the release (%d)", i, v, c)
	}
}

// matrixEntry is a smoke job entry: a runner and the release target it runs.
type matrixEntry struct {
	Runner string `yaml:"runner"`
	Target string `yaml:"target"`
}

const (
	// darwinSmokeJob smokes darwin_arm64 outside the matrix: hosted macOS
	// arm64 runners are scarce, and a release may go out without this job
	// when it never got one.
	darwinSmokeJob    = "smoke-darwin-arm64"
	darwinSmokeTarget = "darwin_arm64"
	darwinUnstarted   = "${{ needs." + darwinSmokeJob + ".result == 'cancelled' }}"
)

// Each target's binary runs on a runner of that platform before anything
// is published: darwin_arm64 in its own job, the rest in the matrix.
func TestReleaseSmokeMatrix(t *testing.T) {
	w := readWorkflow(t, releaseWorkflowFile)
	smoke, darwin := w.Jobs["smoke"], w.Jobs[darwinSmokeJob]

	if smoke.RunsOn != "${{ matrix.runner }}" {
		t.Errorf("smoke runs-on = %q, want ${{ matrix.runner }}", smoke.RunsOn)
	}
	if darwin.RunsOn != "macos-15" {
		t.Errorf("%s runs-on = %q, want macos-15", darwinSmokeJob, darwin.RunsOn)
	}
	targets := []string{darwinSmokeTarget}
	for _, entry := range smoke.Strategy.Matrix.Include {
		if entry.Runner == "" {
			t.Errorf("matrix entry %+v has no runner", entry)
		}
		targets = append(targets, entry.Target)
	}
	slices.Sort(targets)
	if want := slices.Sorted(slices.Values(releaseTargets)); !slices.Equal(targets, want) {
		t.Errorf("matrix targets plus %s = %q, want each of %q once", darwinSmokeTarget, targets, releaseTargets)
	}
}

// The darwin_arm64 job runs the matrix's steps, with its target fixed.
func TestReleaseDarwinArm64SmokeMirrorsMatrix(t *testing.T) {
	w := readWorkflow(t, releaseWorkflowFile)
	smoke, darwin := w.Jobs["smoke"], w.Jobs[darwinSmokeJob]

	if len(darwin.Steps) != len(smoke.Steps) {
		t.Fatalf("%s has %d steps, want the matrix's %d", darwinSmokeJob, len(darwin.Steps), len(smoke.Steps))
	}
	for i, s := range smoke.Steps {
		want := s
		if target, ok := s.Env["TARGET"]; ok {
			if target != "${{ matrix.target }}" {
				t.Errorf("smoke step %d TARGET = %q, want ${{ matrix.target }}", i, target)
			}
			want.Env = maps.Clone(s.Env)
			want.Env["TARGET"] = darwinSmokeTarget
		}
		if !reflect.DeepEqual(darwin.Steps[i], want) {
			t.Errorf("%s step %d = %+v, want %+v", darwinSmokeJob, i, darwin.Steps[i], want)
		}
	}
}

// A smoke run that hangs fails instead of holding the release for hours.
func TestReleaseSmokeJobsTimeOut(t *testing.T) {
	w := readWorkflow(t, releaseWorkflowFile)

	for _, id := range []string{"smoke", darwinSmokeJob} {
		if m := w.Jobs[id].TimeoutMinutes; m < 1 || m > 30 {
			t.Errorf("%s timeout-minutes = %d, want 1 to 30", id, m)
		}
	}
}

// The release needs every smoke run to pass, except that darwin_arm64 may
// be cancelled: hosted macOS arm64 runners are sometimes never acquired.
// !cancelled() keeps a run a person cancelled from publishing.
func TestReleasePublishToleratesOnlyACancelledDarwinArm64Smoke(t *testing.T) {
	publish := readWorkflow(t, releaseWorkflowFile).Jobs["publish"]

	want := "${{ !cancelled() && needs.build.result == 'success' && needs.smoke.result == 'success' && " +
		"(needs." + darwinSmokeJob + ".result == 'success' || needs." + darwinSmokeJob + ".result == 'cancelled') }}"
	if publish.If != want {
		t.Errorf("publish if = %q, want %q", publish.If, want)
	}
}

// A tag name may hold shell syntax, so run scripts read GITHUB_REF_NAME and
// step env instead of having expressions pasted into them.
func TestReleaseRunsTakeNoExpressions(t *testing.T) {
	assertRunsTakeNoExpressions(t, readWorkflow(t, releaseWorkflowFile))
}

// assertRunsTakeNoExpressions fails for any run script holding a ${{ }}
// expression: event data such as a ref name may hold shell syntax, so it
// reaches scripts only through env.
func assertRunsTakeNoExpressions(t *testing.T, w workflow) {
	t.Helper()
	for id, job := range w.Jobs {
		for _, s := range job.Steps {
			if strings.Contains(s.Run, "${{") {
				t.Errorf("job %q step %q run contains an expression, want it passed through env:\n%s", id, s.Name, s.Run)
			}
		}
	}
}

// The tagged source is built and tested with the toolchain go.mod pins:
// setup-go installs exactly it and GOTOOLCHAIN=local stops go from fetching
// another.
func TestReleaseBuildTestsWithPinnedToolchain(t *testing.T) {
	build := readWorkflow(t, releaseWorkflowFile).Jobs["build"]

	if got := build.Env["GOTOOLCHAIN"]; got != "local" {
		t.Errorf("build env GOTOOLCHAIN = %q, want local", got)
	}
	assertSetupGoInstallsPinnedToolchain(t, "build", build)
	tests, upload := runIndex(build, "go test ./..."), firstStep(build.Steps, usesAction("actions/upload-artifact"))
	if v := runIndex(build, releaseVerify); tests < v || upload < tests {
		t.Errorf("go test at step %d, want it after verify (%d) and before the upload (%d)", tests, v, upload)
	}
}

// Every setup-go step, in either ai-setup workflow, installs go.mod's
// toolchain version outright, so no job runs another patch release.
func TestSetupGoInstallsPinnedToolchainEverywhere(t *testing.T) {
	for _, file := range []string{ciWorkflowFile, releaseWorkflowFile} {
		for id, job := range readWorkflow(t, file).Jobs {
			assertSetupGoPinned(t, filepath.Base(file)+" job "+id, job)
		}
	}
}

// assertSetupGoInstallsPinnedToolchain fails unless the job has setup-go and
// every setup-go step in it installs go.mod's toolchain.
func assertSetupGoInstallsPinnedToolchain(t *testing.T, id string, job workflowJob) {
	t.Helper()
	if assertSetupGoPinned(t, id, job) == 0 {
		t.Errorf("job %q has no actions/setup-go step", id)
	}
}

// assertSetupGoPinned checks that every setup-go step of the job names go.mod's
// toolchain version outright and returns how many it checked. go-version-file
// is refused: setup-go resolves it from the go directive, which installed an
// older patch release than the toolchain line pins.
func assertSetupGoPinned(t *testing.T, id string, job workflowJob) int {
	t.Helper()
	want := strings.TrimPrefix(pinnedToolchain(t), "go")
	checked := 0
	for i, s := range job.Steps {
		if !usesAction("actions/setup-go")(s) {
			continue
		}
		checked++
		if got := s.With["go-version"]; got != want {
			t.Errorf("%s setup-go step %d go-version = %q, want %q (go.mod toolchain)", id, i, got, want)
		}
		if file, ok := s.With["go-version-file"]; ok {
			t.Errorf("%s setup-go step %d go-version-file = %q, want none: it resolves the go directive, not the toolchain", id, i, file)
		}
	}
	return checked
}

// Two runs for one tag (a re-run, a re-push) queue instead of racing to
// create the same release, and neither is cancelled halfway through.
func TestReleaseOneRunPerTag(t *testing.T) {
	w := readWorkflow(t, releaseWorkflowFile)

	if !strings.Contains(w.Concurrency.Group, "${{ github.ref_name }}") {
		t.Errorf("concurrency group = %q, want one per tag (github.ref_name)", w.Concurrency.Group)
	}
	if w.Concurrency.CancelInProgress {
		t.Errorf("concurrency cancel-in-progress = true, want false")
	}
}

func TestReleaseCheckoutKeepsNoCredentials(t *testing.T) {
	assertCheckoutKeepsNoCredentials(t, readWorkflow(t, releaseWorkflowFile))
}

// assertCheckoutKeepsNoCredentials fails when a job keeps the token in
// .git/config, where a later step could read it.
func assertCheckoutKeepsNoCredentials(t *testing.T, w workflow) {
	t.Helper()
	for id, job := range w.Jobs {
		for _, s := range job.Steps {
			if usesAction("actions/checkout")(s) && s.With["persist-credentials"] != "false" {
				t.Errorf("job %q checkout persist-credentials = %q, want false", id, s.With["persist-credentials"])
			}
		}
	}
}
