// Package tsnode implements the checks of the typescript-node pack.
package tsnode

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/repofs"
)

const defaultMinThreshold = 80

var (
	jestConfigRE    = regexp.MustCompile(`^jest\.config\.(js|cjs|mjs|ts|cts|mts|json)$`)
	thresholdKeyRE  = regexp.MustCompile(`(?:^|[^\w$])["']?(?:branches|functions|lines|statements)["']?\s*:\s*(\d+(?:\.\d+)?)`)
	checkCoverageRE = regexp.MustCompile(`(?:^|[^\w$-])["']?(?:check-coverage|checkCoverage)["']?\s*:\s*true\b`)
	presetRE        = regexp.MustCompile(`(?:^|[^\w$])["']?preset["']?\s*:\s*["']([^"']+)["']`)
)

// CoverageThresholdConfigured passes when every jest, vitest, nyc or c8
// configuration in the repository sets a coverage threshold of at least the
// `min` option on branches, functions, lines or statements.
func CoverageThresholdConfigured(fsys fs.FS, options model.Options) model.Result {
	minimum, err := minOption(options)
	if err != nil {
		return model.Error(err.Error())
	}
	var configs, missing int
	var evidence []model.Evidence
	err = repofs.Walk(fsys, nil, func(p string) error {
		if !configName(path.Base(p)) {
			return nil
		}
		src, err := fs.ReadFile(fsys, p)
		if errors.Is(err, fs.ErrPermission) {
			return nil
		}
		if err != nil {
			return err
		}
		isConfig, configured := inspect(fsys, p, string(src), minimum)
		if !isConfig {
			return nil
		}
		configs++
		if !configured {
			missing++
			evidence = append(evidence, model.Evidence{Path: p, Message: "sets no coverage threshold of at least " + formatPercent(minimum)})
		}
		return nil
	})
	if err != nil {
		return model.Error(err.Error())
	}
	if configs == 0 {
		return model.Skip("no jest, vitest, nyc or c8 configuration")
	}
	r := model.Graded(configs-missing, configs)
	if missing > 0 {
		r.Summary = fmt.Sprintf("%d of %d test configurations set no coverage threshold of at least %s", missing, configs, formatPercent(minimum))
		r.Evidence = evidence
	}
	return r
}

// minOption reads the `min` option: the lowest threshold, in percent, that
// counts as configured.
func minOption(options model.Options) (float64, error) {
	v, present := options["min"]
	if !present {
		return defaultMinThreshold, nil
	}
	minimum, ok := v.(float64)
	if !ok {
		return 0, fmt.Errorf("option min: want a number, got %T", v)
	}
	return minimum, nil
}

func configName(base string) bool {
	return jestConfigRE.MatchString(base) || base == "package.json" ||
		strings.HasPrefix(base, "vitest.config.") || strings.HasPrefix(base, "vite.config.") ||
		strings.HasPrefix(base, ".nycrc") || strings.HasPrefix(base, ".c8rc")
}

// inspect reports whether the file at p, whose name passed configName, is a
// test configuration and whether it sets a coverage threshold of at least
// minimum. A package.json counts only when it configures jest, nyc or c8.
func inspect(fsys fs.FS, p, src string, minimum float64) (isConfig, configured bool) {
	base := path.Base(p)
	switch {
	case jestConfigRE.MatchString(base):
		return true, jestThreshold(fsys, p, src, minimum)
	case strings.HasPrefix(base, "vitest.config."):
		return true, vitestThreshold(src, minimum)
	case strings.HasPrefix(base, "vite.config."):
		return block(src, "test") != "", vitestThreshold(src, minimum)
	case strings.HasPrefix(base, ".nycrc"), strings.HasPrefix(base, ".c8rc"):
		return true, istanbulThreshold(src, minimum)
	default:
		jest, nyc, c8 := block(src, "jest"), block(src, "nyc"), block(src, "c8")
		return jest+nyc+c8 != "", jestThreshold(fsys, p, jest, minimum) ||
			istanbulThreshold(nyc, minimum) || istanbulThreshold(c8, minimum)
	}
}

// jestThreshold reads coverageThreshold from a jest configuration, or from the
// file its preset names relative to the configuration's directory.
func jestThreshold(fsys fs.FS, p, src string, minimum float64) bool {
	if reachesThreshold(block(src, "coverageThreshold"), minimum) {
		return true
	}
	m := presetRE.FindStringSubmatch(src)
	if m == nil {
		return false
	}
	preset, err := fs.ReadFile(fsys, path.Join(path.Dir(p), m[1]))
	return err == nil && reachesThreshold(block(string(preset), "coverageThreshold"), minimum)
}

func vitestThreshold(src string, minimum float64) bool {
	return reachesThreshold(block(block(src, "coverage"), "thresholds"), minimum)
}

// istanbulThreshold reads an nyc or c8 configuration, whose thresholds are
// enforced only with check-coverage.
func istanbulThreshold(src string, minimum float64) bool {
	return checkCoverageRE.MatchString(src) && reachesThreshold(src, minimum)
}

// block returns the text inside the braces that follow `key:` in src, or ""
// when src has no such object.
func block(src, key string) string {
	re := regexp.MustCompile(`(?:^|[^\w$])["']?` + regexp.QuoteMeta(key) + `["']?\s*:\s*\{`)
	loc := re.FindStringIndex(src)
	if loc == nil {
		return ""
	}
	depth := 1
	for i := loc[1]; i < len(src); i++ {
		switch src[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return src[loc[1]:i]
			}
		}
	}
	return src[loc[1]:]
}

func reachesThreshold(scope string, minimum float64) bool {
	for _, m := range thresholdKeyRE.FindAllStringSubmatch(scope, -1) {
		// The pattern admits only plain decimals, so ParseFloat can fail only
		// with ErrRange, whose ±Inf result still compares correctly.
		if v, _ := strconv.ParseFloat(m[1], 64); v >= minimum {
			return true
		}
	}
	return false
}

func formatPercent(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64) + "%"
}
