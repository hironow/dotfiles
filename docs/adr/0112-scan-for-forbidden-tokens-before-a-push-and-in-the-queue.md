# ADR 0112 — Scan for forbidden tokens before a push and in the queue

- **id**: ADR-0112
- **title**: Scan for forbidden tokens before a push and in the queue
- **status**: Accepted
- **date**: 2026-12-28
- **deadline**: 2027-01-11
- **decided-date**: 2026-12-29
- **decision-maker**: Hiroto N.
- **decision-maker-contact**: @hironow
- **author**: Claude Code (owner session)
- **author-contact**: @hironow
- **supersedes**: none
- **superseded-by**: none
- **related**: [0083](0083-git-hooks-run-no-whole-repository-check.md), [0084](0084-git-hooks-only-check.md), [0105](0105-dotfiles-lands-changes-through-a-commit-queue.md)
- **consultation-trace**: [issue #889](https://github.com/hironow/dotfiles/issues/889), [the owner's ruling](https://github.com/hironow/dotfiles/issues/889#issuecomment-8180611634)

## Plain summary

The scan for words that must not become public runs twice more: on the machine that pushes, before a push to the queue, and on GitHub, before a change lands.

Only the first one can prevent a leak. A push to `queue/` already publishes the commits, because this repository is public. The check on GitHub comes after that: it keeps the word off `main` and tells people about it.

## Context

- The scan runs in the commit hooks and in `just ci`. Nothing makes a person or an agent run either: a clone can lack the hooks, and `--no-verify` skips them.
- The list of the words cannot be in the repository. So a check on GitHub needs it as a secret, and a workflow in `queue/` runs from the pushed commit, which could read that secret.
- `tbd` runs `build.local_cmd` before every push to `queue/`, also where hk is not installed. A failure stops the push. `build.local_check` is no gate: when it fails, `tbd` only leaves out the local build.

## Decision

- D1. `build.local_cmd` MUST run `just check-forbidden-tokens-branch`. It reads every commit that `refs/remotes/origin/main` does not have, with its message, author and committer, not the whole repository. A list that is missing, empty or too short stops the push and says which of these it is.
- D2. A workflow of its own MUST scan each change in the queue. It starts only by `workflow_dispatch` and runs from `main`. It reads the pushed commit as data and never checks it out or runs anything from it. The list is a secret of an Environment that only `main` may use.
- D3. A job of `tbd-queue.yaml` MUST start that workflow for its own commit and wait for that one run. Only a success for that commit lets the change land. A run that is missing, cancelled, skipped or late is no result: nothing lands, and the entry stays in the queue. A run that failed takes the entry out, also when only its setup failed.
- D4. `tools/forbidden-tokens/` MUST be a path that needs a person's approval. Its code on `main` gets the list, so a change to it could give the list away.
- D5. A report of these scans MUST name the commit and the place: a file or the message with the count, the author, or the committer. No output shows a word, says which entry of the list it is, or how long the list is. A part of a file name that holds a word is masked, also in an error.

## Options considered

- A. Both checks. Benefits: the first prevents a leak, and the second does not depend on how a machine is set up. Costs: every machine that pushes needs the list, and the owner has to keep a second copy of it on GitHub. Chosen.
- B. Only the check before the push. Rejected: a clone without the hooks of `tbd`, or a push with `--no-verify`, lands unseen.
- C. Only the check on GitHub. Rejected: it finds each word after it is public.
- D. The scan as a step of `tbd-queue.yaml`, with a secret of the repository. Rejected: the pushed commit brings its own workflow, so it could print the secret or drop the scan.
- E. A, and a required status check that only a GitHub App of the owner can report. Benefits: a change could no longer leave the scan out. Costs: see "A change can leave this check out". Not taken now: a later decision.

## Consequences

- Positive: a push with a listed word stops while it is still private, on each machine with the hooks of `tbd` and the list.
- Negative: a machine without the list cannot push to the queue. `DOTFILES_FORBIDDEN_TOKENS_TEXT` can hold the text there.
- Negative: what GitHub finds is already public. The owner has to treat it as leaked: to take the branch away does not take the commits off GitHub. The public log of the check also points at the commit and the file.
- Negative: `git push --no-verify` and a clone without the hooks are not checked on the machine. The check there runs the code of the pushed commit, so it guards against a mistake, not against someone who wants to get round it.
- Neutral: the scan before a push reads the commits up to `HEAD`. A push of another branch, or of several, by hand does not get past it: the pre-push check of `tbd` refuses a commit that is not checked out, and every branch that is not allowed.
- Negative: that check lets a tag, a release branch of the release manager, and `queue/line`, the state of the queue, pass without a scan. No scan reads the text of an annotated tag. `tbd land` pushes no tag, so this concerns a tag that somebody makes and pushes by hand.
- Negative: an address on the list stops every commit that has it as author or committer. An address that is not on the list stops nothing.
- Negative: a change that rewrites `tbd-queue.yaml` can take the waiting job out (see below).
- Neutral: the scan knows only the words on the list, in plain text. It does not see one in a compressed file or in UTF-16.

### A change can leave this check out

A workflow in `queue/` comes from the pushed commit. So a change can take the waiting job out of it.

What is prevented now:

- The list stays out of reach. Only a run from `main` can read it, whatever the pushed workflow does.
- A change to `.github/` needs a person's approval. This stops a mistake only: `tbd-verify`, which asks for the approval, comes from the same commit (ADR-0105, Consequences).
- The source of the required check `tbd-verify` is pinned to GitHub Actions. That does not help here. A workflow of the pushed commit is GitHub Actions too, so it can report that name itself.

What the owner can prevent with a setting, as far as GitHub's documents say:

- Not with a ruleset that requires a workflow. It is set for an organization or an enterprise, and this repository belongs to a personal account. It also works with pull requests or a merge queue, and `tbd` uses neither.
- Not with a push ruleset, which can restrict file paths. It is for private and internal repositories, and this one is public.
- Not with code owners. They approve pull requests, and nothing lands here by one. To require one would stop the fast-forward of the queue.
- With a required status check whose expected source is a GitHub App of the owner. The private key of the App is a secret of the same Environment, so only the trusted workflow on `main` can report the check. A changed `tbd-queue.yaml` can then still leave the scan out, but `main` does not take the commit.

The last one has a cost. The owner creates the App, installs it with permission for checks or statuses, stores its key and adds the rule. The queue stops when the App or its key fails. `tbd` has a setting for the check of an App: `external_check` in `.tbd/config.yaml`. Nobody has tried this here. It is a later decision and no part of this one.

Sources, read on 2026-12-28: docs.github.com, "Available rules for rulesets", "About rulesets", "About code owners", "Managing environments for deployment".

## Reversal

Set `build.local_cmd` to `""`, take the job out of `tbd-queue.yaml`, and delete the workflow, the Environment and its secret.

## Consistency with other decision records

- ADR-0083: unchanged. The hook reads the commits of the push, not the whole repository.
- ADR-0084 (D2) and ADR-0105 (D6, D8): extended. They let `pre-push` check the commit rules and a red `main` only. This adds one more guard against what cannot be undone, which ADR-0084 (D1a) already allows at a commit.
- ADR-0105 (D4): extended by one path.
- ADR-0085 (D1): unchanged. Its nine hooks stay as they are; the scan before a push runs inside the `pre-push` hook of `tbd`.
- Before the acceptance, all records were searched for `pre-push`, `forbidden`, `local_cmd`, `workflow_dispatch`, required checks and secrets on GitHub. No other record conflicts.

## Decision (2026-12-29)

- [x] Accept (option A) / [ ] Accept with changes / [ ] Reject / [ ] Defer
- Decision-maker and date: Hiroto N. (@hironow), 2026-12-29 18:08 JST. Claude Code showed a short form of this record, with the reason to accept it and the work that follows, and asked whether to record it as accepted and land that change. The owner answered "yes". The decision fields were filled in on the owner's behalf from [that ruling](https://github.com/hironow/dotfiles/issues/889#issuecomment-8180611634).
- Action, in this order. Until step 2 lands, the scan runs only where it runs today.
    1. The owner puts the list on every machine that pushes. A machine without it cannot push after step 2.
    2. Set `build.local_cmd` (D1) and make `tools/forbidden-tokens/` a path that needs approval (D4). The same change notes in the status lines of 0084 and 0105 that this record extends them.
    3. The owner creates the Environment and its secret. Then the workflow lands (D2), and after it, as a change of its own, the job that waits for it (D3). GitHub cannot start a workflow that is not on `main` yet, so one change with both would wait for a run that never comes.
- Steps 2 and 3 change `.tbd/` and `.github/`, so each needs the owner's approval in the queue.
