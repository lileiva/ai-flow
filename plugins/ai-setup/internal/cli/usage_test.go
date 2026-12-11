package cli_test

import (
	"path/filepath"
	"testing"
)

func TestUnknownFlagExits2PerSubcommand(t *testing.T) {
	repo := t.TempDir()
	file := writeFile(t, "doc.yaml", "a: 1\n")
	for name, args := range map[string][]string{
		"audit":     {"audit", repo, "--bogus"},
		"report":    {"report", file, "--bogus"},
		"ratchet":   {"ratchet", repo, "--bogus"},
		"baseline":  {"baseline", "--update", repo, "--bogus"},
		"list":      {"list", repo, "--bogus"},
		"builtin":   {"builtin", qaDeployCheck, "--bogus"},
		"yaml2json": {"yaml2json", file, "--bogus"},
		"query":     {"query", ".a", file, "--bogus"},
	} {
		t.Run(name, func(t *testing.T) {
			assertExit2(t, runIn(t, t.TempDir(), nil, args...), "usage: ai-setup "+name)
		})
	}
}

func TestMissingPositionalExits2(t *testing.T) {
	for name, args := range map[string][]string{
		"audit":     {"audit"},
		"report":    {"report"},
		"ratchet":   {"ratchet"},
		"baseline":  {"baseline", "--update"},
		"list":      {"list"},
		"builtin":   {"builtin"},
		"yaml2json": {"yaml2json"},
		"query":     {"query", ".a"},
	} {
		t.Run(name, func(t *testing.T) {
			assertExit2(t, runIn(t, t.TempDir(), nil, args...), "usage: ai-setup "+name)
		})
	}
}

func TestMissingRepoMessageSharedWithAudit(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "no", "existe")
	for name, args := range map[string][]string{
		"ratchet":  {"ratchet", missing},
		"baseline": {"baseline", "--update", missing},
		"list":     {"list", missing},
	} {
		t.Run(name, func(t *testing.T) {
			assertExit2(t, runIn(t, t.TempDir(), nil, args...), "ai-setup: repository not found: "+missing)
		})
	}
}
