package distribution_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const baseExpression = "github.event.pull_request.base.sha || github.event.before"

// gitRepo makes r.dir a git repository and returns a function that commits
// the files written so far and returns the new commit's sha.
func (r jobRun) gitRepo(t *testing.T) func() string {
	t.Helper()
	git := gitIn(t, r.dir, r.temp)
	git("init", "--quiet")
	return func() string {
		git("add", "--all")
		git("commit", "--quiet", "--allow-empty", "-m", "change")
		return git("rev-parse", "HEAD")
	}
}

// gitIn returns a git that runs in dir with home as HOME and no system
// config, and fails the test when git does; it returns git's trimmed output.
func gitIn(t *testing.T, dir, home string) func(args ...string) string {
	t.Helper()
	return func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=ci", "-c", "user.email=ci@example.com"}, args...)...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "HOME="+home, "GIT_CONFIG_NOSYSTEM=1")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
		return strings.TrimSpace(string(out))
	}
}

// withReleaseBuildStub replaces scripts/release-build.sh with a stub that
// logs its arguments and exits with exit; it returns the log path.
func (r jobRun) withReleaseBuildStub(t *testing.T, exit string) string {
	t.Helper()
	log := filepath.Join(r.temp, "release-build.log")
	r.write(t, "scripts/release-build.sh", "echo \"$*\" >> '"+log+"'\nexit "+exit+"\n")
	return log
}

func readLog(t *testing.T, path string) string {
	t.Helper()
	src, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(src)
}

// fakeShellcheckArchive packs an executable shellcheck the way the release
// archive does, under shellcheck-<version>/, and returns the archive.
func fakeShellcheckArchive(t *testing.T, version string) string {
	t.Helper()
	pkg := t.TempDir()
	writeExecutable(t, filepath.Join(pkg, "shellcheck-"+version, "shellcheck"), "#!/bin/sh\necho fake shellcheck\n")
	archive := filepath.Join(t.TempDir(), "shellcheck.tar.xz")
	if out, err := exec.Command("tar", "-cJf", archive, "-C", pkg, "shellcheck-"+version).CombinedOutput(); err != nil {
		t.Fatalf("packing the fake shellcheck: %v\n%s", err, out)
	}
	return archive
}

// The pinned shellcheck is put on PATH only once its archive matches the
// pinned sha256.
func TestCIShellcheckInstallVerifiesTheArchive(t *testing.T) {
	install := jobStep(t, readWorkflow(t, ciWorkflowFile).Jobs["lint-shell"], "shellcheck")
	version, pinned := install.Env["SHELLCHECK_VERSION"], install.Env["SHELLCHECK_SHA256"]
	archive := fakeShellcheckArchive(t, version)

	newInstall := func(t *testing.T) (r jobRun, githubPath, curlLog string) {
		r = newJobRun(t)
		githubPath = filepath.Join(r.temp, "github-path")
		curlLog = filepath.Join(r.temp, "curl.log")
		return r.withEnv(
			"PATH="+absPath(t, stubsDir)+string(os.PathListSeparator)+os.Getenv("PATH"),
			"STUB_CURL_LOG="+curlLog,
			"STUB_CURL_PAYLOAD="+archive,
			"GITHUB_PATH="+githubPath,
		), githubPath, curlLog
	}

	t.Run("matching archive", func(t *testing.T) {
		r, githubPath, curlLog := newInstall(t)
		r = r.withEnv("SHELLCHECK_SHA256=" + sha256Of(t, archive))

		got := r.step(t, install)

		if got.exit != 0 {
			t.Fatalf("exit = %d, want 0 (output %q)", got.exit, r.output(got))
		}
		calls := curlCalls(t, curlLog)
		wantURL := "https://github.com/koalaman/shellcheck/releases/download/" + version + "/shellcheck-" + version + ".linux.x86_64.tar.xz"
		if len(calls) != 1 || !strings.HasSuffix(calls[0], " "+wantURL) || !strings.Contains(calls[0], "--proto =https") {
			t.Errorf("curl calls = %q, want one https-only download of %s", calls, wantURL)
		}
		dir := strings.TrimSpace(readLog(t, githubPath))
		if out, err := exec.Command(filepath.Join(dir, "shellcheck")).Output(); err != nil || string(out) != "fake shellcheck\n" {
			t.Errorf("$GITHUB_PATH = %q, want the directory of the unpacked shellcheck (ran: %q, %v)", dir, out, err)
		}
	})

	t.Run("archive not matching the pin", func(t *testing.T) {
		r, githubPath, _ := newInstall(t)

		got := r.step(t, install)

		if got.exit == 0 {
			t.Errorf("exit = 0, want != 0")
		}
		for _, want := range []string{pinned, sha256Of(t, archive)} {
			if !strings.Contains(r.output(got), want) {
				t.Errorf("output = %q, want it to name %s", r.output(got), want)
			}
		}
		if added := readLog(t, githubPath); added != "" {
			t.Errorf("$GITHUB_PATH = %q, want nothing added", added)
		}
	})
}

// The committed checksums anchor a release, so a change that edits them
// must reproduce them; any other change leaves them alone, since the code
// moves on between releases.
func TestCIVerifiesOnlyWhenChecksumsChange(t *testing.T) {
	verify := jobStep(t, readWorkflow(t, ciWorkflowFile).Jobs["build"], "verify")
	checksums := renderedChecksums(testVersion, []string{
		strings.Repeat("1", 64), strings.Repeat("2", 64), strings.Repeat("3", 64), strings.Repeat("4", 64), strings.Repeat("5", 64),
	})

	for _, tc := range []struct {
		name         string
		base, change func(r jobRun)
		verifyExit   string
		wantVerified bool
		wantExit     int
	}{
		{
			name:   "unchanged",
			base:   func(r jobRun) { r.write(t, "release/checksums.json", checksums) },
			change: func(r jobRun) { r.write(t, "internal/cli/cli.go", "package cli\n") },
		},
		{
			name:         "edited",
			base:         func(r jobRun) { r.write(t, "release/checksums.json", checksums) },
			change:       func(r jobRun) { r.write(t, "release/checksums.json", strings.Replace(checksums, "1111", "aaaa", 1)) },
			verifyExit:   "0",
			wantVerified: true,
		},
		{
			name:         "added",
			base:         func(r jobRun) { r.write(t, "README.md", "# ai-setup\n") },
			change:       func(r jobRun) { r.write(t, "release/checksums.json", checksums) },
			verifyExit:   "0",
			wantVerified: true,
		},
		{
			name:         "edited and not reproduced",
			base:         func(r jobRun) { r.write(t, "release/checksums.json", checksums) },
			change:       func(r jobRun) { r.write(t, "release/checksums.json", strings.Replace(checksums, "1111", "aaaa", 1)) },
			verifyExit:   "1",
			wantVerified: true,
			wantExit:     1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newJobRun(t)
			commit := r.gitRepo(t)
			tc.base(r)
			base := commit()
			tc.change(r)
			commit()
			log := r.withReleaseBuildStub(t, tc.verifyExit)
			r.contexts[baseExpression] = base

			got := r.step(t, verify)

			if got.exit != tc.wantExit {
				t.Errorf("exit = %d, want %d (output %q)", got.exit, tc.wantExit, r.output(got))
			}
			wantLog := ""
			if tc.wantVerified {
				wantLog = "verify\n"
			}
			if calls := readLog(t, log); calls != wantLog {
				t.Errorf("release-build.sh calls = %q, want %q", calls, wantLog)
			}
		})
	}

	t.Run("base unknown", func(t *testing.T) {
		r := newJobRun(t)
		commit := r.gitRepo(t)
		r.write(t, "release/checksums.json", checksums)
		commit()
		log := r.withReleaseBuildStub(t, "0")
		r.contexts[baseExpression] = strings.Repeat("0", 40)

		got := r.step(t, verify)

		if got.exit != 0 || readLog(t, log) != "verify\n" {
			t.Errorf("exit = %d, release-build.sh calls = %q, want verify run anyway (output %q)", got.exit, readLog(t, log), r.output(got))
		}
		if !strings.Contains(r.output(got), "::warning::") {
			t.Errorf("output = %q, want a warning that the base could not be compared", r.output(got))
		}
	})
}
