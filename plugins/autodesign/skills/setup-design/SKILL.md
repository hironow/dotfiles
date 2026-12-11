---
name: setup-design
description: >
  Initialize an autodesign environment: design branch, design-config.yaml,
  evaluator dependency checks, design-results.tsv and baseline measurement. Use
  when configuring or preparing a design exploration loop before it starts.
allowed-tools:
  - Read
  - Write
  - Bash
  - Grep
  - Glob
---

# Design Exploration Setup

Initialize the autodesign experiment environment: create branch, config,
results file, and run baseline measurement.

## Setup Checklist

Execute these steps in order before starting the exploration loop:

### 0. Environment Preflight

Run `bash "${CLAUDE_PLUGIN_ROOT}/scripts/eval-composite.sh" --check-yq` before creating the branch. If it fails, stop: the composite evaluator requires mikefarah/yq v4. Do not install it or fall back to parsing YAML as text.

The out-of-scope edit guard (check-scope.sh) requires `jq` and silently
disables itself (fail-open) without it. Verify:

```bash
command -v jq >/dev/null && echo "jq OK" || echo "jq MISSING"
```

If jq is missing, tell the user the scope guard will be inactive for this
loop and ask whether to install jq first or continue knowingly without it.

### 1. Agree on Design Tag

Propose a tag based on today's date and purpose (e.g., `mar21-cafe-redesign`).
Confirm the branch name `design/<tag>` does not already exist.

### 2. Create Design Branch

```bash
git checkout -b design/<tag>
```

### 3. Create design-config.yaml

Create `design-config.yaml` at the project root with all required fields:

```yaml
tag: "<tag>"
target_files:
  - "path/to/target.tsx"
eval_target: "http://localhost:3000"    # or file path
eval_command: "bash ${CLAUDE_PLUGIN_ROOT}/scripts/eval-composite.sh"
metric_name: "composite_score"
metric_direction: "higher"
timeout_seconds: 90
results_file: "design-results.tsv"
# Optional: omit to start from existing files
# initial_prompt: "Design description here"
evaluators:
  structure: { enabled: true, weight: 0.30 }
  readability: { enabled: true, weight: 0.20 }
  lighthouse: { enabled: true, weight: 0.30 }
  completeness: { enabled: true, weight: 0.20 }
constraints:
  structure_errors_max: 3
  aeo_score_min: 50
  lighthouse_avg_min: 70
  completeness_score_min: 60
exploration_axes:
  - layout
  - color
  - typography
  - animation
  - spacing
  - imagery
```

Request each field value from the user if not obvious from context.

### 4. Verify eval_target Reachability

For URL targets:

```bash
curl -s -o /dev/null -w "%{http_code}" <eval_target>
```

For file targets:

```bash
test -f <eval_target> && echo "OK" || echo "NOT FOUND"
```

### 5. Check Evaluator Dependencies

Every evaluator runs on bun (`bun -e` or `bun x`). For each enabled evaluator, verify dependencies are available:

- **structure** (Pa11y): Requires bun and Chrome/Chromium
- **readability**: Requires bun (no Chrome)
- **lighthouse**: Requires bun, Chrome/Chromium, Python 3 and an installed `node_modules/lighthouse/cli/index.js` in the project. Evaluation never installs it.
- **completeness**: Requires bun (no Chrome)

`html-validate.sh` is standalone; do not add it to `evaluators` in the composite config.

```bash
# Check bun and Chrome availability
which bun || echo "bun not found"
which google-chrome || which chromium || echo "Chrome not found"
```

If Chrome is not available, disable structure and lighthouse evaluators and
adjust weights so remaining evaluators sum to 1.0.

### 6. Initialize design-results.tsv

Create results file with header:

```bash
printf 'commit\tcomposite_score\tstatus\tconstraint\taxis\tdescription\n' > design-results.tsv
```

Add to `.gitignore` if not already present:

```bash
grep -q 'design-results.tsv' .gitignore 2>/dev/null || echo 'design-results.tsv' >> .gitignore
```

### 7. Read Scope Files

Read all target files and evaluation config to build full understanding
of the design before exploring. Identify:

- What can be changed (target files)
- What must not be changed (evaluation, config, dependencies)
- Current design patterns and architecture
- Available CSS framework and tools

### 8. Run Baseline (when initial_prompt is NOT set)

When starting from existing files (no `initial_prompt`), execute the evaluation
and record the baseline:

```bash
<eval_command> > run.log 2>&1
grep "^composite_score:" run.log
```

Record in design-results.tsv:

```bash
printf '%s\t%s\tkeep\t-\tbaseline\tinitial design\n' \
  "$(git rev-parse --short HEAD)" "<composite_score>" >> design-results.tsv
```

When `initial_prompt` is set, skip this step; the `/design` entry skill's
*Initial Generation* section generates the design, commits it, and records the
baseline before the first designer iteration.

### 9. Confirm and Go

Present setup summary to the user:

- Branch name
- Target files
- Evaluation target and command
- Enabled evaluators and their weights
- Constraint thresholds
- Baseline composite_score (if measured)
- Exploration axes

Once confirmed, hand off to the design-loop skill or designer agent.

## Validation

Before proceeding, verify:

- [ ] jq available (scope guard active) — or the user explicitly accepted
      running without it
- [ ] Design branch created and checked out
- [ ] design-config.yaml exists and is valid
- [ ] eval_target is reachable
- [ ] Evaluator dependencies are available
- [ ] design-results.tsv initialized with header
- [ ] design-results.tsv is in .gitignore
- [ ] Baseline run completed (or initial_prompt set for deferred baseline)
- [ ] All scope files read and understood
