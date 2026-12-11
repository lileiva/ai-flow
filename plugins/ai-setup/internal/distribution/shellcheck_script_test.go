package distribution_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const shellcheckScript = "../../tests/shellcheck.sh"

// shellcheckCall is one run of the shellcheck stub: its arguments and the
// content of each file argument, keyed by the argument.
type shellcheckCall struct {
	args  []string
	files map[string]string
}

// stubShellcheck puts first on PATH a shellcheck that records each call
// (arguments and a copy of every file named) and exits with exit.
func stubShellcheck(t *testing.T, exit string) (pathEnv []string, calls func() []shellcheckCall) {
	t.Helper()
	dir := t.TempDir()
	log := filepath.Join(dir, "calls.log")
	writeExecutable(t, filepath.Join(dir, "bin", "shellcheck"), `#!/bin/sh
n=0
[ ! -f '`+log+`' ] || n=$(wc -l < '`+log+`')
save='`+dir+`'/saved-$((n))
printf '%s\037' "$@" >> '`+log+`'
echo >> '`+log+`'
for f; do
	[ -f "$f" ] || continue
	mkdir -p "$save/$(dirname "$f")"
	cp "$f" "$save/$f"
done
exit `+exit+`
`)
	pathEnv = []string{"PATH=" + filepath.Join(dir, "bin") + string(os.PathListSeparator) + os.Getenv("PATH")}
	return pathEnv, func() []shellcheckCall {
		t.Helper()
		var got []shellcheckCall
		for i, line := range strings.Split(strings.TrimSuffix(readLog(t, log), "\n"), "\n") {
			if line == "" {
				continue
			}
			call := shellcheckCall{args: strings.Split(strings.TrimSuffix(line, "\x1f"), "\x1f"), files: map[string]string{}}
			for _, arg := range call.args {
				if src, err := os.ReadFile(filepath.Join(dir, "saved-"+strconv.Itoa(i), arg)); err == nil {
					call.files[arg] = string(src)
				}
			}
			got = append(got, call)
		}
		return got
	}
}

// splitCalls returns the call linting files as sh scripts and the one
// linting the YAML-embedded scripts as bash.
func splitCalls(t *testing.T, calls []shellcheckCall) (sh, bash shellcheckCall) {
	t.Helper()
	if len(calls) != 2 {
		t.Fatalf("shellcheck calls = %d, want 2 (sh scripts and embedded bash)", len(calls))
	}
	for _, c := range calls {
		if slices.Equal(c.args[:min(2, len(c.args))], []string{"-s", "bash"}) {
			bash = c
		} else {
			sh = c
		}
	}
	if bash.args == nil || sh.args == nil {
		t.Fatalf("shellcheck calls = %q, want one with -s bash and one without", [][]string{calls[0].args, calls[1].args})
	}
	return sh, bash
}

func TestShellcheckScriptLintsTheShScripts(t *testing.T) {
	path, calls := stubShellcheck(t, "0")

	got := runScript(t, absPath(t, shellcheckScript), t.TempDir(), path)

	if got.exit != 0 {
		t.Fatalf("exit = %d, want 0 (stderr %q)", got.exit, got.stderr)
	}
	sh, _ := splitCalls(t, calls())
	for _, dir := range []string{"scripts", "tests"} {
		entries, err := os.ReadDir(filepath.Join("../..", dir))
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if name := dir + "/" + e.Name(); !slices.Contains(sh.args, name) {
				t.Errorf("sh lint args = %q, want %s among them", sh.args, name)
			}
		}
	}
}

// yamlSources maps the name the script gives each YAML file to its path
// from this package.
func yamlSources(t *testing.T) map[string]string {
	t.Helper()
	sources := map[string]string{"action.yml": actionFile}
	workflows, err := filepath.Glob("../../../../.github/workflows/ai-setup*.yml")
	if err != nil || len(workflows) == 0 {
		t.Fatalf("ai-setup workflows = %q (%v), want some", workflows, err)
	}
	for _, w := range workflows {
		sources[".github/workflows/"+filepath.Base(w)] = w
	}
	return sources
}

// runScripts is every run script in a YAML file, as a YAML parser reads it.
func runScripts(t *testing.T, name, path string) []string {
	t.Helper()
	var steps []actionStep
	if name == "action.yml" {
		steps = readAction(t).Runs.Steps
	} else {
		for _, job := range readWorkflow(t, path).Jobs {
			steps = append(steps, job.Steps...)
		}
	}
	var scripts []string
	for _, s := range steps {
		if s.Run != "" {
			scripts = append(scripts, strings.TrimSuffix(s.Run, "\n"))
		}
	}
	return scripts
}

// The bash scripts in action.yml and the workflows reach shellcheck exactly
// as a YAML parser reads them, each named after its file and the line of
// its run key.
func TestShellcheckScriptLintsTheScriptsInYAML(t *testing.T) {
	assertLintsRunScripts(t, yamlSources(t))
}

// The recipes' templates end up in users' repositories, so their bash
// scripts are linted like the plugin's own workflows.
func TestShellcheckScriptLintsRecipeTemplates(t *testing.T) {
	sources := map[string]string{}
	for _, path := range recipeTemplateFiles(t) {
		sources[strings.TrimPrefix(path, "../../")] = path
	}

	assertLintsRunScripts(t, sources)
}

// assertLintsRunScripts runs the script with a recording shellcheck and
// requires that every run script of each source, named after the source's
// key, was linted as bash.
func assertLintsRunScripts(t *testing.T, sources map[string]string) {
	t.Helper()
	path, calls := stubShellcheck(t, "0")

	got := runScript(t, absPath(t, shellcheckScript), t.TempDir(), path)

	if got.exit != 0 {
		t.Fatalf("exit = %d, want 0 (stderr %q)", got.exit, got.stderr)
	}
	_, bash := splitCalls(t, calls())
	for name, source := range sources {
		lines := strings.Split(readText(t, source), "\n")
		var extracted []string
		for _, arg := range bash.args[2:] {
			file, line, ok := strings.Cut(arg, ":")
			if !ok || file != name {
				continue
			}
			n, err := strconv.Atoi(line)
			if err != nil || n < 1 || n > len(lines) || !strings.Contains(lines[n-1], "run:") {
				t.Errorf("embedded script %q, want it named after the line of a run key", arg)
			}
			extracted = append(extracted, strings.TrimSuffix(bash.files[arg], "\n"))
		}
		want := runScripts(t, name, source)
		slices.Sort(extracted)
		slices.Sort(want)
		if !slices.Equal(extracted, want) {
			t.Errorf("%s: linted scripts =\n%q\nwant\n%q", name, extracted, want)
		}
	}
}

// A finding in either group fails the lint, and the other group is still
// linted so one run shows every finding.
func TestShellcheckScriptFailsWhenShellcheckDoes(t *testing.T) {
	path, calls := stubShellcheck(t, "1")

	got := runScript(t, absPath(t, shellcheckScript), t.TempDir(), path)

	if got.exit == 0 {
		t.Errorf("exit = 0, want != 0")
	}
	splitCalls(t, calls())
}

func TestShellcheckScriptWithoutShellcheckFails(t *testing.T) {
	path := onlyToolsPath(t, filepath.Join(t.TempDir(), "tools"), []string{"sh", "dirname"}, nil)

	got := runScript(t, absPath(t, shellcheckScript), t.TempDir(), []string{path})

	if got.exit == 0 {
		t.Errorf("exit = 0, want != 0")
	}
	if !strings.Contains(got.stderr, "shellcheck is not installed") {
		t.Errorf("stderr = %q, want it to say shellcheck is not installed", got.stderr)
	}
}

// With the real shellcheck, a finding in an embedded script points at the
// YAML file and the line of its run key.
func TestShellcheckScriptPointsAtTheYAMLLine(t *testing.T) {
	if _, err := exec.LookPath("shellcheck"); err != nil {
		t.Skip("shellcheck is not installed on this host")
	}
	root := t.TempDir()
	plugin := filepath.Join(root, "plugins", "ai-setup")
	copyFile(t, shellcheckScript, filepath.Join(plugin, "tests", "shellcheck.sh"), 0o644)
	writeExecutable(t, filepath.Join(plugin, "scripts", "ok.sh"), "#!/bin/sh\necho ok\n")
	write := func(path, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(plugin, "action.yml"), `runs:
  using: composite
  steps:
    - shell: bash
      run: |
        echo ok
    - shell: bash
      run: |
        target=$1
        rm -rf $target
`)
	write(filepath.Join(root, ".github", "workflows", "ai-setup.yml"), "jobs:\n  a:\n    steps:\n      - run: echo ok\n")

	got := runScript(t, filepath.Join(plugin, "tests", "shellcheck.sh"), t.TempDir(), nil)

	if got.exit == 0 {
		t.Errorf("exit = 0, want != 0")
	}
	for _, want := range []string{"action.yml:8", "SC2086"} {
		if !strings.Contains(got.stdout, want) {
			t.Errorf("stdout = %q, want it to contain %q", got.stdout, want)
		}
	}
}
