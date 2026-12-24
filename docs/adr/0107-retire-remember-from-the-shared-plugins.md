# ADR 0107 — Retire remember from the shared Claude plugin set

- **id**: ADR-0107
- **title**: Retire remember from the shared Claude plugin set
- **status**: Accepted
- **date**: 2026-12-25
- **decided-date**: 2026-12-25
- **decision-maker**: Hiroto N.
- **decision-maker-contact**: @hironow
- **author**: Claude Code (owner session)
- **author-contact**: @hironow
- **supersedes**: part of [0057](0057-shared-plugins-need-no-per-home-settings.md) D3 (remember leaves the declared set)
- **superseded-by**: none
- **related**: [0056](0056-common-claude-plugin-set.md), [0057](0057-shared-plugins-need-no-per-home-settings.md), [0096](0096-retire-hookify-from-the-shared-plugins.md)
- **consultation-trace**: the owner's request on 2026-12-25 (04:13 JST), quoted in the pull request that adds this record ([PR #834](https://github.com/hironow/dotfiles/pull/834)); the owner accepted the record on 2026-12-25 (04:17 JST)

## Plain summary

The shared Claude plugin set no longer includes remember, the plugin that writes per-session notes to `.remember/`.
`dump/harness/claude-plugins.json` drops it from `plugins` and retires it once per home, so the plugin sync switches it off in every existing Claude home. Saved notes stay.

## Context

- The owner asked to disable the Remember skill, hook or plugin (2026-12-25 04:13 JST: "Remenberのスキルかフック、プラグインを無効化したいです"). The request gives no reason.
- dotfiles has one thing of that name: `remember@claude-plugins-official`, declared for every Claude home.
- ADR-0057: a plugin in neither `plugins`, `disabled` nor `retired` is left as it is, so removing remember from `plugins` alone would leave it enabled in every home that has it.

## Decision

- D1. `dump/harness/claude-plugins.json` MUST NOT declare `remember@claude-plugins-official` in `plugins`.
- D2. It MUST be retired by the migration `2026-12-25-remember` (ADR-0057 D5): the plugin sync switches it off at user scope once per home, records the id, and does not touch it again.
- D3. The sync MUST NOT delete the notes in `.remember/`.

## Options considered

- A. This record (retired), as ADR-0096 did for hookify. Benefits: every home stops running it; the owner can switch it back on in one home. Costs: one migration id stays in the declaration.
- B. Disabled. Benefits: it stays off everywhere. Costs: every run switches it off again, even where the owner turned it on; `disabled` is for what a rule forbids. Not chosen.
- C. Remove it from `plugins` only. Benefits: smallest edit. Costs: it stays enabled in every existing home. Not chosen.

## Consequences

- Positive: remember's hooks and skills no longer load in any Claude home.
- Negative: new sessions no longer get the notes it kept.
- Neutral: `tools/skills-doctor` still skips `.remember/`, because old notes remain.

## Reversal

Add remember back to `plugins`. The migration stays recorded, so the plugin sync then installs and enables it in every home.

## Consistency with other decision records

- ADR-0057 D3 (the declared set) loses remember; on acceptance its status line says so. D4 and D5 are used as written.
- ADR-0056: its D1 set was already replaced by ADR-0057; unchanged.
- ADR-0096: the same method for another plugin; unchanged.

## Decision (2026-12-25)

- [x] Accept / [ ] Accept with changes / [ ] Reject / [ ] Defer
- Decision-maker and date: Hiroto N. (@hironow), 2026-12-25 04:17 JST. Asked on a decision card whether to put this change on main, the owner chose "採択して main に入れる" (translated: accept it and put it on main) over option B and over waiting. The decision fields were filled in on the owner's behalf from that choice ([PR #834](https://github.com/hironow/dotfiles/pull/834)).
- Action: ADR-0057's status line says this record replaced part of D3; nothing else in it changes. The plugin sync retires remember on each machine's next run.
