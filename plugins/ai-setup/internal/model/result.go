package model

// Result is what a check reports. Build it with the constructors so that the
// score always matches the status: 1 for pass, 0 for fail, nil when the check
// did not score.
type Result struct {
	Status   Status
	Score    *float64
	Summary  string
	Evidence []Evidence
	Recipe   string
}

// Evidence points at what a check saw. Path is relative to the repository
// root; Line 0 means the evidence has no line.
type Evidence struct {
	Path    string
	Line    int
	Message string
}

func Pass() Result {
	return Result{Status: StatusPass, Score: score(1)}
}

func Fail() Result {
	return Result{Status: StatusFail, Score: score(0)}
}

// Skip reports that the check does not apply to the repository.
func Skip(reason string) Result {
	return Result{Status: StatusSkip, Summary: reason}
}

// Error reports that the check could not produce a verdict.
func Error(reason string) Result {
	return Result{Status: StatusError, Summary: reason}
}

func score(v float64) *float64 {
	return &v
}
