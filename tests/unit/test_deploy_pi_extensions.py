"""Agent installation and manual recovery on the Windows and Unix deploy paths."""

import os
import re
import shutil
import subprocess
from pathlib import Path

import pytest
from _bash_hook import bash_path, resolve_bash

ROOT = Path(__file__).resolve().parents[2]
DEPLOY = (ROOT / "scripts/deploy.sh").read_text(encoding="utf-8")
STEPS_BLOCK = DEPLOY[
    DEPLOY.index("AGENT_STEPS='") : DEPLOY.index('case "$(uname -s)" in')
]
# The first step is the Jev launcher, which runs through its own recipe so the
# binary is built first; the rest are scripts deploy runs directly.
AGENT_SCRIPTS = (
    "jev",
    "codex_agy_plugins.py",
    "claude_plugins.py",
    "headroom_mcp.py",
    "agent_mcp.py",
)
RECOVERY_RECIPES = (
    "pi-extensions-install",
    "codex-agy-plugins-install",
    "claude-plugins-install",
    "headroom-mcp-register",
    "agent-mcp-install",
    "doctor-build",
)

needs_posix = pytest.mark.skipif(
    os.name != "posix", reason="uses an isolated POSIX PATH"
)


JUST = shutil.which("just")
needs_just = pytest.mark.skipif(JUST is None, reason="needs just")


def _just(*args: str) -> subprocess.CompletedProcess[str]:
    return subprocess.run(
        [str(JUST), "--justfile", str(ROOT / "justfile"), *args],
        cwd=ROOT,
        capture_output=True,
        encoding="utf-8",
        errors="replace",
        check=False,
    )


@needs_just
def test_every_recovery_recipe_a_failed_step_names_can_be_run() -> None:
    # just itself resolves the name, so this asks the task runner, not the file.
    for recipe in RECOVERY_RECIPES:
        done = _just("--show", recipe)
        assert done.returncode == 0, f"{recipe}: {done.stderr}"


@needs_just
def test_the_jev_recipes_build_the_binary_before_they_run_it() -> None:
    # `just agent-bump egm` rewrites the EGM pin in Go and then runs these two.
    # Without the build first they would install the binary from before the
    # bump and report success, which is the one failure nobody would notice.
    for recipe in ("pi-extensions-install", "jev"):
        done = _just("--dry-run", recipe)
        assert done.returncode == 0, f"{recipe}: {done.stderr}"
        printed = done.stderr + done.stdout
        build = printed.index("go build -trimpath -o ../../output/jev/")
        assert build < printed.index("output/jev/jev"), printed


def _isolated_deploy(
    tmp_path: Path,
    *,
    uname: str,
    mise: bool,
    pi: bool = False,
    python3: bool = False,
    release: bool = True,
) -> tuple[str, list[list[str]], Path]:
    bash = shutil.which("bash")
    if bash is None:
        pytest.skip("needs bash")
    home = tmp_path / "home with spaces"
    bin_dir = tmp_path / "bin"
    scratch = tmp_path / "tmp"
    bin_dir.mkdir()
    scratch.mkdir()
    (home / ".local/share/fzf-tab").mkdir(parents=True)
    for rel in ("starship.toml", "config/mise/config.toml", "dump/gitignore-global"):
        target = home / "dotfiles" / rel
        target.parent.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(ROOT / rel, target)

    # No ambient PATH, credentials, tools, or startup files. Link only the
    # filesystem tools the script needs into the otherwise private bin.
    for name in (
        "awk",
        "cat",
        "cp",
        "cut",
        "dirname",
        "grep",
        "head",
        "ln",
        "mkdir",
        "touch",
    ):
        executable = shutil.which(name, path=os.defpath)
        assert executable is not None, f"missing core utility: {name}"
        (bin_dir / name).symlink_to(executable)

    def stub(name: str, body: str) -> None:
        exe = bin_dir / name
        exe.write_text("#!/bin/sh\n" + body + "\n", encoding="utf-8", newline="\n")
        exe.chmod(0o755)

    receipt = 'printf "%s" "${0##*/}"; printf "\\t%s" "$@"; printf "\\n"'
    stub("uname", f'printf "%s\\n" "{uname}"')
    stub("git", f'{{ {receipt}; }} >> "$CALLS"; exit 91')
    stub("sheldon", 'test "$#" -eq 1 && [ "$1" = lock ]')
    if mise:
        stub(
            "just",
            f'{{ {receipt}; }} >> "$CALLS"\n'
            'case "$3" in\n'
            "  agent-bump) "
            + ('echo "v0.2.0 ' + "a" * 40 + '" ;;' if release else "exit 1 ;;")
            + "\n"
            "  pi-extensions-install|doctor-build) ;;\n"
            "  *) exit 1 ;;\n"
            "esac",
        )
        log_mise = f'{{ printf "%s\\t" "${{MISE_NODE_COREPACK:-unset}}"; {receipt}; }} >> "$CALLS"'
        stub(
            "mise",
            log_mise
            + '\ncase "$6" in *plugins.py|*extensions.py) echo "release=$DOTFILES_EGM_TAG $DOTFILES_EGM_COMMIT";; esac',
        )
    if pi:
        stub("pi", f'{{ {receipt}; }} >> "$CALLS"; exit 92')
    if python3:
        stub("python3", f'{{ {receipt}; }} >> "$CALLS"')

    log = tmp_path / "calls"
    log.touch()
    done = subprocess.run(
        [bash, "--noprofile", "--norc", str(ROOT / "scripts/deploy.sh")],
        cwd=home,
        env={
            "HOME": str(home),
            "PATH": str(bin_dir),
            "CALLS": str(log),
            "TMPDIR": str(scratch),
            "DOTFILES_PS_PROFILE": str(home / "profile.ps1"),
        },
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
        check=False,
        timeout=20,
    )
    assert done.returncode == 0, (done.stdout, done.stderr)
    calls = [line.split("\t") for line in log.read_text(encoding="utf-8").splitlines()]
    return done.stdout, calls, home / "dotfiles/scripts"


@needs_posix
@pytest.mark.parametrize(
    ("uname", "corepack"),
    [("MINGW64_NT-10.0", "0"), ("Linux", "unset")],
    ids=["windows", "unix"],
)
def test_deploy_runs_the_agent_steps_after_mise_installs(
    tmp_path: Path, uname: str, corepack: str
) -> None:
    output, calls, scripts = _isolated_deploy(tmp_path, uname=uname, mise=True)
    assert output.count("release=v0.2.0 " + "a" * 40) == 2
    justfile = str(scripts.parent / "justfile")
    assert calls == [
        [corepack, "mise", "-C", "/", "install"],
        ["just", "--justfile", justfile, "agent-bump", "--resolve-egm"],
        ["just", "--justfile", justfile, "pi-extensions-install"],
        *(
            [corepack, "mise", "-C", "/", "exec", "--", "python", str(scripts / script)]
            for script in AGENT_SCRIPTS[1:]
        ),
        ["just", "--justfile", justfile, "doctor-build"],
    ]


@needs_posix
def test_release_failure_keeps_plugins_and_runs_mcp(tmp_path: Path) -> None:
    output, calls, scripts = _isolated_deploy(
        tmp_path, uname="Linux", mise=True, release=False
    )
    assert "EGM" in output
    ran = [call for call in calls if call[0] != "just"]
    assert [call[-1] for call in ran[1:]] == [
        str(scripts / script) for script in AGENT_SCRIPTS[3:]
    ]


@pytest.mark.skipif(shutil.which("bash") is None, reason="needs bash")
def test_each_step_runs_through_mise_and_a_failure_only_warns(tmp_path: Path) -> None:
    bin_dir = tmp_path / "bin"
    bin_dir.mkdir()
    log = tmp_path / "calls"
    mise = bin_dir / "mise"
    mise.write_text(
        "#!/bin/sh\n"
        f'printf "%s %s\\n" "${{MISE_NODE_COREPACK:-}}" "$6" >> "{log.as_posix()}"\n'
        'case "$6" in *claude_plugins.py) exit 1 ;; esac\n',
        encoding="utf-8",
        newline="\n",
    )
    mise.chmod(0o755)
    script = (
        f'PATH="{bash_path(bin_dir)}:$PATH"\n'
        + 'just() { echo "v0.2.0 '
        + "a" * 40
        + '"; }\n'
        + STEPS_BLOCK
        + "(export MISE_NODE_COREPACK=0 && run_agent_steps)\n"
    )
    done = subprocess.run(
        [resolve_bash(), "-c", script],
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
        check=False,
    )
    assert done.returncode == 0, done.stderr
    calls = log.read_text(encoding="utf-8").splitlines()
    assert [call.split()[0] for call in calls] == ["0", "0", "0", "0"]
    assert tuple(call.rsplit("/", 1)[-1] for call in calls) == AGENT_SCRIPTS[1:]
    assert "WARN: claude_plugins.py failed; run 'just claude-plugins-install'" in (
        done.stdout
    )
    assert "==> Registering headroom's MCP server..." in done.stdout


@needs_posix
def test_without_mise_names_each_skipped_step(tmp_path: Path) -> None:
    stdout, calls, _scripts = _isolated_deploy(tmp_path, uname="Linux", mise=False)
    # Nothing is installed without mise: the Jev binary needs it to be built.
    assert calls == []
    assert sorted(re.findall(r"'just ([a-z-]+)'", stdout)) == sorted(RECOVERY_RECIPES)
