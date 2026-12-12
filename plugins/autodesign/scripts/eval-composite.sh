#!/usr/bin/env bash
# Usage: eval-composite.sh [config-path] | --check-yq
set -euo pipefail

if ! version=$(yq --version 2>/dev/null) ||
  [[ ! $version =~ ^yq\ \(https://github\.com/mikefarah/yq/?\)\ version\ v4\.[0-9]+\.[0-9]+([+-].*)?$ ]]; then
  echo 'ERROR: autodesign requires mikefarah/yq v4 to read design-config.yaml.' >&2
  exit 1
fi
if [[ $# == 1 && $1 == --check-yq ]]; then exit 0; fi
if (( $# > 1 )); then echo 'usage: eval-composite.sh [config-path]' >&2; exit 2; fi
config=${1:-design-config.yaml}
if [[ ! -f $config ]]; then echo "ERROR: Config not found: $config" >&2; exit 1; fi

# Wait for a successful parse before any evaluator can run. Keep the consumer's
# cwd: a relative eval_target belongs to the project, not the installed plugin.
config_json=$(yq -p yaml -o json '.' - < "$config")
exec python3 -I -X utf8 "$(dirname "${BASH_SOURCE[0]}")/_composite.py" <<< "$config_json"
