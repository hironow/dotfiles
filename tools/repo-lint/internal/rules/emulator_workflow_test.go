package rules

import (
	"strings"
	"testing"
)

func emulatorWorkflowFixture() Inputs {
	step := func(run string) any { return map[string]any{"name": "A step", "run": run} }
	return Inputs{
		justfilePath: "ci-emu:\n    just emu-lint\n    # The older emu-clean recipe used shared resources.\n\nother:\n    just emu-clean\n",
		emulatorWorkflow: map[string]any{"jobs": map[string]any{"unit-integration-e2e": map[string]any{
			"defaults": map[string]any{"run": map[string]any{"working-directory": "emulator"}},
			"env": map[string]any{
				"PODMAN_COMPOSE_PROVIDER":      "podman-compose",
				"DOTFILES_E2E_REQUIRED":        "1",
				"DOTFILES_PODMAN_RUN_MANIFEST": "${{ github.workspace }}/podman-run.json",
			},
			"steps": []any{
				step("bash .devcontainer/ci-bootstrap.sh"),
				step("uv run --frozen --only-group lint ruff check ."),
				step(`uv run --frozen python -m tests.utils.isolation prepare \
  --source "$GITHUB_WORKSPACE" --manifest "$DOTFILES_PODMAN_RUN_MANIFEST" \
  --services firebase-emulator,spanner-emulator,pgadapter,postgres --telemetry`),
				step(`uv run --frozen python -m tests.utils.isolation start --manifest "$DOTFILES_PODMAN_RUN_MANIFEST"`),
				step(`uv run --frozen python -m tests.utils.isolation wait --manifest "$DOTFILES_PODMAN_RUN_MANIFEST"`),
				step(`uv run --frozen pytest tests/ -v -m 'not e2e'`),
				step(`set -o pipefail
if command -v docker >/dev/null 2>&1; then
  echo 'Docker executable unexpectedly present on PATH' >&2
  exit 1
fi
export PYTEST_ADDOPTS="--junitxml=${GITHUB_WORKSPACE}/pytest-report.xml"
uv run --frozen pytest tests/e2e -v -m e2e -ra | tee e2e.log`),
				step(`uv run --frozen pytest tests/test_postgres18_features.py tests/test_postgres18_emulator.py -v --junitxml="${GITHUB_WORKSPACE}/pytest-postgres-report.xml"`),
				map[string]any{"if": "failure()", "run": `if [ -f "$DOTFILES_PODMAN_RUN_MANIFEST" ]; then
  uv run --frozen python -m tests.utils.isolation status --manifest "$DOTFILES_PODMAN_RUN_MANIFEST"
fi`},
				map[string]any{"if": "always()", "run": `if [ -f "$DOTFILES_PODMAN_RUN_MANIFEST" ]; then
  uv run --frozen python -m tests.utils.isolation cleanup --manifest "$DOTFILES_PODMAN_RUN_MANIFEST"
fi`},
			},
		}}},
	}
}

func TestEmulatorWorkflowContract(t *testing.T) {
	job := func(in Inputs) map[string]any {
		j, _ := table(in[emulatorWorkflow], "jobs", "unit-integration-e2e")
		return j
	}
	steps := func(in Inputs) []any { return job(in)["steps"].([]any) }
	option := func(index int, key string, value any) func(Inputs) {
		return func(in Inputs) { set(steps(in)[index], value, key) }
	}
	changeRun := func(index int, old, new string) func(Inputs) {
		return func(in Inputs) {
			step := steps(in)[index].(map[string]any)
			body := step["run"].(string)
			if !strings.Contains(body, old) {
				t.Fatalf("fixture lacks %q", old)
			}
			step["run"] = strings.Replace(body, old, new, 1)
		}
	}
	env := func(key string, value any) func(Inputs) {
		return func(in Inputs) { set(job(in), value, "env", key) }
	}
	runCases(t, emulatorWorkflowContract(), emulatorWorkflowFixture, []ruleCase{
		{"missing job", func(in Inputs) { in[emulatorWorkflow] = nil }, "unit-integration-e2e"},
		{"optional e2e", env("DOTFILES_E2E_REQUIRED", nil), "DOTFILES_E2E_REQUIRED"},
		{"wrong provider", env("PODMAN_COMPOSE_PROVIDER", "docker-compose"), "PODMAN_COMPOSE_PROVIDER"},
		{"wrong job manifest", env("DOTFILES_PODMAN_RUN_MANIFEST", "other.json"), "DOTFILES_PODMAN_RUN_MANIFEST"},
		{"job pytest override", env("PYTEST_ADDOPTS", "--collect-only"), "PYTEST_ADDOPTS"},
		{"root pytest override", func(in Inputs) { set(in[emulatorWorkflow], map[string]any{"PYTEST_ADDOPTS": "--collect-only"}, "env") }, "PYTEST_ADDOPTS"},
		{"step manifest override", option(3, "env", map[string]any{"DOTFILES_PODMAN_RUN_MANIFEST": "other.json"}), "must not override"},
		{"step pytest override", option(5, "env", map[string]any{"PYTEST_ADDOPTS": "--collect-only"}), "must not override"},
		{"step skips tests", option(5, "if", "false"), "unconditional"},
		{"step hides failure", option(5, "continue-on-error", true), "continue-on-error"},
		{"step changes working directory", option(6, "working-directory", "."), "working-directory"},
		{"step changes shell", option(6, "shell", "sh"), "Bash"},
		{"omitted workflow phase", option(4, "run", "echo waiting"), "phase order"},
		{"duplicate workflow phase", changeRun(3, "isolation start", "isolation wait"), "phase order"},
		{"reordered phases", func(in Inputs) { s := steps(in); s[4], s[5] = s[5], s[4] }, "phase order"},
		{"no telemetry", changeRun(2, " --telemetry", ""), "unrecognized emulator run"},
		{"missing selected services", changeRun(2, ",postgres", ""), "unrecognized emulator run"},
		{"prepare source override", changeRun(2, `"$GITHUB_WORKSPACE"`, "."), "unrecognized emulator run"},
		{"start manifest override", changeRun(3, `"$DOTFILES_PODMAN_RUN_MANIFEST"`, "other.json"), "unrecognized emulator run"},
		{"unfrozen workflow command", changeRun(4, "--frozen ", ""), "unrecognized emulator run"},
		{"skip workload via options", changeRun(5, "-v", "-v --collect-only"), "unrecognized emulator run"},
		{"narrow selector", changeRun(6, "pytest tests/e2e", "pytest tests/e2e/subset"), "unrecognized emulator run"},
		{"masked pipeline failure", changeRun(6, "set -o pipefail", "set +o pipefail"), "unrecognized emulator run"},
		{"different Postgres tests", changeRun(7, "tests/test_postgres18_emulator.py", "tests/test_other.py"), "unrecognized emulator run"},
		{"cleanup is not always-run", option(9, "if", "failure()"), "cleanup must use if: always()"},
		{"missing cleanup existence guard", changeRun(9, `-f "$DOTFILES_PODMAN_RUN_MANIFEST"`, "-n fake"), "unrecognized emulator run"},
		{"disabled command in shell", changeRun(4, "uv run", "exit 0\nuv run"), "unrecognized emulator run"},
		{"echoed command instead of executing", changeRun(5, "uv run", "echo uv run"), "unrecognized emulator run"},
		{"comment is not a command", changeRun(5, "uv run", "# uv run"), "phase order"},
		{"shared workflow cleanup", option(0, "run", "just emu-clean || true"), "shared lifecycle"},
		{"shared local cleanup", func(in Inputs) { in[justfilePath] = "ci-emu:\n    just emu-clean || true\n" }, "shared lifecycle"},
		{"shared local script", func(in Inputs) { in[justfilePath] = "ci-emu:\n    bash scripts/test-e2e.sh\n" }, "shared lifecycle"},
	})
	t.Run("renames and comments do not change the contract", func(t *testing.T) {
		in := emulatorWorkflowFixture()
		s := steps(in)[5].(map[string]any)
		s["name"] = "A differently named unit step"
		s["run"] = "# no just emu-clean here\nuv run  --frozen  pytest tests/ -v -m \"not e2e\" # still not emu-clean"
		steps(in)[9].(map[string]any)["if"] = "${{ always() }}"
		if got := findingsOf(t, emulatorWorkflowContract(), in); len(got) > 0 {
			t.Fatalf("equivalent step rejected: %v", got)
		}
	})
}
