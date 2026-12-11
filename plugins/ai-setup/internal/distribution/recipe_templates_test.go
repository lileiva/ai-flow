package distribution_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const (
	recipeTemplates    = "../../packs/*/recipes/*/templates/*.yml"
	secretScanTemplate = "../../packs/github-actions/recipes/secret-scanning/templates/secret-scan.yml"
	headExpression     = "github.event.pull_request.head.sha || github.sha"
)

func recipeTemplateFiles(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob(recipeTemplates)
	if err != nil || len(files) == 0 {
		t.Fatalf("recipe templates = %q (%v), want some", files, err)
	}
	return files
}

// The setup skill copies the templates into users' repositories, so they
// follow the rules of the plugin's own workflows: read-only token, actions
// pinned to a commit, inputs through env, no persisted credentials.
func TestRecipeTemplatesFollowWorkflowRules(t *testing.T) {
	for _, path := range recipeTemplateFiles(t) {
		t.Run(filepath.Base(path), func(t *testing.T) {
			w := readWorkflow(t, path)

			if want := map[string]string{"contents": "read"}; !reflect.DeepEqual(w.Permissions, want) {
				t.Errorf("permissions = %v, want %v", w.Permissions, want)
			}
			if len(w.Jobs) == 0 {
				t.Errorf("workflow has no jobs")
			}
			for id, job := range w.Jobs {
				for _, s := range job.Steps {
					if s.Uses != "" && !pinnedUses.MatchString(s.Uses) {
						t.Errorf("job %q uses = %q, want owner/repo@<40 hex commit sha>", id, s.Uses)
					}
				}
			}
			assertRunsTakeNoExpressions(t, w)
			assertCheckoutKeepsNoCredentials(t, w)
		})
	}
}

// gitleaks comes from a release pinned by version and hash.
func TestSecretScanTemplatePinsGitleaks(t *testing.T) {
	install := jobStep(t, readWorkflow(t, secretScanTemplate).Jobs["gitleaks"], "install")

	if !exactVersion.MatchString(install.Env["GITLEAKS_VERSION"]) {
		t.Errorf("GITLEAKS_VERSION = %q, want an exact vX.Y.Z", install.Env["GITLEAKS_VERSION"])
	}
	if !sha256Hex.MatchString(install.Env["GITLEAKS_SHA256"]) {
		t.Errorf("GITLEAKS_SHA256 = %q, want the 64 hex sha256 of the release archive", install.Env["GITLEAKS_SHA256"])
	}
}

// fakeGitleaksArchive packs an executable gitleaks at the root of a tar.gz,
// as the release archive does, and returns the archive.
func fakeGitleaksArchive(t *testing.T) string {
	t.Helper()
	pkg := t.TempDir()
	writeExecutable(t, filepath.Join(pkg, "gitleaks"), "#!/bin/sh\necho fake gitleaks\n")
	archive := filepath.Join(t.TempDir(), "gitleaks.tar.gz")
	if out, err := exec.Command("tar", "-czf", archive, "-C", pkg, "gitleaks").CombinedOutput(); err != nil {
		t.Fatalf("packing the fake gitleaks: %v\n%s", err, out)
	}
	return archive
}

// The scan runs gitleaks only once its archive matches the pinned sha256.
func TestSecretScanTemplateInstallVerifiesTheArchive(t *testing.T) {
	install := jobStep(t, readWorkflow(t, secretScanTemplate).Jobs["gitleaks"], "install")
	version, pinned := install.Env["GITLEAKS_VERSION"], install.Env["GITLEAKS_SHA256"]
	archive := fakeGitleaksArchive(t)

	newInstall := func(t *testing.T) (r jobRun, curlLog string) {
		r = newJobRun(t)
		curlLog = filepath.Join(r.temp, "curl.log")
		return r.withEnv(
			"PATH="+absPath(t, stubsDir)+string(os.PathListSeparator)+os.Getenv("PATH"),
			"STUB_CURL_LOG="+curlLog,
			"STUB_CURL_PAYLOAD="+archive,
		), curlLog
	}

	t.Run("matching archive", func(t *testing.T) {
		r, curlLog := newInstall(t)
		r = r.withEnv("GITLEAKS_SHA256=" + sha256Of(t, archive))

		got := r.step(t, install)

		if got.exit != 0 {
			t.Fatalf("exit = %d, want 0 (output %q)", got.exit, r.output(got))
		}
		calls := curlCalls(t, curlLog)
		wantURL := "https://github.com/gitleaks/gitleaks/releases/download/" + version + "/gitleaks_" + strings.TrimPrefix(version, "v") + "_linux_x64.tar.gz"
		if len(calls) != 1 || !strings.HasSuffix(calls[0], " "+wantURL) || !strings.Contains(calls[0], "--proto =https") {
			t.Errorf("curl calls = %q, want one https-only download of %s", calls, wantURL)
		}
		if out, err := exec.Command(filepath.Join(r.temp, "gitleaks")).Output(); err != nil || string(out) != "fake gitleaks\n" {
			t.Errorf("$RUNNER_TEMP/gitleaks ran %q (%v), want the unpacked gitleaks", out, err)
		}
	})

	t.Run("archive not matching the pin", func(t *testing.T) {
		r, _ := newInstall(t)

		got := r.step(t, install)

		if got.exit == 0 {
			t.Errorf("exit = 0, want != 0")
		}
		for _, want := range []string{pinned, sha256Of(t, archive)} {
			if !strings.Contains(r.output(got), want) {
				t.Errorf("output = %q, want it to name %s", r.output(got), want)
			}
		}
		if _, err := os.Stat(filepath.Join(r.temp, "gitleaks")); err == nil {
			t.Errorf("$RUNNER_TEMP/gitleaks exists, want nothing unpacked")
		}
	})
}

// withFakeGitleaks puts a gitleaks in $RUNNER_TEMP that records its
// arguments, one per line, and exits with exit; it returns the record.
func (r jobRun) withFakeGitleaks(t *testing.T, exit string) string {
	t.Helper()
	record := filepath.Join(r.temp, "gitleaks.args")
	writeExecutable(t, filepath.Join(r.temp, "gitleaks"), "#!/bin/sh\nprintf '%s\\n' \"$@\" > '"+record+"'\nexit "+exit+"\n")
	return record
}

// The scan reads only the commits the push or pull request brings, and the
// whole history when the previous commit is unknown; a finding fails the
// step, so only the job's continue-on-error makes it advisory.
func TestSecretScanTemplateScansTheNewCommits(t *testing.T) {
	scan := jobStep(t, readWorkflow(t, secretScanTemplate).Jobs["gitleaks"], "scan")

	for _, tc := range []struct {
		name        string
		knownBase   bool
		gitleaks    string
		wantExit    int
		wantWarning bool
	}{
		{name: "known base", knownBase: true, gitleaks: "0"},
		{name: "unknown base", gitleaks: "0", wantWarning: true},
		{name: "finding", knownBase: true, gitleaks: "1", wantExit: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newJobRun(t)
			commit := r.gitRepo(t)
			r.write(t, "README.md", "# app\n")
			base := commit()
			r.write(t, "src/app.ts", "export const app = 1;\n")
			head := commit()
			record := r.withFakeGitleaks(t, tc.gitleaks)
			r.contexts[headExpression] = head
			r.contexts[baseExpression] = strings.Repeat("0", 40)
			wantCommits := head
			if tc.knownBase {
				r.contexts[baseExpression] = base
				wantCommits = base + ".." + head
			}

			got := r.step(t, scan)

			if got.exit != tc.wantExit {
				t.Errorf("exit = %d, want %d (output %q)", got.exit, tc.wantExit, r.output(got))
			}
			want := []string{"git", "--redact", "--no-banner", "--exit-code", "1", "--log-opts=" + wantCommits, "."}
			if args := strings.Fields(readLog(t, record)); !reflect.DeepEqual(args, want) {
				t.Errorf("gitleaks args = %q, want %q", args, want)
			}
			if warned := strings.Contains(r.output(got), "::warning::"); warned != tc.wantWarning {
				t.Errorf("output = %q, want a warning: %v", r.output(got), tc.wantWarning)
			}
		})
	}
}
