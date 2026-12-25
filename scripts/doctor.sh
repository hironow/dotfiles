#!/usr/bin/env bash
# Environment doctor: start the built doctor. Entrypoint: `just doctor`.
#
# The checks themselves live in tools/doctor; this script only starts the
# binary. It stays a standalone plain-bash script (not a justfile shebang
# body) so the recipe can start from any shell and any just version: a
# diagnostics tool must not depend on the machinery it diagnoses.
#
# Never compile or download as a side effect of diagnosing a broken machine.
# A machine without a build is told what to run, in one ERR line, and the
# launcher exits 1: a doctor that checked nothing must never look like a pass.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
bin="${root}/output/doctor/doctor"
case "$(uname -s)" in MINGW*|MSYS*|CYGWIN*) bin="${bin}.exe" ;; esac

if [ -x "$bin" ]; then
  exec "$bin" --source "${root}/tools/doctor" --root "$root"
fi

# No build. Only facts that need no child process: a bare `command -v`, and
# the place this script was started from. They are what a person needs to see
# the next step.
echo '🩺 Running environment doctor...'
echo 'ERR  doctor-build - this machine has no doctor build -- run: just doctor-build'
mise='missing'
if command -v mise >/dev/null 2>&1; then mise='present'; fi
go='missing'
if command -v go >/dev/null 2>&1; then
  go='on PATH'
elif [ -d "${MISE_DATA_DIR:-${XDG_DATA_HOME:-$HOME/.local/share}/mise}/installs/go" ]; then
  go='installed by mise'
fi
echo "INFO doctor-launcher - mise: ${mise} / go: ${go}"
echo "INFO doctor-launcher - checkout: ${root}"
echo 'Doctor summary: ok=0 warn=0 err=1 info=2'
exit 1
