"""The processes a home waits for, read from each OS (agent_processes.py)."""

import os
import shutil
import subprocess
import sys
from datetime import UTC, datetime, timedelta
from pathlib import Path

import pytest

sys.path.insert(0, str(Path(__file__).resolve().parents[2] / "scripts"))

import agent_processes
from agent_hook_retirement_policy import Process
from agent_processes import Listed, ProcessesUncounted

VERSIONS = "/h/.local/share/claude/versions"


@pytest.fixture
def proc(tmp_path: Path) -> Path:
    """A /proc of a machine that booted as b00t."""
    boot = tmp_path / "sys/kernel/random/boot_id"
    boot.parent.mkdir(parents=True)
    boot.write_text("b00t\n", encoding="ascii")
    return tmp_path


def add(proc: Path, pid: int, stat: str, *, exe: str = "", argv: str = "") -> None:
    entry = proc / str(pid)
    entry.mkdir()
    (entry / "stat").write_text(stat, encoding="utf-8")
    (entry / "cmdline").write_text(argv, encoding="utf-8")
    if exe:
        (entry / "exe").symlink_to(exe)


def stat(pid: int, name: str, start: int, state: str = "S") -> str:
    """The fields of proc(5): the start is the 22nd."""
    return f"{pid} ({name}) {state} {'0 ' * 18}{start} 0 0\n"


def test_linux_marks_a_process_with_its_boot_and_its_start_tick(proc):
    # given: a name with the characters that end the field, and a program that
    # an update has replaced since
    exe = f"{VERSIONS}/2.1.322 (deleted)"
    add(proc, 41, stat(41, "2.1 (x) y", 777), exe=exe, argv="claude\0-p\0hi\0")

    # when
    (seen,) = agent_processes.read_proc(proc)

    # then
    assert seen.process == Process(41, "b00t:777")
    assert seen.programs[0] == "2.1 (x) y"
    assert Path(seen.programs[1]) == Path(VERSIONS, "2.1.322")
    assert seen.programs[2] == "claude"
    assert seen.command == "claude -p hi"


def test_linux_reads_what_it_may_and_leaves_out_what_has_ended(proc):
    # given: a zombie, a process that ended during the read, and one whose
    # program and arguments are hidden
    add(proc, 7, stat(7, "claude", 1, state="Z"))
    (proc / "8").mkdir()
    add(proc, 9, stat(9, "node", 3))

    # then
    assert agent_processes.read_proc(proc) == [
        Listed(Process(9, "b00t:3"), ("node",), None)
    ]


def test_linux_without_a_proc_counts_nothing(tmp_path):
    with pytest.raises(ProcessesUncounted):
        agent_processes.read_proc(tmp_path / "none")


def test_macos_joins_the_two_listings_by_pid():
    # given: a process that ended between them (12), and one that began (13)
    listings = {
        "pid=,lstart=,comm=": (
            "   11 Sat Dec 26 07:01:02 2026     /Applications/A B/claude\n"
            "   12 Sat Dec  5 07:01:03 2026     node\n"
        ),
        "pid=,args=": "   11 /Applications/A B/claude -p x\n   13 codex\n",
    }

    # when
    seen = agent_processes.read_ps(lambda columns: listings[columns])

    # then
    assert seen == [
        Listed(
            Process(11, "Sat Dec 26 07:01:02 2026"),
            ("/Applications/A B/claude",),
            "/Applications/A B/claude -p x",
        ),
        Listed(Process(12, "Sat Dec  5 07:01:03 2026"), ("node",), None),
    ]


def test_a_listing_in_another_form_is_not_taken_for_a_short_one():
    with pytest.raises(ProcessesUncounted):
        agent_processes.read_ps(lambda _: "PID STARTED COMM\n")


def test_running_keeps_the_processes_of_one_harness():
    claude, codex = Process(1, "a"), Process(2, "b")
    listing = [
        Listed(claude, ("claude",), "claude"),
        Listed(codex, ("node",), "node /x/bin/codex"),
        Listed(Process(3, "c"), ("node",), "node server.js"),
    ]

    assert agent_processes.running("claude", listing) == {claude}
    assert agent_processes.running("codex", listing) == {codex}


@pytest.mark.parametrize(
    "found_by", ["its name", "its folder" if sys.platform == "win32" else "ps"]
)
def test_a_real_process_keeps_its_mark_until_it_ends(tmp_path, monkeypatch, found_by):
    # given: a process of this test's own, under a name or in a folder nothing
    # else has, so that Windows is asked for no other
    name = f"claude-probe-{os.getpid()}"
    if sys.platform == "win32":
        folder = (name, "versions")
        program = tmp_path.joinpath(*folder, "2.1.322.exe")
        if found_by == "its name":
            program = tmp_path / f"{name}.exe"
        program.parent.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(Path(os.environ["SystemRoot"], "System32/cmd.exe"), program)
        argv, read = (
            [str(program), "/d", "/q"],
            lambda: agent_processes.read_windows((f"{name}.exe",), folder),
        )
    else:
        # ps names the program, sh, so found() reads the command line too
        program = Path("/bin/sh")
        argv, read = (
            [name, "-c", "read line"],
            agent_processes.read_ps
            if found_by == "ps"
            else agent_processes.list_processes,
        )

    def found() -> list[Listed]:
        return [
            seen
            for seen in read()
            if name in " ".join([*seen.programs, seen.command or ""])
        ]

    # when: it runs, seen by two syncs whose terminals differ, and when it has ended
    with subprocess.Popen(
        argv, executable=program, stdin=subprocess.PIPE, stdout=subprocess.DEVNULL
    ) as child:
        monkeypatch.setenv("LC_ALL", "C")
        monkeypatch.setenv("TZ", "UTC0")
        first = found()
        monkeypatch.setenv("LC_ALL", "ja_JP.UTF-8")
        monkeypatch.setenv("TZ", "JST-9")
        again = found()
        child.communicate()
    after = found()

    # then
    assert [seen.process.pid for seen in first] == [child.pid]
    assert first[0].process.started
    assert again == first
    assert after == []
    if found_by == "ps":
        began = datetime.strptime(first[0].process.started, "%a %b %d %H:%M:%S %Y")
        age = datetime.now(UTC) - began.replace(tzinfo=UTC)
        assert abs(age) < timedelta(minutes=1)
