#!/usr/bin/env bash
# go run -exec adapter: compile in the tool module, interpret paths in the caller's cwd.
set -eu
cd -- "${DOTFILES_CLI_CWD:?missing just invocation directory}"
exec "$@"
