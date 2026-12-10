// Package runner executes checks as processes under the check-result
// contract.
package runner

import (
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
)

// SelfArg0 in a check's run argv stands for the running ai-setup binary.
const SelfArg0 = "ai-setup"

// stderrTailBytes is how much of the end of a failed check's stderr is kept
// as evidence.
const stderrTailBytes = 2 << 10

// maxStdout bounds what a check may print; more is a contract violation.
const maxStdout = 1 << 20

// Spec describes one check run. Repo is the absolute path of the audited
// repository, Self the path of the ai-setup binary that replaces a leading
// "ai-setup" in Argv, Options the JSON object handed to the check (empty
// means {}), Timeout how long the check may run (zero means 60s) and
// Requires what must be available for the check to run at all.
type Spec struct {
	CheckID  string
	Argv     []string
	Repo     string
	Self     string
	Offline  bool
	Options  json.RawMessage
	Timeout  time.Duration
	Requires []string
}

// RunOne runs one check and returns its result. A check that cannot start,
// exits non-zero or breaks the contract yields an error result, never a Go
// error, so the audit goes on with the other checks.
func RunOne(ctx context.Context, s Spec) model.Result {
	if r, missing := s.missingRequirement(); missing {
		return model.Unavailable("missing requirement: " + r)
	}
	stdout, failure := execute(ctx, s)
	if failure == nil {
		var r model.Result
		if r, failure = decode(stdout); failure == nil {
			return r
		}
	}
	return s.errorResult(failure)
}

// runFailure is a run that produced no result: summary says why in one
// line, detail is kept as evidence.
type runFailure struct {
	summary string
	detail  string
}

func (s Spec) command() string {
	if s.Argv[0] == SelfArg0 {
		return s.Self
	}
	return s.Argv[0]
}

// defaultTimeout bounds a check whose manifest sets no timeoutSeconds.
const defaultTimeout = 60 * time.Second

func (s Spec) timeout() time.Duration {
	if s.Timeout == 0 {
		return defaultTimeout
	}
	return s.Timeout
}

func execute(ctx context.Context, s Spec) ([]byte, *runFailure) {
	ctx, cancel := context.WithTimeout(ctx, s.timeout())
	defer cancel()
	cmd := exec.CommandContext(ctx, s.command(), s.Argv[1:]...)
	killGroupOnCancel(cmd)
	cmd.Dir = s.Repo
	cmd.Env = checkEnv(s)
	stdout := &cappedBuffer{limit: maxStdout}
	stderr := &tailBuffer{size: stderrTailBytes}
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case err != nil && ctx.Err() != nil:
		return nil, &runFailure{summary: "timeout after " + s.timeout().String(), detail: stderr.String()}
	case errors.As(err, &exit):
		return nil, &runFailure{summary: "check failed: " + exit.Error(), detail: stderr.String()}
	case err != nil:
		return nil, &runFailure{summary: "cannot run check: " + err.Error()}
	case stdout.overflow:
		return nil, violation("stdout exceeds 1 MiB")
	}
	return stdout.data, nil
}

const summaryLimit = 200

// errorResult turns a failure into an error result whose summary fits the
// contract and whose texts name the repository and the check's files
// without their absolute paths.
func (s Spec) errorResult(f *runFailure) model.Result {
	r := model.Error(truncate(strings.Join(strings.Fields(s.scrub(f.summary)), " "), summaryLimit))
	if detail := s.scrub(f.detail); detail != "" {
		r.Evidence = []model.Evidence{{Path: ".", Message: detail}}
	}
	return r
}

func (s Spec) scrub(text string) string {
	for _, arg := range append([]string{s.command()}, s.Argv[1:]...) {
		if filepath.IsAbs(arg) {
			text = strings.ReplaceAll(text, arg, filepath.Base(arg))
		}
	}
	return strings.ReplaceAll(text, s.Repo, ".")
}

func truncate(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit-1]) + "…"
}

// cappedBuffer keeps the first limit bytes and records whether more came.
type cappedBuffer struct {
	data     []byte
	limit    int
	overflow bool
}

// Write accepts all of p even past the limit, so that the check keeps
// running to its exit instead of dying on a closed pipe.
func (b *cappedBuffer) Write(p []byte) (int, error) {
	kept := p
	if room := b.limit - len(b.data); len(kept) > room {
		b.overflow = true
		kept = kept[:room]
	}
	b.data = append(b.data, kept...)
	return len(p), nil
}

// tailBuffer keeps the last size bytes written to it.
type tailBuffer struct {
	data []byte
	size int
}

func (b *tailBuffer) Write(p []byte) (int, error) {
	b.data = append(b.data, p...)
	if extra := len(b.data) - b.size; extra > 0 {
		b.data = b.data[extra:]
	}
	return len(p), nil
}

func (b *tailBuffer) String() string {
	return string(b.data)
}
