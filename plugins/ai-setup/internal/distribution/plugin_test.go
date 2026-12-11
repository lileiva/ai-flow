package distribution_test

import (
	"encoding/json"
	"os"
	"testing"
)

const pluginManifest = "../../.claude-plugin/plugin.json"

// ai-setup installs and works on its own: it depends on no other plugin
// (ai-flow included) and asks the user for no configuration at install time.
func TestPluginJSONNoDependenciesNoUserConfig(t *testing.T) {
	var manifest map[string]any
	if err := json.Unmarshal([]byte(readText(t, pluginManifest)), &manifest); err != nil {
		t.Fatalf("decoding plugin.json: %v", err)
	}
	if manifest["name"] != "ai-setup" {
		t.Fatalf("plugin.json name = %v, want ai-setup", manifest["name"])
	}
	for _, key := range []string{"dependencies", "userConfig"} {
		if _, ok := manifest[key]; ok {
			t.Errorf("plugin.json declares %q, want no %s", key, key)
		}
	}
}

// Claude Code puts a plugin's top-level bin/ on PATH; ai-setup's binary is
// reached only through scripts/ai-setup, which verifies it first.
func TestNoTopLevelBinDir(t *testing.T) {
	if _, err := os.Lstat("../../bin"); !os.IsNotExist(err) {
		t.Errorf("plugins/ai-setup/bin: %v, want it absent", err)
	}
}
