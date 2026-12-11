package distribution_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/lileiva/ai-flow/plugins/ai-setup/contracts"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/version"
)

const (
	releaseScript = "../../scripts/release-build.sh"
	releaseStubs  = "testdata/release-stubs"
)

// releaseTargets are the five release targets in the order release-build.sh
// writes them, each as the suffix of its asset name.
var releaseTargets = []string{"darwin_amd64", "darwin_arm64", "linux_amd64", "linux_arm64", "windows_amd64.exe"}

func releaseAssets(v string) []string {
	assets := make([]string, len(releaseTargets))
	for i, target := range releaseTargets {
		assets[i] = "ai-setup_" + v + "_" + target
	}
	return assets
}

type scriptRun struct {
	exit           int
	stdout, stderr string
}

// runScript runs `sh script args...` from cwd with the host environment
// plus env (a later duplicate wins, so env can replace PATH).
func runScript(t *testing.T, script, cwd string, env []string, args ...string) scriptRun {
	t.Helper()
	return runShell(t, "sh", script, cwd, env, args...)
}

// runShell is runScript with another shell, e.g. bash or zsh.
func runShell(t *testing.T, shell, script, cwd string, env []string, args ...string) scriptRun {
	t.Helper()
	var stdout, stderr bytes.Buffer
	cmd := exec.Command(shell, append([]string{script}, args...)...)
	cmd.Dir = cwd
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	var exitErr *exec.ExitError
	if err != nil && !errors.As(err, &exitErr) {
		t.Fatalf("running %s: %v", script, err)
	}
	return scriptRun{exit: cmd.ProcessState.ExitCode(), stdout: stdout.String(), stderr: stderr.String()}
}

func copyFile(t *testing.T, src, dst string, mode os.FileMode) {
	t.Helper()
	content, err := os.ReadFile(src)
	if err != nil {
		t.Fatalf("reading %s: %v", src, err)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatalf("creating %s: %v", filepath.Dir(dst), err)
	}
	if err := os.WriteFile(dst, content, mode); err != nil {
		t.Fatalf("writing %s: %v", dst, err)
	}
}

var toolchainLine = regexp.MustCompile(`(?m)^toolchain (go\S+)$`)

// pinnedToolchain is the toolchain go.mod pins, e.g. go1.27.5.
func pinnedToolchain(t *testing.T) string {
	t.Helper()
	mod, err := os.ReadFile("../../go.mod")
	if err != nil {
		t.Fatalf("reading go.mod: %v", err)
	}
	m := toolchainLine.FindSubmatch(mod)
	if m == nil {
		t.Fatal("go.mod pins no toolchain")
	}
	return string(m[1])
}

// releaseTree is a throwaway plugin root with release-build.sh, the real
// go.mod and version.go, where go is a stub that logs its calls, so the
// script's own logic runs in milliseconds.
type releaseTree struct {
	script, dir, goLog string
}

func newReleaseTree(t *testing.T) releaseTree {
	t.Helper()
	dir := t.TempDir()
	tree := releaseTree{
		script: filepath.Join(dir, "scripts", "release-build.sh"),
		dir:    dir,
		goLog:  filepath.Join(dir, "go.log"),
	}
	copyFile(t, releaseScript, tree.script, 0o755)
	copyFile(t, "../../go.mod", filepath.Join(dir, "go.mod"), 0o644)
	copyFile(t, "../version/version.go", filepath.Join(dir, "internal", "version", "version.go"), 0o644)
	return tree
}

// stubGo puts the go stub first on PATH; it reports goVersion.
func (tree releaseTree) stubGo(t *testing.T, goVersion string) []string {
	t.Helper()
	return []string{
		"PATH=" + absPath(t, releaseStubs) + string(os.PathListSeparator) + os.Getenv("PATH"),
		"STUB_GO_LOG=" + tree.goLog,
		"STUB_GO_VERSION=" + goVersion,
	}
}

func (tree releaseTree) run(t *testing.T, env []string, args ...string) scriptRun {
	t.Helper()
	return runScript(t, tree.script, t.TempDir(), env, args...)
}

func (tree releaseTree) goCalls(t *testing.T) []string {
	t.Helper()
	log, err := os.ReadFile(tree.goLog)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatalf("reading %s: %v", tree.goLog, err)
	}
	return strings.Split(strings.TrimSuffix(string(log), "\n"), "\n")
}

func TestReleaseBuildRunsPinnedGoBuildPerTarget(t *testing.T) {
	tree := newReleaseTree(t)
	toolchain := pinnedToolchain(t)

	got := tree.run(t, tree.stubGo(t, toolchain), "build")

	if got.exit != 0 {
		t.Fatalf("exit = %d, want 0 (stderr %q)", got.exit, got.stderr)
	}
	var want []string
	for i, asset := range releaseAssets(version.Version) {
		goos, goarch, _ := strings.Cut(strings.TrimSuffix(releaseTargets[i], ".exe"), "_")
		want = append(want, "GOTOOLCHAIN=local CGO_ENABLED=0 GOOS="+goos+" GOARCH="+goarch+
			" go build -trimpath -buildvcs=false -ldflags=-s -w -o dist/"+asset+" ./cmd/ai-setup")
	}
	builds := buildCalls(tree.goCalls(t))
	if strings.Join(builds, "\n") != strings.Join(want, "\n") {
		t.Errorf("go build calls =\n%s\nwant\n%s", strings.Join(builds, "\n"), strings.Join(want, "\n"))
	}
}

func buildCalls(calls []string) []string {
	var builds []string
	for _, call := range calls {
		if strings.Contains(call, " go build ") {
			builds = append(builds, call)
		}
	}
	return builds
}

// Without GOTOOLCHAIN=local, go would switch to (and download) the
// toolchain go.mod names instead of failing on a host that lacks it.
func TestReleaseBuildRunsEveryGoCallWithLocalToolchain(t *testing.T) {
	tree := newReleaseTree(t)

	got := tree.run(t, tree.stubGo(t, pinnedToolchain(t)), "build")

	calls := tree.goCalls(t)
	if len(calls) == 0 {
		t.Fatalf("go was never called (exit %d, stderr %q)", got.exit, got.stderr)
	}
	for _, call := range calls {
		if !strings.HasPrefix(call, "GOTOOLCHAIN=local ") {
			t.Errorf("go call %q, want GOTOOLCHAIN=local", call)
		}
	}
}

// realBuild runs release-build.sh build with the host's go into a fresh
// DIST_DIR and returns that directory.
func realBuild(t *testing.T, env ...string) string {
	t.Helper()
	dist := t.TempDir()
	got := runScript(t, absPath(t, releaseScript), t.TempDir(), append(env, "DIST_DIR="+dist), "build")
	if got.exit != 0 {
		t.Fatalf("release-build.sh build: exit = %d, want 0 (stderr %q)", got.exit, got.stderr)
	}
	return dist
}

func readText(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%s missing: %v", filepath.Base(path), err)
	}
	return string(content)
}

// renderedChecksums is release/checksums.json for v and the assets' sha256
// in release order, in the one-entry-per-line layout release-build.sh writes.
func renderedChecksums(v string, sums []string) string {
	var b strings.Builder
	b.WriteString("{\n  \"schemaVersion\": 1,\n  \"version\": \"" + v + "\",\n  \"tag\": \"ai-setup--v" + v + "\",\n  \"assets\": {\n")
	for i, asset := range releaseAssets(v) {
		sep := ","
		if i == len(sums)-1 {
			sep = ""
		}
		b.WriteString("    \"" + asset + "\": \"" + sums[i] + "\"" + sep + "\n")
	}
	b.WriteString("  }\n}\n")
	return b.String()
}

// assertReleaseChecksums checks a checksums document against
// release-checksums.v1 and the rules the schema cannot express: the
// version, the tag and an entry for each of the five assets of v.
func assertReleaseChecksums(t *testing.T, doc []byte, v string) {
	t.Helper()
	if err := contracts.Validate(contracts.ReleaseChecksumsV1, doc); err != nil {
		t.Fatalf("checksums: %v", err)
	}
	var sums struct {
		Version string            `json:"version"`
		Tag     string            `json:"tag"`
		Assets  map[string]string `json:"assets"`
	}
	if err := json.Unmarshal(doc, &sums); err != nil {
		t.Fatalf("decoding checksums: %v", err)
	}
	if sums.Version != v {
		t.Errorf("version = %q, want %q", sums.Version, v)
	}
	if sums.Tag != "ai-setup--v"+v {
		t.Errorf("tag = %q, want %q", sums.Tag, "ai-setup--v"+v)
	}
	for _, asset := range releaseAssets(v) {
		if _, ok := sums.Assets[asset]; !ok {
			t.Errorf("assets lack %s", asset)
		}
	}
}

// assertDist checks the release files in dist against the assets there:
// SHA256SUMS lists each asset's sha256 in release order and checksums.json
// carries the same hashes in the layout renderedChecksums shows.
func assertDist(t *testing.T, dist, v string) {
	t.Helper()
	assets := releaseAssets(v)
	sums := make([]string, len(assets))
	var wantSums strings.Builder
	for i, asset := range assets {
		sums[i] = sha256Of(t, filepath.Join(dist, asset))
		wantSums.WriteString(sums[i] + "  " + asset + "\n")
	}
	if got := readText(t, filepath.Join(dist, "SHA256SUMS")); got != wantSums.String() {
		t.Errorf("SHA256SUMS =\n%s\nwant\n%s", got, wantSums.String())
	}
	checksums := readText(t, filepath.Join(dist, "checksums.json"))
	assertReleaseChecksums(t, []byte(checksums), v)
	if want := renderedChecksums(v, sums); checksums != want {
		t.Errorf("checksums.json =\n%s\nwant\n%s", checksums, want)
	}
}

func TestReleaseBuildWritesSumsAndChecksums(t *testing.T) {
	tree := newReleaseTree(t)

	got := tree.run(t, tree.stubGo(t, pinnedToolchain(t)), "build")

	if got.exit != 0 {
		t.Fatalf("exit = %d, want 0 (stderr %q)", got.exit, got.stderr)
	}
	assertDist(t, filepath.Join(tree.dir, "dist"), version.Version)
}

func TestReleaseBuildFiveAssets(t *testing.T) {
	assertDist(t, realBuild(t), version.Version)
}

// The cross builds are real binaries: the one for this host runs.
func TestReleaseBuildHostBinaryRuns(t *testing.T) {
	dist := realBuild(t)
	host := "ai-setup_" + version.Version + "_" + runtime.GOOS + "_" + runtime.GOARCH
	if runtime.GOOS == "windows" {
		host += ".exe"
	}

	out, err := exec.Command(filepath.Join(dist, host), "--version").Output()

	if err != nil {
		t.Fatalf("%s --version: %v", host, err)
	}
	if !strings.Contains(string(out), "ai-setup "+version.Version+" ") {
		t.Errorf("%s --version = %q, want it to report %s", host, out, version.Version)
	}
}

func assertStderr(t *testing.T, got scriptRun, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(got.stderr, want) {
			t.Errorf("stderr = %q, want it to contain %q", got.stderr, want)
		}
	}
}

// assertNothingBuilt fails when the script built anything or created dist/.
func assertNothingBuilt(t *testing.T, tree releaseTree) {
	t.Helper()
	if builds := buildCalls(tree.goCalls(t)); builds != nil {
		t.Errorf("go build calls = %q, want none", builds)
	}
	if _, err := os.Stat(filepath.Join(tree.dir, "dist")); err == nil {
		t.Errorf("dist/ exists, want nothing built")
	}
}

func TestReleaseToolchainMismatchFails(t *testing.T) {
	tree := newReleaseTree(t)
	pinned := pinnedToolchain(t)

	got := tree.run(t, tree.stubGo(t, "go1.26.0"), "build")

	if got.exit == 0 {
		t.Errorf("exit = 0, want != 0")
	}
	assertStderr(t, got, "toolchain mismatch", pinned, "go1.26.0")
	assertNothingBuilt(t, tree)
}

// hostileBuildEnv holds settings, from the environment or `go env -w`,
// that change the generated code when go build honours them.
var hostileBuildEnv = []string{"GOFLAGS=-gcflags=all=-N", "GOAMD64=v3", "GOARM64=v9.0"}

func TestReleaseBuildIgnoresHostCodegenSettings(t *testing.T) {
	clean, hostile := newReleaseTree(t), newReleaseTree(t)

	cleanRun := clean.run(t, clean.stubGo(t, pinnedToolchain(t)), "build")
	hostileRun := hostile.run(t, append(hostile.stubGo(t, pinnedToolchain(t)), hostileBuildEnv...), "build")

	if cleanRun.exit != 0 || hostileRun.exit != 0 {
		t.Fatalf("exits = %d, %d, want 0 (stderr %q, %q)", cleanRun.exit, hostileRun.exit, cleanRun.stderr, hostileRun.stderr)
	}
	want := readText(t, filepath.Join(clean.dir, "dist", "checksums.json"))
	if got := readText(t, filepath.Join(hostile.dir, "dist", "checksums.json")); got != want {
		t.Errorf("checksums with %v =\n%s\nwant the clean build's\n%s", hostileBuildEnv, got, want)
	}
}

// Two real builds, the second under hostile settings, give the same bytes.
func TestReleaseBuildReproducible(t *testing.T) {
	first := realBuild(t)
	second := realBuild(t, hostileBuildEnv...)

	want := readText(t, filepath.Join(first, "checksums.json"))
	if got := readText(t, filepath.Join(second, "checksums.json")); got != want {
		t.Errorf("second build checksums =\n%s\nwant the first build's\n%s", got, want)
	}
}

func TestReleaseWithoutVersionFails(t *testing.T) {
	tree := newReleaseTree(t)
	versionFile := filepath.Join(tree.dir, "internal", "version", "version.go")
	if err := os.WriteFile(versionFile, []byte("package version\n"), 0o644); err != nil {
		t.Fatalf("writing %s: %v", versionFile, err)
	}

	got := tree.run(t, tree.stubGo(t, pinnedToolchain(t)), "build")

	if got.exit == 0 {
		t.Errorf("exit = 0, want != 0")
	}
	assertStderr(t, got, "internal/version/version.go")
	assertNothingBuilt(t, tree)
}

func distAssets(t *testing.T, dist string) []string {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(dist, "ai-setup_*"))
	if err != nil {
		t.Fatalf("listing %s: %v", dist, err)
	}
	for i, m := range matches {
		matches[i] = filepath.Base(m)
	}
	return matches
}

// The release uploads dist/ai-setup_*, so assets of an earlier build must
// not survive into it.
func TestReleaseBuildDropsStaleAssets(t *testing.T) {
	tree := newReleaseTree(t)
	for _, stale := range releaseAssets("0.0.9") {
		writeExecutable(t, filepath.Join(tree.dir, "dist", stale), "old\n")
	}

	got := tree.run(t, tree.stubGo(t, pinnedToolchain(t)), "build")

	if got.exit != 0 {
		t.Fatalf("exit = %d, want 0 (stderr %q)", got.exit, got.stderr)
	}
	want := releaseAssets(version.Version)
	if assets := distAssets(t, filepath.Join(tree.dir, "dist")); strings.Join(assets, " ") != strings.Join(want, " ") {
		t.Errorf("dist assets = %q, want %q", assets, want)
	}
}

// releaseTools are the host programs release-build.sh and the go stub need,
// leaving out every sha256 tool.
var releaseTools = []string{"sh", "sed", "dirname", "mkdir", "rm"}

// onlyReleaseTools replaces PATH with releaseTools, extra host programs and
// the go stub, so a test decides which sha256 tool exists.
func (tree releaseTree) onlyReleaseTools(t *testing.T, extra ...string) []string {
	t.Helper()
	path := onlyToolsPath(t, filepath.Join(tree.dir, "tools"), append(releaseTools, extra...),
		[]string{filepath.Join(absPath(t, releaseStubs), "go")})
	return append(tree.stubGo(t, pinnedToolchain(t)), path)
}

func TestReleaseShasumFallback(t *testing.T) {
	tree := newReleaseTree(t)

	got := tree.run(t, tree.onlyReleaseTools(t, "shasum"), "build")

	if got.exit != 0 {
		t.Fatalf("exit = %d, want 0 (stderr %q)", got.exit, got.stderr)
	}
	assertDist(t, filepath.Join(tree.dir, "dist"), version.Version)
}

func TestReleaseNoShaToolFails(t *testing.T) {
	tree := newReleaseTree(t)

	got := tree.run(t, tree.onlyReleaseTools(t), "build")

	if got.exit == 0 {
		t.Errorf("exit = 0, want != 0")
	}
	assertStderr(t, got, "release-build.sh: ", "sha256sum", "shasum")
	assertNothingBuilt(t, tree)
}

func TestReleaseUsageExits2(t *testing.T) {
	for name, args := range map[string][]string{
		"no command":      nil,
		"unknown command": {"deploy"},
		"extra argument":  {"build", "now"},
	} {
		t.Run(name, func(t *testing.T) {
			tree := newReleaseTree(t)

			got := tree.run(t, tree.stubGo(t, pinnedToolchain(t)), args...)

			if got.exit != 2 {
				t.Errorf("exit = %d, want 2", got.exit)
			}
			assertStderr(t, got, "usage: release-build.sh build|verify")
			assertNothingBuilt(t, tree)
		})
	}
}

// released builds the tree with the go stub and commits the result as
// release/checksums.json, as the release PR does; it returns that file.
func (tree releaseTree) released(t *testing.T) string {
	t.Helper()
	if got := tree.run(t, tree.stubGo(t, pinnedToolchain(t)), "build"); got.exit != 0 {
		t.Fatalf("build: exit = %d, want 0 (stderr %q)", got.exit, got.stderr)
	}
	committed := filepath.Join(tree.dir, "release", "checksums.json")
	copyFile(t, filepath.Join(tree.dir, "dist", "checksums.json"), committed, 0o644)
	return committed
}

// flipFirstHex changes the first hex digit of the line naming asset.
func flipFirstHex(t *testing.T, path, asset string) (before, after string) {
	t.Helper()
	doc := readText(t, path)
	prefix := "\"" + asset + "\": \""
	i := strings.Index(doc, prefix)
	if i < 0 {
		t.Fatalf("%s has no line for %s", path, asset)
	}
	at := i + len(prefix)
	flipped := byte('0')
	if doc[at] == '0' {
		flipped = '1'
	}
	tampered := doc[:at] + string(flipped) + doc[at+1:]
	if err := os.WriteFile(path, []byte(tampered), 0o644); err != nil {
		t.Fatalf("writing %s: %v", path, err)
	}
	end := at + 64
	return doc[at:end], tampered[at:end]
}

func TestReleaseVerifyDetectsTamper(t *testing.T) {
	tree := newReleaseTree(t)
	committed := tree.released(t)
	real, tampered := flipFirstHex(t, committed, releaseAssets(version.Version)[2])

	got := tree.run(t, tree.stubGo(t, pinnedToolchain(t)), "verify")

	if got.exit == 0 {
		t.Errorf("exit = 0, want != 0")
	}
	for _, want := range []string{"-    \"" + releaseAssets(version.Version)[2] + "\": \"" + tampered, "+    \"" + releaseAssets(version.Version)[2] + "\": \"" + real} {
		if !strings.Contains(got.stdout, want) {
			t.Errorf("stdout = %q, want the diff line %q", got.stdout, want)
		}
	}
	assertStderr(t, got, "release/checksums.json")
}

func TestReleaseVerifyMatchesCommittedChecksums(t *testing.T) {
	tree := newReleaseTree(t)
	tree.released(t)

	got := tree.run(t, tree.stubGo(t, pinnedToolchain(t)), "verify")

	if got.exit != 0 {
		t.Errorf("exit = %d, want 0 (stdout %q, stderr %q)", got.exit, got.stdout, got.stderr)
	}
}

// verify hashes the assets themselves, so an asset swapped after the build
// fails even though dist/checksums.json still matches.
func TestReleaseVerifyDetectsTamperedAsset(t *testing.T) {
	tree := newReleaseTree(t)
	tree.released(t)
	asset := releaseAssets(version.Version)[0]
	writeExecutable(t, filepath.Join(tree.dir, "dist", asset), "swapped\n")

	got := tree.run(t, tree.stubGo(t, pinnedToolchain(t)), "verify")

	if got.exit == 0 {
		t.Errorf("exit = 0, want != 0")
	}
	if !strings.Contains(got.stdout, "+    \""+asset+"\": \""+sha256Of(t, filepath.Join(tree.dir, "dist", asset))) {
		t.Errorf("stdout = %q, want a diff line with the swapped asset's sha256", got.stdout)
	}
}

func TestReleaseVerifyWithoutCommittedChecksumsFails(t *testing.T) {
	tree := newReleaseTree(t)
	tree.released(t)
	if err := os.Remove(filepath.Join(tree.dir, "release", "checksums.json")); err != nil {
		t.Fatal(err)
	}

	got := tree.run(t, tree.stubGo(t, pinnedToolchain(t)), "verify")

	if got.exit == 0 {
		t.Errorf("exit = 0, want != 0")
	}
	assertStderr(t, got, "release/checksums.json")
}

func TestReleaseVerifyMissingAssetFails(t *testing.T) {
	tree := newReleaseTree(t)
	tree.released(t)
	asset := releaseAssets(version.Version)[4]
	if err := os.Remove(filepath.Join(tree.dir, "dist", asset)); err != nil {
		t.Fatal(err)
	}

	got := tree.run(t, tree.stubGo(t, pinnedToolchain(t)), "verify")

	if got.exit == 0 {
		t.Errorf("exit = 0, want != 0")
	}
	assertStderr(t, got, "release-build.sh: ", asset)
}

// verify runs where the assets are published, which need not have the
// pinned Go: it hashes files and never calls go.
func TestReleaseVerifyNeedsNoGo(t *testing.T) {
	tree := newReleaseTree(t)
	tree.released(t)
	if err := os.Remove(tree.goLog); err != nil {
		t.Fatal(err)
	}

	got := tree.run(t, tree.stubGo(t, "go1.26.0"), "verify")

	if got.exit != 0 {
		t.Errorf("exit = %d, want 0 (stderr %q)", got.exit, got.stderr)
	}
	if calls := tree.goCalls(t); calls != nil {
		t.Errorf("go calls = %q, want none", calls)
	}
}

// The committed checksums are what every launcher verifies against; they
// exist from the release PR on.
func TestReleaseChecksumsFileValidIfPresent(t *testing.T) {
	doc, err := os.ReadFile("../../release/checksums.json")
	if errors.Is(err, os.ErrNotExist) {
		t.Skip("no release/checksums.json before the release PR")
	}
	if err != nil {
		t.Fatalf("reading release/checksums.json: %v", err)
	}
	assertReleaseChecksums(t, doc, version.Version)
}

// A sha256 tool that cannot read an asset must stop the build instead of
// leaving an empty hash in SHA256SUMS and checksums.json.
func TestReleaseBuildFailsWhenHashingFails(t *testing.T) {
	tree := newReleaseTree(t)
	failing := filepath.Join(tree.dir, "failing-sha")
	writeExecutable(t, filepath.Join(failing, "sha256sum"), "#!/bin/sh\necho \"sha256sum: $1: Operation not permitted\" >&2\nexit 1\n")
	env := append(tree.stubGo(t, pinnedToolchain(t)),
		"PATH="+strings.Join([]string{failing, absPath(t, releaseStubs), os.Getenv("PATH")}, string(os.PathListSeparator)))

	got := tree.run(t, env, "build")

	if got.exit == 0 {
		t.Errorf("exit = 0, want != 0")
	}
	assertStderr(t, got, "release-build.sh: ", releaseAssets(version.Version)[0])
	if _, err := os.Stat(filepath.Join(tree.dir, "dist", "checksums.json")); err == nil {
		t.Errorf("dist/checksums.json exists, want none without every hash")
	}
}
