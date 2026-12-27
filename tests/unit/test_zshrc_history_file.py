"""The history file of zsh stays zsh's own.

ksh takes HISTFILE from the environment, and deletes a file there that is not
in its own format: opening ksh in a terminal erased the history of zsh.
"""

from pathlib import Path

import pytest
from _zsh_startup import run_zsh


@pytest.mark.parametrize("parent", [":", "export HISTFILE=/from/the/parent"])
def test_programs_started_from_zsh_do_not_get_its_history_file(
    tmp_path: Path, parent: str
) -> None:
    output = run_zsh(
        tmp_path,
        parent
        + r"""
source "$1"
print -r -- "zsh: ${HISTFILE#$HOME/}"
/usr/bin/env | while IFS= read -r line; do
  [[ "$line" == HISTFILE=* ]] && print -r -- "program: $line"
done
exit 0
""",
    )
    assert output.splitlines() == ["zsh: .zsh_history"]
