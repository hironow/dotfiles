package rules

import (
	"strings"
	"unicode/utf8"
)

func trackedRTKSettings() Rule {
	const id = "rtk-managed-settings-policy"
	return Rule{
		ID: id, Why: "the RTK permission test seam must not appear anywhere in managed settings",
		Inputs: []Input{{Path: jsInventoryPathspec, Format: TrackedPaths, Glob: true}, {Path: trackedFiles, Format: Text, Glob: true}},
		check: func(in Inputs) []Finding {
			r := &report{rule: id, path: "Git index"}
			entries, ok := in[jsInventoryPathspec].([]string)
			if !ok {
				r.add("missing index inventory")
				return r.out
			}
			files, _ := in[trackedFiles].(map[string]any)
			for _, name := range entries {
				if !strings.HasPrefix(name, ".claude/settings") || !strings.HasSuffix(name, ".json") {
					continue
				}
				source, ok := files[name].(string)
				switch {
				case !ok || !utf8.ValidString(source):
					r.addAt(name, "tracked settings must be readable UTF-8")
				case strings.Contains(source, "RTK_HOOK_PERMISSION_DECISION"):
					r.addAt(name, "remove the RTK permission test seam from managed settings")
				}
			}
			return r.out
		},
	}
}

// Keep the retired Coder docs explicit: the original cutover missed them.
// For docs/plan only the named plan retired, not neighboring rollout plans.
func newRetiredPrefixes() []string {
	return []string{
		"exe/README.md",
		"exe/docs/",
		"exe/coder/",
		"exe/cloudflared/",
		"exe/tailscale/",
		"tofu/exe/",
		"tests/exe/",
		"tests/docker/ExeStartup.Dockerfile",
		"tests/test_actor_type_injection.py",
		"tests/unit/test_cdr_wrapper.py",
		"tests/unit/test_vm_bootstrap.py",
		"tests/unit/test_publish_workflow.py",
		"tests/unit/test_exe_stack_mode.py",
		".github/workflows/publish-devcontainer.yaml",
		"exe/scripts/cdr",
		"exe/scripts/cdr-exec",
		"exe/scripts/cdr-header",
		"exe/scripts/cdr-job",
		"exe/scripts/cdr-project",
		"exe/scripts/bootstrap.sh",
		"exe/scripts/smoke.sh",
		"exe/scripts/teardown.sh",
		"exe/scripts/project-up.sh",
		"exe/scripts/project-down.sh",
		"exe/scripts/fetch-projects-env.sh",
		"exe/scripts/test-fetch-projects-env.sh",
		"exe/",
		"tofu/exe-platform/",
		"tofu/exe-cluster/",
		"tools/exe-reaper/",
		"tests/e2e/",
		"docs/plan/exe-google-ax.md",
		"docker/exe-task.Dockerfile",
		"scripts/check_exe_pins.py",
		"scripts/exe_platform_bootstrap.sh",
		".semgrep/rules/e2e/",
		"submodules/",
	}
}

func retiredStackInventory() Rule {
	retiredPrefixes := newRetiredPrefixes()

	const id = "retired-stack-index-paths"
	return Rule{
		ID: id, Why: "files of the retired Coder and exe stacks must not be tracked",
		Inputs: []Input{{Path: jsInventoryPathspec, Format: TrackedPaths, Glob: true}},
		check: func(in Inputs) []Finding {
			r := &report{rule: id, path: "Git index"}
			entries, ok := in[jsInventoryPathspec].([]string)
			if !ok {
				r.add("missing index inventory")
				return r.out
			}
			for _, name := range entries {
				for _, retired := range retiredPrefixes {
					if strings.HasPrefix(name, retired) {
						r.add("retired stack path %q", name)
						break
					}
				}
			}
			return r.out
		},
	}
}

// Input keys distinguish projections: ** loads text, **/* names, **/** symlinks.
const symlinkGlob = "**/**"

func noIndexedSymlinks() Rule {
	const id = "no-indexed-symlinks"
	return Rule{
		ID: id, Why: "tracked symlinks break ordinary Windows checkouts and the sandbox",
		Inputs: []Input{{Path: symlinkGlob, Format: TrackedSymlinks, Glob: true}},
		check: func(in Inputs) []Finding {
			r := &report{rule: id, path: "Git index"}
			links, ok := in[symlinkGlob].([]string)
			if !ok {
				r.add("missing index modes")
			}
			for _, link := range links {
				r.add("tracked symlink %q", link)
			}
			return r.out
		},
	}
}
