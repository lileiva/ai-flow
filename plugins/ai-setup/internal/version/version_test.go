package version_test

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/version"
)

const pluginRoot = "../.."

var changelogRelease = regexp.MustCompile(`(?m)^## \[([^\]]+)\]`)

func jsonVersion(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	var doc struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("decoding %s: %v", path, err)
	}
	return doc.Version
}

func TestVersionSync(t *testing.T) {
	if got := jsonVersion(t, pluginRoot+"/.claude-plugin/plugin.json"); got != version.Version {
		t.Errorf("plugin.json version = %q, want %q", got, version.Version)
	}

	changelog, err := os.ReadFile(pluginRoot + "/CHANGELOG.md")
	if err != nil {
		t.Fatalf("reading CHANGELOG.md: %v", err)
	}
	first := changelogRelease.FindSubmatch(changelog)
	if first == nil {
		t.Errorf("CHANGELOG.md has no \"## [x.y.z]\" heading")
	} else if got := string(first[1]); got != version.Version {
		t.Errorf("first CHANGELOG.md release = %q, want %q", got, version.Version)
	}

	checksums := pluginRoot + "/release/checksums.json"
	if _, err := os.Stat(checksums); errors.Is(err, fs.ErrNotExist) {
		return
	}
	if got := jsonVersion(t, checksums); got != version.Version {
		t.Errorf("release/checksums.json version = %q, want %q", got, version.Version)
	}
}

var datedRelease = regexp.MustCompile(`^## \[[^\]]+\] - \d{4}-\d{2}-\d{2}$`)

// Committed checksums mean the version is being released, so its changelog
// entry can no longer be "unreleased".
func TestReleasedVersionIsDated(t *testing.T) {
	if _, err := os.Stat(pluginRoot + "/release/checksums.json"); errors.Is(err, fs.ErrNotExist) {
		t.Skip("no release/checksums.json before the release PR")
	}
	changelog, err := os.ReadFile(pluginRoot + "/CHANGELOG.md")
	if err != nil {
		t.Fatalf("reading CHANGELOG.md: %v", err)
	}
	heading := changelogRelease.FindIndex(changelog)
	if heading == nil {
		t.Fatalf("CHANGELOG.md has no \"## [x.y.z]\" heading")
	}
	line, _, _ := strings.Cut(string(changelog[heading[0]:]), "\n")
	if !datedRelease.MatchString(line) {
		t.Errorf("CHANGELOG.md heading %q, want \"## [%s] - YYYY-MM-DD\" once release/checksums.json exists", line, version.Version)
	}
}
