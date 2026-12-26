"""Walk the world of glossary/Spec/script_retirement.qnt with the real decisions.

Two processes, and everything that can go wrong between two syncs. The walk
reaches as many states as the model checker does: 37731 for Codex, and 1511 for
Claude Code.
"""

import sys
from collections.abc import Iterator
from dataclasses import replace
from pathlib import Path
from typing import NamedTuple

import pytest

sys.path.insert(0, str(Path(__file__).resolve().parents[2] / "scripts"))

import agent_hook_retirement_policy as policy
from agent_hook_retirement_policy import AwaitedProcesses, Home, Process

# A guard's declaration is a number, as in the model: 0 the scripts', 1 and 2
# agent-hook's before and after it changed.
SCRIPTS = 0


class Started(NamedTuple):
    """What a process keeps from its start."""

    declared: frozenset[int]
    trusted: frozenset[int]


class World(NamedTuple):
    trusts: bool  # Codex runs only what it trusts; Claude Code runs all
    budget: int  # how much more can go wrong
    declared: frozenset[int] = frozenset({SCRIPTS})
    trusted: frozenset[int] = frozenset({SCRIPTS})
    guard_on: bool = True
    files: bool = True
    installed: bool = True
    awaited: AwaitedProcesses | None = None
    wanted: int = 1
    at: str = "idle"
    keeps: frozenset[int] = frozenset()  # what Claude Code's one write leaves
    seen: frozenset[Process] = frozenset()
    unseen: bool = False  # a person switched the guard off, and no sync saw it
    processes: tuple[Started | None, Started | None] = (None, None)


def mark(index: int) -> Process:
    return Process(index + 1, "t")


def running(world: World) -> frozenset[Process]:
    return frozenset(mark(i) for i, p in enumerate(world.processes) if p is not None)


def home(world: World) -> Home:
    return Home(
        trusts=world.trusts,
        marked=not world.installed,
        unready="",
        guard=str(world.wanted),
        declared=world.wanted in world.declared,
        older_guards=bool(world.declared - {SCRIPTS, world.wanted}),
        scripts=SCRIPTS in world.declared,
        files=world.files,
    )


def set_process(world: World, index: int, process: Started | None) -> World:
    changed = list(world.processes)
    changed[index] = process
    return world._replace(processes=(changed[0], changed[1]))


def starts(world: World, index: int) -> World:
    if not world.trusts:
        trusted = frozenset({0, 1, 2})
    elif world.guard_on:
        trusted = world.trusted
    else:
        trusted = world.trusted & {SCRIPTS}
    return set_process(world, index, Started(world.declared, trusted))


def ends(world: World, index: int) -> World:
    """The mark of a process that ended never comes back, so it leaves the list."""
    after = set_process(world, index, None)
    if world.awaited is not None:
        left = world.awaited.processes - {mark(index)}
        after = after._replace(awaited=replace(world.awaited, processes=left))
    return after._replace(seen=world.seen - {mark(index)})


# ---- one sync: decide, register, trust, ask, list, record ----


def answer(world: World) -> bool:
    """What Codex says of the guards now: trusted, and not switched off."""
    return world.guard_on and world.wanted in world.trusted


def decides(world: World, trusted: bool | None) -> World:
    step = policy.gate(home(world), world.awaited, trusted, running(world))

    def stays(declaration: int) -> bool:
        if declaration == world.wanted:
            return True
        return step.scripts if declaration == SCRIPTS else step.older_guards

    # What leaves and what is added is one write. Codex's is split here, which
    # only adds states; Claude Code's happens in registers().
    kept = frozenset(d for d in world.declared if stays(d))
    return world._replace(
        declared=kept if world.trusts else world.declared,
        keeps=frozenset() if world.trusts else kept,
        files=world.files and not step.deletes_files,
        awaited=step.awaited,
        at="register",
        unseen=world.unseen and trusted is None,
    )


def registers(world: World) -> World:
    adds = world.wanted not in world.declared
    return world._replace(
        declared=(world.declared if world.trusts else world.keeps) | {world.wanted},
        keeps=frozenset(),
        awaited=None if adds else world.awaited,  # before it adds the guard
        at="trust" if world.trusts else "ask",
    )


def trusts(world: World) -> World:
    adds = world.wanted not in world.trusted
    return world._replace(
        trusted=world.trusted | world.declared,
        awaited=None if adds else world.awaited,  # before it trusts the guard
        at="ask",
    )


def asks(world: World, trusted: bool | None) -> World:
    ending = policy.ending(home(world), world.awaited, trusted)
    return world._replace(
        awaited=ending.awaited,
        at=f"list {ending.lists}" if ending.lists else "idle",
        unseen=world.unseen and trusted is None,
    )


def records(world: World) -> World:
    stage = world.at.removeprefix("record ")
    return world._replace(
        awaited=AwaitedProcesses(stage, str(world.wanted), world.seen),
        at="idle",
        seen=frozenset(),
    )


def sync_moves(world: World) -> World | None:
    step = world.at.partition(" ")[0]
    if step == "idle":
        return world._replace(at="decide") if world.installed else None
    if step == "decide":
        return decides(world, answer(world))
    if step == "register":
        return registers(world)
    if step == "trust":
        return trusts(world)
    if step == "ask":
        return asks(world, answer(world))
    if step == "list":
        at = world.at.replace("list", "record")
        return world._replace(seen=running(world), at=at)
    return records(world)


def syncs(world: World) -> World:
    """One whole sync, with nothing in between."""
    after = sync_moves(world)
    assert after is not None
    while after.at != "idle":
        moved = sync_moves(after)
        assert moved is not None
        after = moved
    return after


# ---- what goes wrong ----


def disturbances(world: World) -> Iterator[World]:
    cut = world._replace(budget=world.budget - 1)
    if world.at in {"decide", "ask"} and world.trusts:  # Codex gives no answer
        yield decides(cut, None) if world.at == "decide" else asks(cut, None)
    if world.at == "trust":  # the trust step fails
        yield cut._replace(at="ask")
    if world.at != "idle":  # the sync is cut
        yield cut._replace(at="idle", keeps=frozenset(), seen=frozenset())
    if world.trusts and world.guard_on and SCRIPTS in world.declared:
        yield cut._replace(guard_on=False, unseen=True)
    if world.trusts and SCRIPTS in world.declared and world.declared != {SCRIPTS}:
        only_scripts = frozenset({SCRIPTS})
        yield cut._replace(declared=only_scripts, trusted=only_scripts)
        yield cut._replace(trusted=only_scripts)
    if world.at != "idle":
        return
    if world.installed and SCRIPTS in world.declared:
        only_scripts = frozenset({SCRIPTS})
        yield cut._replace(declared=only_scripts, trusted=only_scripts, installed=False)
    if world.installed:  # a sync of an older checkout puts the scripts back
        back = world.declared | {SCRIPTS} if world.trusts else world.declared
        yield cut._replace(declared=back, files=True)
    if world.wanted == 1:  # a release with another declaration
        yield cut._replace(wanted=2)


def next_worlds(world: World) -> Iterator[World]:
    for index, process in enumerate(world.processes):
        yield starts(world, index) if process is None else ends(world, index)
    moved = sync_moves(world)
    if moved is not None:
        yield moved
    if not world.guard_on and not world.unseen:
        yield world._replace(guard_on=True)
    if not world.installed and world.at == "idle":
        yield world._replace(installed=True)
    if world.budget > 0:
        yield from disturbances(world)


def problem(world: World) -> str:
    """What a running process misses, whether it keeps the registration of its
    start or reads it again."""
    for process in world.processes:
        if process is None:
            continue
        for declared in (process.declared, world.declared):
            works = declared & process.trusted
            if not any(d != SCRIPTS or world.files for d in works):
                return "a process runs without a guard"
            if SCRIPTS in declared and not world.files:
                return "a process names a script that is gone"
    return ""


def both_running(world: World) -> World:
    return starts(starts(world, 0), 1)


@pytest.mark.parametrize(
    ("harness_trusts", "states"),
    [(True, 37731), (False, 1511)],
    ids=["codex", "claude"],
)
def test_no_order_of_events_leaves_a_process_without_its_guard(harness_trusts, states):
    # given: a home with only the scripts, and two processes that rely on them
    first = both_running(World(trusts=harness_trusts, budget=3))
    reached, waiting = {first}, [first]

    # when: everything happens, in every order
    while waiting:
        for after in next_worlds(waiting.pop()):
            if after not in reached:
                assert not problem(after), after
                reached.add(after)
                waiting.append(after)

    # then: that was the model's whole world, with the end of the retirement
    assert len(reached) == states
    assert any(w.declared == {w.wanted} and not w.files for w in reached)
