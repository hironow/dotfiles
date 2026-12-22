# Commit discipline

Read this before you write a commit message. AGENTS.md has the short version.

## Before you commit, all of these must hold

- The tests, lint, and type checks that cover the change pass, with no finding.
- The change is one logical unit of work.
- The message follows Conventional Commits v1.0.0.

The full gate, `just check`, belongs at the end of the work, not before each
commit (AGENTS.md). CI runs it again on every pull request that is ready for
review, and blocks the merge where it is a required check. A commit hook runs
only fast checks, so a passing hook does not mean the tree is green
(docs/agents/enforcement.md).

## Message format

```
<type>(<scope>)<!>: <subject>

<body>

<footer>
```

- Subject: imperative mood, lowercase, no period at the end, 72 characters at most.
- Scope: optional, but recommended in monorepos and multi-module repos
  (for example `feat(sightjack):`).
- Breaking change: put `!` after the type or scope **and** add a
  `BREAKING CHANGE:` footer.

## Each type is either behavioral or structural (fixed — never mix)

Every type is always behavioral or always structural. One commit has one type.
If a change needs two types, make two commits, structural first.

**Behavioral** — changes what the system does:

| type   | meaning                                          |
| ------ | ------------------------------------------------ |
| `feat` | new feature (behavior added)                     |
| `fix`  | bug fix (behavior corrected)                     |
| `perf` | performance change (measurable behavior change)  |

**Structural** — does not change behavior:

| type       | meaning                                            |
| ---------- | -------------------------------------------------- |
| `refactor` | restructuring without behavior change              |
| `style`    | formatting, whitespace, naming                     |
| `test`     | add/fix tests (no production behavior change)      |
| `docs`     | documentation only                                 |
| `chore`    | tooling, dependency bumps without behavior impact  |
| `build`    | build system or external dependency changes        |
| `ci`       | CI/CD configuration changes                        |

Never add `[STRUCTURAL]` or `[BEHAVIORAL]` tags. The type already says which
one it is.

## Commit small and often

- Make small, frequent commits, not large, rare ones.
- If you want to write "and" in the subject, split the commit.
