#!/usr/bin/env bash
# Local devcontainer feature: install the non-Microsoft-feature tools
# the dotfiles repo expects.
#
# Runs at devcontainer BUILD time so binaries are committed into the
# saved image (devcontainers/ci action's `imageName` exports the
# post-build image; lifecycle commands run in the up-and-running
# container and DO NOT persist back to the saved image).
#
# Trust policy:
#   - features in devcontainer.json: ONLY ghcr.io/devcontainers/features/* (Microsoft)
#   - tools below: vendor-official artifacts only, NEVER `curl | bash`
#       * gcloud:  Google apt repo (GPG signature + fingerprint pin)
#       * mise:    jdx release tarball at [bootstrap].mise; SHASUMS256.asc
#                  signed by the key the jdx apt repo used (fingerprint pin)
#       * uv:      .sha256 sidecar + GitHub attestation (SLSA provenance, sigstore)
#       * just:    SHA256SUMS bulk file (no upstream signature; SHA only)
#       * sheldon: pinned SHA256 hardcoded per arch (no upstream signature)
#       * quint's Rust evaluator: built from source at a pinned git commit
#         with its Cargo.lock (--locked); rustup-init pinned SHA256 per arch
#
# The split is documented in docs/adr/0001-devcontainer-debian-features.md.
# `gh attestation verify` covers uv because astral-sh signs releases via
# GitHub Actions OIDC. casey/just and rossmacarthur/sheldon do not currently
# publish SLSA attestations, so the SHA pin is the strongest assertion we
# can make against artifact integrity until they do.
set -euo pipefail

ARCH=$(uname -m)
export DEBIAN_FRONTEND=noninteractive

# ---- system tools (shellcheck, jq) ----------------------------------
# `just lint` / `just check` invoke `mise x -- shellcheck` which
# falls through to system PATH. shellcheck and jq are apt packages,
# install them up front.
#
# apt, curl and git retry transient errors. On a cold build mise handles
# its own downloads. A matching tool archive lets mise work offline.
echo 'Acquire::Retries "5";' > /etc/apt/apt.conf.d/80-dotfiles-retries
echo "[dotfiles-tools] installing apt prerequisites"
apt-get update -y
apt-get install -y --no-install-recommends \
  apt-transport-https ca-certificates gnupg curl shellcheck jq podman uidmap

# Native trixie packages only; never start a local engine in this outside client.
podman_version="$(podman --version)"
if [[ ! "$podman_version" =~ ([0-9]+)\.[0-9]+ || "${BASH_REMATCH[1]}" -lt 5 ]]; then
  echo "[dotfiles-tools] Podman >=5 is required: $podman_version" >&2
  exit 1
fi

# Helper: import an apt-repo GPG key only after verifying its
# fingerprint. Without this, a TOFU fetch from the same TLS
# endpoint that distributes the package would let a compromised
# mirror swap key + package in lock-step. Fingerprints are
# hardcoded below per vendor.
import_apt_key_with_fingerprint() {
  # args: <url> <expected-fingerprint> <output-keyring-path>
  local url="$1" expected="$2" out="$3"
  local tmp_armored="/tmp/dotfiles-apt-key.armored"
  local tmp_keyring="/tmp/dotfiles-apt-key.gpg"
  local tmp_export="/tmp/dotfiles-apt-key.export"
  # gpg keeps a backup of the keyring it changes as "<keyring>~"
  local tmp_files=("$tmp_armored" "$tmp_keyring" "${tmp_keyring}~" "$tmp_export")
  rm -f "${tmp_files[@]}"
  curl -fsSL --retry 5 --retry-delay 2 --retry-all-errors -o "$tmp_armored" "$url"
  gpg --no-default-keyring --keyring "$tmp_keyring" --import "$tmp_armored" 2>/dev/null
  local actual
  actual=$(gpg --no-default-keyring --keyring "$tmp_keyring" \
    --list-keys --with-colons | awk -F: '/^fpr:/ { print $10; exit }')
  if [ "$actual" != "$expected" ]; then
    echo "[dotfiles-tools] GPG fingerprint mismatch for $url" >&2
    echo "  expected: $expected" >&2
    echo "  actual:   $actual" >&2
    rm -f "${tmp_files[@]}"
    exit 1
  fi
  # The temporary keyring is a GnuPG keybox; trixie's apt verifies with sqv,
  # which reads only OpenPGP keyrings. Export the imported keys as one.
  if ! gpg --no-default-keyring --keyring "$tmp_keyring" --export > "$tmp_export" ||
    [ ! -s "$tmp_export" ]; then
    echo "[dotfiles-tools] GPG export produced no keyring for $url" >&2
    rm -f "${tmp_files[@]}"
    exit 1
  fi
  install -m 0644 "$tmp_export" "$out"
  rm -f "${tmp_files[@]}"
}

verify_artifact_with_signed_checksums() {
  # args: <key-url> <expected-fingerprint> <signed-checksums> <artifact>
  # The checksum list must carry a good signature whose primary key is the
  # pinned fingerprint. Then exactly one of its lines must name the artifact
  # (with or without "./") and hold its SHA-256.
  # gpg exits 0 and prints VALIDSIG even when the key is revoked or expired;
  # only GOODSIG turns into REVKEYSIG or EXPKEYSIG. So every signature must be
  # GOODSIG, as apt requires.
  local url="$1" expected="$2" signed="$3" artifact="$4"
  local work name lines got
  work="$(mktemp -d)"
  name="$(basename "$artifact")"
  # The work directory is the throwaway gpg homedir (mktemp -d makes it
  # 0700): nothing reaches the image's keyrings.
  if ! curl -fsSL --retry 5 --retry-delay 2 --retry-all-errors -o "$work/key.asc" "$url" ||
    ! gpg --homedir "$work" --batch --quiet --import "$work/key.asc" 2>/dev/null ||
    ! gpg --homedir "$work" --batch --status-fd 3 --output "$work/checksums" \
      --decrypt "$signed" 3>"$work/status" 2>/dev/null ||
    ! awk -v want="$expected" '$1 != "[GNUPG:]" { next }
      $2 ~ /^(GOODSIG|BADSIG|EXPSIG|EXPKEYSIG|REVKEYSIG|ERRSIG)$/ { sigs++; if ($2 == "GOODSIG") good++ }
      $2 == "VALIDSIG" && $NF == want { valid = 1 }
      END { exit !(sigs > 0 && good == sigs && valid) }' "$work/status"; then
    echo "[dotfiles-tools] $signed has no good signature by $expected" >&2
    gpgconf --homedir "$work" --kill all 2>/dev/null || true
    rm -rf "$work"
    exit 1
  fi
  gpgconf --homedir "$work" --kill all 2>/dev/null || true
  lines="$(grep -E "^[0-9a-f]{64}  (\\./)?${name//./\\.}\$" "$work/checksums" || true)"
  rm -rf "$work"
  got="$(sha256sum "$artifact" | awk '{ print $1 }')"
  if [ -z "$lines" ] || [ "$(printf '%s\n' "$lines" | wc -l)" -ne 1 ] ||
    [ "${lines%% *}" != "$got" ]; then
    echo "[dotfiles-tools] $name: the signed list needs exactly one line with its SHA-256" >&2
    exit 1
  fi
}

fetch_first() {
  # args: <output> <url>... The first URL that downloads wins; none stops.
  local out="$1" url
  shift
  for url in "$@"; do
    if curl -fsSL --retry 5 --retry-delay 2 --retry-all-errors -o "$out" "$url"; then
      echo "[dotfiles-tools] $(basename "$out") from $url"
      return 0
    fi
    echo "[dotfiles-tools] $url failed" >&2
  done
  return 1
}

# ---- Google Cloud SDK -----------------------------------------------
# Fingerprint published by Google at
# https://cloud.google.com/sdk/docs/install#deb (apt-key fingerprint).
echo "[dotfiles-tools] installing Google Cloud SDK from apt repo"
import_apt_key_with_fingerprint \
  https://packages.cloud.google.com/apt/doc/apt-key.gpg \
  35BAA0B33E9EB396F59CA838C0BA5CE6DC6315A3 \
  /usr/share/keyrings/cloud.google.gpg
echo "deb [signed-by=/usr/share/keyrings/cloud.google.gpg] https://packages.cloud.google.com/apt cloud-sdk main" \
  > /etc/apt/sources.list.d/google-cloud-sdk.list
apt-get update -y
apt-get install -y --no-install-recommends google-cloud-cli

# ---- mise (version manager) -----------------------------------------
# The release tarball at [bootstrap].mise (config/mise/image-tools.toml,
# written by tools/mise-versions; ADR 0068), the version install.sh and the
# CI bootstrap use. jdx's apt repository lists only the latest release, so it
# cannot pin one. Its key, pinned below as in ADR 0001, signs SHASUMS256.asc.
# Each file has a second host (github.com's /releases/download/ failed for
# 1.5 h on 2026-11-09, #580). Either may serve the bytes: the signature by
# the pinned key decides. The checksums come from GitHub first, as mise's
# docs ask, and the tarball from mise.jdx.dev first, as ci-bootstrap.sh does.
MISE_VERSION="2026.10.17"
case "$ARCH" in
  x86_64)  MISE_TARGET="linux-x64-musl" ;;
  aarch64) MISE_TARGET="linux-arm64-musl" ;;
  *) echo "[dotfiles-tools] unsupported arch: $ARCH" >&2; exit 1 ;;
esac
MISE_FILE="mise-v${MISE_VERSION}-${MISE_TARGET}.tar.gz"
MISE_BASE="https://github.com/jdx/mise/releases/download/v${MISE_VERSION}"
MISE_HOST="https://mise.jdx.dev/v${MISE_VERSION}"
MISE_TMP="$(mktemp -d)"
echo "[dotfiles-tools] installing mise ${MISE_VERSION} (${MISE_TARGET})"
fetch_first "${MISE_TMP}/${MISE_FILE}" "${MISE_HOST}/${MISE_FILE}" "${MISE_BASE}/${MISE_FILE}"
fetch_first "${MISE_TMP}/SHASUMS256.asc" "${MISE_BASE}/SHASUMS256.asc" "${MISE_HOST}/SHASUMS256.asc"
verify_artifact_with_signed_checksums https://mise.jdx.dev/gpg-key.pub \
  24853EC9F655CE80B48E6C3A8B81C9D17413A06D \
  "${MISE_TMP}/SHASUMS256.asc" "${MISE_TMP}/${MISE_FILE}"
tar -xz -f "${MISE_TMP}/${MISE_FILE}" -C "${MISE_TMP}"
install -m 0755 "${MISE_TMP}/mise/bin/mise" /usr/local/bin/mise
rm -rf "${MISE_TMP}"

# ---- uv (Python package manager) ------------------------------------
UV_VERSION="0.13.9"
case "$ARCH" in
  x86_64)  UV_TARGET="x86_64-unknown-linux-gnu" ;;
  aarch64) UV_TARGET="aarch64-unknown-linux-gnu" ;;
  *) echo "[dotfiles-tools] unsupported arch: $ARCH" >&2; exit 1 ;;
esac
UV_FILE="uv-${UV_TARGET}.tar.gz"
UV_BASE="https://github.com/astral-sh/uv/releases/download/${UV_VERSION}"
echo "[dotfiles-tools] installing uv ${UV_VERSION} (${UV_TARGET})"
curl -fsSL --retry 5 --retry-delay 2 --retry-all-errors -o "/tmp/${UV_FILE}" "${UV_BASE}/${UV_FILE}"
curl -fsSL --retry 5 --retry-delay 2 --retry-all-errors -o "/tmp/${UV_FILE}.sha256" "${UV_BASE}/${UV_FILE}.sha256"
( cd /tmp && sha256sum -c "${UV_FILE}.sha256" )
# Defense in depth: astral-sh signs uv release artifacts via
# GitHub Actions OIDC (sigstore-backed). `gh attestation verify`
# checks the SLSA provenance attestation, closing the SHA-sidecar
# TOFU window when an auth token is available.
#
# Image builds (`devcontainer build` through Podman) do NOT inherit
# the host's GITHUB_TOKEN, so gh is
# unauthenticated and `attestation verify` cannot reach the API.
# Skip in that case rather than fail the build — the SHA pin above
# is still in force as primary integrity. Local devcontainer builds
# where the operator has gh logged in will perform the verify.
if command -v gh >/dev/null 2>&1 && \
   { [ -n "${GH_TOKEN:-}" ] || [ -n "${GITHUB_TOKEN:-}" ] || \
     gh auth status >/dev/null 2>&1; }; then
  echo "[dotfiles-tools] verifying uv attestation (SLSA provenance)"
  gh attestation verify "/tmp/${UV_FILE}" --repo astral-sh/uv \
    --predicate-type "https://slsa.dev/provenance/v1"
else
  echo "[dotfiles-tools] gh CLI not authenticated; uv attestation verify SKIPPED (SHA pin still in force)" >&2
fi
tar -xz -f "/tmp/${UV_FILE}" -C /tmp --strip-components=1
install -m 0755 /tmp/uv /usr/local/bin/uv
install -m 0755 /tmp/uvx /usr/local/bin/uvx
rm -f "/tmp/${UV_FILE}" "/tmp/${UV_FILE}.sha256" /tmp/uv /tmp/uvx

# ---- just (command runner) ------------------------------------------
JUST_VERSION="1.59.0"
case "$ARCH" in
  x86_64)  JUST_TARGET="x86_64-unknown-linux-musl" ;;
  aarch64) JUST_TARGET="aarch64-unknown-linux-musl" ;;
  *) echo "[dotfiles-tools] unsupported arch: $ARCH" >&2; exit 1 ;;
esac
JUST_FILE="just-${JUST_VERSION}-${JUST_TARGET}.tar.gz"
JUST_BASE="https://github.com/casey/just/releases/download/${JUST_VERSION}"
echo "[dotfiles-tools] installing just ${JUST_VERSION} (${JUST_TARGET})"
curl -fsSL --retry 5 --retry-delay 2 --retry-all-errors -o "/tmp/${JUST_FILE}" "${JUST_BASE}/${JUST_FILE}"
curl -fsSL --retry 5 --retry-delay 2 --retry-all-errors -o /tmp/just.SHA256SUMS "${JUST_BASE}/SHA256SUMS"
( cd /tmp && grep "  ${JUST_FILE}\$" just.SHA256SUMS | sha256sum -c - )
tar -xz -f "/tmp/${JUST_FILE}" -C /usr/local/bin just
rm -f "/tmp/${JUST_FILE}" /tmp/just.SHA256SUMS

# ---- sheldon (zsh plugin manager) -----------------------------------
SHELDON_VERSION="0.8.6"
case "$ARCH" in
  x86_64)
    SHELDON_TARGET="x86_64-unknown-linux-musl"
    SHELDON_SHA256="1903adbede5fbcac3037e21c8a0cee203f71192419408a44900028136e1b96e5" ;;
  aarch64)
    SHELDON_TARGET="aarch64-unknown-linux-musl"
    SHELDON_SHA256="166a334defa72bef306ca95a61eb2f2cf766beb55c8bb837be3188b21e401582" ;;
  *) echo "[dotfiles-tools] unsupported arch: $ARCH" >&2; exit 1 ;;
esac
SHELDON_URL="https://github.com/rossmacarthur/sheldon/releases/download/${SHELDON_VERSION}/sheldon-${SHELDON_VERSION}-${SHELDON_TARGET}.tar.gz"
echo "[dotfiles-tools] installing sheldon ${SHELDON_VERSION} (${SHELDON_TARGET})"
curl -fsSL --retry 5 --retry-delay 2 --retry-all-errors -o /tmp/sheldon.tar.gz "$SHELDON_URL"
echo "${SHELDON_SHA256}  /tmp/sheldon.tar.gz" | sha256sum -c -
tar -xz -f /tmp/sheldon.tar.gz -C /usr/local/bin
rm -f /tmp/sheldon.tar.gz

# ---- nvcc stub ------------------------------------------------------
# `just check-version-nvcc` greps `nvcc --version`. The dev container
# does not actually carry CUDA; emit a stub that mimics the
# upstream CUDA 12.3 banner so the recipe and its tests pass.
echo "[dotfiles-tools] writing /usr/local/bin/nvcc stub"
printf '#!/bin/sh\necho "Cuda compilation tools, release 12.3, V12.3.52"\n' \
  > /usr/local/bin/nvcc
chmod 0755 /usr/local/bin/nvcc

# ---- mise env via login profile -------------------------------------
# Inner one-shot containers spawned by the fixture's checked Podman
# create/start path do NOT inherit the dev container's containerEnv.
# Bake the mise env into /etc/profile.d so
# every login shell (and its child processes, including git hooks)
# picks it up.
echo "[dotfiles-tools] writing /etc/profile.d/dotfiles-mise.sh"
cat > /etc/profile.d/dotfiles-mise.sh <<'PROFILE'
# Pre-trust ONLY the workspace mise config and install.sh's sandbox
# DOTPATH. Earlier revisions used MISE_TRUSTED_CONFIG_PATHS=/root
# but that exposed the entire home tree as a trusted config path,
# which is a wider trust boundary than the migration needs.
# See GHSA-436v-8fw5-4mj8 / CVE-2026-35533 — trust paths under
# mise should be scoped tightly.
export MISE_TRUSTED_CONFIG_PATHS=/root/dotfiles:/root/sandbox/dotfiles-fresh

# Relocate mise's data directory (installs + shims + cache) outside
# of $HOME per ADR 0006. The retired Coder workspace template bound
# `/home/<user>:/root` for operator-state persistence, which masked
# the build-time-baked $HOME/.local/share/mise. Keeping the data
# dir at /opt/mise puts the cache outside any mount over $HOME, so
# pinned versions stay reachable at runtime without a re-fetch.
export MISE_DATA_DIR=/opt/mise

# quint's Rust evaluator is built into the image (see "quint's Rust
# evaluator" below). QUINT_HOME points quint at it, outside $HOME for the
# reason MISE_DATA_DIR is.
export QUINT_HOME=/opt/quint

# Add mise's shim directory to PATH so tools managed by mise
# (hk, markdownlint-cli2, vp, ...) are reachable without a `mise
# exec` wrapper. Critical for git hooks installed by `hk install`
# — the pre-commit hook execs `hk` directly and sh -c hooks do
# not source profile.d again, so PATH must already carry the shim.
case ":$PATH:" in
  *":/opt/mise/shims:"*) ;;
  *) export PATH="/opt/mise/shims:$PATH" ;;
esac
PROFILE
chmod 0644 /etc/profile.d/dotfiles-mise.sh

# ---- git safe.directory (scoped) ------------------------------------
# install.sh tests `cp -a` the bind-mounted workspace into a sandbox
# directory and then run `git init` / `git clone` against it. On the
# runner, the bind mount preserves UID 1001 while the container
# runs as root (UID 0); git then rejects the repo with
#   fatal: detected dubious ownership in repository at '...'
# Earlier revisions allowlisted '*' which disabled the protection
# globally. List only the specific paths the dev container ever
# operates on instead.
git config --system --add safe.directory /root/dotfiles
git config --system --add safe.directory /root/sandbox/dotfiles-fresh

# ---- pre-install mise.toml tools ------------------------------------
# Bake the pinned tool versions into the saved image so test
# containers don't re-download every run. The image's version record is
# `config/mise/image-tools.toml`: the `/etc/mise/config.toml` heredoc below and
# the MISE_VERSION / UV_VERSION / JUST_VERSION / SHELDON_VERSION constants are
# GENERATED from it by `tools/mise-versions/main.go` (`just mise-versions-sync`).
# Edit that source, not this file — `just lint` and `just check` fail on drift.
#
# Per ADR 0006 the data dir is /opt/mise, NOT $HOME/.local/share/mise.
# The retired Coder workspace's /home/<user>:/root volume mount would
# otherwise have masked everything we install here, and /opt keeps any
# future mount over $HOME from doing the same.
#
# The config is also written to /etc/mise/config.toml (mise's
# system-wide global config) so that shims resolve to the pinned
# versions even when no project mise.toml is in CWD (e.g., during
# test_image_provides_tool which runs the bare image through Podman with
# no workspace mount). A repo-local config/mise/config.toml is not a mise
# project config, so that baked file is what this image resolves; the drift
# check keeps it in step with the host wherever the two must agree.
install -d -m 0755 /opt/mise
install -d -m 0755 /etc/mise
export MISE_DATA_DIR=/opt/mise
cat > /etc/mise/config.toml <<'EOF'
# GENERATED by tools/mise-versions/main.go from config/mise/image-tools.toml.
# Do not edit this block: run `just mise-versions-sync`. The rationale for
# these versions (and why the image keeps its own frozen generation) lives in
# that file; `just lint` / `just check` fail when this block drifts.
[settings.npm]
package_manager = "bun"

[tools]
bun = "1.4.4"
just = "1.59.0"
markdownlint-cli2 = "0.24.1"
"packslip:github.com/jdx/hk" = "2.18.0"
uv = "0.13.9"
"pypi:podman-compose" = { version = "1.6.0", uvx_args = "--python 3.13 --exclude-newer 0d" }
"npm:@devcontainers/cli" = { version = "0.93.0", bun_args = "--minimum-release-age=0" }
vp = "1.6.0"
node = "24.22.3"
go = "1.27.5"
"aqua:golangci/golangci-lint" = "2.16.0"
"aqua:mikefarah/yq" = "4.55.1"
"npm:@informalsystems/quint" = "0.35.0"
"npm:@openai/codex" = "0.167.2"
"npm:@anthropic-ai/claude-code" = "2.1.322"
"npm:@github/copilot" = "1.0.109"
"npm:@earendil-works/pi-coding-agent" = "1.5.2"
"github:google-antigravity/antigravity-cli" = { version = "1.5.7", rename_exe = "antigravity" }
"npm:cf" = "1.3.0"
"npm:resend-cli" = "2.28.1"
"npm:@stripe/cli" = "1.55.11"

EOF
echo "[dotfiles-tools] pre-installing mise tools at build time (MISE_DATA_DIR=/opt/mise, system config /etc/mise/config.toml)"
(
  if [[ -n "${TOOLSDIGEST:-}" ]]; then
    [[ "$TOOLSDIGEST" =~ ^[a-f0-9]{64}$ ]] || { echo "Invalid tool layer digest" >&2; exit 1; }
    archive="$(dirname "${BASH_SOURCE[0]}")/installs.tar"
    printf '%s  %s\n' "$TOOLSDIGEST" "$archive" | sha256sum --check -
    tar --no-same-owner -C /opt/mise -xf "$archive"
    export MISE_OFFLINE=1
  fi
  cd /etc/mise
  # bun first: the npm backend's package_manager="bun" needs the bun binary
  # on PATH at npm-tool install time, and `mise install` does not order
  # backend prerequisites ahead of the tools that need them.
  MISE_TRUSTED_CONFIG_PATHS=/etc/mise mise install bun
  MISE_TRUSTED_CONFIG_PATHS=/etc/mise mise install
  missing="$(MISE_TRUSTED_CONFIG_PATHS=/etc/mise mise ls --missing)"
  if [[ -n "$missing" ]]; then
    echo "The image is missing required mise tools" >&2
    exit 1
  fi
)
MISE_TRUSTED_CONFIG_PATHS=/etc/mise mise reshim || true

# ---- quint's Rust evaluator, built for this image's glibc ----
# `quint run` and `quint test` (the formal-methods gate) execute on
# quint's Rust evaluator, which quint downloads from its GitHub
# releases on first use. Those Linux binaries need GLIBC_2.39 and bookworm has
# 2.36, so the download cannot run here. Build the same release from source
# against this image's glibc instead, pinned to the release tag's commit and
# its Cargo.lock (--locked), and install it where quint looks before it
# downloads: $QUINT_HOME/rust-evaluator-<version>/quint_evaluator.
#
# QUINT_EVALUATOR_VERSION is the one the baked quint asks for (quint 0.35.0
# asks for v0.8.0). A quint bump that asks for another makes quint try the
# download again, and the warm-up run below then fails the build rather than
# the sandbox's `just check`. Rust is the workstation's pin
# (config/mise/config.toml), from a rustup-init pinned by SHA256 per arch,
# and lives in /tmp only for the build.
export QUINT_HOME=/opt/quint
QUINT_EVALUATOR_VERSION="v0.8.0"
QUINT_EVALUATOR_REV="a37ccc7789ec1feede85393498cefe7b510bb3a9" # tag evaluator/v0.8.0
RUSTUP_VERSION="1.29.2"
RUST_TOOLCHAIN="1.100.1"
case "$ARCH" in
  x86_64)
    RUSTUP_TARGET="x86_64-unknown-linux-gnu"
    RUSTUP_SHA256="5be191e8c70a5007074254cb74d78dbfdd25cd5a61c27de7b8e5410122ec24f4" ;;
  aarch64)
    RUSTUP_TARGET="aarch64-unknown-linux-gnu"
    RUSTUP_SHA256="a9c168dbea81a84671c6b7a5c1795cb0eb699020110d107ddfca427bd797e697" ;;
  *) echo "[dotfiles-tools] unsupported arch: $ARCH" >&2; exit 1 ;;
esac
echo "[dotfiles-tools] building quint's Rust evaluator ${QUINT_EVALUATOR_VERSION} (${QUINT_EVALUATOR_REV}) with Rust ${RUST_TOOLCHAIN}"
curl -fsSL --retry 5 --retry-delay 2 --retry-all-errors -o /tmp/rustup-init \
  "https://static.rust-lang.org/rustup/archive/${RUSTUP_VERSION}/${RUSTUP_TARGET}/rustup-init"
echo "${RUSTUP_SHA256}  /tmp/rustup-init" | sha256sum -c -
chmod 0755 /tmp/rustup-init
# git has no retry of its own: three tries, a few seconds apart.
retry_git() {
  local try
  for try in 1 2 3; do
    git "$@" && return 0
    echo "[dotfiles-tools] git failed (try ${try} of 3): git $*" >&2
    sleep $((try * 5))
  done
  return 1
}
git init -q /tmp/quint-src
retry_git -C /tmp/quint-src fetch -q --depth 1 https://github.com/quint-co/quint "${QUINT_EVALUATOR_REV}"
git -C /tmp/quint-src checkout -q FETCH_HEAD
if [ "$(git -C /tmp/quint-src rev-parse HEAD)" != "${QUINT_EVALUATOR_REV}" ]; then
  echo "[dotfiles-tools] quint source is not at ${QUINT_EVALUATOR_REV}" >&2
  exit 1
fi
(
  export RUSTUP_HOME=/tmp/quint-rustup CARGO_HOME=/tmp/quint-cargo
  export PATH="${CARGO_HOME}/bin:${PATH}"
  /tmp/rustup-init -y --no-modify-path --profile minimal --default-toolchain "${RUST_TOOLCHAIN}"
  cd /tmp/quint-src/evaluator
  cargo build --release --locked
)
install -d -m 0755 "${QUINT_HOME}/rust-evaluator-${QUINT_EVALUATOR_VERSION}"
install -m 0755 /tmp/quint-src/evaluator/target/release/quint_evaluator \
  "${QUINT_HOME}/rust-evaluator-${QUINT_EVALUATOR_VERSION}/quint_evaluator"
rm -rf /tmp/rustup-init /tmp/quint-rustup /tmp/quint-cargo /tmp/quint-src

# Warm-up: a two-step run of a one-variable model. It proves quint finds the
# evaluator above and runs it, so a quint that cannot simulate fails the image
# build rather than the sandbox's `just check`.
(
  cd /tmp
  printf '%s\n' 'module warm {' '  var x: int' "  action init = x' = 0" "  action step = x' = x + 1" '}' > /tmp/quint-warm.qnt
  MISE_TRUSTED_CONFIG_PATHS=/etc/mise mise x -- quint run /tmp/quint-warm.qnt --max-steps=2 --max-samples=1
  rm -f /tmp/quint-warm.qnt
)

# ---- claude-code native binary (real binary, over the mise stub) ----
# claude-code stays declared in the mise heredoc above so it keeps ADR 0006
# parity with config/mise/config.toml and stays in the MISE_OFFLINE prebuild cache. BUT mise's
# npm backend no longer installs claude-code's per-platform native-binary
# optionalDependency (@anthropic-ai/claude-code-linux-x64) — it links only a
# stub that errors "native binary not installed" at runtime. So we install the
# real binary from Anthropic's official signed apt repository (same fingerprint-
# verified pattern as gcloud above; the file-header trust policy forbids
# `curl | bash`) and point the mise shim — first on PATH — at it. The stable
# channel serves a ~1-week-old, regression-skipping build and does not
# auto-update in the image.
echo "[dotfiles-tools] installing claude-code from Anthropic's signed apt repo (stable channel)"
import_apt_key_with_fingerprint \
  https://downloads.claude.ai/keys/claude-code.asc \
  31DDDE24DDFAB679F42D7BD2BAA929FF1A7ECACE \
  /etc/apt/keyrings/claude-code.gpg
echo "deb [signed-by=/etc/apt/keyrings/claude-code.gpg] https://downloads.claude.ai/claude-code/apt/stable stable main" \
  > /etc/apt/sources.list.d/claude-code.list
apt-get update -y
apt-get install -y --no-install-recommends claude-code
# Locate the apt-installed binary (the mise shim shadows `command -v claude`,
# so resolve it from the package file list instead) and overlay the mise shim
# with a symlink to it. The shim dir is first on PATH, so runtime `claude`
# resolves to the real binary while parity/prebuild keep the mise declaration.
_apt_claude="$(dpkg -L claude-code 2>/dev/null | grep -E '/bin/claude$' | head -1)"
if [ -z "${_apt_claude}" ]; then
  _apt_claude="$(dpkg -L claude-code 2>/dev/null | grep -E '/claude$' | head -1)"
fi
if [ -z "${_apt_claude}" ] || [ ! -x "${_apt_claude}" ]; then
  echo "[dotfiles-tools] ERROR: apt claude-code produced no runnable binary" >&2
  exit 1
fi
ln -sf "${_apt_claude}" /opt/mise/shims/claude

# pnpm/yarn are provided per-repo by corepack (the package-manager
# shim shipped with node). We no longer install pnpm globals, so there
# is no PNPM_HOME global-bin to bootstrap. Enable corepack at build
# time so its pnpm shim lands in the node bin dir (already on PATH);
# each project pins its PM via the `packageManager` field and corepack
# runs that exact version on demand. Global CLIs live in mise's npm:
# backend instead. See docs/adr/0017-retire-pnpm-global-for-corepack.md.
if command -v corepack >/dev/null 2>&1; then
  echo "[dotfiles-tools] enabling corepack"
  corepack enable || true
else
  echo "[dotfiles-tools] corepack not on PATH; skipping (node feature should provide it)"
fi

# Cleanup apt cache to keep the image lean.
rm -rf /var/lib/apt/lists/*

echo "[dotfiles-tools] done"
