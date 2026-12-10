package runner

import (
	"os/exec"
	"slices"
)

// network is the requirement on network access, which only --offline
// takes away; every other requirement names a binary looked up on PATH.
const network = "network"

func needsNetwork(requirement string) bool {
	return requirement == network || requirement == "gh"
}

// IsOffline reports whether a check with these requirements can run
// without network access and so counts in the offline score.
func IsOffline(requires []string) bool {
	return !slices.ContainsFunc(requires, needsNetwork)
}

// missingRequirement returns the first requirement of s this run cannot
// satisfy.
func (s Spec) missingRequirement() (string, bool) {
	for _, r := range s.Requires {
		if !s.satisfies(r) {
			return r, true
		}
	}
	return "", false
}

func (s Spec) satisfies(requirement string) bool {
	if s.Offline && needsNetwork(requirement) {
		return false
	}
	if requirement == network {
		return true
	}
	_, err := exec.LookPath(requirement)
	return err == nil
}
