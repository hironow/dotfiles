# ADR 0111 — The user of a Linux runner lingers

- **id**: ADR-0111
- **title**: The user of a Linux runner lingers
- **status**: Accepted
- **date**: 2026-12-28
- **decided-date**: 2026-12-27
- **decision-maker**: Hiroto N.
- **decision-maker-contact**: @hironow
- **author**: Claude Code (owner session)
- **author-contact**: @hironow
- **supersedes**: none
- **superseded-by**: none
- **related**: [0035](0035-runner-disk-gc.md), [0066](0066-doctor-warns-only-what-needs-action.md), [0067](0067-use-podman-for-managed-containers.md)
- **consultation-trace**: [issue #870](https://github.com/hironow/dotfiles/issues/870); the owner chose the options in [a comment](https://github.com/hironow/dotfiles/issues/870#issuecomment-8122406234) on 2026-12-27 (23:17 JST)

## Plain summary

`just runner-gc-install` turns on linger for the user of each Linux runner.
systemd then starts that user's service manager at every boot, also when nobody logs in, and rootless Podman works.

## Context

- Rootless Podman and the user services of systemd need `/run/user/<uid>`. systemd makes it for a login session, or at boot for a user who lingers.
- After a restart of a WSL distro nobody logs in. The runner is a system service. The keepalive of `scripts/wsl_autostart.ps1` and a `wsl.exe -u <user> -- <command>` open no login session.
- On one Windows machine this lasted about 12.5 hours on 2026-12-27. Every hour the runner GC logged `version 5 or newer is needed; everything stays` and removed nothing, although Podman was new enough. `just doctor` showed errors for podman and podman-compose, and no cause.
- On another machine, where the user already lingers, systemd started the user manager at the boot of the distro, before the first login session.

## Decision

- D1. The Linux part of `scripts/install_runner_gc.sh` MUST run `loginctl enable-linger` for the user of each runner it finds. It MUST NOT do so for root, whose Podman does not need the directory.
- D2. In WSL, `just doctor` MUST warn when `/run/user/<uid>` of its user is missing, with the reason and the command that repairs it.
- D3. When `podman --version` fails, `disk-gc` MUST log the exit code and what Podman complained about. It MUST NOT call that Podman old.

## Options considered

- A. Linger, set by the installer. Benefits: it works at every boot, whatever starts the distro. Costs: the enabled user services of that user run all the time. Chosen.
- B. `scripts/wsl_autostart.ps1` starts `user@<uid>.service` as root before it attaches the keepalive. Benefits: no setting changes. Costs: it works only when the logon task runs. Not chosen.

## Consequences

- Positive: the hourly sweep of rootless Podman goes on after a restart without a login.
- Negative: every enabled user service of that user starts at every boot. Disable those the machine does not need: `systemctl --user disable --now <unit>`.
- Neutral: a machine gets this at its next `just runner-gc-install`.
- Neutral: a login session also makes the directory. So `just doctor` in an open WSL terminal finds it, also on a machine without linger.

## Reversal

Take `_linger` out of `scripts/install_runner_gc.sh`, and run `sudo loginctl disable-linger <user>` on each machine.

## Consistency with other decision records

- ADR-0035: the installer gets one more step; the sweeps do not change.
- ADR-0066: the new line warns only when a person has something to do.
- ADR-0067: unchanged. The sweep still needs Podman 5 or newer and keeps everything when it cannot tell.

## Decision (2026-12-27)

- [x] Accept / [ ] Accept with changes / [ ] Reject / [ ] Defer
