package model

// Options is the decoded AI_SETUP_OPTIONS object handed to a check: the
// `.ai-setup.json` options of its pack merged with those of the check.
type Options map[string]any
