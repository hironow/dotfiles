"""A run's side of the retirement of the hook scripts: it finds out what the
gate has to know beyond a home's registration, and keeps the home's list.

decide() comes before a home is planned, begin() right before its registration
is written, and end() last, once Codex trusts its hooks. All three run while
the switch lock is held, and also where nothing else changes: a home that waits
looks just like that (docs/plan/agent-hooks-script-retirement.md).
"""

import json
from collections.abc import Callable, Iterable, Sequence
from dataclasses import dataclass
from pathlib import Path

import agent_hook_retirement_list as retirement_list
from agent_hook_retirement_facts import Offer, Registered, observed
from agent_hook_retirement_policy import (
    AwaitedProcesses,
    Decision,
    Home,
    Process,
    ending,
    gate,
    needs_answers,
    waits_for,
)
from agent_hook_wiring import Roots
from agent_processes import Listed, ProcessesUncounted, running


@dataclass(frozen=True)
class Answer:
    """Whether every guard would run in a Codex that starts now."""

    guard: str  # the hash of the guards it is about
    runs: bool


def write_answer(path: Path, answer: Answer) -> None:
    value = {"guard": answer.guard, "runs": answer.runs}
    path.write_text(json.dumps(value), encoding="utf-8")


def read_answer(path: Path) -> Answer | None:
    """No answer when there is none to read, so the home stays in its step."""
    try:
        value = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, ValueError):
        return None
    match value:
        case {"guard": str() as guard, "runs": bool() as runs}:
            return Answer(guard, runs)
    return None


@dataclass(frozen=True)
class _Decided:
    harness: str
    offer: Offer
    home: Home
    decision: Decision


class ScriptRetirement:
    """One run's decisions, by home."""

    def __init__(
        self,
        roots: Roots,
        read_home: Callable[[str], Registered],
        list_processes: Callable[[], Sequence[Listed]],
        ask_codex: Callable[[], Answer | None],
    ) -> None:
        self._roots, self._read_home = roots, read_home
        self._list_processes, self._ask_codex = list_processes, ask_codex
        self._listing: Sequence[Listed] | None = None
        self._decided: dict[str, _Decided] = {}

    def _running(self, harness: str) -> frozenset[Process] | None:
        """One listing serves every home: a home's list is older than the run."""
        if self._listing is None:
            try:
                self._listing = self._list_processes()
            except ProcessesUncounted as exc:
                print(f"agent-hook: processes not counted: {exc}")
                return None
        return running(harness, self._listing)

    def decide(
        self,
        key: str,
        harness: str,
        marked: bool,
        offer: Offer,
        registered: Registered,
    ) -> Decision:
        guard = retirement_list.guard_hash(offer.guards)
        home = observed(harness, marked, offer, guard, registered)
        awaited = retirement_list.read(self._roots.retirement(key))
        trusted, now = None, None
        if needs_answers(home, awaited):
            # Codex answers through a process of its own, which ends before
            # the processes are listed.
            trusted = _about(self._ask_codex(), guard) if home.trusts else None
            now = self._running(harness)
        decision = gate(home, awaited, trusted, now)
        self._decided[key] = _Decided(harness, offer, home, decision)
        return decision

    def places_scripts(self, key: str) -> bool:
        """Do the script files belong in the home after this run? Not for a
        home that could not be read: it stops, and stays as it is."""
        seen = self._decided.get(key)
        return seen is not None and (
            seen.decision.scripts
            or (seen.home.files and not seen.decision.deletes_files)
        )

    def deletes_scripts(self, key: str) -> bool:
        seen = self._decided.get(key)
        return seen is not None and seen.decision.deletes_files

    def begin(self, key: str) -> None:
        """Before the registration is written: a list that is used up, or for
        guards that did not run, must not outlive a run that is cut."""
        seen = self._decided.get(key)
        if seen is not None and seen.decision.awaited is None:
            retirement_list.write(self._roots.retirement(key), None)

    def end(
        self, keys: Iterable[str], answer: Answer | None
    ) -> tuple[list[str], list[str]]:
        """Read these homes again, and list the processes their next step waits
        for. What a home waits for comes back in one line, and so does what has
        to fail the run."""
        self._listing = None  # those that run now, after the guards began to
        waits, problems = [], []
        for key in keys:
            wait, problem = self._end(key, answer)
            if wait:
                waits.append(f"agent-hook: {key} scripts-held: {wait}")
            if problem:
                problems.append(f"agent-hook: {key} stopped: {problem}")
        return waits, problems

    def _end(self, key: str, answer: Answer | None) -> tuple[str, str]:
        seen, registered = self._decided[key], self._read_home(key)
        guard = seen.home.guard
        home = observed(seen.harness, seen.home.marked, seen.offer, guard, registered)
        path = self._roots.retirement(key)
        before = retirement_list.read(path)
        last = ending(home, before, _about(answer, guard))
        if not last.lists:
            if last.awaited is None or last.awaited != before:
                retirement_list.write(path, last.awaited)
            kept = seen.decision.held if last.awaited is not None else ""
            return last.held or kept, last.problem
        now = self._running(seen.harness)
        retirement_list.write(
            path, None if now is None else AwaitedProcesses(last.lists, guard, now)
        )
        waits = waits_for(now or frozenset(), now)
        return waits or "no process holds them; the next sync goes on", ""


def _about(answer: Answer | None, guard: str) -> bool | None:
    """An answer about other guards is none."""
    return answer.runs if answer is not None and answer.guard == guard else None
