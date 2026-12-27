"""The disk-GC mechanism for both self-hosted runners must not silently
stop collecting within its authorized scope (ADR 0035/0067).
Build/mount-cache reclamation is deliberately omitted by ADR 0067; these tests
do not preserve the old cache-growth guarantee.

Why this exists
---------------
Every failure mode below is *silent* — the scripts still exit 0, they just stop
reclaiming, and the disk resumes its one-way growth until WSL can no longer
start:

- **MSYS path mangling.** Git Bash rewrites unix-looking arguments
  (`/usr/local/bin/runner-gc`, `/mnt/c/...`, a bare `/`) into Windows paths
  before `wsl.exe` sees them, so every Windows->WSL dispatch must disable the
  conversion.
- **Half a sweep.** The Windows entrypoints must drive the native runner *and*
  the WSL one; an `exec` into WSL would drop the Windows leg silently.
- **Mojibake logs.** `powershell.exe` (5.1) reads a BOM-less UTF-8 script as
  ANSI, so the Windows scripts must stay ASCII-only to remain readable in the
  Scheduled Task's log — the only trace an unattended run leaves.
- **Wrong owner.** The hourly timer runs as root. Rootful and rootless Podman
  have different inventories. A successful query in root's context does not
  prove that the runner owner's inventory was reached.
- **Stale directory timestamps.** Windows does not bump a directory's
  `LastWriteTime` when a nested file changes, so a workspace rebuilt minutes ago
  can still carry a two-month-old stamp. Ageing `_work/<repo>` on the directory
  mtime would therefore delete hot checkouts and spare cold ones — the marker
  file is what makes the 2 h budget mean anything there.

The Go tests of tools/disk-gc hold the sweep of the Linux side. These are
mostly static checks (part of `tests/unit/`): the scripts drive a live runner,
systemd and the Windows task scheduler, none of which is reproducible
host-side. The workspace sweep is the exception — it deletes multi-GB trees, so
it is additionally exercised end-to-end against a synthetic runner root
whenever `pwsh` is available.
"""

from __future__ import annotations

import os
import shutil
import stat
import subprocess
import sys
from pathlib import Path

import pytest
from _pwsh import resolve_pwsh

ROOT = Path(__file__).resolve().parents[2]
SCRIPTS = ROOT / "scripts"
INSTALL = SCRIPTS / "install_runner_gc.sh"
COMPACT = SCRIPTS / "wsl_compact.sh"
GC_WIN = SCRIPTS / "runner_gc_win.ps1"
BASH = shutil.which("bash") or "/bin/bash"
PWSH = resolve_pwsh(os.environ)
# How disk-gc starts runner_gc_win.ps1. Without -ExecutionPolicy Bypass,
# Windows PowerShell 5.1 refuses a script under its default policy.
GC_START = ("-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File")

# Every script that shells out to wsl.exe from a possible Git Bash host.

# Written by the GC into every workspace it sees a job finish in; the only
# reliable "last used" signal (see the module docstring).
MARKER = ".runner-gc-last-used"


@pytest.mark.skipif(
    sys.platform == "win32",
    reason=(
        "native Windows: bare `bash` resolves to System32 (WSL) bash, which "
        "cannot read the drive-lettered script path; runs on Linux/WSL/CI"
    ),
)
def test_scripts_parse() -> None:
    """`bash -n` every script so a syntax error cannot ship."""
    for script in (INSTALL, COMPACT):
        proc = subprocess.run(
            [BASH, "-n", str(script)],
            capture_output=True,
            text=True,
            encoding="utf-8",
            errors="replace",
            check=False,
        )
        assert proc.returncode == 0, f"{script.name}: {proc.stderr}"


# ---------------------------------------------------------------------------
# Installer — what it writes into each runner's `.env`
#
# The installer itself needs root and systemd, so these source it and call
# its functions. Sourcing stops before the root check.
# ---------------------------------------------------------------------------

bashonly = pytest.mark.skipif(
    sys.platform == "win32",
    reason="native Windows: bare `bash` resolves to System32 (WSL) bash",
)


def _installer(call: str, *args: str, env: dict[str, str] | None = None) -> str:
    proc = subprocess.run(
        [BASH, "-c", f'. "$0" && {call} "$@"', str(INSTALL), *args],
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
        env={**os.environ, **(env or {})},
        check=False,
    )
    assert proc.returncode == 0, proc.stderr
    return proc.stdout


@bashonly
def test_upsert_env_replaces_the_key_and_keeps_the_rest(tmp_path: Path) -> None:
    dotenv = tmp_path / ".env"
    dotenv.write_text(
        "LANG=C.UTF-8\nTMPDIR=/tmp\nACTIONS_RUNNER_HOOK_JOB_COMPLETED=/usr/local/bin/runner-gc.sh\n",
        encoding="utf-8",
    )
    for _ in range(2):
        _installer("_upsert_env", str(dotenv), "TMPDIR", "/var/tmp/actions-runner-ci")
    assert dotenv.read_text(encoding="utf-8").splitlines() == [
        "LANG=C.UTF-8",
        "ACTIONS_RUNNER_HOOK_JOB_COMPLETED=/usr/local/bin/runner-gc.sh",
        "TMPDIR=/var/tmp/actions-runner-ci",
    ]


@bashonly
def test_upsert_env_works_when_tmp_is_unusable(tmp_path: Path) -> None:
    """The incident that moved TMPDIR: `/tmp` was a full tmpfs."""
    dotenv = tmp_path / ".env"
    _installer(
        "_upsert_env",
        str(dotenv),
        "LANG",
        "C.UTF-8",
        env={"TMPDIR": str(tmp_path / "missing")},
    )
    assert dotenv.read_text(encoding="utf-8").splitlines() == ["LANG=C.UTF-8"]


@bashonly
def test_upsert_env_leaves_a_file_the_runner_can_read(tmp_path: Path) -> None:
    """`mktemp` makes its file 0600. A later installer step can still fail, and
    the runner, which is not root, must be able to read `.env` then."""
    dotenv = tmp_path / ".env"
    _installer("_upsert_env", str(dotenv), "LANG", "C.UTF-8")
    assert stat.S_IMODE(dotenv.stat().st_mode) == 0o644


@bashonly
@pytest.mark.parametrize("code", [0, 2])
def test_the_hook_sweeps_after_the_job_and_never_fails_it(
    tmp_path: Path, code: int
) -> None:
    program = tmp_path / "disk-gc"
    program.write_text(f'#!/bin/sh\necho "ran $*"\nexit {code}\n', encoding="utf-8")
    program.chmod(0o755)
    hook = tmp_path / "runner-gc.sh"
    hook.write_text(_installer("_hook_script", str(program)), encoding="utf-8")
    proc = subprocess.run(
        [BASH, "-e", str(hook)],
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
        check=False,
    )
    assert proc.returncode == 0, proc.stderr
    assert "ran runner --job-end\n" in proc.stdout
    assert ("failed with 2" in proc.stdout) == (code == 2)


@bashonly
def test_the_hook_goes_on_without_its_program(tmp_path: Path) -> None:
    hook = tmp_path / "runner-gc.sh"
    hook.write_text(
        _installer("_hook_script", str(tmp_path / "missing")), encoding="utf-8"
    )
    proc = subprocess.run([BASH, "-e", str(hook)], capture_output=True, check=False)
    assert proc.returncode == 0
    assert b"failed with 127" in proc.stdout


@bashonly
@pytest.mark.parametrize(
    ("owner", "asked"), [("ci", ["enable-linger ci"]), ("root", [])]
)
def test_the_user_of_a_runner_lingers(
    tmp_path: Path, owner: str, asked: list[str]
) -> None:
    """After a restart of the distro nobody logs in, so without linger there is
    no /run/user/<uid>, and the rootless Podman of the sweep fails."""
    calls = tmp_path / "calls"
    calls.touch()
    for name, body in {
        "stat": f"echo {owner}",
        "loginctl": f"echo \"$*\" >>'{calls}'",
    }.items():
        stub = tmp_path / name
        stub.write_text(f"#!/bin/sh\n{body}\n", encoding="utf-8")
        stub.chmod(0o755)
    said = _installer(
        "_linger",
        "/home/ci/actions-runner",
        env={"PATH": f"{tmp_path}{os.pathsep}{os.environ['PATH']}"},
    )
    assert calls.read_text(encoding="utf-8").splitlines() == asked
    assert (f"linger: {owner}" in said) == bool(asked)


@bashonly
def test_a_user_who_cannot_linger_is_reported(tmp_path: Path) -> None:
    """The installer goes on with the rest, and ends with an error."""
    for name, body in {"stat": "echo ci", "loginctl": "exit 1"}.items():
        stub = tmp_path / name
        stub.write_text(f"#!/bin/sh\n{body}\n", encoding="utf-8")
        stub.chmod(0o755)
    said = _installer(
        "! _linger 2>&1",
        "/home/ci/actions-runner",
        env={"PATH": f"{tmp_path}{os.pathsep}{os.environ['PATH']}"},
    )
    assert "linger: cannot turn it on for ci" in said


def _checkout_with_both_builds(tmp_path: Path) -> Path:
    """A checkout that Windows and a distro share: each made its own build."""
    installer = tmp_path / "scripts" / INSTALL.name
    built = tmp_path / "output" / "disk-gc"
    for folder in (installer.parent, built):
        folder.mkdir(parents=True)
    shutil.copy(INSTALL, installer)
    for name in ("disk-gc", "disk-gc-linux"):
        (built / name).write_text(name, encoding="utf-8")
    return installer


def _build_to_install(installer: Path, env: dict[str, str]) -> str:
    proc = subprocess.run(
        [BASH, "-c", '. "$0" && cat "$_src"', str(installer)],
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
        env={**os.environ, **env},
        check=False,
    )
    assert proc.returncode == 0, proc.stderr
    return proc.stdout


@bashonly
def test_a_distro_installs_its_own_build(tmp_path: Path) -> None:
    """The build that Windows left there may be an old one."""
    assert _build_to_install(_checkout_with_both_builds(tmp_path), {}) == "disk-gc"


def _install_from_git_bash(
    installer: Path, does: dict[str, str]
) -> subprocess.CompletedProcess[str]:
    """Runs the installer as Git Bash on Windows would, with every program it
    calls replaced by a stub; `does` overrides what a stub does."""
    stubs = installer.parent.parent / "bin"
    stubs.mkdir()
    for name, body in {
        "uname": "echo MINGW64_NT-10.0",
        "cygpath": 'echo "$2"',
        "powershell.exe": "exit 0",
        "wsl.exe": "exit 0",
        **does,
    }.items():
        stub = stubs / name
        stub.write_text(f"#!/bin/sh\n{body}\n", encoding="utf-8")
        stub.chmod(0o755)
    return subprocess.run(
        [BASH, str(installer)],
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
        env={**os.environ, "PATH": f"{stubs}{os.pathsep}{os.environ['PATH']}"},
        check=False,
    )


@bashonly
def test_windows_installs_the_build_that_it_made_for_the_distro(tmp_path: Path) -> None:
    installer = _checkout_with_both_builds(tmp_path)
    proc = _install_from_git_bash(
        installer,
        # `wsl.exe -d <distro> -u root -e env NAME=value... bash <installer>`
        {"wsl.exe": f"shift 6; printf '%s\\n' \"$@\" >'{tmp_path}/env'"},
    )
    assert proc.returncode == 0, proc.stderr
    lines = (tmp_path / "env").read_text(encoding="utf-8").splitlines()
    passed = dict(line.split("=", 1) for line in lines[: lines.index("bash")])
    assert _build_to_install(installer, passed) == "disk-gc-linux"


@bashonly
def test_windows_powershell_does_not_inherit_the_module_path_of_pwsh(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    """pwsh 7 lists its own modules first in PSModulePath. Windows PowerShell
    5.1 that inherits it loads pwsh's Microsoft.PowerShell.Utility and finds
    no Get-FileHash."""
    monkeypatch.setenv(
        "PSModulePath",
        r"C:\Program Files\PowerShell\7\Modules;"
        r"C:\WINDOWS\system32\WindowsPowerShell\v1.0\Modules",
    )
    installer = _checkout_with_both_builds(tmp_path)
    (installer.parent / "install_runner_gc_win.ps1").touch()
    proc = _install_from_git_bash(
        installer,
        {
            "powershell.exe": f"printf '%s' \"${{PSModulePath-unset}}\" >'{tmp_path}/modules'"
        },
    )
    assert proc.returncode == 0, proc.stderr
    assert (tmp_path / "modules").read_text(encoding="utf-8") == "unset"


@bashonly
def test_a_program_is_replaced_in_one_step(tmp_path: Path) -> None:
    """The timer or a job may be running the old one."""
    new, installed = tmp_path / "new", tmp_path / "disk-gc"
    new.write_text("new\n", encoding="utf-8")
    installed.write_text("old\n", encoding="utf-8")
    with installed.open(encoding="utf-8") as running:
        _installer("_put", "0755", str(new), str(installed))
        assert running.read() == "old\n"
    assert installed.read_text(encoding="utf-8") == "new\n"
    assert stat.S_IMODE(installed.stat().st_mode) == 0o755
    assert sorted(p.name for p in tmp_path.iterdir()) == ["disk-gc", "new"]


def test_job_tmpdir_is_private_on_disk_and_emptied_only_at_boot(tmp_path: Path) -> None:
    # A branch, not a skipif mark: ty reads `sys.platform` per OS, and the
    # installer's Linux leg uses GNU `stat -c`, which macOS lacks.
    if sys.platform != "linux":
        pytest.skip("the installer's Linux leg uses GNU `stat -c`")
    import grp
    import pwd

    runner = tmp_path / "actions-runner-x"
    runner.mkdir()
    user = pwd.getpwuid(os.getuid()).pw_name
    group = grp.getgrgid(os.getgid()).gr_name
    assert (
        _installer("_runner_tmpdir", str(runner)) == f"/var/tmp/actions-runner-{user}"
    )
    assert (
        _installer("_runner_tmpfiles_line", str(runner))
        == f"D /var/tmp/actions-runner-{user} 0700 {user} {group} -\n"
    )


def test_job_tmpdir_follows_a_linked_runner_dir(tmp_path: Path) -> None:
    """A runner dir can be a link that root made, to a dir the runner user
    owns. The job's TMPDIR must belong to the target's owner, not the link's."""
    if sys.platform != "linux":
        pytest.skip("the installer's Linux leg uses GNU `stat -c`")
    import grp
    import pwd

    # `/` is root's, so the target's owner differs from the link's (the
    # test's user) unless the tests run as root.
    target = Path("/")
    link = tmp_path / "actions-runner"
    link.symlink_to(target, target_is_directory=True)
    user = pwd.getpwuid(target.stat().st_uid).pw_name
    group = grp.getgrgid(target.stat().st_gid).gr_name
    assert _installer("_runner_tmpdir", str(link)) == f"/var/tmp/actions-runner-{user}"
    assert (
        _installer("_runner_tmpfiles_line", str(link))
        == f"D /var/tmp/actions-runner-{user} 0700 {user} {group} -\n"
    )


# ---------------------------------------------------------------------------
# The launcher of Windows — what the runner's hook and the hourly task start
#
# The sweep itself is tools/disk-gc (Go), with its own tests. This file stays
# at the old path because installed machines point at it: a machine that only
# pulls must keep collecting, and a hook that fails fails the job.
# ---------------------------------------------------------------------------


def _launcher(
    tmp_path: Path, *args: str, program: str | None = None, timeout: float | None = None
):
    """Run the launcher from a checkout of its own, with a fake sweep."""
    assert PWSH is not None, "pwsh-only helper"
    scripts = tmp_path / "scripts"
    scripts.mkdir()
    shutil.copy(GC_WIN, scripts / GC_WIN.name)
    if program is not None:
        built = tmp_path / "output" / "disk-gc"
        built.mkdir(parents=True)
        # Named .exe because that is what the launcher starts; on this side it
        # is a script, which pwsh runs through its shebang.
        fake = built / "disk-gc.exe"
        fake.write_text(program, encoding="utf-8")
        fake.chmod(0o755)
    return subprocess.run(
        [PWSH, *GC_START, str(scripts / GC_WIN.name), *args],
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
        check=False,
        timeout=timeout,
    )


@pytest.mark.skipif(
    PWSH is None or sys.platform == "win32",
    reason="needs pwsh, and a fake program that this side starts by its shebang",
)
def test_the_launcher_sweeps_as_the_end_of_a_job_and_hands_over_the_settings(
    tmp_path: Path,
) -> None:
    proc = _launcher(
        tmp_path,
        "-Retention",
        "3h",
        "-KeepTagPrefix",
        "mine/",
        program='#!/bin/sh\necho "ran $*"\necho "retention $RUNNER_GC_RETENTION"\n'
        'echo "prefix $RUNNER_GC_KEEP_TAG_PREFIX"\n',
    )
    assert proc.returncode == 0, proc.stderr
    assert "ran runner --job-end" in proc.stdout
    assert "retention 3h" in proc.stdout
    assert "prefix mine/" in proc.stdout


@pytest.mark.skipif(
    PWSH is None or sys.platform == "win32",
    reason="needs pwsh, and a fake program that this side starts by its shebang",
)
def test_the_launcher_never_fails_the_job(tmp_path: Path) -> None:
    proc = _launcher(tmp_path, program="#!/bin/sh\nexit 2\n")
    assert proc.returncode == 0, proc.stderr
    assert "ended with 2" in proc.stdout


@pytest.mark.skipif(
    PWSH is None or sys.platform == "win32",
    reason="needs pwsh, and a fake program that this side starts by its shebang",
)
def test_an_older_build_cannot_start_the_launcher_again(tmp_path: Path) -> None:
    """A build of before this script starts the script itself: it must stop.

    The stand-in counts its starts and gives up after five of its own, so a
    red run cannot grow either.
    """
    counted = tmp_path / "starts"
    again = " ".join(f'"{part}"' for part in (PWSH, *GC_START))
    proc = _launcher(
        tmp_path,
        program="#!/bin/sh\n"
        f'echo start >> "{counted}"\n'
        f'if [ "$(wc -l < "{counted}")" -ge 5 ]; then exit 0; fi\n'
        f'exec {again} "{tmp_path / "scripts" / GC_WIN.name}"\n',
        timeout=120,
    )
    assert proc.returncode == 0, proc.stderr
    assert counted.read_text(encoding="utf-8").count("start") == 1, proc.stdout
    assert "older than this script" in proc.stdout


@pytest.mark.skipif(PWSH is None, reason="needs pwsh to run the launcher")
def test_a_call_leaves_nothing_behind_in_the_session_that_made_it(
    tmp_path: Path,
) -> None:
    """A person may start the script twice from one PowerShell window.

    What the first call handed over must not reach the second one: a leftover
    mark stops it with a wrong reason, and a leftover -Force would sweep beside
    a job.
    """
    assert PWSH is not None
    scripts = tmp_path / "scripts"
    scripts.mkdir()
    launcher = scripts / GC_WIN.name
    shutil.copy(GC_WIN, launcher)
    built = tmp_path / "output" / "disk-gc"
    built.mkdir(parents=True)
    # Any program that fails on these arguments will do: the launcher says so
    # each time it really started one.
    failing = built / "disk-gc.exe"
    if sys.platform == "win32":
        system = Path(os.environ["SYSTEMROOT"]) / "System32"
        shutil.copy(system / "where.exe", failing)
    else:
        failing.write_text("#!/bin/sh\nexit 2\n", encoding="utf-8")
        failing.chmod(0o755)
    first = f"& '{launcher}' -Retention 3h -Force -DryRun -KeepTagPrefix mine/"
    left = "Get-ChildItem Env:RUNNER_GC_* | ForEach-Object { 'left ' + $_.Name + '=' + $_.Value }"
    proc = subprocess.run(
        [
            PWSH,
            *GC_START[:-1],
            "-Command",
            f"{first}; & '{launcher}'; {left}",
        ],
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
        check=False,
        env={
            **{k: v for k, v in os.environ.items() if not k.startswith("RUNNER_GC_")},
            "RUNNER_GC_KEEP_TAG_PREFIX": "own/",
        },
        timeout=120,
    )
    assert proc.stdout.count("the sweep ended with") == 2, proc.stdout + proc.stderr
    assert "older than this script" not in proc.stdout
    kept = [line for line in proc.stdout.splitlines() if line.startswith("left ")]
    assert kept == ["left RUNNER_GC_KEEP_TAG_PREFIX=own/"]


@pytest.mark.skipif(PWSH is None, reason="needs pwsh to run the launcher")
def test_the_launcher_goes_on_without_a_build(tmp_path: Path) -> None:
    """A machine that pulled this repository has no build until it is made."""
    proc = _launcher(tmp_path, "-Retention", "2h")
    assert proc.returncode == 0, proc.stderr
    assert "is not built" in proc.stdout
