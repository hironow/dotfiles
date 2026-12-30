"""When a home may lose its hook scripts (docs/plan/agent-hooks-script-retirement.md).

test_agent_hook_retirement_walk.py takes the same decisions through every order
of events; these pin the cases one by one, and what the model leaves out.
"""

import sys
from dataclasses import replace
from pathlib import Path

import pytest

sys.path.insert(0, str(Path(__file__).resolve().parents[2] / "scripts"))

import agent_hook_retirement_policy as policy
from agent_hook_retirement_policy import (
    FILES,
    GUARDS,
    AwaitedProcesses,
    Home,
    Process,
)

OLD, LATER = Process(41, "1"), Process(52, "2")

# Agent-hook's guards and the scripts are both registered; Codex trusts both.
CODEX = Home(
    trusts=True,
    marked=False,
    unready="",
    guard="g",
    declared=True,
    older_guards=False,
    scripts=True,
    files=True,
)
CLAUDE = replace(CODEX, trusts=False, scripts=False)


UNKNOWN = "Codex did not say whether agent-hook's guards run"
OFF = "agent-hook's guards do not run yet"
ALONE = "a guard of agent-hook's does not run, and no script guards this home"


def listed(*processes: Process, stage: str = GUARDS, guard: str = "g"):
    return AwaitedProcesses(stage, guard, frozenset(processes))


def test_a_reused_pid_is_not_the_process_the_step_waits_for():
    # when: the listed process ended, and a later one took its number
    running = frozenset({replace(OLD, started="9")})
    decision = policy.gate(CODEX, listed(OLD), True, running)

    # then: the scripts leave the registration, and the list is used up
    assert decision == policy.Decision(
        scripts=False,
        older_guards=False,
        everything=True,
        deletes_files=False,
        awaited=None,
        held="",
    )


def test_a_waiting_home_names_the_processes_it_waits_for():
    awaited = listed(LATER, OLD, Process(1, "0"))
    decision = policy.gate(CODEX, awaited, True, frozenset({OLD, LATER}))

    assert decision == policy.Decision(
        scripts=True,
        older_guards=True,
        everything=False,
        deletes_files=False,
        awaited=awaited,
        held="waiting for processes to end: 41, 52",
    )


@pytest.mark.parametrize(
    ("trusted", "running", "kept", "held"),
    [
        (None, frozenset(), True, UNKNOWN),
        (True, None, True, "the running processes could not be counted"),
        (
            False,
            frozenset(),
            False,
            "agent-hook's guards did not run, so the wait starts again",
        ),
    ],
    ids=["no answer", "not counted", "guards off"],
)
def test_a_home_stays_where_it_is_on_what_the_sync_cannot_know(
    trusted, running, kept, held
):
    awaited = listed(OLD)
    decision = policy.gate(CODEX, awaited, trusted, running)

    assert (decision.scripts, decision.older_guards) == (True, True)
    assert decision.awaited == (awaited if kept else None)
    assert decision.held == held


@pytest.mark.parametrize(
    "awaited",
    [None, listed(stage=FILES), listed(guard="another")],
    ids=["no list", "another step's", "other guards'"],
)
def test_only_the_list_of_this_step_and_these_guards_opens_the_gate(awaited):
    decision = policy.gate(CODEX, awaited, True, frozenset())

    assert (decision.scripts, decision.awaited, decision.held) == (True, None, "")


@pytest.mark.parametrize(
    ("change", "awaited", "needed"),
    [
        ({}, listed(), True),
        ({}, None, False),
        ({}, listed(stage=FILES), False),
        ({}, listed(guard="another"), False),
        ({"declared": False}, listed(), False),
    ],
    ids=["this step's", "no list", "another step's", "other guards'", "no guards"],
)
def test_only_a_list_that_can_open_the_gate_needs_answers(change, awaited, needed):
    assert policy.needs_answers(replace(CODEX, **change), awaited) is needed


def test_the_files_go_once_no_listed_process_runs():
    home = replace(CODEX, scripts=False)
    awaited = listed(OLD, stage=FILES)

    # when: the listed process runs, and when it has ended
    waits = policy.gate(home, awaited, True, frozenset({OLD}))
    opens = policy.gate(home, awaited, True, frozenset({LATER}))

    # then
    assert (waits.deletes_files, waits.everything, waits.awaited) == (
        False,
        True,
        awaited,
    )
    assert (opens.deletes_files, opens.everything, opens.awaited) == (True, True, None)


def test_changed_guards_go_beside_the_older_ones():
    home = replace(CODEX, declared=False, older_guards=True, scripts=False, files=False)
    decision = policy.gate(home, None, None, None)

    assert (decision.scripts, decision.older_guards) == (False, True)
    assert decision.everything


def test_claude_code_replaces_its_scripts_at_once():
    # given: a Claude home that sync wires for the first time
    home = replace(CLAUDE, declared=False, scripts=True)
    decision = policy.gate(home, None, None, None)

    # then: its files wait for the processes that name them
    assert (decision.scripts, decision.older_guards) == (False, False)
    assert (decision.everything, decision.deletes_files) == (True, False)
    assert policy.ending(CLAUDE, decision.awaited, None).lists == FILES


HELD = [{"marked": True}, {"unready": "no release"}]


@pytest.mark.parametrize("held", HELD, ids=["marked", "unready"])
@pytest.mark.parametrize(
    ("ours", "scripts"),
    [
        ({"scripts": True, "declared": True}, True),
        ({"scripts": False, "declared": True}, False),
        ({"scripts": False, "declared": False, "older_guards": True}, False),
        ({"scripts": True, "declared": False}, True),
        ({"scripts": False, "declared": False}, True),
    ],
    ids=["both", "guards", "older guards", "scripts only", "neither"],
)
def test_a_home_agent_hook_cannot_serve_keeps_what_it_has(held, ours, scripts):
    # given: a list no process of which runs any more
    home = replace(CODEX, **ours, **held)
    awaited = listed()
    decision = policy.gate(home, awaited, True, frozenset())

    # then: the scripts come back only where nothing of ours is registered, and
    # wherever agent-hook is uninstalled, because its guards leave
    assert decision.scripts is (scripts or home.marked)
    assert not decision.deletes_files
    assert decision.awaited == awaited
    assert not policy.needs_answers(home, awaited)
    problem = ""
    if held.get("unready") and not (ours["declared"] or ours.get("older_guards")):
        problem = "cannot register agent-hook: no release"
    assert policy.ending(home, awaited, False) == policy.Ending(
        awaited, "", "", problem
    )


@pytest.mark.parametrize(
    ("change", "awaited", "trusted", "expected"),
    [
        ({}, None, True, (None, GUARDS, "", "")),
        ({}, listed(OLD), True, (listed(OLD), "", "", "")),
        ({}, listed(OLD), None, (listed(OLD), "", UNKNOWN, "")),
        ({}, listed(OLD, guard="x"), None, (None, "", UNKNOWN, "")),
        ({}, listed(OLD), False, (None, "", OFF, "")),
        ({"scripts": False}, None, True, (None, FILES, "", "")),
        ({"scripts": False}, None, False, (None, "", "", ALONE)),
        ({"scripts": False, "older_guards": True}, None, False, (None, "", OFF, "")),
        ({"scripts": False, "files": False}, listed(), True, (None, "", "", "")),
        ({"scripts": False, "files": False}, None, None, (None, "", "", "")),
    ],
    ids=[
        "lists for the guards",
        "keeps the list",
        "keeps the list without an answer",
        "drops another list without an answer",
        "guards off",
        "lists for the files",
        "nothing guards the home",
        "the older guards still do",
        "done",
        "done without an answer",
    ],
)
def test_a_sync_ends_with_a_list_only_for_guards_that_run(
    change, awaited, trusted, expected
):
    ending = policy.ending(replace(CODEX, **change), awaited, trusted)

    assert ending == policy.Ending(*expected)


NPM = "/opt/npm/node_modules"


@pytest.mark.parametrize(
    ("programs", "command", "harness"),
    [
        (["claude.exe"], None, "claude"),
        (["codex"], "codex app-server", "codex"),
        (["C:\\Tools\\Codex.EXE"], None, "codex"),
        # Claude Code's own installer names the file after its version
        (["2.1.322", "/h/.local/share/claude/versions/2.1.322"], "", "claude"),
        (["node"], f"node {NPM}/@openai/codex/bin/codex.js -m x", "codex"),
        (["/usr/bin/bun"], f"bun {NPM}/@anthropic-ai/claude-code/cli.js", "claude"),
        (["MainThread", "/usr/bin/node"], "node /usr/local/bin/claude", "claude"),
        (["node.exe"], '"C:\\n\\node.exe" "C:\\my npm\\codex.js" exec', "codex"),
        (["node"], None, "claude codex"),  # its arguments cannot be read
        (["node"], "node /h/.claude/plugins/x/server.js --for codex", ""),
        (["node"], f"node {NPM}/@openai/codex-sdk/index.js", ""),
        (["/h/claude/bin/python3"], "python3 /h/bin/claude", ""),
        (["claude-docs"], None, ""),
    ],
)
def test_a_process_is_a_harness_by_its_program_or_its_entry_script(
    programs, command, harness
):
    assert policy.harnesses(programs, command) == set(harness.split())
