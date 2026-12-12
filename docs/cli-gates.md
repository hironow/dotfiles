# CLI checks

`just check` and its CI leg `just check-except-go` run the core/shell checker.
To run just this check from the checkout root:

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

For the disposable Podman check, provide the corresponding Linux executable
on the Podman host and set `CORE_SHELL_GATE_LINUX` and
`CORE_SHELL_GATE_LINUX_SHA256`. The test mounts the file read-only.
Both GitHub workflows require these two repository variables and the file
at that absolute path on the runner. A variable alone does not install it.
Do not put private sources, binaries or download credentials in this checkout.
Missing tools or digest mismatches fail the check.

## Before publication

Run the local mutation gate on a clean commit with the approved native
`MUTATION_SWEEP` path and `MUTATION_SWEEP_SHA256` configured the same way:

```bash
uv run --frozen python scripts/cli_boundary.py mutation --workers 6
```

The inventory in `scripts/cli_boundary.py` covers nine CLIs and the hook
launcher. Of the twelve hook core packages, eleven have mutation sites.
`bashsubst.Output` only calls string functions, so the boundary check and
ordinary tests cover it, not the sweep. The sweep also exercises agent-bump's
update shell and stops on the first error. Review each surviving expression against the actual mutated code,
including added parentheses. A matching inventory records a review decision,
not a proof of equivalence. Check timeout-only catches separately.
