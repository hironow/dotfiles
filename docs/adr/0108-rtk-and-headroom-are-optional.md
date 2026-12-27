# ADR 0108 — rtk and headroom are optional, and the headroom proxy is off by default

- **id**: ADR-0108
- **title**: rtk and headroom are optional, and the headroom proxy is off by default
- **status**: Accepted
- **date**: 2026-12-27
- **decided-date**: 2026-12-27
- **decision-maker**: Hiroto N.
- **decision-maker-contact**: @hironow
- **author**: Claude Code (owner session)
- **author-contact**: @hironow
- **supersedes**: part of [0047](0047-rtk-mandatory-base-tooling.md) (decision 1: "mandatory" and "No repo or agent may opt out") and part of [0049](0049-headroom-mandatory-base-tooling.md) ("mandatory", and the proxy on every `j-cc` launch)
- **superseded-by**: none
- **related**: [0047](0047-rtk-mandatory-base-tooling.md), [0049](0049-headroom-mandatory-base-tooling.md)
- **consultation-trace**: [issue #865](https://github.com/hironow/dotfiles/issues/865); the owner chose this on a decision card on 2026-12-27 (16:35 JST)

## Plain summary

rtk and headroom stay installed, but neither is mandatory any more.
rtk works as before. `j-cc` and `j-pi` use the headroom proxy only when the launch sets `JEV_HEADROOM=on`.

## Context

- ADR-0047 and ADR-0049 made both tools mandatory before their effect on cost was measured here. ADR-0049 left the wider use of the proxy to a measurement of the `j-cc` proxy.
- On 2026-12-27 each tool was measured on its own: 5 tasks (4 past fixes and 1 look through a CI log), 5 runs each with and without the tool, Claude Code with Sonnet 5.6 at effort high.

  | Tool | Cost ratio (with / without) | 95% interval | Passed without | Passed with |
  | --- | --- | --- | --- | --- |
  | rtk 1.4.0 | 0.92 | 0.83 to 1.01 | 25 of 25 | 24 of 25 |
  | headroom 0.46.0 (proxy) | 0.99 | 0.91 to 1.09 | 25 of 25 | 24 of 25 |

- Both intervals include 1.00, so neither measurement shows a difference. The proxy removed 1.3% of the tokens.
- Not measured: long sessions, Codex, Pi, and both tools together. The figures do not show that the tools never help.
- The proxy has a running cost: it outlives the launch that started it, and a session that uses it loses the model when it stops.

## Decision

- D1. rtk and headroom are not mandatory. They MUST stay declared and pinned as they are in `config/mise/config.toml`.
- D2. A `j-cc` launch, a `j-pi` launch and a Codex worker MUST use the headroom proxy only when `JEV_HEADROOM` is `on` (or `1`, `true`, `yes`). Any other value, or none, MUST mean that the launch neither starts a proxy nor uses one that is running.
- D3. The rtk hooks stay on by default, and everything else ADR-0047 decided about them stays.
- D4. The headroom MCP server stays registered in every Claude home, and telemetry stays off, as ADR-0049 decided.

## Options considered

- A. This record. Benefits: no proxy to look after unless someone wants it; both tools stay at hand. Costs: a launch that wants the proxy has to say so.
- B. Make only headroom optional. Benefits: smaller change. Costs: rtk stays mandatory without a measured reason. Not chosen.
- C. Keep both mandatory. Benefits: no change. Costs: the rule rests on an effect that the measurement did not show. Not chosen.

## Consequences

- Positive: a normal `j-cc` launch goes straight to the model, with no proxy that can stop under it.
- Negative: a long session that the proxy might help gets no compression unless the launch asks.
- Neutral: a proxy that is already running keeps running until someone stops it (`docs/runbook/jev-launchers.md`). Comments in the protected hook sources still call rtk mandatory; the next change to those files corrects them.

## Reversal

Make `proxy.Asked` in `tools/jev` true when `JEV_HEADROOM` is unset, and restore the wording in the two guides. A measurement on long sessions that shows a lower cost would be a reason.

## Consistency with other decision records

- ADR-0047: decision 1 loses "mandatory"; decisions 2 to 7 are unchanged. Its status line says so.
- ADR-0049: loses "mandatory" and the proxy by default; the MCP server, the ban on `headroom wrap` and `headroom init`, and the telemetry rules are unchanged. Its status line says so.

## Decision (2026-12-27)

- [x] Accept / [ ] Accept with changes / [ ] Reject / [ ] Defer
- Decision-maker and date: Hiroto N. (@hironow), 2026-12-27 16:35 JST. Asked on a decision card what to do about "mandatory" for rtk and headroom, the owner chose "両方外し、Headroom は普段切る" (translated: drop both, and keep Headroom off normally) over making only headroom optional and over keeping both mandatory. The decision fields were filled in on the owner's behalf from that choice ([issue #865](https://github.com/hironow/dotfiles/issues/865)).
- Action: land this record together with the change to `tools/jev`, then rebuild `jev` and sync the agent homes on each machine.
