package core_test

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/builtin/core"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
)

func repo(files map[string]string) fstest.MapFS {
	fsys := fstest.MapFS{}
	for name, content := range files {
		fsys[name] = &fstest.MapFile{Data: []byte(content)}
	}
	return fsys
}

func instructionsCheck(files map[string]string) model.Result {
	return core.AgentInstructionsPresent(repo(files), model.Options{})
}

func assertFail(t *testing.T, got model.Result) {
	t.Helper()
	if got.Status != model.StatusFail {
		t.Fatalf("status = %q, want %q", got.Status, model.StatusFail)
	}
	if got.Score == nil || *got.Score != 0 {
		t.Errorf("score = %v, want 0", got.Score)
	}
	if got.Summary == "" {
		t.Errorf("summary is empty, want the reason")
	}
}

func TestAgentInstructionsPresent_FailAbsent(t *testing.T) {
	got := instructionsCheck(map[string]string{"README.md": "# App\n"})

	assertFail(t, got)
	if len(got.Evidence) != 0 {
		t.Errorf("evidence = %v, want none", got.Evidence)
	}
}

func assertPass(t *testing.T, got model.Result) {
	t.Helper()
	if got.Status != model.StatusPass {
		t.Fatalf("status = %q, want %q (evidence %v)", got.Status, model.StatusPass, got.Evidence)
	}
	if got.Score == nil || *got.Score != 1 {
		t.Errorf("score = %v, want 1", got.Score)
	}
	if got.Summary != "" || len(got.Evidence) != 0 {
		t.Errorf("summary %q, evidence %v, want none", got.Summary, got.Evidence)
	}
}

func TestAgentInstructionsPresent_PassClaudeMD(t *testing.T) {
	assertPass(t, instructionsCheck(map[string]string{"CLAUDE.md": "# Project\n\nRun the tests before committing.\n"}))
}

func TestAgentInstructionsPresent_PassAgentsMD(t *testing.T) {
	assertPass(t, instructionsCheck(map[string]string{"AGENTS.md": "# Agents\n\nUse the Makefile targets.\n"}))
}

func TestAgentInstructionsPresent_FailWhitespaceOnly(t *testing.T) {
	for _, content := range []string{"", "  \n", "\t\r\n\n"} {
		got := instructionsCheck(map[string]string{"CLAUDE.md": content})

		assertFail(t, got)
		assertBlankEvidence(t, got, "CLAUDE.md")
	}
}

func assertBlankEvidence(t *testing.T, got model.Result, paths ...string) {
	t.Helper()
	if len(got.Evidence) != len(paths) {
		t.Fatalf("evidence = %v, want one entry per file %v", got.Evidence, paths)
	}
	for i, path := range paths {
		if ev := got.Evidence[i]; ev.Path != path || ev.Line != 0 || !strings.Contains(ev.Message, "blank") {
			t.Errorf("evidence[%d] = %s:%d %q, want %s saying it is blank", i, ev.Path, ev.Line, ev.Message, path)
		}
	}
}

func TestAgentInstructionsPresent_ErrorWhenUnreadable(t *testing.T) {
	fsys := fstest.MapFS{"CLAUDE.md/notes.md": &fstest.MapFile{Data: []byte("# Notes\n")}}

	got := core.AgentInstructionsPresent(fsys, model.Options{})

	if got.Status != model.StatusError {
		t.Fatalf("status = %q, want %q", got.Status, model.StatusError)
	}
	if !strings.Contains(got.Summary, "CLAUDE.md") {
		t.Errorf("summary = %q, want it to name CLAUDE.md", got.Summary)
	}
}

func TestAgentInstructionsPresent_IgnoresNestedClaudeMD(t *testing.T) {
	got := instructionsCheck(map[string]string{
		"apps/web/CLAUDE.md": "# Web\n\nUse pnpm.\n",
		"docs/AGENTS.md":     "# Docs\n",
	})

	assertFail(t, got)
	if len(got.Evidence) != 0 {
		t.Errorf("evidence = %v, want none", got.Evidence)
	}
}

func TestAgentInstructionsPresent_PassAgentsMDBesideBlankClaudeMD(t *testing.T) {
	assertPass(t, instructionsCheck(map[string]string{"CLAUDE.md": "\n", "AGENTS.md": "# Agents\n"}))
}

func TestAgentInstructionsPresent_FailBothBlankCitesBoth(t *testing.T) {
	got := instructionsCheck(map[string]string{"AGENTS.md": " ", "CLAUDE.md": "\n"})

	assertFail(t, got)
	assertBlankEvidence(t, got, "CLAUDE.md", "AGENTS.md")
}
