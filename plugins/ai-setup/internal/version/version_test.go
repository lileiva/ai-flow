package version_test

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"regexp"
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
