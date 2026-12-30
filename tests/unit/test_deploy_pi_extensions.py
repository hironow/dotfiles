"""Agent installation and manual recovery on the Windows and Unix deploy paths."""

import os
import re
import shutil
import subprocess
from pathlib import Path

import pytest
from _bash_hook import bash_path, resolve_bash

ROOT = Path(__file__).resolve().parents[2]
# Every step runs through its own recipe, so its binary is built first.
RELEASE_RECIPES = (
    "pi-extensions-install",
    "codex-agy-plugins-install",
    "claude-plugins-install",
)
MCP_RECIPES = ("headroom-mcp-register", "agent-mcp-install")
AGENT_RECIPES = (*RELEASE_RECIPES, *MCP_RECIPES)
RECOVERY_RECIPES = (*AGENT_RECIPES, "doctor-build")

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


@needs_just
def test_the_agent_recipes_build_the_binary_before_they_run_it() -> None:
    for recipe in AGENT_RECIPES[1:]:
        done = _just("--dry-run", recipe, "--check")
        assert done.returncode == 0, f"{recipe}: {done.stderr}"
        printed = done.stderr + done.stdout
        build = printed.index("go build -trimpath -o ../../output/doctor/")
        assert build < printed.index("output/doctor/agent-plugins"), printed
        assert "--check" in printed, printed


def _isolated_deploy(
    tmp_path: Path,
    *,
    uname: str,
    mise: bool,
    pi: bool = False,
    python3: bool = False,
    release: bool = True,
    fail_recipe: str = "",
) -> tuple[str, list[list[str]], Path]:
    bash = resolve_bash()
    if shutil.which(bash) is None:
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

    # Git Bash supplies its own core utilities. Keep user tools off PATH.
    path = bash_path(bin_dir)
    if os.name == "nt":
        path += ":/usr/bin:/bin"
    else:
        for name in (
            "awk",
            "cat",
            "cmp",
            "cp",
            "cut",
            "dirname",
            "grep",
            "head",
            "ln",
            "mkdir",
            "mktemp",
            "mv",
            "rm",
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
            "  doctor-build) ;;\n"
            "  *) exit 1 ;;\n"
            "esac",
        )
        log_mise = f'{{ printf "%s\\t" "${{MISE_NODE_COREPACK:-unset}}"; {receipt}; }} >> "$CALLS"'
        stub(
            "mise",
            log_mise
            + '\nif [ -n "$FAIL_RECIPE" ] && [ "$8" = "$FAIL_RECIPE" ]; then exit 1; fi'
            + '\ncase "$8" in *-plugins-install|pi-extensions-install) echo "release=$DOTFILES_EGM_TAG $DOTFILES_EGM_COMMIT";; esac',
        )
    if pi:
        stub("pi", f'{{ {receipt}; }} >> "$CALLS"; exit 92')
    if python3:
        stub("python3", f'{{ {receipt}; }} >> "$CALLS"')

    log = tmp_path / "calls"
    log.touch()
    done = subprocess.run(
        [bash, "--noprofile", "--norc", "scripts/deploy.sh"],
        cwd=ROOT,
        env={
            "HOME": bash_path(home),
            "PATH": path,
            "CALLS": bash_path(log),
            "TMPDIR": bash_path(scratch),
            "DOTFILES_PS_PROFILE": bash_path(home / "profile.ps1"),
            "FAIL_RECIPE": fail_recipe,
        },
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
        check=False,
        timeout=20,
    )
    assert done.returncode == 0, (done.stdout, done.stderr)
    if uname.startswith("MINGW"):
        assert (home / "profile.ps1").is_file(), (done.stdout, done.stderr)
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
    assert output.count("release=v0.2.0 " + "a" * 40) == len(RELEASE_RECIPES)
    justfile = str(scripts.parent / "justfile")
    assert calls == [
        [corepack, "mise", "-C", "/", "install"],
        ["just", "--justfile", justfile, "agent-bump", "--resolve-egm"],
        *(
            [corepack, "mise", "-C", "/", "exec", "--"]
            + ["just", "--justfile", justfile, recipe]
            for recipe in AGENT_RECIPES
        ),
        ["just", "--justfile", justfile, "doctor-build"],
    ]


@needs_posix
def test_release_failure_keeps_plugins_and_runs_mcp(tmp_path: Path) -> None:
    output, calls, _scripts = _isolated_deploy(
        tmp_path, uname="Linux", mise=True, release=False
    )
    assert "EGM" in output
    ran = [call for call in calls if call[0] != "just"]
    assert tuple(call[-1] for call in ran[1:]) == MCP_RECIPES


@pytest.mark.skipif(shutil.which("bash") is None, reason="needs bash")
def test_each_step_runs_through_mise_and_a_failure_only_warns(tmp_path: Path) -> None:
    output, calls, _scripts = _isolated_deploy(
        tmp_path,
        uname="MINGW64_NT-10.0",
        mise=True,
        fail_recipe="claude-plugins-install",
    )
    steps = [(c[0], c[-1]) for c in calls if c[1:5] == ["mise", "-C", "/", "exec"]]
    assert steps == [("0", recipe) for recipe in AGENT_RECIPES]
    warning = "claude-plugins-install failed; run 'just claude-plugins-install'"
    assert f"WARN: {warning}" in output
    assert "==> Registering headroom's MCP server..." in output


@needs_posix
def test_without_mise_names_each_skipped_step(tmp_path: Path) -> None:
    stdout, calls, _scripts = _isolated_deploy(tmp_path, uname="Linux", mise=False)
    # Nothing is installed without mise: the Jev binary needs it to be built.
    assert calls == []
    assert sorted(re.findall(r"'just ([a-z-]+)'", stdout)) == sorted(RECOVERY_RECIPES)
