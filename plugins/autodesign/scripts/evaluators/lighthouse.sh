#!/usr/bin/env bash
set -euo pipefail
exec python3 "$(dirname "$0")/_lighthouse.py" "${1:?expected URL or file}"
