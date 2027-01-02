# CLI checks

`just ci` and the commit queue run `just core-shell-gate`. Run it separately
if you use only `just check` or the Podman sandbox. Run the mutation sweep
locally before pushing.

```bash
just core-shell-gate         # the targets that have to pass
just core-shell-gate check   # every target, also those that do not pass yet
```

A run judges every target, also after a red one, and names the red ones at the
end.

The recipe installs the checker from the commit that the `justfile` names, and
Go's checksum database holds that commit to its source. On Windows, or to use
another executable, run `scripts/cli_boundary.py check-required` with
`CORE_SHELL_GATE` set to its absolute path and `CORE_SHELL_GATE_SHA256` to its
approved lowercase SHA-256 **from the release manifest**, not a hash calculated
from the installed copy. Use a regular file, not a shim or symlink.
The compiler and module cache are part of the trusted runner environment.
The first run may need the Go module proxy to populate the cache from the
module locks. The inspector runs offline against Linux/amd64 packages. For a
target with `every_platform` it also checks Linux/arm64, Darwin/amd64,
Darwin/arm64 and Windows/amd64, each with the common list of the module plus the
Unix or Windows list. The checker itself runs natively.
For repo-lint, the host Go compiler builds the symbol preflight in a private
copy of the module. The checker only receives the two package exceptions
after that preflight passes without changing the captured files.

Do not put private sources, binaries or download credentials in this checkout.
Missing tools or digest mismatches fail the check.

## What the gate leaves out

Every run finds the Go packages under `tools/` and
`templates/agent-baseline/tools/`, without tests, and the Python scripts directly
in `scripts/`. It prints how many there are, and how many of them no required
target judges. It is red unless each of them is

- a core or a shell of exactly one target in `scripts/cli_boundary.py`,
- or in exactly one line of `scripts/core-shell-gate-exceptions.txt`, with its
  path and the reason,
- or both, for a target that does not pass yet. Then each of its packages has a
  line.

A path that is no regular file, for example a link whose target is missing, is
red too: nobody can say what code it hides.

A target without a line has to pass. When a target with lines is green, `check`
says that they are no longer needed.

**Lines only go away.** New, moved or renamed code has to pass the gate as a part
of a target, or a person changes the rule. Every run compares the file with the
one of `origin/main`, where the change left it, and is red when a path is new.
There is no way to add a line, on purpose: no option and no entry lets one
through. Without main's file there is nothing to compare, so that is red too, for
example in a shallow clone.

## Python scope

The Python check reads the cores in `PYTHON_TESTS` and the direct adapters of
the first two hook policies, listed in `PYTHON_ADAPTERS`. It checks the same
private snapshot for import usage and boundaries. The exceptions permit `Iterable`, `Mapping` and
`Sequence` in parameter annotations and direct `re.compile` calls on string
literals. The local checker must support `-lang python`.

The local sweep uses the invoking Python interpreter with pytest installed.
It stages sibling scripts, the selected test modules, the checkout guard
and three Jev fixtures without cached bytecode. It runs the unmodified core
and adapter suites before mutating each core against its targeted suite. The temporary directory has no Git baseline;
the outer command checks the real checkout before and after the sweep.

## Coverage limits

This gate checks named units, not every file in their modules.

- Only review holds the settings of a target: its platforms, the imports it
  allows, and whether a package is a core or a shell.
- New code inside a package that has a line is not judged.
- Go code outside the two folders, Python in a folder below `scripts/`, and a
  file that `.gitignore` hides and nobody added are not found.
- The registration plans do not cover the entire sync transaction in
  `agent_hook_sync.py`.
- In `tools/agent-hooks/internal`, `process.Search` accepts an executable
  probe, `definition` loads files and caches schemas, `registration` combines
  rendering and CLI I/O, `logline` uses package state and codecs, and
  `selftest` stores a machine factory in each case. They are not included as
  pure cores or excused by entries in the launcher's decision list.
- `tools/agent-hooks/cmd/homesync` has to pass, but it is judged for Linux only,
  and four decisions of its Windows build (`codexshell_windows.go`) are in no list.
- Seven emulator Go commands, both bundled plugin Go commands, the Brotli,
  CA and kernel doctors, run-hidden and simple-server each combine shell and
  decisions in one production package. The crypto doctor's internal doctor
  package still mixes host dependencies and decisions. None is a gated core.
- Remaining Python scripts, the two Pi extensions and the site's copy script
  are not in the inventory. In particular, standalone plugin evaluators and
  RTTM commands mix data processing with I/O. Fixtures, vendored sources and
  submodule contents are outside this check.

## Before publication

Run the local mutation gate on a clean commit, with `MUTATION_SWEEP` and
`MUTATION_SWEEP_SHA256` set to the approved native executable and its hash from
the release manifest:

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
