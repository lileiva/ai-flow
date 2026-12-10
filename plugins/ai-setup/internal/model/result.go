package model

import "fmt"

// Result is what a check reports. Build it with the constructors so that the
// score always matches the status: 1 for pass, 0 for fail, strictly between
// for warn, nil when the check did not score.
type Result struct {
	Status   Status
	Score    *float64
	Summary  string
	Evidence []Evidence
	Metrics  map[string]Metric
	Recipe   string
}

// Evidence points at what a check saw. Path is relative to the repository
// root; Line 0 means the evidence has no line.
type Evidence struct {
	Path    string
	Line    int
	Message string
}

// Better says which direction of a metric is an improvement.
type Better string

const (
	BetterLower  Better = "lower"
	BetterHigher Better = "higher"
)

// Metric is an exact count a check reports next to its score, so that a
// change too small to move the score still shows up.
type Metric struct {
	Value  int64
	Better Better
}

func LowerIsBetter(v int64) Metric {
	return Metric{Value: v, Better: BetterLower}
}

func HigherIsBetter(v int64) Metric {
	return Metric{Value: v, Better: BetterHigher}
}

func Pass() Result {
	return Result{Status: StatusPass, Score: score(1)}
}

func Fail() Result {
	return Result{Status: StatusFail, Score: score(0)}
}

// Warn reports a partial verdict. A score outside (0, 1) is a bug in the
// check, so it panics instead of emitting a result the contract rejects.
func Warn(s float64) Result {
	if s <= 0 || s >= 1 {
		panic(fmt.Sprintf("model.Warn: score %v outside (0, 1)", s))
	}
	return Result{Status: StatusWarn, Score: score(s)}
}

// Graded scores num satisfied items out of den: pass when all are, fail
// when none is, otherwise warn with the exact fraction.
func Graded(num, den int) Result {
	switch num {
	case den:
		return Pass()
	case 0:
		return Fail()
	}
	return Warn(float64(num) / float64(den))
}

// Skip reports that the check does not apply to the repository.
func Skip(reason string) Result {
	return Result{Status: StatusSkip, Summary: reason}
}

// Unavailable reports that the check could not run here, such as a missing
// binary or network in offline mode.
func Unavailable(reason string) Result {
	return Result{Status: StatusUnavailable, Summary: reason}
}

// Error reports that the check could not produce a verdict.
func Error(reason string) Result {
	return Result{Status: StatusError, Summary: reason}
}

func score(v float64) *float64 {
	return &v
}
