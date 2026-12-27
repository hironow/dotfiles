# ADR 0109 — Only a machine that declares Ollama is held to the Ollama setup

- **id**: ADR-0109
- **title**: Only a machine that declares Ollama is held to the Ollama setup
- **status**: Accepted
- **date**: 2026-12-27
- **decided-date**: 2026-12-27
- **decision-maker**: Hiroto N.
- **decision-maker-contact**: @hironow
- **author**: Claude Code (owner session)
- **author-contact**: @hironow
- **supersedes**: none (decides what [0099](0099-pi-web-access-replaces-ollama-web-search.md) D4 left open)
- **superseded-by**: none
- **related**: [0062](0062-one-windows-ollama-for-wsl.md), [0063](0063-declared-tailnet-forward-of-ollama.md), [0064](0064-mirrored-wsl-uses-the-shared-loopback.md), [0066](0066-doctor-warns-only-what-needs-action.md), [0077](0077-doctor-info-for-retained-distros-and-windows-podman-cli.md)
- **consultation-trace**: [issue #860](https://github.com/hironow/dotfiles/issues/860); the owner chose the option in the chat on 2026-12-27 and accepted this record on 2026-12-27 (23:15 JST)

## Plain summary

Some of our Windows machines use Ollama and some do not.
Until now `just doctor` demanded a running Ollama on all of them, so a machine without one failed on every run.
From now on a machine that uses Ollama says so with a file.
Only there does Ollama have to be installed, running and shared with WSL.
What is unsafe or out of place stays an error on every machine.

## Context

- `just doctor` runs `scripts/ollama_host.py --check` on every Windows machine and in every WSL. It demands the one Windows Ollama of ADR-0062, running, and a WSL that is wired to it.
- Since ADR-0099 nothing in dotfiles needs Ollama, and `just deploy` no longer sets it up. ADR-0099 left open whether the Ollama setup goes away or stays only where it is needed.
- On one Windows and WSL machine that does not use Ollama, `just doctor` has ended with 1 on every run since 2026-12-23. A new error is easy to miss there.
- Part of the cause on that machine is the dotfiles bridge that is left in WSL. Windows mirrors its port, so `wslrelay.exe` holds `127.0.0.1:11434`, and the check takes it for a second owner.

## Decision

- D1. A machine declares that it uses Ollama with the file `%USERPROFILE%\.config\dotfiles\ollama-enabled` on the Windows side. The file counts by being there. The declaration of ADR-0063 (`ollama-tailnet-forward`) MUST count as well. WSL MUST follow the Windows side and has no declaration of its own.
- D2. On a machine that declares it, every check of ADR-0062, ADR-0063 and ADR-0064 MUST work as before.
- D3. On a machine that does not, the check MUST NOT demand that Ollama is installed, runs, answers, or is wired to WSL. It does not judge `OLLAMA_HOST` there either, because such a machine may be a client of an Ollama on another machine. It MUST say in one INFO line that nothing is declared.
- D4. These MUST stay errors on every machine: an Ollama on Windows other than Scoop `extras/ollama-full`, an Ollama or models in WSL, and a listener outside loopback.
- D5. On a machine that does not declare it, an Ollama that serves MUST be a WARN that asks for the declaration or for a stop. A dotfiles bridge that is left in WSL MUST be a WARN with the command that removes it.
- D6. When the declaration cannot be read because the Windows probe failed, the full check MUST run.
- D7. dotfiles never writes the declaration. The operator does.

## Options considered

- A. Remove the whole Ollama setup (script, checks, runbook). Benefits: about 1,700 lines of script go away. Costs: the machines that do use Ollama lose the check for a second copy and for exposure. Not chosen: some machines use it.
- B. This record. Benefits: each machine is held to what it uses, and nothing unsafe passes. Costs: one file to create on each machine that uses Ollama.
- C. Keep the check as it is. Benefits: no change. Costs: `just doctor` always fails on a machine without Ollama. Not chosen.
- D. Like B, but the machines *without* Ollama declare it. Benefits: nothing to do where Ollama is used. Costs: a new machine fails until someone declares what it does not have, although nothing needs Ollama any more. Not chosen; D5 covers the risk that a machine with Ollama forgets to declare it.

## Consequences

- Positive: `just doctor` can end with 0 on a machine without Ollama, and an error there means something again.
- Negative: a machine that uses Ollama but has no declaration, and where Ollama is stopped, is told nothing about its setup. As soon as Ollama serves, the WARN of D5 appears.
- Negative: on a declared machine, WSL needs `ollama_host.py --setup` once more, because the copy of the script that it runs changed.
- Neutral: `dump/windows/scoop.json` still lists `ollama-full`. Installed but stopped is fine without a declaration.

## Reversal

Make `uses_ollama` in `scripts/ollama_host.py` always true, and every machine is checked as before.

## Consistency with other decision records

The titles of all records were scanned for Ollama, the doctor, WSL, Windows and per-machine declarations. The ones that say something about Ollama were read: 0032, 0058, 0062, 0063, 0064, 0066, 0077, 0099. 0059, 0065, 0074 and 0075 only link to one of them.

- ADR-0062: decisions 1 and 2 say where Ollama may live. D4 keeps that on every machine. Whether a machine has to have one was not decided there; D3 decides it.
- ADR-0063: its declaration keeps its meaning and its conditions, and now also says that the machine uses Ollama.
- ADR-0064, ADR-0077: unchanged. A stopped WSL distribution is still a WARN unless it is declared as retained.
- ADR-0066: a WARN is something to act on, a fact is INFO. D3 and D5 follow it. Where its decision 5 makes the check silent (a container, a host that is neither Windows nor WSL), it stays silent.
- ADR-0099: D4 kept the setup and left its future to another decision. This is that decision.
- No contradiction, duplicate, or wrong relation was found.

## Decision (2026-12-27)

- [x] Accept / [ ] Accept with changes / [ ] Reject / [ ] Defer
- Decision-maker and date: Hiroto N. (@hironow), 2026-12-27 23:15 JST. Asked on 2026-12-27 whether any machine still uses Ollama (none: option A, some: option B), the owner answered "ollamaは使っている機種と使っていない機種がまだらだね" (translated: some machines use Ollama and some do not). Shown this record in short, with the results of the checks and the review, and asked to accept it and land the change, the owner answered "YES". The decision fields were filled in on the owner's behalf from these answers ([issue #860](https://github.com/hironow/dotfiles/issues/860)).
- Action: land this record with the change to `scripts/ollama_host.py`; on each machine that uses Ollama, create the file of D1; run `just doctor` once on the machine of issue #860, on Windows and in WSL.
