# CLI checks

Run both checks locally on a clean commit before pushing. Until `hironow/skills`
distributes these tools, `just check`, GitHub Actions and the Podman sandbox
do not invoke them. Start at the checkout root:

```bash
uv run --frozen python scripts/cli_boundary.py check
```

Provision the native Go toolchain and set `CORE_SHELL_GATE` to the absolute
path of the administrator-installed executable. Set `CORE_SHELL_GATE_SHA256`
to its approved lowercase SHA-256 **from the release manifest**, not a hash
calculated from the installed copy. Use a regular file, not a shim or symlink.
The compiler and module cache are part of the trusted runner environment.
The first run may need the Go module proxy to populate the cache from the
module locks. The inspector runs offline against Linux/amd64 packages. For the hook
launcher it also checks Linux/arm64, Darwin/amd64, Darwin/arm64 and
Windows/amd64. Each invocation uses the common list under `tools/agent-hooks`
plus the Unix or Windows list. The checker itself runs natively.
For repo-lint, the host Go compiler builds the symbol preflight in a private
copy of the module. The checker only receives the two package exceptions
after that preflight passes without changing the captured files.

Do not put private sources, binaries or download credentials in this checkout.
Missing tools or digest mismatches fail the check.

## Python scope

The Python check reads four cores (`doctor_lines`, `agent_hook_policy`,
`agent_hook_codex_policy`, `agent_hook_retirement_policy`) and the direct
adapters of the first two hook policies, listed in `PYTHON_ADAPTERS`. It checks the same private snapshot for import
usage and boundaries. The exceptions permit `Iterable`, `Mapping` and
`Sequence` in parameter annotations and direct `re.compile` calls on string
literals. The local checker must support `-lang python`.

The local sweep uses the invoking Python interpreter with pytest installed.
It stages sibling scripts, the selected test modules, the checkout guard
and three Jev fixtures without cached bytecode. It runs the unmodified core
and adapter suites before mutating each core against its targeted suite. The temporary directory has no Git baseline;
the outer command checks the real checkout before and after the sweep.

## Coverage limits

This gate checks named units, not every file in their modules.

- The registration plans do not cover the entire sync transaction in
  `agent_hook_sync.py`.
- In `tools/agent-hooks/internal`, `process.Search` accepts an executable
  probe, `definition` loads files and caches schemas, `registration` combines
  rendering and CLI I/O, `logline` uses package state and codecs, and
  `selftest` stores a machine factory in each case. They are not included as
  pure cores or excused by entries in the launcher's decision list.
- `tools/agent-hooks/cmd/homesync` is checked for Linux only. What it starts on
  Windows to try Codex's shell (`codexshell_windows.go`) is not.
- Seven emulator Go commands, both bundled plugin Go commands, the Brotli,
  CA and kernel doctors, run-hidden and simple-server each combine shell and
  decisions in one production package. The crypto doctor's internal doctor
  package still mixes host dependencies and decisions. None is a gated core.
- Remaining Python scripts, the two Pi extensions and the site's copy script
  are not in the inventory. In particular, standalone plugin evaluators and
  RTTM commands mix data processing with I/O. Fixtures, vendored sources and
  submodule contents are outside this check.

## Before publication

Run the local mutation gate on a clean commit with the approved native
`MUTATION_SWEEP` path and `MUTATION_SWEEP_SHA256` configured the same way:

```bash
uv run --frozen python scripts/cli_boundary.py mutation --workers 6
```

The Go inventory in `scripts/cli_boundary.py` covers nine CLIs and the hook
launcher. Of the launcher's twelve core packages, eleven have mutation sites.
`bashsubst.Output` only calls string functions, so the boundary check and
ordinary tests cover it, not the sweep. The sweep also exercises agent-bump's
update shell and stops on the first error. Review each surviving expression
against the actual mutated code,
including added parentheses. A matching inventory records a review decision,
not a proof of equivalence. Check timeout-only catches separately.
