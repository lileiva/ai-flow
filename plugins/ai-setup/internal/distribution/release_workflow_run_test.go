package distribution_test

import (
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/version"
)

const releaseTag = "ai-setup--v" + version.Version

// jobRun plays the part of a GitHub runner for the release jobs' run steps:
// dir stands for plugins/ai-setup, the jobs' working directory, and the
// pushed tag is releaseTag.
type jobRun struct {
	dir, temp string
	// contexts answers the ${{ }} expressions in a step's env.
	contexts map[string]string
	// env is added after the runner's own variables.
	env []string
}

func newJobRun(t *testing.T) jobRun {
	return jobRun{
		dir:  t.TempDir(),
		temp: t.TempDir(),
		contexts: map[string]string{
			"github.token":      "test-token",
			"github.repository": "example-org/ai-flow",
		},
		env: []string{"GITHUB_REF_NAME=" + releaseTag},
	}
}

func (r jobRun) withEnv(env ...string) jobRun {
	r.env = append(slices.Clone(r.env), env...)
	return r
}

func (r jobRun) step(t *testing.T, s actionStep) scriptRun {
	t.Helper()
	return runBash(t, s, r.dir, append([]string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + r.temp,
		"RUNNER_TEMP=" + r.temp,
	}, append(resolveEnv(t, s.Env, r.contexts), r.env...)...))
}

func (r jobRun) write(t *testing.T, name, content string) {
	t.Helper()
	path := filepath.Join(r.dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func jobStep(t *testing.T, job workflowJob, id string) actionStep {
	t.Helper()
	i := firstStep(job.Steps, withID(id))
	if i < 0 {
		t.Fatalf("no step with id %q", id)
	}
	return job.Steps[i]
}

func (r jobRun) output(got scriptRun) string { return got.stdout + got.stderr }

// versioned gives the plugin the real plugin.json and version.go saying
// plugin and code, and release/checksums.json for sums.
func (r jobRun) versioned(t *testing.T, plugin, code, sums string) {
	t.Helper()
	manifest := readText(t, "../../.claude-plugin/plugin.json")
	r.write(t, ".claude-plugin/plugin.json", strings.Replace(manifest, `"version": "`+version.Version+`"`, `"version": "`+plugin+`"`, 1))
	source := readText(t, "../version/version.go")
	r.write(t, "internal/version/version.go", strings.Replace(source, `"`+version.Version+`"`, `"`+code+`"`, 1))
	if sums == "" {
		return
	}
	hashes := slices.Repeat([]string{strings.Repeat("0", 64)}, len(releaseTargets))
	checksums := renderedChecksums(sums, hashes)
	assertReleaseChecksums(t, []byte(checksums), sums)
	r.write(t, "release/checksums.json", checksums)
}

// The tag names the version being released; every place that states the
// version must agree before anything is built.
func TestReleaseVersionCheck(t *testing.T) {
	build := readWorkflow(t, releaseWorkflowFile).Jobs["build"]
	check := jobStep(t, build, "version")
	if c, b := firstStep(build.Steps, withID("version")), runIndex(build, releaseBuild); c > b {
		t.Errorf("version check at step %d, build at step %d, want the check first", c, b)
	}
	v := version.Version

	t.Run("all agree", func(t *testing.T) {
		r := newJobRun(t)
		r.versioned(t, v, v, v)

		got := r.step(t, check)

		if got.exit != 0 {
			t.Errorf("exit = %d, want 0 (output %q)", got.exit, r.output(got))
		}
	})
	for _, tc := range []struct {
		name, tag, plugin, code, sums, blamed, says string
	}{
		{"tag of another version", "ai-setup--v9.9.9", v, v, v, ".claude-plugin/plugin.json", v},
		{"plugin.json", releaseTag, "9.9.9", v, v, ".claude-plugin/plugin.json", "9.9.9"},
		{"version.go", releaseTag, v, "9.9.9", v, "internal/version/version.go", "9.9.9"},
		{"checksums.json", releaseTag, v, v, "9.9.9", "release/checksums.json", "9.9.9"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newJobRun(t).withEnv("GITHUB_REF_NAME=" + tc.tag)
			r.versioned(t, tc.plugin, tc.code, tc.sums)

			got := r.step(t, check)

			if got.exit == 0 {
				t.Errorf("exit = 0, want != 0")
			}
			for _, want := range []string{tc.tag, tc.blamed, tc.says} {
				if !strings.Contains(r.output(got), want) {
					t.Errorf("output = %q, want it to name %q", r.output(got), want)
				}
			}
		})
	}
	t.Run("no release/checksums.json", func(t *testing.T) {
		r := newJobRun(t)
		r.versioned(t, v, v, "")

		got := r.step(t, check)

		if got.exit == 0 {
			t.Errorf("exit = 0, want != 0")
		}
		if !strings.Contains(r.output(got), "release/checksums.json") {
			t.Errorf("output = %q, want it to name release/checksums.json", r.output(got))
		}
	})
}

// withGh puts a gh stub first on PATH: it logs each call to the returned
// log, one line per call with the arguments separated by \x1f, and answers
// `gh release view` as view says: "exists", "missing" or anything else for
// an API error. `gh api` prints the file STUB_GH_API names, or fails
// without it.
func (r jobRun) withGh(t *testing.T, view string) (jobRun, string) {
	t.Helper()
	stubs := filepath.Join(r.temp, "gh-stub")
	log := filepath.Join(r.temp, "gh.log")
	writeExecutable(t, filepath.Join(stubs, "gh"), `#!/bin/sh
printf '%s\037' "$@" >> '`+log+`'
echo >> '`+log+`'
if [ "$1" = api ]; then
	[ -n "$STUB_GH_API" ] || { echo "HTTP 403: Resource not accessible by integration" >&2; exit 1; }
	cat "$STUB_GH_API"
	exit
fi
[ "$1 $2" = "release view" ] || exit 0
case $STUB_GH_VIEW in
exists) echo "title:	ai-setup" ;;
missing) echo "release not found" >&2; exit 1 ;;
*) echo "HTTP 401: Bad credentials (https://api.github.com/graphql)" >&2; exit 1 ;;
esac
`)
	return r.withEnv("PATH="+stubs+string(os.PathListSeparator)+os.Getenv("PATH"), "STUB_GH_VIEW="+view), log
}

// Release assets are never replaced: publishing stops when the release
// exists, or when gh cannot tell whether it does.
func TestReleaseNoClobberAndExistenceGuard(t *testing.T) {
	publish := readWorkflow(t, releaseWorkflowFile).Jobs["publish"]
	guard := jobStep(t, publish, "not-published")
	if g, c := firstStep(publish.Steps, withID("not-published")), runIndex(publish, releaseCreate); c < 0 || g > c {
		t.Errorf("guard at step %d, release created at step %d, want the guard first", g, c)
	}
	src := readText(t, releaseWorkflowFile)
	for _, rewrite := range []string{"--clobber", "gh release upload", "gh release edit", "gh release delete"} {
		if strings.Contains(src, rewrite) {
			t.Errorf("workflow contains %q, want published assets left alone", rewrite)
		}
	}

	for _, tc := range []struct {
		view   string
		passes bool
		says   string
	}{
		{"missing", true, ""},
		{"exists", false, "already exists"},
		{"unauthorized", false, "Bad credentials"},
	} {
		t.Run(tc.view, func(t *testing.T) {
			r, log := newJobRun(t).withGh(t, tc.view)

			got := r.step(t, guard)

			if passes := got.exit == 0; passes != tc.passes {
				t.Errorf("exit = %d, want passing %v (output %q)", got.exit, tc.passes, r.output(got))
			}
			if !strings.Contains(r.output(got), tc.says) {
				t.Errorf("output = %q, want it to contain %q", r.output(got), tc.says)
			}
			if calls := ghCalls(t, log); len(calls) != 1 || !slices.Equal(calls[0][:3], []string{"release", "view", releaseTag}) {
				t.Errorf("gh calls = %q, want one release view %s", calls, releaseTag)
			}
		})
	}
}

// ghCalls reads the stub's log: the arguments of each gh call.
func ghCalls(t *testing.T, log string) [][]string {
	t.Helper()
	var calls [][]string
	for _, line := range strings.Split(strings.TrimSuffix(readText(t, log), "\n"), "\n") {
		calls = append(calls, strings.Split(strings.TrimSuffix(line, "\x1f"), "\x1f"))
	}
	return calls
}

// withDist fills dist/ as the build job leaves it: the five assets,
// SHA256SUMS and checksums.json.
func (r jobRun) withDist(t *testing.T) {
	t.Helper()
	for _, asset := range append(releaseAssets(version.Version), "SHA256SUMS", "checksums.json") {
		r.write(t, filepath.Join("dist", asset), asset+"\n")
	}
}

const releaseNotes = "release-notes.md"

// The release carries exactly the five binaries and SHA256SUMS, from the
// pushed tag only, and never takes "latest" from ai-flow's releases.
func TestReleaseLatestFalseVerifyTag(t *testing.T) {
	publish := readWorkflow(t, releaseWorkflowFile).Jobs["publish"]
	i := runIndex(publish, releaseCreate)
	if i < 0 {
		t.Fatalf("no publish step runs %s", releaseCreate)
	}
	r, log := newJobRun(t).withGh(t, "missing")
	r.withDist(t)

	got := r.step(t, publish.Steps[i])

	if got.exit != 0 {
		t.Fatalf("exit = %d, want 0 (output %q)", got.exit, r.output(got))
	}
	calls := ghCalls(t, log)
	if len(calls) != 1 {
		t.Fatalf("gh calls = %q, want one release create", calls)
	}
	args := calls[0]
	if !slices.Equal(args[:3], []string{"release", "create", releaseTag}) {
		t.Errorf("gh %q, want release create %s", args, releaseTag)
	}
	var assets []string
	for _, arg := range args[3:] {
		if strings.HasPrefix(arg, "dist/") {
			assets = append(assets, arg)
		}
	}
	want := []string{"dist/SHA256SUMS"}
	for _, asset := range releaseAssets(version.Version) {
		want = append(want, "dist/"+asset)
	}
	slices.Sort(assets)
	slices.Sort(want)
	if !slices.Equal(assets, want) {
		t.Errorf("assets = %q, want %q", assets, want)
	}
	for flag, value := range map[string]string{
		"--title":      "ai-setup v" + version.Version,
		"--notes-file": filepath.Join(r.temp, releaseNotes),
	} {
		if j := slices.Index(args, flag); j < 0 || j+1 == len(args) || args[j+1] != value {
			t.Errorf("gh %q, want %s %q", args, flag, value)
		}
	}
	for _, flag := range []string{"--latest=false", "--verify-tag"} {
		if !slices.Contains(args, flag) {
			t.Errorf("gh %q, want %s", args, flag)
		}
	}
}

const changelogWithTwoReleases = "# Changelog\n\n## [" + version.Version + "] - 2026-12-20\n\n- First release.\n- Audit and ratchet.\n\n## [0.0.9] - 2026-01-01\n\n- Older notes.\n"

// The release notes are the plugin changelog's section for the tag.
func TestReleaseNotesFromChangelog(t *testing.T) {
	publish := readWorkflow(t, releaseWorkflowFile).Jobs["publish"]
	notes := jobStep(t, publish, "notes")
	if n, c := firstStep(publish.Steps, withID("notes")), runIndex(publish, releaseCreate); c < 0 || n > c {
		t.Errorf("notes at step %d, release created at step %d, want the notes first", n, c)
	}

	t.Run("section of the tag", func(t *testing.T) {
		r := newJobRun(t)
		r.write(t, "CHANGELOG.md", changelogWithTwoReleases)

		got := r.step(t, notes)

		if got.exit != 0 {
			t.Fatalf("exit = %d, want 0 (output %q)", got.exit, r.output(got))
		}
		written := readText(t, filepath.Join(r.temp, releaseNotes))
		if !strings.Contains(written, "- First release.\n- Audit and ratchet.\n") {
			t.Errorf("notes = %q, want the %s section", written, version.Version)
		}
		for _, other := range []string{"## [", "Older notes"} {
			if strings.Contains(written, other) {
				t.Errorf("notes = %q, want nothing of %q", written, other)
			}
		}
	})
	t.Run("no section for the tag", func(t *testing.T) {
		r := newJobRun(t).withEnv("GITHUB_REF_NAME=ai-setup--v9.9.9")
		r.write(t, "CHANGELOG.md", changelogWithTwoReleases)

		got := r.step(t, notes)

		if got.exit == 0 {
			t.Errorf("exit = 0, want != 0")
		}
		for _, want := range []string{"CHANGELOG.md", "9.9.9"} {
			if !strings.Contains(r.output(got), want) {
				t.Errorf("output = %q, want it to name %q", r.output(got), want)
			}
		}
	})
}

// hostTarget is this machine's release target, e.g. darwin_arm64.
func hostTarget() string {
	target := runtime.GOOS + "_" + runtime.GOARCH
	if runtime.GOOS == "windows" {
		target += ".exe"
	}
	return target
}

// withSmokeBinary puts binary in dist/ under target's asset name, as the
// smoke job downloads it, and makes target the matrix entry.
func (r jobRun) withSmokeBinary(t *testing.T, target, binary string) jobRun {
	t.Helper()
	copyFile(t, binary, filepath.Join(r.dir, "dist", "ai-setup_"+version.Version+"_"+target), 0o644)
	if err := os.MkdirAll(filepath.Join(r.dir, "internal", "cli", "testdata", "golden", "repo"), 0o755); err != nil {
		t.Fatal(err)
	}
	r.contexts = maps.Clone(r.contexts)
	r.contexts["matrix.target"] = target
	return r
}

// fakeSmokeBinary answers --version with versionLine and exits with
// auditExit for anything else.
func fakeSmokeBinary(t *testing.T, versionLine string, auditExit int) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ai-setup")
	writeExecutable(t, path, "#!/bin/sh\n[ \"$1\" = --version ] || exit "+strconv.Itoa(auditExit)+"\necho '"+versionLine+"'\n")
	return path
}

// The smoke test runs the downloaded binary itself: it must report the
// tag's version and its own platform, and audit a repository.
func TestReleaseSmokeRunsTheTargetBinary(t *testing.T) {
	smoke := jobStep(t, readWorkflow(t, releaseWorkflowFile).Jobs["smoke"], "smoke")
	platform := runtime.GOOS + "/" + runtime.GOARCH

	t.Run("binary of the target", func(t *testing.T) {
		bin, err := testBinary()
		if err != nil {
			t.Fatalf("building ai-setup: %v", err)
		}
		r := newJobRun(t).withSmokeBinary(t, hostTarget(), bin)

		got := r.step(t, smoke)

		if got.exit != 0 {
			t.Errorf("exit = %d, want 0 (output %q)", got.exit, r.output(got))
		}
	})
	for _, tc := range []struct {
		name, versionLine string
		auditExit         int
		says              string
	}{
		{"another version", "ai-setup 9.9.9 (go1.27.5 " + platform + ")", 0, "9.9.9"},
		{"another platform", "ai-setup " + version.Version + " (go1.27.5 plan9/386)", 0, "plan9/386"},
		{"audit fails", "ai-setup " + version.Version + " (go1.27.5 " + platform + ")", 2, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newJobRun(t).withSmokeBinary(t, hostTarget(), fakeSmokeBinary(t, tc.versionLine, tc.auditExit))

			got := r.step(t, smoke)

			if got.exit == 0 {
				t.Errorf("exit = 0, want != 0")
			}
			if !strings.Contains(r.output(got), tc.says) {
				t.Errorf("output = %q, want it to contain %q", r.output(got), tc.says)
			}
		})
	}
}

// withJobsAPI is withGh whose `gh api` answers with pages, the run's jobs
// as the Actions API lists them; without pages it fails.
func (r jobRun) withJobsAPI(t *testing.T, pages ...string) (jobRun, string) {
	t.Helper()
	r.contexts = maps.Clone(r.contexts)
	r.contexts["github.run_id"] = "4242"
	r.contexts["github.run_attempt"] = "2"
	r, log := r.withGh(t, "missing")
	if len(pages) == 0 {
		return r, log
	}
	answer := filepath.Join(t.TempDir(), "jobs-api-answer.json")
	if err := os.WriteFile(answer, []byte(strings.Join(pages, "")), 0o644); err != nil {
		t.Fatal(err)
	}
	return r.withEnv("STUB_GH_API=" + answer), log
}

// jobsPage is one page of a run's jobs: build, which ran, and the
// darwin_arm64 smoke with steps, a JSON value, as its step list.
func jobsPage(darwinSteps string) string {
	return `{"total_count":2,"jobs":[` +
		`{"id":101,"name":"build","status":"completed","conclusion":"success","steps":[{"name":"Set up job","status":"completed","conclusion":"success","number":1}]},` +
		`{"id":102,"name":"` + darwinSmokeJob + `","status":"completed","conclusion":"cancelled","steps":` + darwinSteps + `}]}`
}

const otherJobsPage = `{"total_count":2,"jobs":[{"id":103,"name":"smoke (ubuntu-24.04, linux_amd64)","status":"completed","conclusion":"success","steps":[]}]}`

// A cancelled darwin_arm64 smoke lets the release out only when the job
// never ran a step, that is never got a runner; one cancelled after it
// started (a timeout, a person) stops it, as does any doubt.
func TestReleaseDarwinArm64UnstartedCheck(t *testing.T) {
	w := readWorkflow(t, releaseWorkflowFile)
	publish := w.Jobs["publish"]
	check := jobStep(t, publish, "darwin-unstarted")
	if check.If != darwinUnstarted {
		t.Errorf("check if = %q, want %q", check.If, darwinUnstarted)
	}
	// The API lists a job without a name under its id, which the check looks up.
	if name := w.Jobs[darwinSmokeJob].Name; name != "" || check.Env["SMOKE_JOB"] != darwinSmokeJob {
		t.Errorf("%s name = %q and check SMOKE_JOB = %q, want no name and SMOKE_JOB %s", darwinSmokeJob, name, check.Env["SMOKE_JOB"], darwinSmokeJob)
	}
	c := firstStep(publish.Steps, withID("darwin-unstarted"))
	if a := firstStep(publish.Steps, usesAction("actions/attest-build-provenance")); a < 0 || c > a {
		t.Errorf("check at step %d, attestation at step %d, want the check first", c, a)
	}

	for _, tc := range []struct {
		name   string
		pages  []string
		passes bool
		says   string
	}{
		{"no step ran", []string{jobsPage("[]")}, true, ""},
		{"no step ran, on a later page", []string{otherJobsPage, jobsPage("[]")}, true, ""},
		{"steps ran", []string{jobsPage(`[{"name":"Set up job","status":"completed","conclusion":"success","number":1},{"name":"Run actions/checkout","status":"completed","conclusion":"cancelled","number":2}]`)}, false, "2 steps"},
		{"no step list", []string{jobsPage("null")}, false, darwinSmokeJob},
		{"job missing", []string{otherJobsPage}, false, darwinSmokeJob},
		{"API error", nil, false, "Resource not accessible"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, log := newJobRun(t).withJobsAPI(t, tc.pages...)

			got := r.step(t, check)

			if passes := got.exit == 0; passes != tc.passes {
				t.Errorf("exit = %d, want passing %v (output %q)", got.exit, tc.passes, r.output(got))
			}
			if !strings.Contains(r.output(got), tc.says) {
				t.Errorf("output = %q, want it to contain %q", r.output(got), tc.says)
			}
			want := []string{"api", "--paginate", "repos/example-org/ai-flow/actions/runs/4242/attempts/2/jobs?per_page=100"}
			if calls := ghCalls(t, log); len(calls) != 1 || !slices.Equal(calls[0], want) {
				t.Errorf("gh calls = %q, want %q", calls, want)
			}
		})
	}
}

// A release published without the darwin_arm64 smoke says so in its notes
// and warns in the run.
func TestReleaseNotesSayDarwinArm64WasNotSmoked(t *testing.T) {
	publish := readWorkflow(t, releaseWorkflowFile).Jobs["publish"]
	note := jobStep(t, publish, "darwin-unstarted-note")
	if note.If != darwinUnstarted {
		t.Errorf("note if = %q, want %q", note.If, darwinUnstarted)
	}
	i := firstStep(publish.Steps, withID("darwin-unstarted-note"))
	if n, c := firstStep(publish.Steps, withID("notes")), runIndex(publish, releaseCreate); i < n || i > c {
		t.Errorf("note at step %d, want it between the notes (%d) and the release (%d)", i, n, c)
	}
	r := newJobRun(t)
	notes := filepath.Join(r.temp, releaseNotes)
	if err := os.WriteFile(notes, []byte("- First release.\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	got := r.step(t, note)

	if got.exit != 0 {
		t.Fatalf("exit = %d, want 0 (output %q)", got.exit, r.output(got))
	}
	const line = "darwin_arm64 smoke test did not run (no runner available); the binary is verified by checksum."
	if written := readText(t, notes); written != "- First release.\n\n"+line+"\n" {
		t.Errorf("notes = %q, want the notes followed by %q", written, line)
	}
	if !strings.Contains(got.stdout, "::warning::"+line) {
		t.Errorf("stdout = %q, want a warning saying %q", got.stdout, line)
	}
}
