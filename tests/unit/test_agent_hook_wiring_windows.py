"""On native Windows the POSIX disk adapter and the switch lock refuse plainly,
and the roots are the ones homesync uses.

Windows wires its homes through homesync (agent_hook_windows). The writers
below are POSIX's; reached on Windows they must say so, not fail on whatever
POSIX call happens to be missing there.
"""

from __future__ import annotations

import sys
from pathlib import Path

import pytest

sys.path.insert(0, str(Path(__file__).resolve().parents[2] / "scripts"))

import agent_hook_wiring as wiring

pytestmark = pytest.mark.skipif(
    sys.platform != "win32", reason="checks the native Windows refusal"
)


def test_real_disk_refuses_to_create_a_file(tmp_path):
    with pytest.raises(NotImplementedError, match="POSIX"):
        wiring.RealDisk().create(tmp_path / "file", 0o600)
    assert not (tmp_path / "file").exists()


def test_real_disk_refuses_to_flush_a_directory(tmp_path):
    with pytest.raises(NotImplementedError, match="POSIX"):
        wiring.RealDisk().fsync_directory(tmp_path)


def test_switch_lock_refuses_before_it_makes_anything(tmp_path):
    roots = wiring.Roots(data=tmp_path / "data", state=tmp_path / "state")
    with (
        pytest.raises(NotImplementedError, match="POSIX"),
        wiring.switch_lock(roots, wait_limit=0),
    ):
        pytest.fail("the lock was taken")
    assert not (tmp_path / "state").exists()


def test_the_roots_are_below_the_profile_whatever_home_says(tmp_path):
    """homesync reads USERPROFILE, as Go does; Git Bash also sets HOME."""
    env = {"USERPROFILE": str(tmp_path), "HOME": str(tmp_path / "other")}
    roots = wiring.Roots.from_env(env)
    assert roots.data == tmp_path / ".local/share/dotfiles/agent-hooks"
    assert roots.state == tmp_path / ".local/state/dotfiles/agent-hooks"


def test_unusable_roots_name_the_profile():
    with pytest.raises(ValueError, match="XDG_DATA_HOME or USERPROFILE"):
        wiring.Roots.from_env({"HOME": "C:/Users/someone"})


def test_the_session_module_loads_without_fcntl():
    import agent_hook_sync

    assert agent_hook_sync.HomeResult("claude", "nothing", "committed").message
