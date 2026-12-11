package core

import (
	"encoding/json"
	"errors"
	"io/fs"
	"path"
	"strconv"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/yamlx"
)

const aiFlowConfig = ".ai-flow.json"

const (
	noMapSummary      = "ai-flow's qa-verify phase is off: set qaVerify.map in .ai-flow.json to the project's verification map (see ai-flow skills/_shared/qa-verification.md)"
	badConfigSummary  = ".ai-flow.json cannot be read as an ai-flow configuration"
	badPathSummary    = "qaVerify.map in .ai-flow.json does not name a file in the repository"
	missingMapSummary = "the verification map named in .ai-flow.json is missing"
	brokenMapSummary  = "the verification map named in .ai-flow.json does not parse"
)

// QAVerifyMapPresent passes when .ai-flow.json names, in qaVerify.map, a
// verification map that exists in the repository and parses as YAML or JSON.
// The map's own schema belongs to ai-flow and is not checked here.
func QAVerifyMapPresent(fsys fs.FS, _ model.Options) model.Result {
	src, err := fs.ReadFile(fsys, aiFlowConfig)
	if errors.Is(err, fs.ErrNotExist) {
		return model.Skip("no .ai-flow.json: the project does not use ai-flow")
	}
	if err != nil {
		return model.Error(err.Error())
	}
	mapPath, failure, ok := configuredMap(src)
	if !ok {
		return failure
	}
	mapSrc, err := fs.ReadFile(fsys, mapPath)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return mapFailure(missingMapSummary, aiFlowConfig, "qaVerify.map names "+mapPath+", which does not exist")
	case err != nil:
		return model.Error(err.Error())
	}
	if _, err := yamlx.ParseDocument(mapPath, mapSrc); err != nil {
		return mapFailure(brokenMapSummary, mapPath, mapPath+" does not parse: "+err.Error())
	}
	return model.Pass()
}

// configuredMap returns the clean repository path that the .ai-flow.json
// source names in qaVerify.map, or the failure that explains why it names none.
func configuredMap(src []byte) (string, model.Result, bool) {
	var doc any
	if err := json.Unmarshal(src, &doc); err != nil {
		return "", mapFailure(badConfigSummary, aiFlowConfig, ".ai-flow.json is not valid JSON: "+err.Error()), false
	}
	config, ok := doc.(map[string]any)
	if !ok {
		return "", mapFailure(badConfigSummary, aiFlowConfig, ".ai-flow.json is not a JSON object"), false
	}
	qaVerify, _ := config["qaVerify"].(map[string]any)
	named, present := qaVerify["map"]
	if !present {
		return "", mapFailure(noMapSummary, aiFlowConfig, "no qaVerify.map in .ai-flow.json"), false
	}
	mapPath, ok := named.(string)
	if !ok {
		return "", mapFailure(badPathSummary, aiFlowConfig, "qaVerify.map is not a path"), false
	}
	clean, inside := repoPath(mapPath)
	if !inside {
		return "", mapFailure(badPathSummary, aiFlowConfig, "qaVerify.map "+strconv.Quote(mapPath)+" is not a path inside the repository"), false
	}
	return clean, model.Result{}, true
}

// repoPath cleans a repository-relative path and reports whether it names a
// file inside the repository.
func repoPath(p string) (string, bool) {
	clean := path.Clean(p)
	return clean, p != "" && clean != "." && fs.ValidPath(clean)
}

func mapFailure(summary, path, message string) model.Result {
	r := model.Fail()
	r.Summary = summary
	r.Evidence = []model.Evidence{{Path: path, Message: message}}
	return r
}
