package rules

import (
	"regexp"
	"slices"
	"strings"
)

const (
	emulatorWorkflow = ".github/workflows/test-emulators.yaml"
	emulatorJob      = "unit-integration-e2e"
	emulatorManifest = `"$DOTFILES_PODMAN_RUN_MANIFEST"`
	isolationCommand = "uv run --frozen python -m tests.utils.isolation "
	emulatorPytest   = "uv run --frozen pytest "
	prepareEmulator  = isolationCommand + `prepare --source "$GITHUB_WORKSPACE" --manifest ` + emulatorManifest +
		" --services firebase-emulator,spanner-emulator,pgadapter,postgres --telemetry"
	postgresSelection = emulatorPytest + "tests/test_postgres18_features.py tests/test_postgres18_emulator.py -v"
	unitSelection     = emulatorPytest + "tests/ -v -m "
	e2eSelection      = emulatorPytest + "tests/e2e -v -m e2e -ra"
)

var (
	managedEmulatorPhases = []string{"prepare", "start", "wait", "unit", "e2e", "postgres", "cleanup"}
	emulatorSharedHelper  = regexp.MustCompile(`\b(?:emu-(?:start(?:-full)?|clean|prebuild|test-fast|test-e2e)\b|scripts/[\w-]+\.sh\b)`)
	emulatorRunCandidate  = regexp.MustCompile(`\b(?:uv run\b|tests\.utils\.isolation\b|pytest (?:tests/(?: |$)|tests/e2e\b|tests/test_postgres18_(?:features|emulator)\.py\b))`)
	emulatorLintOnly      = regexp.MustCompile(`^uv run --frozen --(?:only-group|group) lint (?:ruff (?:format --check|check) \.|ty check)$`)
	emulatorReportSuffix  = regexp.MustCompile(`^ --junitxml=(?:[A-Za-z0-9_./-]+|"\$\{GITHUB_WORKSPACE\}/[A-Za-z0-9_./-]+")$`)
	emulatorDockerError   = regexp.MustCompile(`^echo '[^']*' >&2$`)
)

func emulatorWorkflowContract() Rule {
	const id = "emulator-workflow-isolated-tests"
	return Rule{
		ID:     id,
		Why:    "emulator tests run all selected phases against one owned manifest and never clean the shared stack",
		Inputs: []Input{{Path: emulatorWorkflow, Format: YAML}, {Path: justfilePath, Format: Text}},
		Check: func(in Inputs) []Finding {
			r := &report{rule: id, path: emulatorWorkflow}
			workflow := in[emulatorWorkflow]
			checkEmulatorWorkflow(r, workflow)
			local, _ := in[justfilePath].(string)
			if recipe, ok := recipeBody(local, "ci-emu"); !ok {
				r.addAt(justfilePath, "missing ci-emu recipe")
			} else if hasEmulatorSharedHelper(emulatorRunLines(recipe)) {
				r.addAt(justfilePath, "ci-emu must not refer to a shared lifecycle recipe or shell script")
			}
			return r.out
		},
	}
}

func checkEmulatorWorkflow(r *report, workflow any) {
	job, ok := table(workflow, "jobs", emulatorJob)
	if !ok {
		r.add("missing jobs.%s", emulatorJob)
		return
	}
	for _, entry := range []struct{ key, value string }{
		{"PODMAN_COMPOSE_PROVIDER", "podman-compose"},
		{"DOTFILES_E2E_REQUIRED", "1"},
		{"DOTFILES_PODMAN_RUN_MANIFEST", "${{ github.workspace }}/podman-run.json"},
	} {
		if got, _ := str(job, "env", entry.key); got != entry.value {
			r.add("%s env %s must be %q", emulatorJob, entry.key, entry.value)
		}
	}
	for _, env := range []any{workflow, job} {
		if _, ok := at(env, "env", "PYTEST_ADDOPTS"); ok {
			r.add("workflow and job env must not set inherited PYTEST_ADDOPTS")
		}
	}
	checkEmulatorSteps(r, workflow, job)
}

func checkEmulatorSteps(r *report, workflow, job any) {
	if !emulatorRequired(job) {
		r.add("%s must not use continue-on-error", emulatorJob)
	}
	steps, _ := at(job, "steps")
	items, _ := steps.([]any)
	var phases []string
	for i, step := range items {
		run, _ := str(step, "run")
		lines := emulatorRunLines(run)
		if hasEmulatorSharedHelper(lines) {
			r.add("step %d must not refer to a shared lifecycle recipe or shell script", i+1)
		}
		phase := emulatorStepPhase(lines)
		if phase == "" {
			if hasUnrecognizedEmulatorRun(lines) {
				r.add("step %d has an unrecognized emulator run; use the isolated frozen invocation", i+1)
			}
			continue
		}
		if phase != "status" {
			phases = append(phases, phase)
		}
		checkEmulatorStep(r, workflow, job, step, phase, i+1)
	}
	if !slices.Equal(phases, managedEmulatorPhases) {
		r.add("phase order must be %s; got %s", strings.Join(managedEmulatorPhases, ", "), strings.Join(phases, ", "))
	}
}

// If a run setting is present, its value wins, even if it is invalid.
func emulatorRunSetting(workflow, job, step any, key string) any {
	if v, ok := at(step, key); ok {
		return v
	}
	if v, ok := at(job, "defaults", "run", key); ok {
		return v
	}
	v, _ := at(workflow, "defaults", "run", key)
	return v
}

func emulatorRequired(item any) bool {
	v, ok := at(item, "continue-on-error")
	return !ok || v == false
}

func checkEmulatorStep(r *report, workflow, job, step any, phase string, index int) {
	if emulatorRunSetting(workflow, job, step, "working-directory") != "emulator" {
		r.add("step %d (%s) working-directory must be emulator", index, phase)
	}
	if shell := emulatorRunSetting(workflow, job, step, "shell"); shell != nil && shell != "bash" {
		r.add("step %d (%s) must use the runner's Bash or explicit bash", index, phase)
	}
	if !emulatorRequired(step) {
		r.add("step %d (%s) must not use continue-on-error", index, phase)
	}
	for _, key := range []string{"DOTFILES_PODMAN_RUN_MANIFEST", "DOTFILES_E2E_REQUIRED", "PODMAN_COMPOSE_PROVIDER", "PYTEST_ADDOPTS"} {
		if _, has := at(step, "env", key); has {
			r.add("step %d (%s) must not override %s", index, phase, key)
		}
	}
	raw, has := at(step, "if")
	cond, _ := raw.(string)
	cond = strings.TrimSpace(cond)
	if expr, ok := strings.CutPrefix(cond, "${{"); ok {
		if value, closed := strings.CutSuffix(expr, "}}"); closed {
			cond = strings.TrimSpace(value)
		}
	}
	switch phase {
	case "cleanup":
		if cond != "always()" {
			r.add("cleanup must use if: always()")
		}
	case "status":
		if cond != "failure()" {
			r.add("status must use if: failure()")
		}
	default:
		if has && cond != "success()" {
			r.add("step %d (%s) must run unconditionally after success", index, phase)
		}
	}
}

func emulatorIsolationCall(phase string) string {
	return isolationCommand + phase + " --manifest " + emulatorManifest
}

// Each managed step has a small shell grammar; a command merely appearing in
// an echo, here-doc or unreachable branch does not make it the dispatched phase.
func emulatorStepPhase(lines []string) string {
	switch len(lines) {
	case 1:
		line := lines[0]
		switch line {
		case prepareEmulator:
			return "prepare"
		case emulatorIsolationCall("start"):
			return "start"
		case emulatorIsolationCall("wait"):
			return "wait"
		}
		if emulatorTestInvocation(line, unitSelection+`'not e2e'`) || emulatorTestInvocation(line, unitSelection+`"not e2e"`) {
			return "unit"
		}
		if emulatorTestInvocation(line, postgresSelection) {
			return "postgres"
		}
	case 3:
		if lines[0] == "if [ -f "+emulatorManifest+" ]; then" && lines[2] == "fi" {
			for _, action := range []string{"status", "cleanup"} {
				if lines[1] == emulatorIsolationCall(action) {
					return action
				}
			}
		}
	case 7:
		if lines[0] == "set -o pipefail" && lines[1] == "if command -v docker >/dev/null 2>&1; then" &&
			emulatorDockerError.MatchString(lines[2]) && lines[3] == "exit 1" && lines[4] == "fi" &&
			lines[5] == `export PYTEST_ADDOPTS="--junitxml=${GITHUB_WORKSPACE}/pytest-report.xml"` {
			if test, ok := strings.CutSuffix(lines[6], " | tee e2e.log"); ok && emulatorTestInvocation(test, e2eSelection) {
				return "e2e"
			}
		}
	}
	return ""
}

func emulatorTestInvocation(line, invocation string) bool {
	rest, ok := strings.CutPrefix(line, invocation)
	return ok && (rest == "" || emulatorReportSuffix.MatchString(rest))
}

func hasEmulatorSharedHelper(lines []string) bool {
	return slices.ContainsFunc(lines, emulatorSharedHelper.MatchString)
}

func hasUnrecognizedEmulatorRun(lines []string) bool {
	return slices.ContainsFunc(lines, func(line string) bool {
		return emulatorRunCandidate.MatchString(line) && !emulatorLintOnly.MatchString(line)
	})
}

func emulatorRunLines(raw string) []string {
	var lines []string
	pending := ""
	for line := range strings.SplitSeq(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		full := pending + line
		normalized := normalizeEmulatorRunLine(full)
		// Check the untrimmed source to distinguish a continuation from a
		// backslash followed by whitespace. A comment cannot continue a line.
		if before, more := strings.CutSuffix(full, ` \`); more && strings.HasSuffix(normalized, ` \`) {
			pending = before + " "
			continue
		}
		if normalized != "" {
			lines = append(lines, normalized)
		}
		pending = ""
	}
	if pending != "" {
		lines = append(lines, pending+`\`)
	}
	return lines
}

// Collapse horizontal padding outside quotes; quoted arguments and shell
// operators are retained for the grammar above, not passed to a shell.
func normalizeEmulatorRunLine(line string) string {
	var normalized strings.Builder
	var quote byte
	space, escaped := false, false
	for i := 0; i < len(line); i++ {
		c := line[i]
		if quote == 0 && !escaped && (c == ' ' || c == '\t') {
			space = normalized.Len() > 0
			continue
		}
		if c == '#' && quote == 0 && !escaped && (space || normalized.Len() == 0) {
			break
		}
		if space {
			normalized.WriteByte(' ')
			space = false
		}
		normalized.WriteByte(c)
		switch {
		case escaped:
			escaped = false
		case c == '\\' && quote != '\'':
			escaped = true
		case c == quote:
			quote = 0
		case quote == 0 && (c == '\'' || c == '"'):
			quote = c
		}
	}
	return normalized.String()
}
