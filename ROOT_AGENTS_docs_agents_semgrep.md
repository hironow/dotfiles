# Semgrep rules (`.semgrep/`)

Read this when you add or maintain a static-analysis rule for one project.

## When to add a rule

A rule turns what reviewers catch again and again into a check. Start with few
rules, and add one when:

- a reviewer makes the same comment for the **second** time (once is a
  coincidence; twice is a pattern);
- an ADR decision needs a mechanical check (for example "always Cloud SQL
  PostgreSQL, never Spanner");
- you can express the root cause of a production incident as a code pattern.

Do not add one when:

- a type checker would catch it: let ty do its job;
- ruff already has a built-in rule for it;
- it would often fire false positives: tune it or drop it.

## Directory structure

Put each rule in `.semgrep/rules/{category}/{rule-id}.yaml` and its test in
`.semgrep/tests/{category}/{rule-id}.{py|go|ts|…}`. `.semgrep/README.md` gives
the ruleset overview and how to add a rule.

## Rule file convention

- One rule per file; the filename matches the rule id.
- Rule id: `{project-prefix}-{category}-{short-name}`
  (for example `paintress-concurrency-unguarded-goroutine`).
- Every rule has a test file with at least one example that matches and one
  that does not.

## Rule template

```yaml
rules:
  - id: paintress-concurrency-unguarded-goroutine
    message: |
      Launching a goroutine without passing a context.Context is forbidden.
      Pass ctx explicitly so the caller can cancel.
    severity: ERROR
    languages: [go]
    pattern: |
      go func() {
        ...
      }()
    metadata:
      category: concurrency
      added: "2026-04-18"
      adr: docs/adr/NNNN-goroutine-context.md
```

## Running the rules

- `just semgrep` runs `semgrep --config .semgrep/rules/ --error`.
- Make semgrep a required CI check before merge (see
  `.github/workflows/quality-gate.yaml` from the agent baseline).
- CI runs semgrep with the rest of `just check`; a commit hook does not.
