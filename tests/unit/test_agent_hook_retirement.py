"""A run's side of the retirement (agent_hook_retirement.py), sync after sync."""

import json
import sys
from dataclasses import dataclass, field
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / "scripts"))

import agent_hook_retirement as retirement
import agent_hook_retirement_list as lists
from agent_hook_retirement import Answer, ScriptRetirement
from agent_hook_retirement_facts import Offer, Registered, offered
from agent_hook_retirement_policy import FILES, GUARDS, Process
from agent_hook_wiring import Roots
from agent_processes import Listed, ProcessesUncounted


def group(*names: str, harness: str) -> dict:
    link = f"'/d/current/{harness}/agent-hook' {harness} pre"
    return {
        "matcher": "Bash",
        "hooks": [{"command": f"{link} --hook {name}"} for name in names],
    }


def offer(harness: str) -> Offer:
    names = "files-guard", "secrets-guard", "command-guard"
    rendered = {"PreToolUse": [group(*names, harness=harness)]}
    return offered(rendered, "")


@dataclass
class Machine:
    """One PC across syncs: who runs, and what Codex says when it is asked."""

    roots: Roots
    running: dict[int, str] = field(default_factory=dict)  # pid to program
    codex: Answer | None = None
    homes: dict[str, Registered] = field(default_factory=dict)
    counts: bool = True
    listings: int = 0
    asked: int = 0

    def list_processes(self) -> list[Listed]:
        self.listings += 1
        if not self.counts:
            raise ProcessesUncounted("no")
        return [
            Listed(Process(pid, "t"), (program,), None)
            for pid, program in self.running.items()
        ]

    def ask_codex(self) -> Answer | None:
        self.asked += 1
        return self.codex

    def run(self) -> ScriptRetirement:
        return ScriptRetirement(
            self.roots, self.homes.__getitem__, self.list_processes, self.ask_codex
        )

    def listed(self, key: str) -> set[int] | None:
        found = lists.read(self.roots.retirement(key))
        return None if found is None else {p.pid for p in found.processes}


@pytest.fixture
def machine(tmp_path: Path) -> Machine:
    machine = Machine(Roots(tmp_path / "data", tmp_path / "state"))
    guard = lists.guard_hash(offer("codex").guards)
    machine.codex = Answer(guard, runs=True)
    return machine


def home(harness: str, *, scripts: bool, files: bool = True) -> Registered:
    return Registered(offer(harness).guards, {"Stop": []} if scripts else {}, files)


def sync(
    machine: Machine, harness: str, before: Registered, after: Registered
) -> tuple[ScriptRetirement, list[str], list[str]]:
    """One sync of one home, which `after` is once it is written and trusted."""
    run = machine.run()
    run.decide(harness, harness, False, offer(harness), before)
    run.begin(harness)
    machine.homes[harness] = after
    return run, *run.end([harness], machine.codex)


def test_a_claude_home_loses_its_files_once_every_older_session_ended(
    machine: Machine,
) -> None:
    machine.running = {41: "claude", 7: "codex"}
    wired, bare = (
        home("claude", scripts=False),
        home("claude", scripts=False, files=False),
    )
    # when: the first sync wires the home
    run, waits, _ = sync(machine, "claude", Registered({}, {"Stop": []}, True), wired)
    assert (run.places_scripts("claude"), run.deletes_scripts("claude")) == (
        True,
        False,
    )
    assert waits == [
        "agent-hook: claude scripts-held: waiting for processes to end: 41"
    ]
    # and: another session starts, which no list names
    machine.running[52] = "claude"
    run, waits, _ = sync(machine, "claude", wired, wired)
    assert waits == [
        "agent-hook: claude scripts-held: waiting for processes to end: 41"
    ]
    assert machine.listed("claude") == {41}
    # and: the listed one ends
    del machine.running[41]
    run, waits, problems = sync(machine, "claude", wired, bare)
    # then: the files go, and nothing is left to do or to list
    assert (run.places_scripts("claude"), run.deletes_scripts("claude")) == (
        False,
        True,
    )
    assert (waits, problems, machine.listed("claude")) == ([], [], None)
    before = machine.listings
    assert sync(machine, "claude", bare, bare)[1:] == ([], [])
    assert (machine.listings, machine.asked) == (before, 0)


def test_a_codex_home_waits_for_its_guards_and_then_for_its_files(
    machine: Machine,
) -> None:
    both, alone = home("codex", scripts=True), home("codex", scripts=False)
    # given: no Codex runs, so each step ends at the next sync
    run, waits, _ = sync(machine, "codex", Registered({}, {"Stop": []}, True), both)
    ready = "no process holds them; the next sync goes on"
    assert waits == [f"agent-hook: codex scripts-held: {ready}"]
    assert (run.places_scripts("codex"), machine.asked) == (True, 0)

    decision = machine.run().decide("codex", "codex", False, offer("codex"), both)
    assert (decision.scripts, decision.everything) == (False, True)
    run, waits, _ = sync(machine, "codex", both, alone)
    assert run.places_scripts("codex") and not run.deletes_scripts("codex")
    assert waits == [f"agent-hook: codex scripts-held: {ready}"]

    run, waits, _ = sync(
        machine, "codex", alone, home("codex", scripts=False, files=False)
    )
    assert run.deletes_scripts("codex") and waits == []


@pytest.mark.parametrize(
    "answer", [None, Answer("another", True)], ids=["no answer", "other guards"]
)
def test_an_unknown_answer_of_codex_holds_the_home_and_its_list(
    machine: Machine, answer: Answer | None
) -> None:
    both = home("codex", scripts=True)
    sync(machine, "codex", both, both)
    machine.codex = answer
    run, waits, problems = sync(machine, "codex", both, both)
    assert run.places_scripts("codex") and machine.listed("codex") == set()
    why = "Codex did not say whether agent-hook's guards run"
    assert (waits, problems) == ([f"agent-hook: codex scripts-held: {why}"], [])


def test_a_list_is_dropped_before_the_home_gets_its_guards_back(
    machine: Machine,
) -> None:
    both = home("codex", scripts=True)
    machine.running = {7: "codex"}
    sync(machine, "codex", both, both)
    # when: somebody took the guards out, and the sync is cut after it wrote them
    run = machine.run()
    run.decide(
        "codex", "codex", False, offer("codex"), Registered({}, {"Stop": []}, True)
    )
    assert machine.listed("codex") == {7}
    run.begin("codex")
    # then
    assert machine.listed("codex") is None


def test_a_home_without_a_release_keeps_its_list(machine: Machine) -> None:
    both = home("codex", scripts=True)
    sync(machine, "codex", both, both)
    run = machine.run()
    run.decide("codex", "codex", False, offered(None, "no Go"), both)
    run.begin("codex")
    assert run.end(["codex"], None) == ([], [])
    assert run.places_scripts("codex") and machine.listed("codex") == set()


def test_a_home_that_was_never_decided_gets_nothing_and_loses_nothing(
    machine: Machine,
) -> None:
    both = home("codex", scripts=True)
    sync(machine, "codex", both, both)
    run = machine.run()
    run.begin("codex")
    assert not run.places_scripts("codex") and not run.deletes_scripts("codex")
    assert machine.listed("codex") == set()


def test_processes_that_cannot_be_counted_hold_the_home(
    machine: Machine, capsys: pytest.CaptureFixture[str]
) -> None:
    wired = home("claude", scripts=False)
    held = [
        "agent-hook: claude scripts-held: the running processes could not be counted"
    ]
    # when: they cannot be listed for the step, nor counted later
    machine.counts = False
    assert sync(machine, "claude", wired, wired)[1] == held
    assert machine.listed("claude") is None
    machine.counts = True
    sync(machine, "claude", wired, wired)
    machine.counts = False
    run, waits, _ = sync(machine, "claude", wired, wired)
    # then
    assert waits == held and machine.listed("claude") == set()
    assert not run.deletes_scripts("claude")
    assert "agent-hook: processes not counted: no" in capsys.readouterr().out


def test_a_guard_that_does_not_run_fails_a_home_without_scripts(
    machine: Machine,
) -> None:
    alone = home("codex", scripts=False, files=False)
    assert machine.codex is not None
    machine.codex = Answer(machine.codex.guard, runs=False)
    _, waits, problems = sync(machine, "codex", alone, alone)
    assert waits == []
    assert problems == [
        (
            "agent-hook: codex stopped: a guard of agent-hook's does not run, "
            "and no script guards this home"
        )
    ]


def test_the_homes_of_one_run_share_a_listing(machine: Machine) -> None:
    wired = home("claude", scripts=False)
    keys = "claude", "work-a"
    machine.homes = dict.fromkeys(keys, wired)
    for _ in range(2):
        run = machine.run()
        for key in keys:
            run.decide(key, "claude", False, offer("claude"), wired)
            run.begin(key)
        before = machine.listings
        run.end(keys, None)
    # the first run counted at its end; the second before it decided, and again
    # at its end, when others may run
    assert (before, machine.listings) == (2, 3)


def test_an_answer_is_read_as_it_was_written(tmp_path: Path) -> None:
    path = tmp_path / "answer.json"
    assert retirement.read_answer(path) is None
    retirement.write_answer(path, Answer("ab12", runs=False))
    assert retirement.read_answer(path) == Answer("ab12", runs=False)
    path.write_text('{"guard": "ab12"}', encoding="utf-8")
    assert retirement.read_answer(path) is None


@pytest.mark.parametrize(
    ("case", "step"),
    [
        ("render/claude/darwin/default/stable/plain", FILES),
        ("render/codex/darwin/sh/stable/plain", GUARDS),
    ],
)
def test_what_agent_hook_really_renders_is_an_offer(
    machine: Machine, case: str, step: str
) -> None:
    corpus = ROOT / "tools/agent-hooks/internal/rendercorpus/render.jsonl"
    lines = corpus.read_text(encoding="utf-8").splitlines()
    [found] = [json.loads(line) for line in lines if f'"{case}"' in line]
    rendered = json.loads(found["stdout"])["hooks"]
    real = offered(rendered, "")
    assert real.unready == "" and real.guards
    harness = case.split("/")[1]
    run = machine.run()
    registered = Registered(rendered, {"Stop": []} if harness == "codex" else {}, True)
    run.decide(harness, harness, False, real, registered)
    machine.homes[harness] = registered
    run.end([harness], Answer(lists.guard_hash(real.guards), True))
    found_list = lists.read(machine.roots.retirement(harness))
    assert found_list is not None and found_list.stage == step
