#!/usr/bin/env python3
"""The Claude homes dotfiles manages, for what still reads them in Python.

ai_tools_check and agent_hook_doctor read each home's settings. The homes
themselves are declared in dump/harness/agent-homes.json; this module takes
the Claude ones, in the declared order.
"""

from pathlib import Path

import agent_homes

NAMES = agent_homes.folders(kind="claude")


def existing(home: Path) -> list[Path]:
    """The managed homes under `home` that exist; a missing one is never made."""
    return [home / name for name in NAMES if (home / name).is_dir()]
