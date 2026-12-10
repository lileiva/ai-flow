package model

import (
	"fmt"
	"slices"
)

// Status is the outcome a check reports.
type Status string

const (
	StatusPass        Status = "pass"
	StatusWarn        Status = "warn"
	StatusFail        Status = "fail"
	StatusSkip        Status = "skip"
	StatusUnavailable Status = "unavailable"
	StatusError       Status = "error"
)

var checkStatuses = []Status{StatusPass, StatusWarn, StatusFail, StatusSkip, StatusUnavailable, StatusError}

// ParseCheckStatus returns the status named s, or an error when a check
// cannot report it. "disabled" is an error: only the report marks a check
// disabled, from the configuration.
func ParseCheckStatus(s string) (Status, error) {
	status := Status(s)
	if !slices.Contains(checkStatuses, status) {
		return "", fmt.Errorf("unknown check status %q", s)
	}
	return status, nil
}
