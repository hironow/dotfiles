"""The hook session of native Windows: homesync wires the homes, and sync talks
to it.

homesync (tools/agent-hooks/cmd/homesync) is one child process for one run. It
takes the switch lock before its first answer and drops it when its input
closes, so nobody changes a home between its plan and what sync does with it.
Each request and each answer is one line of JSON (session.go).

The first line already says which homes lose their scripts, before there is a
lock. So a run decides that twice, the second time under the lock, and starts
again when homesync was told something else (agent_hook_retirement).
"""

from __future__ import annotations

import json
import queue
import subprocess
from collections.abc import Callable, Generator, Mapping, Sequence
from contextlib import AbstractContextManager, contextmanager, suppress
from dataclasses import dataclass, replace
from functools import partial
from pathlib import Path
from tempfile import TemporaryDirectory
from threading import Thread
from typing import IO, Protocol

import agent_hook_release as release_tools
from agent_hook_retirement import ScriptRetirement
from agent_hook_retirement_facts import Offer, Registered, offered
from agent_hook_retirement_policy import CODEX, Decision
from agent_hook_sync import SyncStopped, rendered_registration
from agent_hook_wiring import Roots

# The first answer comes after the switch lock (30 s at most), a build of the
# release, a second build that checks it, and a probe of Codex's shell.
FIRST_ANSWER_TIMEOUT = 2 * release_tools.CHECK_TIMEOUT + 60
# One home: its files, two runs of the release's own test at most.
APPLY_TIMEOUT = 120
# How long homesync may take to end once its input is closed.
END_TIMEOUT = 10
# How often a run may tell homesync which homes lose their scripts. The second
# time it knows what the first run found: a home restored, or no release.
ATTEMPTS = 2

# homesync's plans (homeplan.go) that leave agent-hook out of a home for want
# of a release, and those that give the home this release.
UNREADY = frozenset({"keep", "scripts"})
REGISTERS = frozenset({"register", "install", "link", "nothing"})


@dataclass(frozen=True)
class Home:
    """What homesync has to know of a home; the rest it reads itself."""

    key: str
    directory: Path
    harness: str
    scripts: dict | None  # F's hooks value; None: no scripts fragment
    third_party: tuple[str, ...]  # hook files that are not dotfiles' own
    registered: Callable[[], Registered]  # what it has now

    @property
    def registration(self) -> str:
        return "hooks.json" if self.harness == CODEX else "settings.json"

    def request(self, decision: Decision | None) -> dict:
        """The home's part of the first line. A decision changes only what
        Codex registers: Claude Code needs no trust, so agent-hook takes the
        scripts' place there at once. No decision: the scripts guard the home."""
        scripts, older_guards, everything = self.scripts, False, True
        if self.harness == CODEX:
            older_guards = decision is None or decision.older_guards
            everything = decision is not None and decision.everything
            drops = decision is not None and not decision.scripts
            scripts = {} if drops and scripts is not None else scripts
        return {
            "key": self.key,
            "directory": str(self.directory),
            "harness": self.harness,
            "scripts": scripts,
            "third_party": list(self.third_party),
            "older_guards": older_guards,
            "everything": everything,
        }


@dataclass(frozen=True)
class Planned:
    registration: str
    action: str
    reason: str


@dataclass(frozen=True)
class Applied:
    status: str
    message: str


class Conversation(Protocol):
    def ask(self, request: dict, limit: float) -> dict:
        """The answer to one line, or SyncStopped when none comes in time."""
        ...


class Programs(Protocol):
    """The programs of tools/agent-hooks that a run needs before homesync has
    published a release."""

    def offers(
        self, homes: Sequence[Home], roots: Roots, env: Mapping[str, str]
    ) -> Mapping[str, Offer]:
        """What this checkout's agent-hook registers in each home."""
        ...

    def start(self, env: Mapping[str, str]) -> AbstractContextManager[Conversation]: ...


@dataclass(frozen=True)
class Machine:
    """What a run needs besides its homes."""

    roots: Roots
    env: Mapping[str, str]
    retirement: Callable[[], ScriptRetirement]  # one for each time it decides
    programs: Programs


@dataclass(frozen=True)
class Seen:
    """A home as a decision saw it, or why it could not be read."""

    registered: Registered | None
    decision: Decision | None
    problem: str = ""


class Session:
    """One run, while homesync holds the switch lock."""

    # homesync changes only the hooks of a registration. The env block and the
    # shared settings stay with sync.
    writes_shared_settings = False

    def __init__(
        self,
        homesync: Conversation,
        homes: Sequence[Home],
        told: dict,
        retirement: ScriptRetirement,
        seen: Mapping[str, Seen],
    ) -> None:
        self._homesync, self._seen = homesync, seen
        self._homes = {home.key: home for home in homes}
        self.retirement = retirement
        self.release_reason: str = told["release"]
        problems = {key: home.problem for key, home in seen.items() if home.problem}
        self.plans = {
            home["key"]: Planned(
                self._homes[home["key"]].registration,
                "stop" if home["key"] in problems else home["action"],
                problems.get(home["key"], home["reason"]),
            )
            for home in told["homes"]
        }
        # A home that stops writes nothing, but it has to fail the run.
        self.changed: bool = told["changed"] or any(
            plan.action == "stop" for plan in self.plans.values()
        )

    def apply_home(self, key: str) -> Applied:
        problem = self._changed_since(key)
        if problem:
            return Applied("stopped", f"agent-hook: {key} stopped: {problem}")
        if self.plans[key].action != "stop":
            self.retirement.begin(key)
        try:
            told = self._homesync.ask({"apply": key}, APPLY_TIMEOUT)
        except SyncStopped as exc:
            # The next run recovers a switch that was cut (its journal).
            return Applied(
                "stopped", f"agent-hook: {key} stopped: {exc}; run sync again"
            )
        return Applied(told["status"], told["message"])

    def _changed_since(self, key: str) -> str:
        """Why the decision on this home no longer holds; "" when it does."""
        seen, home = self._seen.get(key), self._homes[key]
        if seen is None or seen.registered is None:
            return "" if seen is None else seen.problem
        now = _see(home, lambda _: None)
        if now.registered is None:
            return now.problem
        # Sync itself may have put script files there since.
        if now.registered.groups == seen.registered.groups and (
            now.registered.scripts == seen.registered.scripts
        ):
            return ""
        return f"{home.registration} changed while sync ran; run sync again"


@contextmanager
def talk(
    argv: Sequence[str], *, cwd: Path, env: Mapping[str, str]
) -> Generator[Conversation]:
    """A conversation with a child process, which ends when its input closes.
    What it writes to stderr reaches the person as it is."""
    child = subprocess.Popen(
        argv, cwd=cwd, env=env, stdin=subprocess.PIPE, stdout=subprocess.PIPE
    )
    assert child.stdin is not None and child.stdout is not None
    try:
        yield _Lines(child, child.stdin, child.stdout)
    finally:
        with suppress(OSError):
            child.stdin.close()
        try:
            child.wait(timeout=END_TIMEOUT)
        except subprocess.TimeoutExpired:
            child.kill()
            child.wait()


class _Lines:
    """JSON lines over a child's pipes. Once it broke, it stays broken: a late
    answer must never be read as the answer to a later question."""

    def __init__(
        self, child: subprocess.Popen[bytes], stdin: IO[bytes], stdout: IO[bytes]
    ) -> None:
        self._child, self._stdin = child, stdin
        self._answers: queue.Queue[bytes | None] = queue.Queue()
        self._broken = ""
        # A thread, so that a wait for an answer can end.
        Thread(target=self._read, args=(stdout,), daemon=True).start()

    def _read(self, stdout: IO[bytes]) -> None:
        with stdout, suppress(OSError):
            for line in stdout:
                self._answers.put(line)
        self._answers.put(None)

    def ask(self, request: dict, limit: float) -> dict:
        if not self._broken:
            answer = self._exchange(request, limit)
            if isinstance(answer, dict):
                return answer
            self._broken = answer
            self._child.kill()
        raise SyncStopped(f"homesync {self._broken}")

    def _exchange(self, request: dict, limit: float) -> dict | str:
        """The answer, or why there is none."""
        with suppress(OSError):  # it ended, and the pipe's end says so below
            self._stdin.write(json.dumps(request).encode("utf-8") + b"\n")
            self._stdin.flush()
        try:
            line = self._answers.get(timeout=limit)
        except queue.Empty:
            return f"gave no answer within {limit:g} s"
        if line is None:
            with suppress(subprocess.TimeoutExpired):
                code = self._child.wait(timeout=END_TIMEOUT)
                return f"ended with exit {code} before it answered"
            return "closed its output before it answered"
        try:
            answer = json.loads(line)
        except ValueError:
            answer = None
        return answer if isinstance(answer, dict) else "answered no JSON object"


@contextmanager
def _built(name: str, env: Mapping[str, str]) -> Generator[tuple[str, dict[str, str]]]:
    """A program of this checkout, and the environment that it was built in."""
    selected, found = release_tools.go_environment(env)
    if not found.ok:
        raise SyncStopped(f"{name}: {found.reason}")
    # A virus scanner may hold the program for a moment after it ended.
    with TemporaryDirectory(prefix=f"{name}-", ignore_cleanup_errors=True) as folder:
        program, built = release_tools.build_program(name, Path(folder), selected)
        if not built.ok:
            raise SyncStopped(f"{name}: build: {built.reason}")
        yield program, selected


class GoPrograms:
    """Built from this checkout, for one run each."""

    def offers(
        self, homes: Sequence[Home], roots: Roots, env: Mapping[str, str]
    ) -> dict[str, Offer]:
        try:
            with _built("agent-hook", env) as (program, selected):
                return {
                    home.key: _offer(program, home, roots.link(home.key), selected)
                    for home in homes
                }
        except SyncStopped as exc:  # homesync says so too, home by home
            return {home.key: offered(None, str(exc)) for home in homes}

    @contextmanager
    def start(self, env: Mapping[str, str]) -> Generator[Conversation]:
        with (
            _built("homesync", env) as (program, selected),
            talk(
                [program, "hooks", "session"], cwd=release_tools.MODULE, env=selected
            ) as conversation,
        ):
            yield conversation


GO_PROGRAMS = GoPrograms()


def _offer(program: str, home: Home, link: Path, env: Mapping[str, str]) -> Offer:
    rendered = release_tools.run(
        release_tools.render_command(program, str(link), home.harness, "Windows"),
        cwd=release_tools.MODULE,
        env=env,
        timeout=release_tools.PROGRAM_TIMEOUT,
    )
    try:
        return offered(rendered_registration(rendered)["hooks"], "")
    except ValueError as exc:
        return offered(None, f"render: {exc}")


@contextmanager
def _asked(
    operation: str,
    machine: Machine,
    homes: Sequence[dict],
    registrations: Sequence[Path] = (),
    delete: bool = False,
) -> Generator[tuple[Conversation, dict]]:
    """homesync, and its answer to the first line."""
    with machine.programs.start(machine.env) as homesync:
        told = homesync.ask(
            {
                "operation": operation,
                "homes": homes,
                "registrations": [str(path) for path in registrations],
                "delete": delete,
            },
            FIRST_ANSWER_TIMEOUT,
        )
        for message in told["messages"]:
            print(message)
        if told["stopped"]:
            raise SyncStopped(told["stopped"])
        yield homesync, told


def _see(home: Home, decide: Callable[[Registered], Decision | None]) -> Seen:
    try:
        registered = home.registered()
    except (OSError, ValueError) as exc:
        return Seen(None, None, f"cannot read the home's state: {exc}")
    return Seen(registered, decide(registered))


def _decide(
    operation: str,
    homes: Sequence[Home],
    offers: Mapping[str, Offer],
    roots: Roots,
    retirement: ScriptRetirement,
) -> dict[str, Seen]:
    """An install wires a marked home as if it had no mark."""

    def decide(home: Home, registered: Registered) -> Decision:
        marked = operation != "install" and roots.mark(home.key).exists()
        offer = offers[home.key]
        return retirement.decide(home.key, home.harness, marked, offer, registered)

    return {home.key: _see(home, partial(decide, home)) for home in homes}


def _requests(homes: Sequence[Home], seen: Mapping[str, Seen]) -> list[dict]:
    return [home.request(seen[home.key].decision) for home in homes]


def _learnt(offers: Mapping[str, Offer], planned: Sequence[dict]) -> dict[str, Offer]:
    """Only homesync builds the release and tries Codex's shell, so its plan
    says whether agent-hook can be registered."""
    learnt = dict(offers)
    for home in planned:
        key, offer = home["key"], offers[home["key"]]
        if home["action"] in UNREADY:
            learnt[key] = replace(offer, unready=home["reason"] or "no release")
        elif home["action"] in REGISTERS and offer.unready:
            # Which guards it registers is unknown, so nothing can rely on them.
            raise SyncStopped(f"{key}: {offer.unready}")
    return learnt


@contextmanager
def open_session(
    operation: str, homes: Sequence[Home], machine: Machine
) -> Generator[Session]:
    """A run that wires these homes, or tells how it would (preview)."""
    if operation == "uninstall":  # each home goes back to its scripts
        requests = [home.request(None) for home in homes]
        with _asked(operation, machine, requests) as (homesync, told):
            yield Session(homesync, homes, told, machine.retirement(), {})
        return
    offers = machine.programs.offers(homes, machine.roots, machine.env)
    for _ in range(ATTEMPTS):
        seen = _decide(operation, homes, offers, machine.roots, machine.retirement())
        requests = _requests(homes, seen)
        with _asked(operation, machine, requests) as (homesync, told):
            offers = _learnt(offers, told["homes"])
            retirement = machine.retirement()  # it reads the lists again too
            seen = _decide(operation, homes, offers, machine.roots, retirement)
            if _requests(homes, seen) == requests:
                yield Session(homesync, homes, told, retirement, seen)
                return
    raise SyncStopped("a home changed while sync ran; run sync again")


def collect_releases(
    machine: Machine, registrations: Sequence[Path], *, delete: bool
) -> None:
    """gc: it is over with the first answer."""
    with _asked("gc", machine, [], registrations, delete):
        pass
