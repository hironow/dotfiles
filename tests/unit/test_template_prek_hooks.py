"""Run the template hooks on staged files in a disposable Git repository.

Repo-lint checks their configuration. The Linux unit job requires hk;
these execution tests use POSIX shims.
"""

from __future__ import annotations

import os
import re
import shutil
import subprocess
import sys
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[2]
TEMPLATE = ROOT / "templates/agent-baseline"
CONFIG = TEMPLATE / "hk.pkl"
JUSTFILE = TEMPLATE / "justfile"
HOOK_IDS = [
    "trailing-whitespace",
    "end-of-file-fixer",
    "check-yaml",
    "check-toml",
    "check-json",
    "check-added-large-files",
    "check-merge-conflict",
    "detect-private-key",
    "ruff-format-check",
    "ruff-check",
]
MIN_HK = (2, 16, 0)


def _config() -> str:
    return CONFIG.read_text(encoding="utf-8")


# --- runtime ----------------------------------------------------------------


def _hk() -> str:
    if sys.platform == "win32":
        pytest.skip("the runtime tests use POSIX shell shims")
    found = shutil.which("hk")
    if found is None:
        if os.environ.get("DOTFILES_REQUIRE_HK") == "1":
            pytest.fail("hk is required here (DOTFILES_REQUIRE_HK=1) but not on PATH")
        pytest.skip("hk is not installed")
    out = subprocess.run(
        [found, "--version"],
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
        check=True,
    ).stdout
    match = re.search(r"(\d+)\.(\d+)\.(\d+)", out)
    assert match, out
    version = tuple(int(x) for x in match.groups())
    assert version >= MIN_HK, f"hk {out.strip()} is older than 2.16.0"
    return found


def _git(repo: Path, *args: str) -> str:
    return subprocess.run(
        ["git", *args],
        cwd=repo,
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
        check=True,
    ).stdout


class Repo:
    """A temp git repo holding the template's hk config, with a `uv` shim on
    PATH that runs dotfiles' pinned ruff with the arguments after `ruff`."""

    def __init__(self, tmp: Path, config: str | None = None) -> None:
        self.hk = _hk()
        uv = shutil.which("uv")
        if uv is None:
            pytest.skip("uv is not installed")
        self.root = tmp / "repo"
        self.root.mkdir()
        _git(self.root, "init", "-q")
        _git(self.root, "config", "user.email", "t@example.invalid")
        _git(self.root, "config", "user.name", "t")
        (self.root / "hk.pkl").write_text(
            config if config is not None else _config(), encoding="utf-8"
        )
        self.bin = tmp / "bin"
        self.bin.mkdir()
        shim = self.bin / "uv"
        shim.write_text(
            "#!/bin/sh\n"
            f'if [ "$2" = --no-project ]; then exec "{uv}" "$@"; fi\n'
            'while [ "$#" -gt 0 ] && [ "$1" != ruff ]; do shift; done\n'
            "shift\n"
            f'exec "{uv}" run --project "{ROOT}" --frozen --only-group lint ruff "$@"\n',
            encoding="utf-8",
        )
        shim.chmod(0o755)
        self.env = {**os.environ, "PATH": f"{self.bin}{os.pathsep}{os.environ['PATH']}"}

    def write(self, name: str, data: bytes) -> Path:
        path = self.root / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_bytes(data)
        return path

    def stage(self, *names: str) -> None:
        _git(self.root, "add", "-f", "--", *names)

    def run(self, *args: str) -> subprocess.CompletedProcess[str]:
        return subprocess.run(
            [self.hk, "run", "pre-commit", "--step", *args],
            cwd=self.root,
            capture_output=True,
            text=True,
            encoding="utf-8",
            errors="replace",
            env=self.env,
            timeout=300,
            check=False,
        )


def _fails(done: subprocess.CompletedProcess[str], hook: str) -> None:
    assert done.returncode != 0, done.stdout + done.stderr
    assert hook in done.stdout + done.stderr


@pytest.mark.parametrize(
    ("hook", "bad", "good"),
    [
        ("trailing-whitespace", b"x  \n", b"x\n"),
        ("end-of-file-fixer", b"x", b"x\n"),
    ],
)
def test_the_hygiene_hooks_report_and_never_write(
    tmp_path: Path, hook: str, bad: bytes, good: bytes
) -> None:
    repo = Repo(tmp_path)
    path = repo.write("a.txt", bad)
    repo.stage("a.txt")
    _fails(repo.run(hook), hook)
    assert path.read_bytes() == bad
    repo.write("a.txt", good)
    repo.stage("a.txt")
    assert repo.run(hook).returncode == 0


def test_ruff_format_reports_and_never_writes(tmp_path: Path) -> None:
    repo = Repo(tmp_path)
    path = repo.write("bad.py", b"x=1\n")
    repo.stage("bad.py")
    _fails(repo.run("ruff-format-check"), "ruff-format-check")
    assert path.read_bytes() == b"x=1\n"
    repo.write("bad.py", b"x = 1\n")
    repo.stage("bad.py")
    assert repo.run("ruff-format-check").returncode == 0


def test_ruff_check_never_fixes_even_when_the_config_says_fix(tmp_path: Path) -> None:
    repo = Repo(tmp_path)
    repo.write(
        "pyproject.toml",
        b'[tool.ruff]\nfix = true\n[tool.ruff.lint]\nselect = ["F401"]\n',
    )
    path = repo.write("m.py", b"import os\n")
    repo.stage("pyproject.toml", "m.py")
    _fails(repo.run("ruff-check"), "ruff-check")
    assert path.read_bytes() == b"import os\n"


def test_partial_staging_checks_what_will_be_committed(tmp_path: Path) -> None:
    repo = Repo(tmp_path)
    repo.write("pyproject.toml", b'[tool.ruff.lint]\nselect = ["F401"]\n')
    repo.write("m.py", b"import os\n")
    repo.stage("pyproject.toml", "m.py")
    path = repo.write("m.py", b"x = 1\n")  # the fix, not staged
    _fails(repo.run("ruff-check"), "ruff-check")
    assert path.read_bytes() == b"x = 1\n"  # the unstaged edit is still there
    repo.stage("m.py")
    repo.write("m.py", b"import os\n")  # staged good, unstaged bad
    assert repo.run("ruff-check").returncode == 0
    assert path.read_bytes() == b"import os\n"


@pytest.mark.parametrize("name", ["-m.py", "types.pyi", "script"])
def test_python_file_selection(tmp_path: Path, name: str) -> None:
    repo = Repo(tmp_path)
    path = repo.write(name, b"#!/usr/bin/env python3\nx=1\n")
    if name == "script":
        path.chmod(0o755)
    repo.stage(name)
    _fails(repo.run("ruff-format-check"), "ruff-format-check")


def test_no_hook_runs_at_pre_push(tmp_path: Path) -> None:
    repo = Repo(tmp_path)
    repo.write("a.txt", b"x  \n")
    repo.stage("a.txt")
    _, installed = _install_hooks(tmp_path, env=repo.env)
    assert installed.returncode == 0, installed.stdout + installed.stderr
    assert not (repo.root / ".git/hooks/pre-push").exists()
    done = subprocess.run(
        ["git", "hook", "run", "--ignore-missing", "pre-push"],
        cwd=repo.root,
        env=repo.env,
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
        check=False,
    )
    assert done.returncode == 0, done.stdout + done.stderr
    for hook in HOOK_IDS:
        assert hook not in done.stdout + done.stderr


def test_nested_hk_config_does_not_replace_root_checks(tmp_path: Path) -> None:
    repo = Repo(
        tmp_path,
        config='amends "hk:/Config.pkl"\nsteps { ["check-yaml"] { check = "yq -p=yaml . -- {{files}}" } }\n',
    )
    repo.write("templates/agent-baseline/hk.pkl", CONFIG.read_bytes())
    repo.write("templates/agent-baseline/broken.yaml", b"a: [\n")
    repo.stage("hk.pkl", "templates/agent-baseline/hk.pkl")
    listed = subprocess.run(
        [repo.hk, "run", "pre-commit", "--plan"],
        cwd=repo.root,
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
        env=repo.env,
        check=False,
    )
    assert listed.returncode == 0, listed.stdout + listed.stderr
    assert "ruff-format-check" not in listed.stdout + listed.stderr
    repo.stage("templates/agent-baseline/broken.yaml")
    _fails(repo.run("check-yaml"), "check-yaml")


@pytest.mark.parametrize(
    ("hook", "name", "bad", "good"),
    [
        ("check-json", "a.json", b"{} {}\n", b"{}\n"),
        ("check-json", "empty.json", b"", b"null\n"),
        ("check-yaml", "a.yaml", b"a: [\n", b"a: []\n"),
        ("check-toml", "a.toml", b"a = [\n", b"a = []\n"),
        ("check-added-large-files", "a.dat", b"\x00" * 512001, b"\x00" * 512000),
        (
            "detect-private-key",
            "a.txt",
            b"-----BEGIN " + b"PRIVATE KEY-----\n",
            b"public\n",
        ),
        ("check-merge-conflict", "a.txt", b"<<<<<<< HEAD\n", b"resolved\n"),
    ],
    ids=["two-json", "empty-json", "yaml", "toml", "large", "secret", "merge"],
)
def test_other_guards_check_without_editing(
    tmp_path: Path, hook: str, name: str, bad: bytes, good: bytes
) -> None:
    repo = Repo(tmp_path)
    path = repo.write(name, bad)
    repo.stage(name)
    _fails(repo.run(hook), hook)
    assert path.read_bytes() == bad
    repo.write(name, good)
    repo.stage(name)
    result = repo.run(hook)
    assert result.returncode == 0, result.stdout + result.stderr


# --- install-hooks ------------------------------------------------------------


def _install_hooks(
    tmp: Path, *, env: dict[str, str] | None = None
) -> tuple[Path, subprocess.CompletedProcess[str]]:
    """Run the template's recipe; use a fake hk for the collision cases."""
    if sys.platform == "win32":
        pytest.skip("the runtime tests use POSIX shell shims")
    just = shutil.which("just")
    if just is None:
        pytest.skip("just is not installed")
    repo = tmp / "repo"
    if env is None:
        bin_dir = tmp / "bin"
        bin_dir.mkdir(exist_ok=True)
        fake = bin_dir / "hk"
        fake.write_text(
            "#!/bin/sh\n"
            '[ "$1" = install ] || exit 2\n'
            'hooks="$(git rev-parse --git-common-dir)/hooks"\n'
            'mkdir -p "$hooks"\n'
            "printf '#!/bin/sh\\n# File generated by hk: test\\n' > \"$hooks/pre-commit\"\n"
            "echo installed\n",
            encoding="utf-8",
        )
        fake.chmod(0o755)
        env = {**os.environ, "PATH": f"{bin_dir}{os.pathsep}{os.environ['PATH']}"}
    done = subprocess.run(
        [
            just,
            "--justfile",
            str(JUSTFILE),
            "--working-directory",
            str(repo),
            "install-hooks",
        ],
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
        env=env,
        timeout=60,
        check=False,
    )
    return repo, done


def _new_repo(tmp: Path) -> Path:
    repo = tmp / "repo"
    repo.mkdir()
    _git(repo, "init", "-q")
    return repo


def _hooks_path(repo: Path) -> str:
    return subprocess.run(
        ["git", "config", "--show-scope", "--get-all", "core.hooksPath"],
        cwd=repo,
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
        check=False,
    ).stdout.strip()


def test_install_hooks_installs_when_nothing_is_in_the_way(tmp_path: Path) -> None:
    repo = Repo(tmp_path)
    _, installed = _install_hooks(tmp_path, env=repo.env)
    assert installed.returncode == 0, installed.stdout + installed.stderr

    def run_hook(data: bytes) -> subprocess.CompletedProcess[str]:
        fixture = repo.write("example.yaml", data)
        repo.stage("hk.pkl", fixture.name)
        done = subprocess.run(
            ["git", "hook", "run", "pre-commit"],
            cwd=repo.root,
            capture_output=True,
            text=True,
            encoding="utf-8",
            errors="replace",
            env=repo.env,
            timeout=60,
            check=False,
        )
        assert fixture.read_bytes() == data
        return done

    bad = run_hook(b"items: [unterminated\n")
    assert bad.returncode != 0 and "check-yaml" in (bad.stdout + bad.stderr).lower()
    good = run_hook(b"items: [value]\n")
    assert good.returncode == 0, good.stdout + good.stderr


def test_install_hooks_replaces_the_old_template_setting(tmp_path: Path) -> None:
    repo = _new_repo(tmp_path)
    _git(repo, "config", "--local", "core.hooksPath", ".githooks")
    _, done = _install_hooks(tmp_path)
    assert done.returncode == 0, done.stdout + done.stderr
    assert _hooks_path(repo) == ""


def test_install_hooks_migrates_an_old_prek_shim(tmp_path: Path) -> None:
    repo = _new_repo(tmp_path)
    (repo / ".git/hooks").mkdir(exist_ok=True)
    (repo / ".git/hooks/pre-commit").write_text(
        "#!/bin/sh\n# File generated by prek: old\n", encoding="utf-8"
    )
    _, done = _install_hooks(tmp_path)
    assert done.returncode == 0, done.stdout + done.stderr
    assert (repo / ".git/hooks/pre-commit.prek-backup").is_file()


def test_install_hooks_can_reinstall_a_legacy_hk_shim(tmp_path: Path) -> None:
    repo = Repo(tmp_path)
    subprocess.run(
        [repo.hk, "install", "--legacy"], cwd=repo.root, env=repo.env, check=True
    )
    _, installed = _install_hooks(tmp_path, env=repo.env)
    assert installed.returncode == 0, installed.stdout + installed.stderr
    assert (repo.root / ".git/hooks/pre-commit").is_file()


@pytest.mark.parametrize(
    "setup",
    [
        "tbd",
        "backup-exists",
        "other-local",
        "worktree",
        "foreign-hook",
        "foreign-hook-with-githooks",
        "legacy-file",
    ],
)
def test_install_hooks_stops_and_changes_nothing(tmp_path: Path, setup: str) -> None:
    repo = _new_repo(tmp_path)
    hooks = repo / ".git/hooks"
    hooks.mkdir(exist_ok=True)
    if setup == "tbd":
        (repo / ".tbd").mkdir()
        (repo / ".tbd/config.yaml").write_text("mode: queue\n", encoding="utf-8")
        _git(repo, "config", "--local", "core.hooksPath", ".githooks")
    elif setup == "backup-exists":
        (hooks / "pre-commit").write_text(
            "# File generated by prek: old", encoding="utf-8"
        )
        (hooks / "pre-commit.prek-backup").write_text("keep", encoding="utf-8")
    elif setup == "other-local":
        _git(repo, "config", "--local", "core.hooksPath", "custom-hooks")
    elif setup == "worktree":
        _git(repo, "config", "extensions.worktreeConfig", "true")
        _git(repo, "config", "--worktree", "core.hooksPath", "wt-hooks")
    elif setup == "foreign-hook":
        (hooks / "pre-commit").write_text("#!/bin/sh\njust check\n", encoding="utf-8")
    elif setup == "foreign-hook-with-githooks":
        _git(repo, "config", "--local", "core.hooksPath", ".githooks")
        (hooks / "pre-commit").write_text("#!/bin/sh\njust check\n", encoding="utf-8")
    else:
        (hooks / "pre-commit.legacy").write_text("#!/bin/sh\n", encoding="utf-8")
    before_path = _hooks_path(repo)
    before_files = {p.name: p.read_bytes() for p in hooks.iterdir() if p.is_file()}
    _, done = _install_hooks(tmp_path)
    assert done.returncode != 0
    assert "installed" not in done.stdout
    assert _hooks_path(repo) == before_path
    assert {
        p.name: p.read_bytes() for p in hooks.iterdir() if p.is_file()
    } == before_files
