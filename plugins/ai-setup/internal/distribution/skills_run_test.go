package distribution_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// shellBlocks returns the body of every ```sh fence in a skill: the commands
// the skill has the agent run through the Bash tool.
func shellBlocks(body string) []string {
	var blocks []string
	var current []string
	inside := false
	for _, line := range strings.Split(body, "\n") {
		switch {
		case !inside && line == "```sh":
			inside, current = true, nil
		case inside && line == "```":
			inside = false
			blocks = append(blocks, strings.Join(current, "\n")+"\n")
		case inside:
			current = append(current, line)
		}
	}
	return blocks
}

// auditBlock is the skill's one sh block that runs `audit` through the
// launcher.
func auditBlock(t *testing.T) string {
	t.Helper()
	var found []string
	for _, block := range shellBlocks(readSkill(t, auditSkill).body) {
		if strings.Contains(block, launcherCall+" audit ") {
			found = append(found, block)
		}
	}
	if len(found) != 1 {
		t.Fatalf("sh blocks running %s audit = %d, want 1", launcherCall, len(found))
	}
	return found[0]
}

// skillSession stands in for a Claude Code session: the plugin root and data
// dir that Claude Code substitutes into the skill, the user's repository as
// the working directory, and a gh on PATH whose `auth status` answers as told.
type skillSession struct {
	root, data, repo, home, stubs string
	env                           []string
}

func newSkillSession(t *testing.T, root string, ghAuthenticated bool) skillSession {
	t.Helper()
	s := skillSession{root: root, data: t.TempDir(), repo: t.TempDir(), home: t.TempDir(), stubs: t.TempDir()}
	auth := "1"
	if ghAuthenticated {
		auth = "0"
	}
	writeExecutable(t, filepath.Join(s.stubs, "gh"), "#!/bin/sh\n[ \"$1 $2\" = 'auth status' ] && exit "+auth+"\nexit 1\n")
	if err := os.WriteFile(filepath.Join(s.repo, "CLAUDE.md"), []byte("# Instructions\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.env = []string{"HOME=" + s.home, "PATH=" + s.stubs + string(os.PathListSeparator) + os.Getenv("PATH"), "AI_SETUP_BIN="}
	return s
}

// withRecordedBinary makes the launcher run the binary under test through a
// wrapper that writes its arguments, one per line, to the returned log.
func (s skillSession) withRecordedBinary(t *testing.T) (skillSession, string) {
	t.Helper()
	bin, err := testBinary()
	if err != nil {
		t.Fatalf("building ai-setup: %v", err)
	}
	log := filepath.Join(s.stubs, "ai-setup.args")
	wrapper := filepath.Join(s.stubs, "ai-setup-recorder")
	writeExecutable(t, wrapper, "#!/bin/sh\nprintf '%s\\n' \"$@\" > '"+log+"'\nexec '"+bin+"' \"$@\"\n")
	s.env = append(s.env, "AI_SETUP_BIN="+wrapper)
	return s, log
}

// run substitutes the plugin variables the way Claude Code does and runs the
// block alone in a fresh shell, as each Bash tool call is.
func (s skillSession) run(t *testing.T, shell, block string) scriptRun {
	t.Helper()
	script := strings.NewReplacer("${CLAUDE_PLUGIN_ROOT}", s.root, "${CLAUDE_PLUGIN_DATA}", s.data).Replace(block)
	file := filepath.Join(t.TempDir(), "block.sh")
	if err := os.WriteFile(file, []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	return runShell(t, shell, file, s.repo, s.env)
}

func (s skillSession) repoFiles(t *testing.T) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(s.repo, func(path string, _ os.DirEntry, err error) error {
		rel, _ := filepath.Rel(s.repo, path)
		files = append(files, rel)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// userShells are the shells a Bash tool call may run in.
func userShells(t *testing.T) []string {
	t.Helper()
	var shells []string
	for _, shell := range []string{"sh", "bash", "zsh"} {
		if _, err := exec.LookPath(shell); err == nil {
			shells = append(shells, shell)
		}
	}
	return shells
}

func samePath(t *testing.T, a, b string) bool {
	t.Helper()
	ra, errA := filepath.EvalSymlinks(a)
	rb, errB := filepath.EvalSymlinks(b)
	return errA == nil && errB == nil && ra == rb
}

// assertAuditRun checks one run of the audit block: the launcher got
// `audit <repo> [--offline] --json <tmp>/x --md <tmp>/y` with both reports in
// one directory outside the repository, the Markdown report reached stdout
// with the JSON report's path, and the repository was left as it was.
func assertAuditRun(t *testing.T, s skillSession, got scriptRun, argsLog string, wantFlags []string, wantMode string) {
	t.Helper()
	if got.exit != 0 {
		t.Fatalf("exit = %d, want 0; stderr:\n%s", got.exit, got.stderr)
	}
	args := strings.Fields(readText(t, argsLog))
	if len(args) < 2 || args[0] != "audit" || !samePath(t, args[1], s.repo) {
		t.Fatalf("launcher args = %q, want audit <repo %s> ...", args, s.repo)
	}
	flags := slices.Clone(args[2:])
	var reports []string
	for i := 0; i+1 < len(flags); i++ {
		if flags[i] == "--json" || flags[i] == "--md" {
			reports = append(reports, flags[i+1])
			flags = slices.Delete(flags, i+1, i+2)
		}
	}
	if want := append(slices.Clone(wantFlags), "--json", "--md"); !reflect.DeepEqual(flags, want) || len(reports) != 2 {
		t.Fatalf("launcher flags = %q, want %q (each report flag with a path)", flags, want)
	}
	jsonReport, mdReport := reports[0], reports[1]
	if filepath.Dir(jsonReport) != filepath.Dir(mdReport) || strings.HasPrefix(jsonReport, s.repo) || !filepath.IsAbs(jsonReport) {
		t.Errorf("reports = %s and %s, want both in one temporary directory outside the repository", jsonReport, mdReport)
	}

	var report struct {
		Mode string `json:"mode"`
	}
	if err := json.Unmarshal([]byte(readText(t, jsonReport)), &report); err != nil || report.Mode != wantMode {
		t.Errorf("JSON report mode = %q (%v), want %q", report.Mode, err, wantMode)
	}
	if md := readText(t, mdReport); !strings.Contains(got.stdout, md) {
		t.Errorf("stdout does not carry the Markdown report:\n%s", got.stdout)
	}
	if !strings.Contains(got.stdout, jsonReport) {
		t.Errorf("stdout does not name the JSON report %s:\n%s", jsonReport, got.stdout)
	}
	if files := s.repoFiles(t); !reflect.DeepEqual(files, []string{".", "CLAUDE.md"}) {
		t.Errorf("repository files after the audit = %q, want it untouched", files)
	}
}

// Without an authenticated gh the extended checks cannot run, so the skill
// audits offline.
func TestAuditSkillAuditsOfflineWithoutGh(t *testing.T) {
	block := auditBlock(t)
	for _, shell := range userShells(t) {
		t.Run(shell, func(t *testing.T) {
			s, argsLog := newSkillSession(t, absPath(t, "../.."), false).withRecordedBinary(t)

			assertAuditRun(t, s, s.run(t, shell, block), argsLog, []string{"--offline"}, "offline")
		})
	}
}

// With gh signed in the audit also scores the extended checks.
func TestAuditSkillAuditsExtendedWithGh(t *testing.T) {
	block := auditBlock(t)
	for _, shell := range userShells(t) {
		t.Run(shell, func(t *testing.T) {
			s, argsLog := newSkillSession(t, absPath(t, "../.."), true).withRecordedBinary(t)

			assertAuditRun(t, s, s.run(t, shell, block), argsLog, nil, "extended")
		})
	}
}

// A launcher failure (here: a plugin without release/checksums.json) ends the
// block with the launcher's message and no report.
func TestAuditSkillSurfacesLauncherErrors(t *testing.T) {
	root := t.TempDir()
	copyFile(t, "../../scripts/ai-setup", filepath.Join(root, "scripts", "ai-setup"), 0o755)
	s := newSkillSession(t, root, false)

	got := s.run(t, "sh", auditBlock(t))

	if got.exit == 0 {
		t.Errorf("exit = 0, want the launcher's failure")
	}
	if !strings.Contains(got.stderr, "no release yet; set AI_SETUP_BIN") {
		t.Errorf("stderr = %q, want the launcher's message", got.stderr)
	}
	if got.stdout != "" {
		t.Errorf("stdout = %q, want nothing after a failed audit", got.stdout)
	}
}
