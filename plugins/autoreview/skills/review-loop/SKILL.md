---
name: review-loop
description: >
  Core methodology reference for the autoreview keep/revert cycle.
  This skill provides the rules and decision logic used by the reviewer
  agent during each iteration. Not invoked directly by users — loaded
  automatically when the reviewer agent needs to make keep/revert decisions.
  For the user-facing entry point, see the review skill.
---

# Review Loop Methodology

The autoreview loop follows a strict modify-evaluate-decide cycle inspired
by autoresearch. Each iteration targets one category of guardrails rules
applied to one file (or a small group of related files).

## Cycle Steps

### 1. Scan (Before)

**scan-fix mode:**

```bash
RULES=$(bash "${CLAUDE_PLUGIN_ROOT}/scripts/resolve-guardrails.sh")
baseline=$(mktemp)
GOWORK=off GOTOOLCHAIN=local go -C "${CLAUDE_PLUGIN_ROOT}/scripts/scan-iteration" run -mod=readonly . --root "$PWD" --rules "$RULES" <category> <primary-file> [other-planned-files...] > "$baseline"
```

Record `primary_count` and inspect `primary_findings`. Include every file the fix may change; restart the baseline before editing if the file list changes.

**spec-review mode:**
Read the target file and evaluate against guardrails principles for the
current category. Assign a quality score (1-10) as `findings_before`
(inverted: 10 - score, so lower = better, consistent with scan-fix).

### 2. Analyze

Parse findings and identify the root cause pattern. Group related findings
that share the same fix.

### 3. Fix

Apply the fix. Follow these constraints:

- Modify only files within `target_paths` from config
- Fix one logical concern per iteration (related findings OK)
- Preserve existing behavior — structural changes only
- Never introduce new dependencies

### 4. Commit

```bash
git add <modified_files>
git commit -m "review(<category>): <concise description>"
```

### 5. Rescan (After)

For scan-fix repeat Step 1 with `--before "$baseline"` and the same files. Record `after`. A failed or incomplete scan is `crash`, never a zero or a keep. Remove the temporary file afterward. For spec-review repeat the original assessment.

### 6. Decide

For scan-fix use the comparison decision. `assess-simplification` permits a keep only if the code is simpler. For spec-review, compare LLM
quality scores. See `references/decision-logic.md` for the complete decision
matrix, special cases, and infinite loop prevention rules.

### 7. Record

Append to review-results.tsv (tab-separated):

```
<commit>\t<mode>\t<category>\t<file>\t<findings_before>\t<findings_after>\t<status>\t<description>
```

### 8. Git Action

- **keep**: Commit stays, proceed to next iteration
- **revert**: `git reset --hard "$base"` (the iteration baseline recorded by the
  reviewer agent's Step 0 preflight; never `HEAD~1`), try a different approach or skip

## Additional Resources

### Reference Files

For the detailed keep/revert decision matrix:

- [Decision logic](references/decision-logic.md) — Complete decision criteria for both modes
