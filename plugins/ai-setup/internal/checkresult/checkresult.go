// Package checkresult maps model.Result to and from the check-result.v1 wire
// shape that checks print and the runner reads.
package checkresult

import "github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"

// Doc is the check-result.v1 wire shape: score and summary are always
// present (score null when the check did not score), evidence is always an
// array, and empty metrics, an empty recipe or a zero line are omitted.
type Doc struct {
	SchemaVersion int               `json:"schemaVersion"`
	Status        model.Status      `json:"status"`
	Score         *float64          `json:"score"`
	Summary       string            `json:"summary"`
	Evidence      []Evidence        `json:"evidence"`
	Metrics       map[string]Metric `json:"metrics,omitempty"`
	Recipe        string            `json:"recipe,omitempty"`
}

type Evidence struct {
	Path    string `json:"path"`
	Line    int    `json:"line,omitempty"`
	Message string `json:"message"`
}

type Metric struct {
	Value  int64        `json:"value"`
	Better model.Better `json:"better"`
}

func New(r model.Result) Doc {
	evidence := make([]Evidence, 0, len(r.Evidence))
	for _, e := range r.Evidence {
		evidence = append(evidence, Evidence{Path: e.Path, Line: e.Line, Message: e.Message})
	}
	metrics := make(map[string]Metric, len(r.Metrics))
	for name, m := range r.Metrics {
		metrics[name] = Metric{Value: m.Value, Better: m.Better}
	}
	return Doc{
		SchemaVersion: 1,
		Status:        r.Status,
		Score:         r.Score,
		Summary:       r.Summary,
		Evidence:      evidence,
		Metrics:       metrics,
		Recipe:        r.Recipe,
	}
}

// Result converts a decoded doc back to a model.Result.
func (d Doc) Result() model.Result {
	var evidence []model.Evidence
	for _, e := range d.Evidence {
		evidence = append(evidence, model.Evidence{Path: e.Path, Line: e.Line, Message: e.Message})
	}
	metrics := make(map[string]model.Metric, len(d.Metrics))
	for name, m := range d.Metrics {
		metrics[name] = model.Metric{Value: m.Value, Better: m.Better}
	}
	return model.Result{
		Status:   d.Status,
		Score:    d.Score,
		Summary:  d.Summary,
		Evidence: evidence,
		Metrics:  metrics,
		Recipe:   d.Recipe,
	}
}
