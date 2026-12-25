# Podman GC: scoped safety evidence

ADR 0067 authorizes this narrower image/container GC policy. It does **not**
retain ADR 0035's automatic build-cache growth guarantee. No real inventory,
engine, machine, package manager, or service is used by the simulations.

Both sides are `disk-gc runner` (`tools/disk-gc`, Go) since 2026-12. The findings and the
receipts below were made with the Bash and PowerShell scripts that it replaced; those scripts, and
the Python harness that replayed them, are gone. The Go tests and the glossary carry the same
checks now.

## What was found and how

| Finding | Evidence | Status |
| --- | --- | --- |
| Forced image removal can delete referencing containers | Previous shell's public engine-only entrypoint emitted unsafe commands under fake I/O; faithful fake refuses newly referenced images unless forced | Replaced with individual nonforced `rmi --no-prune`; no force escalation |
| Implicit parent pruning can delete a young dangling parent | Fake rejects any removal lacking `--no-prune`; fresh-parent regression and model counterexample | Parent pruning disabled |
| Podman local tags have a `localhost/` qualifier | Mixed-alias and custom/qualified-prefix regressions run the actual script | Strip only `localhost/` from prefix and every RepoTag; any match retains the image |
| Failed inspection can otherwise look like an old/unreferenced image | Invalid timestamps/tags/reference data and enumeration errors injected at CLI boundaries; a failed tag decoder hidden in process substitution reproduced a real keep-invariant failure | Fail closed; checked decoder capture and re-inspection immediately before deletion |
| Bash retention multiplication wrapped into an unsafe cutoff | Public-script fake replay of `5124095576030431h` removed a fresh image and stopped container; independent arbitrary-precision age witnesses failed | Normalize decimal strings, validate clock success/signed range, compare duration to `floor(now/unit)` before multiplication; invalid/excessive values retain both inventories |
| Native image enumeration and inspection use different full-ID forms | Parent read-only observation: enumeration `sha256:<64hex>`, inspect `.Id` bare `<64hex>`; positive public-script collection regression failed | One strict image-ID normalizer per language for enumeration/inspection/container references; canonical bare lowercase 64hex, separate container identity |
| Blanket cache reclamation has no proven age-safe equivalent | Owner-reviewed Podman 6.1.4 `images.go`: All or BuildCache invokes unfiltered mount-cache cleanup | No automatic image/system/builder/buildx prune or mount-cache GC |

## Model and implementation boundaries

`glossary/Spec/podman_image.qnt` models one image and its parent, and
`just glossary-check` checks every reachable state. The first look at the image, the look at the
containers, the check for a job, the second look, and the removal are separate steps. A protection
tag, a container, a job, or a failed read may come between any two of them. An image exactly as old
as the retention stays. The claims, and the gaps that remain, are in
[the generated glossary](../../glossary/docs/generated/glossary.md) and in
[the findings](../../glossary/docs/findings.md).

| Model property/action | Go guard (`tools/disk-gc`) |
| --- | --- |
| `busyStays` | `runner.Check`; `podmanMayGoOn` before every removal |
| (outside the model: the sweep stops before these steps) | `readRetention`: digits only, bound before multiplication; a mistake stops every stage |
| `youngStays` | `Rules.old`: parsed Created `< Cutoff` |
| `unreadStays` | `ContainerIDs`, `ReadContainer`, `Rules.MayRemoveImage`: one answer that cannot be read keeps the inventory, or that image |
| `seenProtectedStays`, `lookAgain` | `localName` applied to each RepoTag; second image inspect |
| `usedStays` | `containers` read again, `InUse`; nonforced `podman rmi` |
| `noNameGoesWhenItGrew` | `AddedName` compares the two looks |
| `gainedStays`, `protectedLaterStays`, `stayingKeepsAName` | `LastNameApart`: the last name stays on, so nonforced `podman rmi` refuses an image that gained one |
| `parentStays` | explicit `rmi --no-prune` |
| `remove` | `podmanImage`: all guards before individual rmi |

The Go guards have their tests in `tools/disk-gc/internal/podman/podman_test.go` (the rules) and
`tools/disk-gc/podman_test.go` (whole sweeps against the fake Podman in `tools/disk-gc/fake`).

The model also shows what each guard is for. Forced removal, removal without `--no-prune`, and a
sweep without the second look each have a counterexample, and so has a sweep that takes the last name
away before it removes the image.

## Seed replay of actual code

A Python harness used to replay the whole PowerShell script against a fake engine, with a seed per
run. It went with the script. What it proved now lives in Go:

- `tools/disk-gc/internal/podman/podman_test.go` holds the rules: image IDs in every spelling,
  `Created` values that cannot be read, every `RepoTag` against the protecting prefix, and a
  container inventory that one unreadable answer keeps whole.
- `tools/disk-gc/podman_test.go` runs whole sweeps against the fake engine in `tools/disk-gc/fake`,
  which refuses what the real one refuses without `--force`: an image that a container uses, or that
  has a second tag. A job, a tag or a new container can appear between any two steps.
- `tools/disk-gc/internal/runner/settings_test.go` holds the reading of the retention, including
  leading zeros (`08h`, `000120m`), explicit zero, and values so large that they reach back before
  1970.

No test connects to a real engine, and none needs PowerShell any more.

## Compatible names

`RUNNER_GC_DOCKER_ONLY=1` means `RUNNER_GC_PODMAN_ONLY=1`. The old switches of the Windows script
(`-SkipDocker`, `-SkipPodman`, `-DockerTimeoutSec`, `-PodmanTimeoutSec`) do nothing any more. The
launcher `scripts/runner_gc_win.ps1` still accepts them, because an older installation may pass them:
it says that `-SkipPodman` is gone, and ignores the others.
The variable that remains is restrictive and still uses only Podman. The root justfile describes cleanup of stopped Podman containers and
individually selected aged images, explicitly excluding build/mount cache.

## Remediation regression receipts

This section records how the shell and PowerShell sweep was repaired. Both are gone, and so are the
tests named here: `tools/disk-gc` holds the same cases in Go (see "Seed replay of actual code").

Before production fixes, the full-digest structural fixture baseline passed
12 tests. The two selected public-script regressions then failed real assertions:
`test_invalid_or_excessive_retention_retains_both_inventories` with
`5124095576030431h` recorded fresh-container/image deletion age violations, and
`test_native_full_image_identity_collects[True-False-shell]` collected nothing
instead of its eligible image. These are not missing-tool/import/mock failures.
The same regressions pass after the checked cutoff and normalization changes.
A further strict-ID assertion exposed Bash substitution stripping a terminal
newline from malformed inspect metadata; lossless capture and pre-decode NUL
rejection now pass the control-suffix regressions.
PowerShell equivalents are authored but require the parent's runtime acceptance;
source checks are not evidence of PowerShell execution.

Remediation checks: focused runner/replay/text-encoding tests passed 186 with 96
explicit platform skips (PowerShell/native Windows unavailable). Ruff lint and
format, ty, shellcheck and Bash syntax passed. Pinned Quint 0.33.0 typechecked;
all 10 scripted tests passed with the TypeScript backend and `--max-samples 100`.
Safety sampling found no violation in 1000 traces, 12 steps, seed 565 (`0x235`),
TypeScript backend. Replay seed 23 passed on Unix; PowerShell skipped. Selecting
`PODMAN_GC_REQUIRE_PWSH=1` explicitly failed its mandatory runtime assertion, as
required on this host; that failure is not PowerShell acceptance.

## Exclusions and remaining acceptance

- The model leaves out how the retention, the image IDs, JSON, and dates are read. The Go tests and
  the fake-I/O regressions check those.
- Arbitrary third-party retag **after** final inspection is not atomically fenced.
- Foreign-job checks are point-in-time observations, not a global lock. The
  existing explicit FORCE override is outside the model.
- Unchanged workspace, toolcache, apt/journal, WSL compaction and disk-cache
  policies are outside the new image-GC model. The dry run of both sides covers
  every stage.
- Native Podman command semantics, selected owner contexts, machine/socket
  configuration, Windows 5.1 runtime and real timeout termination require the
  parent's isolated/platform acceptance. No child performs live GC, even dry-run.
