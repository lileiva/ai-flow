// Package conformance discovers the fixture cases that every pack check must
// satisfy.
package conformance

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Case is one fixture repository and the status its check must report on it.
type Case struct {
	Pack    string
	CheckID string
	Status  string
	Name    string
	Dir     string
	Expect  Expect
}

// Expect holds the optional `<case>.expect.json` assertions of a case.
type Expect struct {
	EvidencePaths []string `json:"evidencePaths"`
}

var statuses = []string{"pass", "warn", "fail", "skip"}

// caseDepth is the number of segments in `<pack>/checks/<check>/fixtures/<status>/<case>`.
const caseDepth = 6

// Cases lists the fixture cases under packsRoot in lexical path order.
func Cases(packsRoot string) ([]Case, error) {
	fsys := os.DirFS(packsRoot)
	var cases []Case
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		parts := strings.Split(p, "/")
		if !d.IsDir() || len(parts) < caseDepth {
			return nil
		}
		if !isCasePath(parts) {
			return fs.SkipDir
		}
		expect, err := readExpect(fsys, p+".expect.json")
		if err != nil {
			return err
		}
		cases = append(cases, Case{
			Pack:    parts[0],
			CheckID: parts[0] + "/" + parts[2],
			Status:  parts[4],
			Name:    parts[5],
			Dir:     filepath.Join(packsRoot, filepath.FromSlash(p)),
			Expect:  expect,
		})
		return fs.SkipDir
	})
	if err != nil {
		return nil, fmt.Errorf("conformance cases in %s: %w", packsRoot, err)
	}
	return cases, nil
}

func isCasePath(parts []string) bool {
	return parts[1] == "checks" && parts[3] == "fixtures" && slices.Contains(statuses, parts[4])
}

func readExpect(fsys fs.FS, name string) (Expect, error) {
	var expect Expect
	data, err := fs.ReadFile(fsys, name)
	if errors.Is(err, fs.ErrNotExist) {
		return expect, nil
	}
	if err != nil {
		return expect, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&expect); err != nil {
		return expect, fmt.Errorf("%s: %w", name, err)
	}
	return expect, nil
}
