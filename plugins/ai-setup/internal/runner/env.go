package runner

import "os"

// checkEnv is the whole environment a check sees: PATH and HOME from the
// caller plus the AI_SETUP_* contract variables, so nothing else of the
// caller's environment (tokens, credentials) reaches a check.
func checkEnv(s Spec) []string {
	options := string(s.Options)
	if options == "" {
		options = "{}"
	}
	return []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + os.Getenv("HOME"),
		"AI_SETUP_REPO=" + s.Repo,
		"AI_SETUP_CHECK_ID=" + s.CheckID,
		"AI_SETUP_OFFLINE=" + offlineFlag(s.Offline),
		"AI_SETUP_BIN=" + s.Self,
		"AI_SETUP_OPTIONS=" + options,
	}
}

func offlineFlag(offline bool) string {
	if offline {
		return "1"
	}
	return "0"
}
