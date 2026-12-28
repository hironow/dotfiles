# ADR 0112 — Scan for forbidden tokens before a push and in the queue

- **id**: ADR-0112
- **title**: Scan for forbidden tokens before a push and in the queue
- **status**: Proposed
- **date**: 2026-12-28
- **deadline**: 2027-01-11
- **decision-maker**: Hiroto N.
- **decision-maker-contact**: @hironow
- **author**: Claude Code (owner session)
- **author-contact**: @hironow
- **supersedes**: none
- **superseded-by**: none
- **related**: [0083](0083-git-hooks-run-no-whole-repository-check.md), [0084](0084-git-hooks-only-check.md), [0105](0105-dotfiles-lands-changes-through-a-commit-queue.md)
- **consultation-trace**: [issue #889](https://github.com/hironow/dotfiles/issues/889)

## Plain summary

The scan for words that must not become public runs twice more: on the machine that pushes, before a push to the queue, and on GitHub, before a change lands.

Only the first one can prevent a leak. A push to `queue/` already publishes the commits, because this repository is public. The check on GitHub comes after that: it keeps the word off `main` and tells people about it.

## Context

- The scan runs in the commit hooks and in `just ci`. Nothing makes a person or an agent run either: a clone can lack the hooks, and `--no-verify` skips them.
- The list of the words cannot be in the repository. So a check on GitHub needs it as a secret, and a workflow in `queue/` runs from the pushed commit, which could read that secret.
- `tbd` runs `build.local_cmd` before every push to `queue/`, also where hk is not installed. A failure stops the push. `build.local_check` is no gate: when it fails, `tbd` only leaves out the local build.

## Decision

- D1. `build.local_cmd` MUST run `just check-forbidden-tokens-branch`. It reads every commit that `main` does not have, not the whole repository. A list that is missing, empty or too short stops the push and says which of these it is.
- D2. A workflow of its own MUST scan each change in the queue. It starts only by `workflow_dispatch` and runs from `main`. It reads the pushed commit as data and never checks it out or runs anything from it. The list is a secret of an Environment that only `main` may use.
- D3. A job of `tbd-queue.yaml` MUST start that workflow for its own commit and wait for that one run. Only a success for that commit lets the change land. A run that is missing, cancelled, skipped or late is no result: nothing lands, and the entry stays in the queue. A run that failed takes the entry out, also when only its setup failed.
- D4. `tools/forbidden-tokens/` MUST be a path that needs a person's approval. Its code on `main` gets the list, so a change to it could give the list away.
- D5. A report MUST name the commit, the file or message, and the count, and never a word. A part of a file name that holds a word is masked.

## Options considered

- A. Both checks. Benefits: the first prevents a leak, and the second does not depend on how a machine is set up. Costs: every machine that pushes needs the list, and the owner has to keep a second copy of it on GitHub. Proposed.
- B. Only the check before the push. Costs: a clone without the hooks of `tbd`, or a push with `--no-verify`, lands unseen.
- C. Only the check on GitHub. Costs: it finds each word after it is public.
- D. The scan as a step of `tbd-queue.yaml`, with a secret of the repository. Costs: the pushed commit brings its own workflow, so it could print the secret or drop the scan.

## Consequences

- Positive: a push with a listed word stops while it is still private, on each machine with the hooks of `tbd` and the list.
- Negative: a machine without the list cannot push to the queue. `DOTFILES_FORBIDDEN_TOKENS_TEXT` can hold the text there.
- Negative: what GitHub finds is already public. The owner has to treat it as leaked: to take the branch away does not take the commits off GitHub. The public log of the check also points at the commit and the file.
- Negative: `git push --no-verify`, a clone without the hooks, and the push of a tag are not checked on the machine. The check there runs the code of the pushed commit, so it guards against a mistake, not against someone who wants to get round it.
- Negative: a change that rewrites `tbd-queue.yaml` can take the waiting job out. Such a change needs approval, but `tbd-verify`, which asks for it, comes from the same commit (ADR-0105, Consequences). The list stays out of reach all the same.
- Neutral: the scan knows only the words on the list, in plain text. It does not see one in a compressed file or in UTF-16.

## Reversal

Set `build.local_cmd` to `""`, take the job out of `tbd-queue.yaml`, and delete the workflow, the Environment and its secret.

## Consistency with other decision records

- ADR-0083: unchanged. The hook reads the commits of the push, not the whole repository.
- ADR-0084 (D2) and ADR-0105 (D6, D8): extended. They let `pre-push` check the commit rules and a red `main` only. This adds one more guard against what cannot be undone, which ADR-0084 (D1a) already allows at a commit.
- ADR-0105 (D4): extended by one path.

## Decision (pending)

- [ ] Accept / [ ] Accept with changes / [ ] Reject / [ ] Defer
