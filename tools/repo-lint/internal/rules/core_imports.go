package rules

import (
	"fmt"
	"strings"
)

// ProductionGoFile says whether a directory entry is source the core
// preflight protects: Go, but not a test.
func ProductionGoFile(name string) bool {
	return strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go")
}

// RequireProductionCoreUnits rejects an empty projection: a core package with
// no production Go files cannot be judged, so the shell fails rather than
// letting the rule pass silently.
func RequireProductionCoreUnits(dir string, units []CoreUnit) error {
	if len(units) == 0 {
		return fmt.Errorf("%s: no production Go files", dir)
	}
	return nil
}

// CoreUnit describes a production Go file in a package checked as core.
type (
	CoreUnit struct {
		File      string
		Imports   []GoImport
		Selectors []GoSelector
	}
	GoImport   struct{ Path, Alias string }
	GoSelector struct {
		Qualifier, Name string
		Direct          bool
	}
)

func CoreValueAPIs() Rule {
	const id = "core-value-api-uses"
	inputs := []Input{{Path: "tools/repo-lint/internal/rules", Format: GoCoreFiles}, {Path: "tools/repo-lint/internal/jsonc", Format: GoCoreFiles}, {Path: "tools/repo-lint/internal/hclblocks", Format: GoCoreFiles}}
	return Rule{ID: id, Why: "core import exceptions permit only the reviewed value transformations", Inputs: inputs, check: func(in Inputs) []Finding {
		var findings []Finding
		for _, input := range inputs {
			units, ok := in[input.Path].([]CoreUnit)
			if !ok || len(units) == 0 {
				findings = append(findings, Finding{Path: input.Path, Rule: id, Message: "missing core source projection"})
				continue
			}
			for _, u := range units {
				for _, msg := range coreImportProblems(u) {
					findings = append(findings, Finding{Path: u.File, Rule: id, Message: msg})
				}
			}
		}
		return findings
	}}
}

func coreImportProblems(u CoreUnit) []string {
	var problems []string
	seen := map[string]bool{}
	aliases := map[string]int{}
	for _, imp := range u.Imports {
		aliases[imp.Alias]++
	}
	for _, imp := range u.Imports {
		if imp.Path != "html" && imp.Path != "go/version" {
			continue
		}
		if seen[imp.Path] {
			problems = append(problems, "duplicate import of "+imp.Path)
		}
		seen[imp.Path] = true
		if imp.Alias == "." || imp.Alias == "_" {
			problems = append(problems, imp.Path+" requires a named import")
			continue
		}
		if aliases[imp.Alias] != 1 {
			problems = append(problems, "ambiguous import alias "+imp.Alias)
		}
		for _, s := range u.Selectors {
			if s.Qualifier != imp.Alias {
				continue
			}
			allowed := imp.Path == "html" && s.Name == "UnescapeString" || imp.Path == "go/version" && (s.Name == "IsValid" || s.Name == "Compare")
			if !allowed || !s.Direct {
				problems = append(problems, fmt.Sprintf("%s.%s: only a direct call to a reviewed value API is permitted", imp.Path, s.Name))
			}
		}
	}
	return problems
}
