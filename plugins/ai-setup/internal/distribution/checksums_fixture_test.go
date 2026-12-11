package distribution_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"

	"github.com/lileiva/ai-flow/plugins/ai-setup/contracts"
)

// The launcher tests are only as good as their checksums file: it must have
// the shape release-build.sh writes and name the fake release's sha256.
func TestChecksumsFixtureIsAReleaseOfTheFake(t *testing.T) {
	doc, err := os.ReadFile(checksumsFixture)
	if err != nil {
		t.Fatalf("reading %s: %v", checksumsFixture, err)
	}
	if err := contracts.Validate(contracts.ReleaseChecksumsV1, doc); err != nil {
		t.Fatalf("%s: %v", checksumsFixture, err)
	}
	fake, err := os.ReadFile(fakeRelease)
	if err != nil {
		t.Fatalf("reading %s: %v", fakeRelease, err)
	}
	sum := sha256.Sum256(fake)
	want := hex.EncodeToString(sum[:])

	var sums struct {
		Version string            `json:"version"`
		Assets  map[string]string `json:"assets"`
	}
	if err := json.Unmarshal(doc, &sums); err != nil {
		t.Fatalf("decoding %s: %v", checksumsFixture, err)
	}
	if sums.Version != testVersion {
		t.Errorf("version = %q, want %q", sums.Version, testVersion)
	}
	for asset, got := range sums.Assets {
		if got != want {
			t.Errorf("%s = %s, want the sha256 of %s %s", asset, got, fakeRelease, want)
		}
	}
}
