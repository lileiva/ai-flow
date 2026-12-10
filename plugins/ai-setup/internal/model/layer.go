// Package model holds the domain types shared by checks, the runner and the
// report: layers, statuses and check results.
package model

import (
	"fmt"
	"slices"
)

// Layer is one of the fixed dimensions a check scores.
type Layer string

const (
	LayerCI               Layer = "ci"
	LayerCoverage         Layer = "coverage"
	LayerEscapes          Layer = "escapes"
	LayerSecrets          Layer = "secrets"
	LayerQADeploy         Layer = "qa-deploy"
	LayerProdProtection   Layer = "prod-protection"
	LayerPostDeployVerify Layer = "post-deploy-verify"
	LayerAgentContext     Layer = "agent-context"
)

var canonicalLayers = []Layer{
	LayerCI,
	LayerCoverage,
	LayerEscapes,
	LayerSecrets,
	LayerQADeploy,
	LayerProdProtection,
	LayerPostDeployVerify,
	LayerAgentContext,
}

// Layers returns the layers in canonical report and scoring order.
func Layers() []Layer {
	return slices.Clone(canonicalLayers)
}

// ParseLayer returns the layer named s, or an error when s is not a layer.
func ParseLayer(s string) (Layer, error) {
	layer := Layer(s)
	if !slices.Contains(canonicalLayers, layer) {
		return "", fmt.Errorf("unknown layer %q", s)
	}
	return layer, nil
}
