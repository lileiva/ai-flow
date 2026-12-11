package distribution_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/version"
)

// jsonLayouts rewrites a JSON document in layouts other than the one
// release-build.sh writes, which every reader of release/checksums.json and
// plugin.json must accept: one line, tab indentation, keys in another order,
// CRLF line ends and spaces around the colons.
func jsonLayouts(t *testing.T, doc []byte) map[string][]byte {
	t.Helper()
	var compact, tabs bytes.Buffer
	if err := json.Compact(&compact, doc); err != nil {
		t.Fatalf("compacting JSON: %v", err)
	}
	if err := json.Indent(&tabs, doc, "", "\t"); err != nil {
		t.Fatalf("indenting JSON: %v", err)
	}
	var fields map[string]any
	if err := json.Unmarshal(doc, &fields); err != nil {
		t.Fatalf("decoding JSON: %v", err)
	}
	// encoding/json writes map keys sorted, so assets comes first and
	// version last, with no comma after it.
	sorted, err := json.MarshalIndent(fields, "", "   ")
	if err != nil {
		t.Fatalf("encoding JSON: %v", err)
	}
	return map[string][]byte{
		"one line":            compact.Bytes(),
		"tab indentation":     tabs.Bytes(),
		"keys reordered":      sorted,
		"CRLF line ends":      bytes.ReplaceAll(doc, []byte("\n"), []byte("\r\n")),
		"spaces around colon": bytes.ReplaceAll(doc, []byte(`": `), []byte(`" : `)),
	}
}

func TestLauncherReadsAnyChecksumsLayout(t *testing.T) {
	doc := []byte(readText(t, checksumsFixture))
	for name, layout := range jsonLayouts(t, doc) {
		t.Run(name, func(t *testing.T) {
			tree := newLauncherTree(t)
			writeFile(t, filepath.Join(tree.dir, "release", "checksums.json"), layout)
			env, curlLog := pluginDataEnv(t, tree)

			got := runLauncher(t, tree, env, "audit", "x")

			if args := ranWith(t, tree, got); args != "audit x" {
				t.Errorf("args = %q, want %q", args, "audit x")
			}
			wantURL := "/ai-setup--v" + testVersion + "/" + testAsset
			if calls := curlCalls(t, curlLog); len(calls) != 1 || !strings.HasSuffix(calls[0], wantURL) {
				t.Errorf("curl calls = %q, want one fetching .../%s", calls, wantURL)
			}
		})
	}
}

func TestActionVersionStepReadsAnyChecksumsLayout(t *testing.T) {
	doc := []byte(readText(t, checksumsFixture))
	for name, layout := range jsonLayouts(t, doc) {
		t.Run(name, func(t *testing.T) {
			r := newActionRun(t)
			writeFile(t, filepath.Join(r.tree.dir, "release", "checksums.json"), layout)

			got := r.step(t, stepWithID(t, readAction(t), "version"))

			if got.exit != 0 {
				t.Fatalf("exit = %d, want 0 (stderr %q)", got.exit, got.stderr)
			}
			if version := r.outputs(t)["version"]; version != testVersion {
				t.Errorf("version output = %q, want %q", version, testVersion)
			}
		})
	}
}

func TestReleaseVersionCheckReadsAnyLayout(t *testing.T) {
	check := jobStep(t, readWorkflow(t, releaseWorkflowFile).Jobs["build"], "version")
	v := version.Version
	files := []string{".claude-plugin/plugin.json", "release/checksums.json"}
	written := newJobRun(t)
	written.versioned(t, v, v, v)
	layouts := map[string]map[string][]byte{}
	for _, file := range files {
		layouts[file] = jsonLayouts(t, []byte(readText(t, filepath.Join(written.dir, file))))
	}
	for name := range layouts[files[0]] {
		t.Run(name, func(t *testing.T) {
			r := newJobRun(t)
			r.versioned(t, v, v, v)
			for _, file := range files {
				r.write(t, file, string(layouts[file][name]))
			}

			got := r.step(t, check)

			if got.exit != 0 {
				t.Errorf("exit = %d, want 0 (output %q)", got.exit, r.output(got))
			}
		})
	}
}

func writeFile(t *testing.T, path string, content []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}
}
