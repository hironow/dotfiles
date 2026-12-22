# Working on `emulator/`

The `AGENTS.md` at the repository root applies here too. This file adds only what
is special about the emulators. `README.md` in this folder says how to start,
choose, and test the services.

- Stop the shared stack with `just emu-stop`, and delete its data with
  `just emu-clean`. Both enable every Compose profile. A plain
  `podman compose down` stops only the lite services and leaves the heavy ones
  running.
- Run isolated tests through `tests/utils/isolation.py` (`README.md`, "Isolated
  required tests"), and clean them up with the same manifest, never with the
  recipes of the shared stack.
- The operator starts the Podman machine. `restart: unless-stopped` does not
  bring a service back after the host or its VM reboots.
- Test against the real emulator, not against a mock of it. Tests import helpers
  only from `tests/utils/`.
- Use `aiohttp` for HTTP and `asyncio` for concurrency. Ruff rejects the usual
  alternatives (`pyproject.toml` in this folder).
- Finish with `just emu-fmt` and `just emu-lint`.
