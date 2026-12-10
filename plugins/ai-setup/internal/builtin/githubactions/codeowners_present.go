package githubactions

import (
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"strings"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
)

// codeownersLocations are the places GitHub looks for CODEOWNERS, in the
// order it looks: the first file found is the only one GitHub uses.
var codeownersLocations = []string{".github/CODEOWNERS", "CODEOWNERS", "docs/CODEOWNERS"}

// workflowFile stands for any workflow: a rule that owns it owns the
// workflows directory.
const workflowFile = ".github/workflows/deploy.yml"

// CodeownersPresent passes when the CODEOWNERS file GitHub uses gives the
// workflows directory at least one owner: the last rule matching a workflow
// file wins, as on GitHub, so a later rule without owners unassigns it.
func CodeownersPresent(fsys fs.FS, _ model.Options) model.Result {
	for _, name := range codeownersLocations {
		src, err := fs.ReadFile(fsys, name)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return model.Error(err.Error())
		}
		rule, found := lastMatchingRule(string(src), workflowFile)
		if found && len(rule.owners) > 0 {
			return model.Pass()
		}
		evidence := model.Evidence{Path: name, Message: "no rule matches .github/workflows/"}
		if found {
			evidence.Line = rule.line
			evidence.Message = fmt.Sprintf("rule %q has no owners and is the last one matching .github/workflows/", rule.pattern)
		}
		result := model.Fail()
		result.Summary = "CODEOWNERS gives .github/workflows/ no owner"
		result.Evidence = []model.Evidence{evidence}
		return result
	}
	result := model.Fail()
	result.Summary = "no CODEOWNERS file in .github/, the repository root or docs/"
	return result
}

type codeownersRule struct {
	pattern string
	owners  []string
	line    int
}

func lastMatchingRule(src, file string) (codeownersRule, bool) {
	var last codeownersRule
	found := false
	for i, text := range strings.Split(src, "\n") {
		text, _, _ = strings.Cut(text, "#")
		fields := strings.Fields(text)
		if len(fields) == 0 {
			continue
		}
		rule := codeownersRule{pattern: fields[0], owners: fields[1:], line: i + 1}
		if codeownersPattern(rule.pattern).MatchString(file) {
			last, found = rule, true
		}
	}
	return last, found
}

// codeownersPattern compiles a gitignore-style CODEOWNERS pattern: a pattern
// with a slash before its end is anchored at the repository root, one without
// matches at any depth, and a matched directory owns everything below it
// except after a trailing `/*`, which GitHub limits to the files directly in
// that directory.
func codeownersPattern(pattern string) *regexp.Regexp {
	trimmed := strings.TrimSuffix(pattern, "/")
	prefix := "(^|.*/)"
	if strings.Contains(trimmed, "/") {
		prefix = "^"
		trimmed = strings.TrimPrefix(trimmed, "/")
	}
	below := "(/.*)?"
	if strings.HasSuffix(pattern, "/*") {
		below = ""
	}
	return regexp.MustCompile(prefix + segmentsPattern(strings.Split(trimmed, "/")) + below + "$")
}

// segmentsPattern turns path segments into a regexp: `**` spans any number of
// directories, `*` stays inside one segment.
func segmentsPattern(segments []string) string {
	var b strings.Builder
	for i, segment := range segments {
		last := i == len(segments)-1
		switch {
		case segment == "**" && last:
			b.WriteString(".*")
		case segment == "**":
			b.WriteString("(.*/)?")
		default:
			b.WriteString(strings.ReplaceAll(regexp.QuoteMeta(segment), `\*`, "[^/]*"))
			if !last {
				b.WriteString("/")
			}
		}
	}
	return b.String()
}
