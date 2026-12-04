package rules

import (
	goversion "go/version"
	"maps"
	"regexp"
	"slices"
)

const (
	goMods       = "**/*go.mod"
	golangciRoot = ".golangci.yaml"
	golangciYAML = "**/.golangci.yaml"
	golangciYML  = "**/.golangci.yml"
)

var (
	stableGo  = regexp.MustCompile(`(?m)^[\t ]*go[\t ]+([0-9]+\.[0-9]+(?:\.[0-9]+)?)[\t ]*(?://[^\n]*)?$`)
	goimports = regexp.MustCompile(`\bgoimports\b`)
)

func goModuleFloor() Rule {
	const id = "go-module-floor"
	return Rule{
		ID:     id,
		Why:    "tracked Go modules must use a stable Go version of at least 1.27",
		Inputs: []Input{{Path: goMods, Format: Text, Glob: true, IncludeMissing: true}},
		Check: func(in Inputs) []Finding {
			r := &report{rule: id, path: goMods}
			files, _ := in[goMods].(map[string]any)
			if len(files) == 0 {
				r.add("no tracked Go modules found")
			}
			for _, path := range slices.Sorted(maps.Keys(files)) {
				text, ok := files[path].(string)
				if !ok {
					r.addAt(path, "tracked module is missing from the worktree")
					continue
				}
				directive := stableGo.FindStringSubmatch(text)
				switch {
				case directive == nil || !goversion.IsValid("go"+directive[1]):
					r.addAt(path, "missing stable numeric go directive")
				case goversion.Compare("go"+directive[1], "go1.27") < 0:
					r.addAt(path, "go directive must be at least 1.27, not %s", directive[1])
				}
			}
			return r.out
		},
	}
}

func goFormatterConfig() Rule {
	const id = "go-formatter-config"
	return Rule{
		ID:  id,
		Why: "Go fmt and lint share one root version-2 golangci config with gofumpt as the only formatter",
		Inputs: []Input{
			{Path: golangciRoot, Format: YAML},
			{Path: golangciYAML, Format: Text, Glob: true, IncludeMissing: true},
			{Path: golangciYML, Format: Text, Glob: true, IncludeMissing: true},
		},
		Check: func(in Inputs) []Finding {
			r := &report{rule: id, path: golangciRoot}
			cfg := in[golangciRoot]
			if v, _ := at(cfg, "version"); v != "2" && v != float64(2) {
				r.add("golangci-lint config must declare version 2")
			}
			if !slices.Equal(strs(cfg, "formatters", "enable"), []string{"gofumpt"}) {
				r.add("formatters.enable must contain only gofumpt")
			}
			if hasGoimports(cfg) {
				r.add("goimports must not be configured")
			}
			for _, glob := range []string{golangciYAML, golangciYML} {
				files, _ := in[glob].(map[string]any)
				for _, path := range slices.Sorted(maps.Keys(files)) {
					if path != golangciRoot {
						r.addAt(path, "use the shared root %s, not an extra config", golangciRoot)
					}
				}
			}
			return r.out
		},
	}
}

func hasGoimports(v any) bool {
	switch x := v.(type) {
	case string:
		return goimports.MatchString(x)
	case []any:
		return slices.ContainsFunc(x, hasGoimports)
	case map[string]any:
		for key, item := range x {
			if goimports.MatchString(key) || hasGoimports(item) {
				return true
			}
		}
	}
	return false
}
