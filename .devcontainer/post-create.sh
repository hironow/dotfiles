#!/usr/bin/env bash
# Dev container onCreateCommand — runtime steps that depend on the
# bind-mounted workspace (devcontainer features cannot reach
# /root/dotfiles because the bind mount is established AFTER build).
#
# Build-time tool installation (gcloud, mise, uv, just, sheldon) lives
# in the local feature .devcontainer/features/dotfiles-tools/ which
# runs during devcontainer build and bakes binaries into the saved
# image.
set -euo pipefail

# MISE_OFFLINE=1 is set in containerEnv to keep `just test` runs
# hermetic. Per ADR 0006 the workspace mise toolset is fully pinned
# and the data dir lives at /opt/mise (outside any bind-mounted
# overlay), so `mise install` here only needs to verify the
# already-installed cache matches the pinned versions — no
# network required.
echo "[post-create] mise install (config/mise/config.toml tools, MISE_OFFLINE=1)"
cd /root/dotfiles
mise trust config/mise/config.toml >/dev/null 2>&1 || true
touch mise.lock
MISE_DATA_DIR=/opt/mise mise install

# The doctor is a built binary and never compiles while it diagnoses, so the
# container carries its build. Offline: tools/doctor needs no module outside
# the standard library.
echo "[post-create] doctor-build"
MISE_DATA_DIR=/opt/mise just doctor-build

echo "[post-create] done"
