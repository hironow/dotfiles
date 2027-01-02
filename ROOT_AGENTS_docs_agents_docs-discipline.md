# Documentation discipline

Read this when you edit docs, write an ADR (architecture decision record)
or PDR (product decision record), or touch `INTENT.md`,
`HANDOFF.md`, `decision-queue.md`, `plan/`, or `research/`. AGENTS.md has the
short version. Write every document in plain language
(docs/agents/plain-language.md).

## Choose by purpose

Split mixed requests by purpose. Use the matching installed skill when
available. Articles and books follow their own editorial process.

- **Generated documentation** explains what can be reproduced. Generate API tables,
  diagrams and change histories from checked inputs. Follow the consumer
  schema for evidence files. A rendered list cannot approve a decision.
- **Handwritten records** cover instructions, product boundaries, intent
  and handoffs. Audit agent instructions for reachability before proposing
  cuts. Preserve active guards, links and local records.
- **Decision records** cover durable technical and product choices. Map
  open questions, dependencies and alternatives. Record the person's
  ruling, evidence, tradeoffs, scope and conditions for review. A successful
  experiment or a recommendation leaves a proposal undecided.

Keep one source for a choice. Link to it from working records. Use the
project's existing format first. Where there is none, agree on one
structured register for both kinds of decision and generate its views.
Never open a competing register alongside an established one. Keep its
existing files, approvals and checks until the readers and checks migrate.

Each kind of document answers one question. The rows from
`docs/decision-queue.md` down are opt-in: only repos that adopted them have
them.

| file              | answers                                  | mutability             |
| ----------------- | ---------------------------------------- | ---------------------- |
| `docs/*.md`       | What does the system do **now**? (for humans) | generated; never edited by hand |
| `docs/adr/*.md`   | **Why** did we decide X (in the past)?   | immutable once accepted|
| `INTENT.md`  | **Why** are we doing this right now?     | updated when intent shifts |
| `HANDOFF.md`| **Where** are we, what's **next**?       | updated each session   |
| `docs/decision-queue.md` | What awaits a **human decision**? | updated as decisions open/close |
| `docs/pdr/*.md`   | **Why** did we decide X (product/ops)?   | immutable once accepted|
| `docs/plan/*.md`  | **How** will we implement X (phased)?    | mutable until done, then graduates |
| `docs/research/*.md` | What did we **find** (dated)?         | snapshot; superseded by newer |

## `docs/*.md` — generated, for humans

- Documentation explains the system to humans. Generate it from the code and
  the project's provable glossary with a root `just` recipe. Never write it or
  edit it by hand. A check fails when the committed docs differ from what the
  generator makes now, so the docs cannot fall behind the code.
- Agents do not read documentation as the spec. The spec is the code (types,
  tests, recipes, checks) and the glossary's proved terms and claims
  (docs/agents/naming.md).
- To explain something, write it where the generator reads it: a type, a
  test, a recipe's `[doc]` text, a check, or a glossary term or claim. Do not
  add a hand-written doc, or a code comment that restates the glossary
  (docs/agents/naming.md).
- A README keeps only a few hand-written lines: what the project is, and how
  to generate its docs and where to find them.
- Hand-written docs that a repo already has stay until generated docs replace
  them. While they last, keep them correct, describe only the current
  implementation (no history, no TODOs, no roadmap), and fix in the same
  commit what a code change makes wrong. Do not add new ones or new sections.
- Not documentation, and still written by hand:
    - instruction files: `AGENTS.md`, `CLAUDE.md`, the guides in
      `docs/agents/`, and skills;
    - working records: `docs/adr/`, `INTENT.md`, `HANDOFF.md`, the
      opt-in `docs/decision-queue.md`, `docs/pdr/`, `docs/plan/`,
      `docs/research/`, and the analysis documents of the provable glossary
      (findings and limits, the comparison with industry practice).

## Choose the record before writing

Use uppercase names at the repository root for new handwritten project files.
Limit them to instructions, decisions and current work. Keep the short README
introduction described above. Generate the rest of the README. Keep managed
records and tool instructions in their existing locations.

- Record product exclusions in `PRODUCT.md` and design constraints in
  `DESIGN.md` only when the owner has made decisions worth preserving.
- Use `SECURITY.md` for a threat model only if it leaves vulnerability
  reporting intact. Otherwise use `THREAT_MODEL.md`. Ask the owner before
  treating a risk as accepted.
- Read legacy notes when resuming work. Preserve them for reference.
  Check for conflicting files, uncommitted work and local-only records before
  writing. Confirm the new path follows the same tracking policy. Never copy
  private notes into a tracked file. Ask the owner to resolve conflicts.
- Before writing intent or a handoff, compare both with the live work,
  check open questions, and show the draft or changes for confirmation.
  Honor existing approval for that scope. Keep one current snapshot.

## `docs/adr/` — Architecture Decision Records

Where the project uses ADRs, follow its established checks and template.
The record explains why a decision was made. The same review applies to
product decisions in projects using PDRs.

Write one when you:

- introduce a new technology or framework;
- change an established pattern;
- make a non-obvious tradeoff with significant consequences;
- deprecate or replace an approach;
- make a decision future developers might question.

Name it `docs/adr/NNNN-short-title.md`: a sequential number (`0001`, `0002`,
…) and a lowercase, hyphenated title. Example:
`docs/adr/0001-use-fastapi-for-api-layer.md`.

Template:

```markdown
# {NNNN}. {Title}

**Date:** YYYY-MM-DD
**Status:** Proposed / Accepted / Deprecated / Superseded by [NNNN]

## Context
{The problem, and the limits that applied when you decided.}

## Decision
{What we decided, in one or two sentences.}

## Consequences
### Positive
- {Benefit}
### Negative
- {Tradeoff}
### Neutral
- {An effect that is neither clearly good nor bad}
```

Keep settled text intact. Record a change in a new decision. Check related
decisions and obtain a human ruling for conflicts. Name the exact clauses
replaced and keep unaffected clauses in force. Update only the permitted
status and links on the old record, then reconcile the index and queue.

## `INTENT.md` — the human's intent for the current work unit

**Before you create or update it, ask the human about anything unclear.
Never guess, and never fill a gap with an assumption.** Check each of these:
goal, success criteria, scope boundaries, non-goals, constraints, deadlines,
affected components, rollback conditions.

Start it with the date, the requester, and the work unit (for example a Linear
issue). Then, in this order:

- **Goal**: the outcome the requester wants, in one or two sentences.
- **Success criteria**: observable and testable.
- **Scope**: what is in scope, and what is not (non-goals).
- **Constraints**: technical, deadline, budget, compliance.
- **Open questions**: what must be settled before implementation.

Update it when the requester's intent changes, not for every implementation
detail. Use Git history for tracked versions. Back up local-only records privately.

## `HANDOFF.md` — for the next actor

Write it so a human or an agent can read it in under two minutes. Start it with
the date and time (with the timezone) and who updated it: a name, or the AI
session id. Then, in this order:

- **Current state**: what is done, in one paragraph.
- **In progress**: the active work, with its branch, PR, and issue.
- **Next actions**: concrete steps, numbered.
- **Known risks and blockers**: each with its mitigation.
- **Context the next actor needs**: gotchas, environment quirks, external
  dependencies.
- **Relevant files and commands**: each with why it matters.

Update it at the end of every work session that changed code or plans (per
session, not per commit). Do not copy `INTENT.md` into it; link to it.

## Opt-in categories (adopt per repo)

Use these only in repos that adopted them. In such a repo, its governance ADR
decides any local changes to these rules.

- **`docs/decision-queue.md` + `docs/pdr/`** — use the decision process
  the project adopted. The queue is the single source of
  truth for unapproved (Proposed) ADRs and PDRs. The flow: file a record →
  add it to the queue → the human decides → move the row to the decided log.
  Record the adoption itself as an ADR. That ADR sets local profiles (for
  example a solo profile without Slack, or replacing `INTENT.md` with PDRs).
- **`docs/plan/`** — phased execution plans (the HOW; decisions stay in
  decision records). Keep a standard status header (state / related decision
  records / blocking decisions). Never leave a pending human decision inside a
  plan: file a decision record into the queue and mark the plan blocked. When
  the plan is done, move lasting explanations to the architecture docs or an
  ADR, and mark the plan `done(→destination)`. A plan that contains no new
  decision moves into the architecture docs, not into an ADR with no why.
- **`docs/research/`** — dated investigation snapshots (`YYYY-MM-…` filenames).
  Newer research replaces older research. Never treat them as current-state
  docs.
