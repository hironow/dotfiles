"""Unit tests for _merge_settings_fragment in sync_agents.

The shared settings fragment (`.claude/settings.shared.json`) carries the
cross-machine `env` block plus a curated set of top-level settings keys, and is
merged into each claude-family agent's `settings.json` the same update-in-place
way as the hook fragment. Ownership model (stronger than the hook merge):

- `env`: sync OWNS the whole block — target env is replaced wholesale, so keys
  the fragment drops are removed. Machine-local env must live in
  `settings.local.json` (which sync never touches).
- `settings`: curated top-level keys are upserted (add/update only); all other
  target keys (theme, language, enabledPlugins, hooks, statusLine, ...) are
  preserved untouched. Top-level key removal is NOT auto-propagated (v1).

The function is idempotent and dry-run aware, mirroring `_merge_hook_settings`.
"""

import json
import os
import sys
from collections.abc import Callable
from pathlib import Path

import pytest

sys.path.insert(0, str(Path(__file__).resolve().parents[2] / "scripts"))

from sync_agents import (
    AgentTarget,
    _merge_hook_settings,
    _merge_settings_fragment,
)


@pytest.fixture()
def workspace(tmp_path: Path) -> dict[str, Path]:
    """Create dotfiles and target (agent home) directory structure."""
    dotfiles_dir = tmp_path / "dotfiles"
    target_dir = tmp_path / "target"
    dotfiles_dir.mkdir()
    target_dir.mkdir()
    return {"dotfiles": dotfiles_dir, "target": target_dir}


def _make_agent(target_dir: Path) -> AgentTarget:
    """Create an AgentTarget pointing to target_dir."""
    return AgentTarget(directory=target_dir, name="Test")


def _write_shared_fragment(dotfiles_dir: Path, data: dict) -> Path:
    """Write the shared settings fragment under <dotfiles>/.claude/."""
    path = dotfiles_dir / ".claude" / "settings.shared.json"
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(data), encoding="utf-8")
    return path


def _write_hook_fragment(dotfiles_dir: Path, data: dict) -> Path:
    """Write the hook settings fragment under <dotfiles>/.claude/."""
    path = dotfiles_dir / ".claude" / "settings.hooks.json"
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(data), encoding="utf-8")
    return path


def _write_target(target_dir: Path, data: dict) -> Path:
    """Write the agent's settings.json target."""
    path = target_dir / "settings.json"
    path.write_text(json.dumps(data, indent=2), encoding="utf-8")
    return path


def _read_target(target_dir: Path) -> dict:
    return json.loads((target_dir / "settings.json").read_text(encoding="utf-8"))


@pytest.mark.parametrize("merge", [_merge_hook_settings, _merge_settings_fragment])
def test_a_merge_does_not_write_into_another_name_of_the_settings(
    workspace: dict[str, Path], merge: Callable[[Path, AgentTarget], bool]
) -> None:
    # given: settings that others cannot read, and a second name of the file
    group = {"hooks": [{"type": "command", "command": "true"}]}
    _write_hook_fragment(workspace["dotfiles"], {"hooks": {"Stop": [group]}})
    _write_shared_fragment(workspace["dotfiles"], {"env": {"A": "1"}})
    settings = _write_target(workspace["target"], {"mine": 1})
    settings.chmod(0o640)
    second = workspace["dotfiles"].parent / "second.json"
    os.link(settings, second)

    # when
    assert merge(workspace["dotfiles"], _make_agent(workspace["target"]))

    # then: only the settings change, and others still cannot read them
    assert json.loads(second.read_text(encoding="utf-8")) == {"mine": 1}
    assert _read_target(workspace["target"]).keys() > {"mine"}
    assert settings.stat().st_mode == second.stat().st_mode


def test_new_settings_get_the_permissions_of_any_new_file(
    workspace: dict[str, Path],
) -> None:
    _write_shared_fragment(workspace["dotfiles"], {"env": {"A": "1"}})
    assert _merge_settings_fragment(
        workspace["dotfiles"], _make_agent(workspace["target"])
    )
    other = workspace["target"] / "other.json"
    other.touch()
    settings = workspace["target"] / "settings.json"
    assert settings.stat().st_mode == other.stat().st_mode


def test_env_replaced_wholesale(workspace: dict[str, Path]) -> None:
    """env is owned by sync: dropped keys are removed, fragment keys present."""
    # given
    _write_shared_fragment(workspace["dotfiles"], {"env": {"KEEP": "1", "ADDED": "2"}})
    _write_target(workspace["target"], {"env": {"KEEP": "old", "STALE": "x"}})
    agent = _make_agent(workspace["target"])

    # when
    changed = _merge_settings_fragment(workspace["dotfiles"], agent)

    # then
    assert changed is True
    result = _read_target(workspace["target"])
    assert result["env"] == {"KEEP": "1", "ADDED": "2"}
    assert "STALE" not in result["env"]


def test_toplevel_keys_upserted_and_unrelated_preserved(
    workspace: dict[str, Path],
) -> None:
    """Curated top-level keys are upserted; unrelated keys are untouched."""
    # given
    _write_shared_fragment(
        workspace["dotfiles"],
        {
            "env": {"A": "1"},
            "settings": {
                "includeGitInstructions": False,
                "promptSuggestionEnabled": False,
            },
        },
    )
    _write_target(
        workspace["target"],
        {
            "env": {"A": "1"},
            "theme": "dark-daltonized",
            "language": "japanese",
            "enabledPlugins": {"x@y": True},
            # written by `claude plugin marketplace add` (agent-plugins)
            "extraKnownMarketplaces": {
                "y": {"source": {"source": "github", "repo": "o/r"}}
            },
            "statusLine": {"type": "command", "command": "x"},
        },
    )
    agent = _make_agent(workspace["target"])

    # when
    changed = _merge_settings_fragment(workspace["dotfiles"], agent)

    # then
    assert changed is True
    result = _read_target(workspace["target"])
    assert result["includeGitInstructions"] is False
    assert result["promptSuggestionEnabled"] is False
    # unrelated keys preserved verbatim
    assert result["theme"] == "dark-daltonized"
    assert result["language"] == "japanese"
    assert result["enabledPlugins"] == {"x@y": True}
    assert result["extraKnownMarketplaces"] == {
        "y": {"source": {"source": "github", "repo": "o/r"}}
    }
    assert result["statusLine"] == {"type": "command", "command": "x"}


def test_hooks_block_preserved(workspace: dict[str, Path]) -> None:
    """The settings merge never touches an existing hooks block."""
    # given
    _write_shared_fragment(workspace["dotfiles"], {"env": {"A": "1"}})
    hooks_block = {
        "PreToolUse": [
            {"matcher": "Bash", "hooks": [{"type": "command", "command": "x"}]}
        ]
    }
    _write_target(workspace["target"], {"env": {"A": "0"}, "hooks": hooks_block})
    agent = _make_agent(workspace["target"])

    # when
    _merge_settings_fragment(workspace["dotfiles"], agent)

    # then
    result = _read_target(workspace["target"])
    assert result["hooks"] == hooks_block


def test_idempotent(workspace: dict[str, Path]) -> None:
    """A second run with an unchanged fragment is a no-op."""
    # given
    _write_shared_fragment(
        workspace["dotfiles"],
        {"env": {"A": "1"}, "settings": {"includeGitInstructions": False}},
    )
    _write_target(workspace["target"], {"env": {"OLD": "x"}})
    agent = _make_agent(workspace["target"])

    # when
    first = _merge_settings_fragment(workspace["dotfiles"], agent)
    after_first = (workspace["target"] / "settings.json").read_text(encoding="utf-8")
    second = _merge_settings_fragment(workspace["dotfiles"], agent)
    after_second = (workspace["target"] / "settings.json").read_text(encoding="utf-8")

    # then
    assert first is True
    assert second is False
    assert after_first == after_second


def test_dry_run_detects_without_writing(workspace: dict[str, Path]) -> None:
    """dry_run reports a change but writes nothing to disk."""
    # given
    _write_shared_fragment(workspace["dotfiles"], {"env": {"A": "1"}})
    _write_target(workspace["target"], {"env": {"OLD": "x"}})
    before = (workspace["target"] / "settings.json").read_text(encoding="utf-8")
    agent = _make_agent(workspace["target"])

    # when
    changed = _merge_settings_fragment(workspace["dotfiles"], agent, dry_run=True)

    # then
    assert changed is True
    assert (workspace["target"] / "settings.json").read_text(encoding="utf-8") == before


def test_missing_fragment_is_noop(workspace: dict[str, Path]) -> None:
    """No fragment file => no change, target untouched."""
    # given
    _write_target(workspace["target"], {"env": {"A": "1"}})
    before = (workspace["target"] / "settings.json").read_text(encoding="utf-8")
    agent = _make_agent(workspace["target"])

    # when
    changed = _merge_settings_fragment(workspace["dotfiles"], agent)

    # then
    assert changed is False
    assert (workspace["target"] / "settings.json").read_text(encoding="utf-8") == before


def test_creates_target_when_absent(workspace: dict[str, Path]) -> None:
    """A missing target settings.json is created from the fragment."""
    # given
    _write_shared_fragment(
        workspace["dotfiles"],
        {"env": {"A": "1"}, "settings": {"promptSuggestionEnabled": False}},
    )
    agent = _make_agent(workspace["target"])
    assert not (workspace["target"] / "settings.json").exists()

    # when
    changed = _merge_settings_fragment(workspace["dotfiles"], agent)

    # then
    assert changed is True
    result = _read_target(workspace["target"])
    assert result["env"] == {"A": "1"}
    assert result["promptSuggestionEnabled"] is False


def test_integration_hooks_then_settings(workspace: dict[str, Path]) -> None:
    """Sequential hook merge + settings merge both land in the final file.

    Guards against lost updates: each function reads fresh from disk, so running
    them back-to-back on the same settings.json preserves both results.
    """
    # given
    agent = _make_agent(workspace["target"])
    _write_hook_fragment(
        workspace["dotfiles"],
        {
            "hooks": {
                "PreToolUse": [
                    {
                        "matcher": "Bash",
                        "hooks": [
                            {
                                "type": "command",
                                "command": '"$CLAUDE_PROJECT_DIR/.claude/hooks/foo.sh"',
                            }
                        ],
                    }
                ]
            }
        },
    )
    _write_shared_fragment(workspace["dotfiles"], {"env": {"A": "1"}})
    _write_target(workspace["target"], {"env": {"STALE": "x"}})

    # when (sequential, same process — mirrors sync_mode)
    _merge_hook_settings(workspace["dotfiles"], agent)
    _merge_settings_fragment(workspace["dotfiles"], agent)

    # then
    result = _read_target(workspace["target"])
    # as_posix, not str(): rendered hook commands are posix-style on every
    # host (see _render_hook_command), so str() only matches on mac/linux.
    expected_cmd = f'"{agent.directory.as_posix()}/hooks/foo.sh"'
    assert result["hooks"]["PreToolUse"][0]["hooks"][0]["command"] == expected_cmd
    assert result["env"] == {"A": "1"}


# --- Layered composition (shared -> OS overlay -> profile -> machine-local) ---


def _write_os_fragment(dotfiles_dir: Path, os_name: str, data: dict) -> Path:
    """Write an OS overlay fragment under <dotfiles>/.claude/."""
    path = dotfiles_dir / ".claude" / f"settings.shared.{os_name}.json"
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(data), encoding="utf-8")
    return path


def _write_profile_fragment(dotfiles_dir: Path, key: str, data: dict) -> Path:
    """Write a per-profile fragment under <dotfiles>/.claude/settings.profiles/."""
    path = dotfiles_dir / ".claude" / "settings.profiles" / f"{key}.json"
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(data), encoding="utf-8")
    return path


def _write_machine_local(target_dir: Path, data: dict) -> Path:
    """Write the machine-local layer in the agent home (untracked, user-owned)."""
    path = target_dir / "settings.sync-local.json"
    path.write_text(json.dumps(data), encoding="utf-8")
    return path


def test_os_overlay_applied(workspace: dict[str, Path]) -> None:
    """The running OS's overlay wins over the shared layer."""
    # given
    _write_shared_fragment(
        workspace["dotfiles"],
        {"settings": {"preferredNotifChannel": "auto", "theme": "dark"}},
    )
    _write_os_fragment(
        workspace["dotfiles"],
        "macos",
        {"settings": {"preferredNotifChannel": "ghostty"}},
    )
    _write_os_fragment(
        workspace["dotfiles"],
        "windows",
        {"settings": {"preferredNotifChannel": "wrong"}},
    )
    agent = _make_agent(workspace["target"])

    # when
    changed = _merge_settings_fragment(workspace["dotfiles"], agent, system="Darwin")

    # then
    assert changed is True
    result = _read_target(workspace["target"])
    assert result["preferredNotifChannel"] == "ghostty"
    assert result["theme"] == "dark"


def test_profile_fragment_selected_by_agent_key(workspace: dict[str, Path]) -> None:
    """The profile layer is selected by AgentTarget.key; empty key skips it."""
    # given
    _write_shared_fragment(
        workspace["dotfiles"], {"settings": {"effortLevel": "medium"}}
    )
    _write_profile_fragment(
        workspace["dotfiles"], "work-c", {"settings": {"effortLevel": "xhigh"}}
    )
    keyed = AgentTarget(directory=workspace["target"], name="Test", key="work-c")

    unkeyed_dir = workspace["target"].parent / "target2"
    unkeyed_dir.mkdir()
    unkeyed = AgentTarget(directory=unkeyed_dir, name="Test2")

    # when
    _merge_settings_fragment(workspace["dotfiles"], keyed, system="Linux")
    _merge_settings_fragment(workspace["dotfiles"], unkeyed, system="Linux")

    # then
    assert _read_target(workspace["target"])["effortLevel"] == "xhigh"
    assert _read_target(unkeyed_dir)["effortLevel"] == "medium"


def test_layer_precedence_shared_os_profile_machine(workspace: dict[str, Path]) -> None:
    """Later layers win: shared < OS overlay < profile < machine-local."""
    # given
    _write_shared_fragment(workspace["dotfiles"], {"settings": {"k": "shared"}})
    _write_os_fragment(workspace["dotfiles"], "linux", {"settings": {"k": "os"}})
    _write_profile_fragment(
        workspace["dotfiles"], "work-a", {"settings": {"k": "profile"}}
    )
    agent = AgentTarget(directory=workspace["target"], name="Test", key="work-a")

    # when / then (profile beats OS beats shared)
    _merge_settings_fragment(workspace["dotfiles"], agent, system="Linux")
    assert _read_target(workspace["target"])["k"] == "profile"

    # and machine-local beats profile
    _write_machine_local(workspace["target"], {"settings": {"k": "machine"}})
    _merge_settings_fragment(workspace["dotfiles"], agent, system="Linux")
    assert _read_target(workspace["target"])["k"] == "machine"


def test_env_composed_then_owned_wholesale(workspace: dict[str, Path]) -> None:
    """env is unioned across layers (later wins) then applied wholesale."""
    # given
    _write_shared_fragment(
        workspace["dotfiles"], {"env": {"SHARED_ONLY": "1", "OVERRIDDEN": "shared"}}
    )
    _write_profile_fragment(
        workspace["dotfiles"],
        "work-b",
        {"env": {"OVERRIDDEN": "profile", "EXTRA": "2"}},
    )
    _write_target(workspace["target"], {"env": {"TARGET_ONLY": "stale"}})
    agent = AgentTarget(directory=workspace["target"], name="Test", key="work-b")

    # when
    _merge_settings_fragment(workspace["dotfiles"], agent, system="Linux")

    # then
    assert _read_target(workspace["target"])["env"] == {
        "SHARED_ONLY": "1",
        "OVERRIDDEN": "profile",
        "EXTRA": "2",
    }


def test_settings_dict_values_deep_merged_one_level(workspace: dict[str, Path]) -> None:
    """Dict-valued settings keys deep-merge one level across layers."""
    # given
    _write_shared_fragment(
        workspace["dotfiles"],
        {"settings": {"permissions": {"deny": ["Bash(npm:*)"]}}},
    )
    _write_profile_fragment(
        workspace["dotfiles"],
        "work-d",
        {"settings": {"permissions": {"defaultMode": "default"}}},
    )
    _write_target(workspace["target"], {"permissions": {"stale": True}})
    agent = AgentTarget(directory=workspace["target"], name="Test", key="work-d")

    # when
    _merge_settings_fragment(workspace["dotfiles"], agent, system="Linux")

    # then (composed object upserted wholesale at top level: stale key gone)
    assert _read_target(workspace["target"])["permissions"] == {
        "deny": ["Bash(npm:*)"],
        "defaultMode": "default",
    }


def test_empty_dict_value_clears_the_home_value(workspace: dict[str, Path]) -> None:
    """An empty dict in the fragment empties the home's value (skillOverrides)."""
    # given (no machine-local layer, so nothing composes back in)
    _write_shared_fragment(
        workspace["dotfiles"],
        {"settings": {"skillOverrides": {}}},
    )
    _write_target(
        workspace["target"],
        {"skillOverrides": {"yeet": "name-only"}, "theme": "dark"},
    )
    agent = _make_agent(workspace["target"])

    # when
    _merge_settings_fragment(workspace["dotfiles"], agent, system="Linux")

    # then
    result = _read_target(workspace["target"])
    assert result["skillOverrides"] == {}
    assert result["theme"] == "dark"


def test_machine_local_layer_wins_and_survives_sync(workspace: dict[str, Path]) -> None:
    """Machine-local env/permissions.allow survive repeated syncs."""
    # given
    _write_shared_fragment(
        workspace["dotfiles"],
        {
            "env": {"SHARED": "1"},
            "settings": {"permissions": {"deny": ["Bash(npm:*)"]}},
        },
    )
    _write_machine_local(
        workspace["target"],
        {
            "env": {"MACHINE": "local"},
            "settings": {"permissions": {"allow": ["Bash(cat:*)"]}},
        },
    )
    agent = _make_agent(workspace["target"])

    # when (twice: must be idempotent and never strip the machine layer)
    _merge_settings_fragment(workspace["dotfiles"], agent, system="Linux")
    changed_second = _merge_settings_fragment(
        workspace["dotfiles"], agent, system="Linux"
    )

    # then
    result = _read_target(workspace["target"])
    assert result["env"] == {"SHARED": "1", "MACHINE": "local"}
    assert result["permissions"] == {
        "deny": ["Bash(npm:*)"],
        "allow": ["Bash(cat:*)"],
    }
    assert changed_second is False


def test_missing_layers_noop(workspace: dict[str, Path]) -> None:
    """Only the layers that exist compose; a lone profile layer still merges."""
    # given (no shared fragment at all)
    _write_profile_fragment(
        workspace["dotfiles"], "work-a", {"settings": {"effortLevel": "medium"}}
    )
    agent = AgentTarget(directory=workspace["target"], name="Test", key="work-a")

    # when
    changed = _merge_settings_fragment(workspace["dotfiles"], agent, system="Linux")

    # then
    assert changed is True
    assert _read_target(workspace["target"])["effortLevel"] == "medium"


# --- Retired hook blocks (third-party installers) --------------------------
#
# rtk's installer writes its own PreToolUse block straight into the agent
# home's settings.json:
#
#     {"matcher": "Bash", "hooks": [{"type": "command",
#      "command": "rtk hook claude"}]}
#
# Its command does not point at <agent>/hooks/, so _is_managed_hook_block
# classifies it as a user block and sync PRESERVES it — forever. That block
# now has a dotfiles-managed replacement (hooks/rtk-hook-claude.sh), and
# leaving both in place means rtk rewrites git again and the worktree carve-out
# never fires. Retirement must also be repeatable, because rtk's installer can
# re-add the entry on the next upgrade (dotfiles owns the hook, ADR 0047).


STRAY_RTK_BLOCK = {
    "matcher": "Bash",
    "hooks": [{"type": "command", "command": "rtk hook claude"}],
}


def _hook_fragment_with(command_name: str) -> dict:
    return {
        "hooks": {
            "PreToolUse": [
                {
                    "matcher": "Bash",
                    "hooks": [
                        {
                            "type": "command",
                            "command": (
                                f'bash "$CLAUDE_PROJECT_DIR/.claude/hooks/{command_name}"'
                            ),
                        }
                    ],
                }
            ]
        }
    }


def _commands(result: dict) -> list[str]:
    return [
        hook["command"]
        for block in result.get("hooks", {}).get("PreToolUse", [])
        for hook in block.get("hooks", [])
    ]


def test_stray_rtk_hook_block_is_retired(workspace: dict[str, Path]) -> None:
    """The installer-written `rtk hook claude` block is dropped on sync."""
    # given
    agent = _make_agent(workspace["target"])
    _write_hook_fragment(
        workspace["dotfiles"], _hook_fragment_with("rtk-hook-claude.sh")
    )
    _write_target(
        workspace["target"],
        {"hooks": {"PreToolUse": [STRAY_RTK_BLOCK]}},
    )

    # when
    changed = _merge_hook_settings(workspace["dotfiles"], agent)

    # then
    assert changed is True
    commands = _commands(_read_target(workspace["target"]))
    assert "rtk hook claude" not in commands
    assert any(c.endswith('hooks/rtk-hook-claude.sh"') for c in commands)


def test_unrelated_user_hook_blocks_survive_retirement(
    workspace: dict[str, Path],
) -> None:
    """Retirement names one exact command — other user blocks are untouched."""
    # given
    agent = _make_agent(workspace["target"])
    user_block = {
        "matcher": "Bash",
        "hooks": [{"type": "command", "command": "my-own-audit-hook"}],
    }
    _write_hook_fragment(
        workspace["dotfiles"], _hook_fragment_with("rtk-hook-claude.sh")
    )
    _write_target(
        workspace["target"],
        {"hooks": {"PreToolUse": [STRAY_RTK_BLOCK, user_block]}},
    )

    # when
    _merge_hook_settings(workspace["dotfiles"], agent)

    # then
    commands = _commands(_read_target(workspace["target"]))
    assert "rtk hook claude" not in commands
    assert "my-own-audit-hook" in commands


def test_user_block_mixing_retired_command_is_preserved(
    workspace: dict[str, Path],
) -> None:
    """A block is only retired when EVERY command in it is retired.

    Same all() shape as _is_managed_hook_block: a hand-written block that
    happens to also call `rtk hook claude` is the user's, not the installer's,
    so it is left alone rather than silently trimmed.
    """
    # given
    agent = _make_agent(workspace["target"])
    mixed = {
        "matcher": "Bash",
        "hooks": [
            {"type": "command", "command": "rtk hook claude"},
            {"type": "command", "command": "my-own-audit-hook"},
        ],
    }
    _write_hook_fragment(
        workspace["dotfiles"], _hook_fragment_with("rtk-hook-claude.sh")
    )
    _write_target(workspace["target"], {"hooks": {"PreToolUse": [mixed]}})

    # when
    _merge_hook_settings(workspace["dotfiles"], agent)

    # then
    commands = _commands(_read_target(workspace["target"]))
    assert "rtk hook claude" in commands
    assert "my-own-audit-hook" in commands


def test_retirement_is_idempotent(workspace: dict[str, Path]) -> None:
    """Re-running with nothing to retire reports no change."""
    # given
    agent = _make_agent(workspace["target"])
    _write_hook_fragment(
        workspace["dotfiles"], _hook_fragment_with("rtk-hook-claude.sh")
    )
    _write_target(workspace["target"], {"hooks": {"PreToolUse": [STRAY_RTK_BLOCK]}})

    # when
    first = _merge_hook_settings(workspace["dotfiles"], agent)
    second = _merge_hook_settings(workspace["dotfiles"], agent)

    # then
    assert first is True
    assert second is False


def test_retirement_self_heals_after_reinstall(workspace: dict[str, Path]) -> None:
    """rtk's installer re-adding the block is undone by the next sync."""
    # given
    agent = _make_agent(workspace["target"])
    _write_hook_fragment(
        workspace["dotfiles"], _hook_fragment_with("rtk-hook-claude.sh")
    )
    _write_target(workspace["target"], {"hooks": {"PreToolUse": [STRAY_RTK_BLOCK]}})
    _merge_hook_settings(workspace["dotfiles"], agent)

    # when (rtk upgrade re-adds its block on top of the synced state)
    reinstalled = _read_target(workspace["target"])
    reinstalled["hooks"]["PreToolUse"].insert(0, STRAY_RTK_BLOCK)
    _write_target(workspace["target"], reinstalled)
    changed = _merge_hook_settings(workspace["dotfiles"], agent)

    # then
    assert changed is True
    assert "rtk hook claude" not in _commands(_read_target(workspace["target"]))


def test_retirement_is_dry_run_aware(workspace: dict[str, Path]) -> None:
    """--preview reports the retirement without writing it."""
    # given
    agent = _make_agent(workspace["target"])
    _write_hook_fragment(
        workspace["dotfiles"], _hook_fragment_with("rtk-hook-claude.sh")
    )
    _write_target(workspace["target"], {"hooks": {"PreToolUse": [STRAY_RTK_BLOCK]}})

    # when
    changed = _merge_hook_settings(workspace["dotfiles"], agent, dry_run=True)

    # then
    assert changed is True
    assert "rtk hook claude" in _commands(_read_target(workspace["target"]))
