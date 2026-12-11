// Package packs embeds the official pack, check and recipe manifests, so
// their version is the binary's version by construction. Fixtures, recipe
// instructions and templates stay on disk.
package packs

import "embed"

// Official holds <pack>/pack.json, <pack>/checks/<check>/check.json and
// <pack>/recipes/<recipe>/recipe.json.
//
//go:embed */pack.json */checks/*/check.json */recipes/*/recipe.json
var Official embed.FS
