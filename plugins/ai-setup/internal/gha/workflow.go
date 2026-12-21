// Package gha parses GitHub Actions workflows into a normalized shape that
// keeps the YAML line numbers needed for evidence.
package gha

import (
	"fmt"

	"go.yaml.in/yaml/v3"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/yamlx"
)

// Workflow is one parsed `.github/workflows/*.yml` file.
type Workflow struct {
	Path   string
	Name   string
	On     On
	OnLine int
	Jobs   []Job
}

// On lists the workflow triggers and the trigger details the checks read.
type On struct {
	Events       []string
	PushBranches []string
	WorkflowRun  WorkflowRun
}

// WorkflowRun holds the `on.workflow_run` filter.
type WorkflowRun struct {
	Workflows []string
	Types     []string
}

// Job is one entry of `jobs`, in document order.
type Job struct {
	ID              string
	Name            string
	Uses            string
	Needs           []string
	If              string
	Environment     string
	ContinueOnError string
	Steps           []Step
	// With holds the scalar inputs a job passes to the reusable workflow it calls.
	With map[string]string
	Line int
}

// Step is one entry of a job's `steps`.
type Step struct {
	Name            string
	Uses            string
	Run             string
	ContinueOnError string
}

// Parse decodes a workflow file; path is kept on the result and in errors.
func Parse(path string, src []byte) (Workflow, error) {
	root, err := yamlx.Decode(src)
	if err != nil {
		return Workflow{}, fmt.Errorf("%s: %w", path, err)
	}
	if root.Kind != yaml.MappingNode {
		return Workflow{}, fmt.Errorf("%s: yaml: line %d: workflow must be a mapping", path, root.Line)
	}
	wf := Workflow{Path: path}
	for _, kv := range pairs(root) {
		key, value := kv[0], kv[1]
		switch key.Value {
		case "name":
			wf.Name = value.Value
		case "on":
			wf.OnLine = key.Line
			wf.On = parseOn(value)
		case "jobs":
			wf.Jobs = parseJobs(value)
		}
	}
	return wf, nil
}

func parseOn(n *yaml.Node) On {
	if n.Kind != yaml.MappingNode {
		return On{Events: scalars(n)}
	}
	var on On
	for _, kv := range pairs(n) {
		event, filter := kv[0].Value, kv[1]
		on.Events = append(on.Events, event)
		switch event {
		case "push":
			on.PushBranches = scalars(lookup(filter, "branches"))
		case "workflow_run":
			on.WorkflowRun = WorkflowRun{
				Workflows: scalars(lookup(filter, "workflows")),
				Types:     scalars(lookup(filter, "types")),
			}
		}
	}
	return on
}

func parseJobs(n *yaml.Node) []Job {
	var jobs []Job
	for _, kv := range pairs(n) {
		id, body := kv[0], kv[1]
		jobs = append(jobs, Job{
			ID:              id.Value,
			Name:            lookup(body, "name").Value,
			Uses:            lookup(body, "uses").Value,
			Needs:           scalars(lookup(body, "needs")),
			If:              lookup(body, "if").Value,
			Environment:     environmentName(lookup(body, "environment")),
			ContinueOnError: lookup(body, "continue-on-error").Value,
			Steps:           parseSteps(lookup(body, "steps")),
			With:            scalarMap(lookup(body, "with")),
			Line:            id.Line,
		})
	}
	return jobs
}

func parseSteps(n *yaml.Node) []Step {
	var steps []Step
	for _, body := range items(n, yaml.MappingNode) {
		steps = append(steps, Step{
			Name:            lookup(body, "name").Value,
			Uses:            lookup(body, "uses").Value,
			Run:             lookup(body, "run").Value,
			ContinueOnError: lookup(body, "continue-on-error").Value,
		})
	}
	return steps
}

// scalarMap returns the scalar entries of a mapping, or nil when it has none.
func scalarMap(n *yaml.Node) map[string]string {
	var out map[string]string
	for _, kv := range pairs(n) {
		if kv[1].Kind != yaml.ScalarNode {
			continue
		}
		if out == nil {
			out = map[string]string{}
		}
		out[kv[0].Value] = kv[1].Value
	}
	return out
}

// environmentName accepts both `environment: name` and `environment: {name: ...}`.
func environmentName(n *yaml.Node) string {
	if n.Kind == yaml.MappingNode {
		return lookup(n, "name").Value
	}
	return n.Value
}

// lookup returns the value of key in mapping m, or an empty node when absent.
func lookup(m *yaml.Node, key string) *yaml.Node {
	for _, kv := range pairs(m) {
		if kv[0].Value == key {
			return kv[1]
		}
	}
	return &yaml.Node{}
}

// pairs returns the key/value pairs of a mapping, and nothing for other kinds.
func pairs(m *yaml.Node) [][2]*yaml.Node {
	if m.Kind != yaml.MappingNode {
		return nil
	}
	var out [][2]*yaml.Node
	for i := 0; i+1 < len(m.Content); i += 2 {
		out = append(out, [2]*yaml.Node{m.Content[i], resolve(m.Content[i+1])})
	}
	return out
}

// scalars reads a field that GitHub accepts as one string or a list of strings.
func scalars(n *yaml.Node) []string {
	if n.Kind == yaml.ScalarNode {
		return []string{n.Value}
	}
	var out []string
	for _, item := range items(n, yaml.ScalarNode) {
		out = append(out, item.Value)
	}
	return out
}

// items returns the entries of a sequence that have the given kind.
func items(seq *yaml.Node, kind yaml.Kind) []*yaml.Node {
	if seq.Kind != yaml.SequenceNode {
		return nil
	}
	var out []*yaml.Node
	for _, item := range seq.Content {
		if item = resolve(item); item.Kind == kind {
			out = append(out, item)
		}
	}
	return out
}

// resolve follows YAML aliases, which GitHub Actions accepts in workflows.
func resolve(n *yaml.Node) *yaml.Node {
	for n.Kind == yaml.AliasNode {
		n = n.Alias
	}
	return n
}
