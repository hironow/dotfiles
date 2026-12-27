# ADR 0110 — harden-env leaves a DO_NOT_TRACK that the User already has

- **id**: ADR-0110
- **title**: harden-env leaves a DO_NOT_TRACK that the User already has
- **status**: Accepted
- **date**: 2026-12-27
- **decided-date**: 2026-12-27
- **decision-maker**: Hiroto N.
- **decision-maker-contact**: @hironow
- **author**: Claude Code (owner session)
- **author-contact**: @hironow
- **supersedes**: part of [0049](0049-headroom-mandatory-base-tooling.md) ("Telemetry off, on every process, with both switches", for `DO_NOT_TRACK` in the persisted Windows User env)
- **superseded-by**: none
- **related**: [0047](0047-rtk-mandatory-base-tooling.md), [0049](0049-headroom-mandatory-base-tooling.md), [0108](0108-rtk-and-headroom-are-optional.md)
- **consultation-trace**: [issue #869](https://github.com/hironow/dotfiles/issues/869); the owner accepted the plan on 2026-12-27 (21:53 JST)

## Plain summary

On Windows, `just harden-env` writes `DO_NOT_TRACK=1` for the User only when the User has no such variable.
A value that is there, also an empty one, is that machine's choice and stays.

## Context

- ADR-0049 set `HEADROOM_BEACON=off` and `DO_NOT_TRACK=1` in every place a process gets its environment from. `just harden-env` wrote both into the Windows User env on every run.
- `DO_NOT_TRACK=1` also stops Claude Code from fetching its feature flags. Where the account requires Trusted Devices, Remote Control is then unavailable ([requirements](https://code.claude.com/docs/en/remote-control#requirements)).
- A session of the Claude desktop app ignores a variable in the `env` of `settings.json` when the app's own environment has it ([desktop](https://code.claude.com/docs/en/desktop)). So `settings.sync-local.json` cannot undo a `1` in the User env.
- On 2026-12-27 Remote Control failed on one Windows machine in every session (`Remote Control initialization failed`). It connected after the `1` was gone from the User env and the app was opened again. The next `just harden-env` would have brought the `1` back.
- Measured on headroom 0.46.0 (`headroom telemetry --json`, the program itself, not the mise shim):

  | `HEADROOM_BEACON` | `DO_NOT_TRACK` | `beacon_enabled` |
  | --- | --- | --- |
  | unset | unset | true |
  | `off` | unset | false |
  | `off` | empty | false |
  | `off` | `0` | false |
  | unset | `1` | false |

## Decision

- D1. On native Windows, `just harden-env` MUST write `DO_NOT_TRACK=1` for the User only when it reads that the User has no `DO_NOT_TRACK`. It MUST NOT change a value that is there, also an empty one.
- D2. It MUST go on writing `RTK_TELEMETRY_DISABLED=1` and `HEADROOM_BEACON=off` on every run.
- D3. `just doctor` MUST still warn about a User env without `DO_NOT_TRACK=1`, and MUST NOT send the person to `just harden-env` when the variable has another value.
- D4. The shared Claude settings and mise's `[env]` keep `DO_NOT_TRACK=1`. A machine that needs Remote Control chooses another value itself:
  1. Set `DO_NOT_TRACK` to `0` in the `env` of `~/.claude/settings.sync-local.json`, and run `just sync-agents`.
  2. Set the User environment variable `DO_NOT_TRACK` to `0` too.
  3. Quit the Claude app from the tray and open it from the Start menu. A restart from inside the app keeps the old environment.

  To go back, take the key out of `settings.sync-local.json` and run `just sync-agents`, then delete the User variable and run `just harden-env`.

## Options considered

- A. This record. Benefits: a new machine starts with telemetry off, and a machine can choose. `CLAUDE_CODE_GIT_BASH_PATH` already works this way. Costs: a wrong value that is there stays until someone deletes it.
- B. Drop `DO_NOT_TRACK` everywhere. Benefits: Remote Control works on every machine. Costs: Claude Code's telemetry comes on everywhere, for a need of one machine. Not chosen.
- C. Let harden-env read `settings.sync-local.json`. Benefits: one place to choose. Costs: there are several Claude homes and one User env, so it needs a rule for which home wins. Not chosen.

## Consequences

- Positive: Remote Control keeps working on a machine that chose it.
- Negative: on that machine, Claude Code's own telemetry is on for that home.
- Negative: on that machine, headroom processes that get their environment from the User env have one switch instead of two. `HEADROOM_BEACON` sends on any value but `off`, so a typo there would send.
- Neutral: the MCP registration and the headroom proxy of `jev` still set both switches themselves.

## Reversal

Write `DO_NOT_TRACK=1` on every run again in `scripts/harden_env.sh`, and drop the extra case in `tools/doctor/internal/aitools/telemetry.go`.

## Consistency with other decision records

- ADR-0049: only the persisted User env changes, as above. Its status line says so.
- ADR-0108: D4 ("telemetry stays off, as ADR-0049 decided") still holds for rtk and headroom.
- ADR-0047: unchanged.

## Decision (2026-12-27)

- [x] Accept / [ ] Accept with changes / [ ] Reject / [ ] Defer
- Decision-maker and date: Hiroto N. (@hironow), 2026-12-27 21:53 JST. Shown the plan with this rule and asked whether to open a public issue, fix it and put it on main, the owner answered "進めて" (translated: go ahead). The decision fields were filled in on the owner's behalf from that answer ([issue #869](https://github.com/hironow/dotfiles/issues/869)).
- Action: land this record together with the change to `scripts/harden_env.sh` and `tools/doctor`, then rebuild `doctor` on each machine.
