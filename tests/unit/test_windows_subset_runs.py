"""Run the Windows paths of deploy, clean and dump instead of reading them.

ADR 0018/0022/0024/0031/0033: on native Windows, `just deploy` places only the
cross-platform subset (starship, git ignore, the mise config) and wires
PowerShell's $PROFILE with managed blocks; `just clean` removes exactly that.
ADR 0019/0030: `just dump` records scoop's apps, normalized, per host, and
never installs. scripts/deploy.sh, scripts/clean.sh and the justfile's dump
recipe dispatch on `uname -s`, so a fake `uname` on PATH takes their Windows
branch on Linux and macOS. Each test runs the real script in a temporary HOME
with fake tools, and checks what it did (ADR-0093). A fake `git` that fails
keeps a break that falls through to the Unix path off the network.

Native Windows skips: the fake `uname` and the POSIX PATH do not apply there.
"""

from __future__ import annotations

import json
import os
import shutil
import subprocess
import sys
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[2]

pytestmark = pytest.mark.skipif(
    sys.platform == "win32",
    reason="runs the Windows branch on POSIX through a fake uname",
)

# The three patterns of the scripts' Windows branch (MINGW*|MSYS*|CYGWIN*).
WINDOWS_UNAMES = ["MINGW64_NT-10.0-26100", "MSYS_NT-10.0-26100", "CYGWIN_NT-10.0-26100"]

BEGIN = {
    "mise": "# >>> dotfiles managed block: mise activate >>>",
    "starship": "# >>> dotfiles managed block: starship init >>>",
    "corepack": "# >>> dotfiles managed block: mise node corepack >>>",
    "jev": "# >>> dotfiles managed block: Jev launchers >>>",
}
END = "# <<< end dotfiles managed block <<<"
GIT_BLOCK = "# >>> dotfiles managed block: git aliases include >>>"
ALIASES_INCLUDE = "path = ~/dotfiles/config/git/aliases.gitconfig"
OPERATOR_LINE = "Set-Alias ll Get-ChildItem"
GIT_OVERRIDE = "[commit]\n\tgpgsign = false\n"

# What deploy copies, from where (relative to ~/dotfiles).
SUBSET = {
    ".config/starship.toml": "starship.toml",
    ".config/git/ignore": "dump/gitignore-global",
    ".config/mise/config.toml": "config/mise/config.toml",
}
UNIX_ONLY = (
    ".zshrc",
    ".zprofile",
    ".tmux.conf",
    ".config/sheldon",
    ".config/ghostty",
    ".local/share/fzf-tab",
)


def _bash() -> str:
    bash = shutil.which("bash")
    if bash is None:
        pytest.skip("needs bash")
    return bash


def _stub(bin_dir: Path, name: str, body: str) -> None:
    stub = bin_dir / name
    stub.unlink(missing_ok=True)  # never write through a link to the real tool
    stub.write_text("#!/bin/sh\n" + body, encoding="utf-8", newline="\n")
    stub.chmod(0o755)


def _fake_bin(tmp_path: Path, uname: str, log: Path) -> Path:
    """uname, a git that logs and fails, and a mise that does nothing. The
    fakes come first on PATH, so a real git or mise in /usr/bin never runs and
    nothing reaches the network."""
    bin_dir = tmp_path / "bin"
    bin_dir.mkdir()
    _stub(bin_dir, "uname", f'printf "%s\\n" "{uname}"\n')
    _stub(bin_dir, "git", f'echo "git $*" >> "{log}"\nexit 1\n')
    _stub(bin_dir, "mise", "exit 0\n")
    return bin_dir


class Host:
    """A temporary HOME holding copies of what the Windows branch reads."""

    def __init__(self, tmp_path: Path, uname: str) -> None:
        self.home = tmp_path / "home"
        self.log = tmp_path / "calls"
        self.log.touch()
        dotfiles = self.home / "dotfiles"
        for rel in (*SUBSET.values(), "config/git/aliases.gitconfig"):
            (dotfiles / rel).parent.mkdir(parents=True, exist_ok=True)
            shutil.copy(ROOT / rel, dotfiles / rel)
        self.legacy_profile = (
            self.home / "Documents/PowerShell/Microsoft.PowerShell_profile.ps1"
        )
        self.profile = self.home / "OneDrive/ドキュメント/PowerShell/profile.ps1"
        self.gitconfig = self.home / ".gitconfig"
        self.bin = _fake_bin(tmp_path, uname, self.log)
        # The profile library's mktemp writes here, not to the system /tmp.
        tmp = tmp_path / "tmp"
        tmp.mkdir()
        self.env = {
            "PATH": f"{self.bin}:/usr/bin:/bin",
            "HOME": str(self.home),
            "DOTFILES_PS_PROFILE": str(self.profile),
            "TMPDIR": str(tmp),
        }

    def run(self, script: str, **env: str) -> subprocess.CompletedProcess[str]:
        return subprocess.run(
            [_bash(), str(ROOT / "scripts" / script)],
            cwd=self.home,
            env={**self.env, **env},
            capture_output=True,
            text=True,
            encoding="utf-8",
            errors="replace",
            check=False,
        )

    def seed(self, rel: str, text: str) -> Path:
        path = self.home / rel
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(text, encoding="utf-8", newline="\n")
        return path

    def calls(self) -> str:
        return self.log.read_text(encoding="utf-8")


def _present(path: Path) -> bool:
    """True for a file, a directory, or a symlink, even a broken one."""
    return path.exists() or path.is_symlink()


def _ok(done: subprocess.CompletedProcess[str]) -> None:
    assert done.returncode == 0, done.stdout[-3000:] + done.stderr[-3000:]


def _mise_block() -> str:
    """The mise block, as the library prints it."""
    return subprocess.run(
        [_bash(), "-c", f'. "{ROOT}/scripts/ps_profile_lib.sh"; ps_profile_mise_block'],
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
        check=True,
    ).stdout


def _block(text: str, begin: str) -> str:
    start = text.index(begin)
    return text[start : text.index(END, start) + len(END)]


@pytest.fixture(params=WINDOWS_UNAMES)
def windows(request: pytest.FixtureRequest, tmp_path: Path) -> Host:
    return Host(tmp_path, request.param)


@pytest.fixture
def mingw(tmp_path: Path) -> Host:
    return Host(tmp_path, WINDOWS_UNAMES[0])


# ---------- deploy -----------------------------------------------------


def test_windows_deploy_places_only_the_cross_platform_subset(windows: Host) -> None:
    _ok(windows.run("deploy.sh"))
    for target, source in SUBSET.items():
        assert (windows.home / target).read_bytes() == (
            windows.home / "dotfiles" / source
        ).read_bytes(), target
    # The Unix path never ran: the branch ends before it.
    for unix_only in UNIX_ONLY:
        assert not _present(windows.home / unix_only), unix_only
    assert windows.calls() == ""


def test_windows_deploy_takes_the_shared_gitignore(mingw: Host) -> None:
    # ADR 0030: gitignore-global is shared, never a host's copy.
    mingw.seed("dotfiles/dump/testhost/gitignore-global", "host-only\n")
    _ok(mingw.run("deploy.sh", DOTFILES_HOST="testhost"))
    assert (mingw.home / ".config/git/ignore").read_bytes() == (
        ROOT / "dump/gitignore-global"
    ).read_bytes()


def test_windows_deploy_writes_the_profile_blocks(mingw: Host) -> None:
    mingw.seed(str(mingw.profile.relative_to(mingw.home)), OPERATOR_LINE + "\n")
    _ok(mingw.run("deploy.sh"))
    text = mingw.profile.read_text(encoding="utf-8")
    assert text.count(OPERATOR_LINE) == 1
    for begin in BEGIN.values():
        assert text.count(begin) == 1, begin
    # mise first: starship is mise-managed, so its guard needs mise on PATH.
    assert text.index(BEGIN["mise"]) < text.index(BEGIN["starship"])
    assert _mise_block().strip() in text
    starship = _block(text, BEGIN["starship"])
    assert "if (Get-Command starship -ErrorAction SilentlyContinue) {" in starship
    assert "Invoke-Expression (&starship init powershell)" in starship
    assert '$env:MISE_NODE_COREPACK = "0"' in _block(text, BEGIN["corepack"])


def test_a_second_windows_deploy_adds_no_block(mingw: Host) -> None:
    mingw.seed(str(mingw.profile.relative_to(mingw.home)), OPERATOR_LINE + "\n")
    _ok(mingw.run("deploy.sh"))
    _ok(mingw.run("deploy.sh"))
    text = mingw.profile.read_text(encoding="utf-8")
    assert text.count(OPERATOR_LINE) == 1
    for begin in BEGIN.values():
        assert text.count(begin) == 1, begin
    assert text.count(END) == len(BEGIN)


def test_a_current_profile_is_not_written_again(mingw: Host) -> None:
    # Defender's controlled folder access refuses every write into Documents,
    # a new modification time included.
    mingw.seed(str(mingw.profile.relative_to(mingw.home)), OPERATOR_LINE + "\n")
    _ok(mingw.run("deploy.sh"))
    old = 1_000_000_000
    os.utime(mingw.profile, (old, old))
    deployed = mingw.profile.read_bytes()
    _ok(mingw.run("deploy.sh"))
    assert mingw.profile.read_bytes() == deployed
    assert mingw.profile.stat().st_mtime == old


def test_a_refused_profile_write_warns_and_the_deploy_goes_on(mingw: Host) -> None:
    profile = mingw.seed(
        str(mingw.profile.relative_to(mingw.home)), OPERATOR_LINE + "\n"
    )
    profile.chmod(0o444)
    if os.access(profile, os.W_OK):
        pytest.skip("this user writes a read-only file (root)")
    _stub(mingw.bin, "mise", f'echo "mise $*" >> "{mingw.log}"\n')
    _stub(mingw.bin, "just", f'echo "just $*" >> "{mingw.log}"\n')
    done = mingw.run("deploy.sh")
    _ok(done)
    assert profile.read_text(encoding="utf-8") == OPERATOR_LINE + "\n"
    assert "controlled folder access" in done.stdout
    calls = mingw.calls()
    assert "mise -C / install\n" in calls
    assert "headroom-mcp-register" in calls
    assert "doctor-build" in calls
    assert mingw.gitconfig.read_text(encoding="utf-8").count(GIT_BLOCK) == 1


def test_the_corepack_block_reaches_a_profile_with_the_older_blocks(
    mingw: Host,
) -> None:
    # A host deployed before the corepack block carries the other two; deploy
    # skips a block whose marker is present, so corepack needs its own marker.
    starship = (
        f"\n{BEGIN['starship']}\n"
        "if (Get-Command starship -ErrorAction SilentlyContinue) {\n"
        "    Invoke-Expression (&starship init powershell)\n"
        f"}}\n{END}\n"
    )
    mingw.seed(
        str(mingw.profile.relative_to(mingw.home)),
        OPERATOR_LINE + "\n\n" + _mise_block() + starship,
    )
    _ok(mingw.run("deploy.sh"))
    text = mingw.profile.read_text(encoding="utf-8")
    for begin in BEGIN.values():
        assert text.count(begin) == 1, begin
    assert '$env:MISE_NODE_COREPACK = "0"' in _block(text, BEGIN["corepack"])


STARSHIP_BLOCK = (
    f"{BEGIN['starship']}\n"
    "if (Get-Command starship -ErrorAction SilentlyContinue) {\n"
    "    Invoke-Expression (&starship init powershell)\n"
    f"}}\n{END}\n"
)
OLD_MISE_BLOCK = (
    f"{BEGIN['mise']}\n"
    "# Managed by `just deploy` (see ADR 0024). Edits inside this block are overwritten on next deploy.\n"
    "if (Get-Command mise -ErrorAction SilentlyContinue) {\n"
    "    Invoke-Expression (&mise activate pwsh | Out-String)\n"
    f"}}\n{END}\n"
)


# ADR-0093 D4: deploy migrates the user's $PROFILE in place, so its guards
# are held by runs.


def test_a_starship_block_before_mise_is_moved_after_it(mingw: Host) -> None:
    # Profiles deployed with the old order carry starship first, where it
    # skips: starship is mise-managed.
    mingw.seed(
        str(mingw.profile.relative_to(mingw.home)),
        OPERATOR_LINE + "\n\n" + STARSHIP_BLOCK + "\n" + _mise_block(),
    )
    _ok(mingw.run("deploy.sh"))
    text = mingw.profile.read_text(encoding="utf-8")
    assert text.count(OPERATOR_LINE) == 1
    for begin in BEGIN.values():
        assert text.count(begin) == 1, begin
    assert text.index(BEGIN["mise"]) < text.index(BEGIN["starship"])


def test_an_unclosed_mise_block_is_left_as_it_is(mingw: Host) -> None:
    # Rewriting a block with no end marker could take the user's lines with it.
    seeded = OPERATOR_LINE + "\n\n" + BEGIN["mise"] + "\nmy own line\nanother line\n"
    mingw.seed(str(mingw.profile.relative_to(mingw.home)), seeded)
    done = mingw.run("deploy.sh")
    _ok(done)
    text = mingw.profile.read_text(encoding="utf-8")
    assert text.startswith(seeded), text
    assert text.count(BEGIN["mise"]) == 1
    assert "no end marker" in done.stdout


@pytest.mark.parametrize(
    "broken",
    [
        BEGIN["starship"] + "\n" + OPERATOR_LINE + "\n" + OLD_MISE_BLOCK,
        BEGIN["jev"] + "\nold\n" + END + "\n" + BEGIN["jev"] + "\n" + OPERATOR_LINE,
        BEGIN["starship"] + "\n#\n" + END + "\n" + OLD_MISE_BLOCK,
    ],
)
def test_deploy_does_not_edit_a_damaged_profile(mingw: Host, broken: str) -> None:
    profile = mingw.seed(str(mingw.profile.relative_to(mingw.home)), broken)
    before = profile.read_bytes()

    done = mingw.run("deploy.sh")

    assert profile.read_bytes() == before
    assert "WARNING" in done.stdout and str(profile) in done.stdout
    assert GIT_BLOCK in mingw.gitconfig.read_text(encoding="utf-8")


def test_deploy_preserves_blank_lines_and_survives_a_failed_write(mingw: Host) -> None:
    own = (OPERATOR_LINE + "\r\n\r\n").encode()
    profile = mingw.seed(str(mingw.profile.relative_to(mingw.home)), "")
    before = STARSHIP_BLOCK.encode() + own + OLD_MISE_BLOCK.encode()
    profile.write_bytes(before)
    _stub(mingw.bin, "mv", "exit 1\n")

    done = mingw.run("deploy.sh")

    assert "WARNING" in done.stdout
    assert profile.read_bytes() == before
    assert list(profile.parent.iterdir()) == [profile]
    (mingw.bin / "mv").unlink()
    _ok(mingw.run("deploy.sh"))
    assert profile.read_bytes().startswith(own)


def test_marker_names_in_comments_do_not_count_as_blocks(mingw: Host) -> None:
    note = "# See dotfiles managed block: "
    text = "".join(
        note + name + "\n"
        for name in ("mise activate", "starship init", "mise node corepack")
    )
    mingw.seed(str(mingw.profile.relative_to(mingw.home)), text)
    mingw.seed(
        str(mingw.legacy_profile.relative_to(mingw.home)), note + "starship init\n"
    )

    facts = mingw.run("ps_profile_facts.sh")

    _ok(facts)
    for key in ("block-activate", "block-init", "block-corepack", "legacy-blocks"):
        assert key + "=no" in facts.stdout.splitlines()


@pytest.mark.parametrize("legacy", [True, False])
def test_profile_facts_identify_the_line_to_repair(mingw: Host, legacy: bool) -> None:
    profile = mingw.legacy_profile if legacy else mingw.profile
    text = END if legacy else BEGIN["mise"] + "\n#\n" + END
    mingw.seed(str(profile.relative_to(mingw.home)), text)

    facts = mingw.run("ps_profile_facts.sh")

    _ok(facts)
    assert f"marker-error={profile}:{1 if legacy else 2}:" in facts.stdout
    if not legacy:
        assert "repair this line" in facts.stdout
        assert "no end marker" not in facts.stdout


@pytest.mark.parametrize("legacy", [True, False])
def test_profile_facts_report_an_inaccessible_parent(mingw: Host, legacy: bool) -> None:
    profile = mingw.legacy_profile if legacy else mingw.profile
    mingw.seed(str(profile.parent.relative_to(mingw.home)), "not a directory")

    facts = mingw.run("ps_profile_facts.sh")

    _ok(facts)
    assert f"marker-error=cannot read {profile}" in facts.stdout


def test_deploy_ignores_quoted_marker_examples(mingw: Host) -> None:
    examples = "".join(f"# Example: {marker}\n" for marker in (*BEGIN.values(), END))
    mingw.seed(str(mingw.profile.relative_to(mingw.home)), examples)

    _ok(mingw.run("deploy.sh"))
    facts = mingw.run("ps_profile_facts.sh")

    _ok(facts)
    assert mingw.profile.read_text(encoding="utf-8").startswith(examples)
    for key in ("block-activate", "block-init", "block-corepack"):
        assert key + "=yes" in facts.stdout.splitlines()
    assert "jev-block=current" in facts.stdout


def test_clean_leaves_quoted_markers_but_removes_real_blocks(mingw: Host) -> None:
    example = f"# Example: {BEGIN['starship']}\n"
    mingw.seed(str(mingw.profile.relative_to(mingw.home)), example)
    _ok(mingw.run("deploy.sh"))

    _ok(mingw.run("clean.sh"))

    assert mingw.profile.read_text(encoding="utf-8").strip() == example.strip()
    assert not (mingw.home / ".config/mise/config.toml").exists()


@pytest.mark.parametrize("at", ["snapshot", "adjacent"])
def test_deploy_preserves_a_concurrent_profile_edit(mingw: Host, at: str) -> None:
    before = f"{BEGIN['jev']}\nold\n{END}\n"
    profile = mingw.seed(str(mingw.profile.relative_to(mingw.home)), before)
    edit = f"{BEGIN['jev']}\n{OPERATOR_LINE}\n"
    when = '[ "$#" -eq 0 ]' if at == "snapshot" else '[ "$#" -gt 0 ]'
    _stub(
        mingw.bin,
        "mktemp",
        f'if {when} && [ ! -f "$TMPDIR/edited" ]; then\n'
        '  touch "$TMPDIR/edited"\n'
        f'  printf "%s" \'{edit}\' >> "$DOTFILES_PS_PROFILE"\n'
        'fi\nPATH=/usr/bin:/bin exec mktemp "$@"\n',
    )

    done = mingw.run("deploy.sh")

    assert profile.read_bytes() == (before + edit).encode()
    assert "WARNING" in done.stdout
    assert list(profile.parent.iterdir()) == [profile]


def test_an_acl_denial_is_not_a_defender_block(mingw: Host) -> None:
    _ok(mingw.run("deploy.sh"))
    _stub(
        mingw.bin,
        "powershell.exe",
        'case "$*" in *Get-WinEvent*) echo 0;; *) echo 1;; esac\n',
    )
    _stub(
        mingw.bin,
        "mktemp",
        'case "$*" in *profile.ps1*) echo "mktemp: Permission denied" >&2; exit 1;; esac\n'
        'PATH=/usr/bin:/bin exec mktemp "$@"\n',
    )

    done = mingw.run("clean.sh")

    assert done.returncode == 1
    assert "ERROR: PowerShell $PROFILE" in done.stderr
    assert (mingw.home / ".config/mise/config.toml").is_file()


def test_a_stale_mise_block_is_rewritten_in_place(mingw: Host) -> None:
    after = "Set-Alias gs git-status"
    mingw.seed(
        str(mingw.profile.relative_to(mingw.home)),
        OPERATOR_LINE + "\n\n" + OLD_MISE_BLOCK + after + "\n",
    )
    _ok(mingw.run("deploy.sh"))
    text = mingw.profile.read_text(encoding="utf-8")
    assert _block(text, BEGIN["mise"]) == _mise_block().strip()
    assert text.index(OPERATOR_LINE) < text.index(BEGIN["mise"]) < text.index(after)
    assert text.count(after) == 1 and text.count(BEGIN["mise"]) == 1


def test_an_old_jev_block_is_rewritten_with_the_new_launchers(mingw: Host) -> None:
    # A Jev block that differs is rewritten, so a rename reaches profiles
    # that already carry it (ADR-0093 D4: a migration of the user's profile).
    old = (
        f"{BEGIN['jev']}\n"
        "function jev-claude { & mise exec -- python jev_launch.py claude @args }\n"
        "function jev-pi { & mise exec -- python jev_launch.py pi @args }\n"
        f"{END}\n"
    )
    mingw.seed(
        str(mingw.profile.relative_to(mingw.home)),
        OPERATOR_LINE + "\n\n" + old,
    )
    _ok(mingw.run("deploy.sh"))
    text = mingw.profile.read_text(encoding="utf-8")
    jev = _block(text, BEGIN["jev"])
    assert "function j-cc" in jev and "function j-pi" in jev, jev
    assert "jev-claude" not in text and "jev-pi" not in text, text
    assert text.count(BEGIN["jev"]) == 1 and text.count(OPERATOR_LINE) == 1


def test_windows_deploy_installs_the_global_mise_tools(mingw: Host) -> None:
    # ADR 0033 with ADR 0031's corepack guard: node must not EPERM.
    _stub(
        mingw.bin,
        "mise",
        f'echo "mise $* MISE_NODE_COREPACK=${{MISE_NODE_COREPACK-unset}}" >> "{mingw.log}"\n',
    )
    _ok(mingw.run("deploy.sh"))
    assert "mise -C / install MISE_NODE_COREPACK=0\n" in mingw.calls()


def test_windows_deploy_wires_only_the_git_aliases(mingw: Host) -> None:
    # ADR 0033/0021: never re-include shared.gitconfig over a local override.
    mingw.seed(".gitconfig", GIT_OVERRIDE)
    _ok(mingw.run("deploy.sh"))
    _ok(mingw.run("deploy.sh"))
    text = mingw.gitconfig.read_text(encoding="utf-8")
    assert text.startswith(GIT_OVERRIDE)
    assert text.count(GIT_BLOCK) == 1
    assert text.count(ALIASES_INCLUDE) == 1
    assert "shared.gitconfig" not in text


# ---------- clean ------------------------------------------------------


def test_windows_clean_undoes_deploy_and_nothing_else(windows: Host) -> None:
    windows.seed(str(windows.profile.relative_to(windows.home)), OPERATOR_LINE + "\n")
    windows.seed(".gitconfig", GIT_OVERRIDE)
    users = {
        rel: windows.seed(rel, f"the user's {rel}\n")
        for rel in (
            ".zshrc",
            ".tmux.conf",
            ".config/ghostty/config",
            ".config/sheldon/plugins.toml",
        )
    }
    _ok(windows.run("deploy.sh"))
    windows.legacy_profile.parent.mkdir(parents=True, exist_ok=True)
    legacy_line = "Set-Alias legacy Get-Location"
    windows.legacy_profile.write_bytes(
        (legacy_line + "\n").encode("utf-8") + windows.profile.read_bytes()
    )
    _ok(windows.run("clean.sh"))
    for path in (windows.profile, windows.legacy_profile):
        profile = path.read_text(encoding="utf-8")
        assert "dotfiles managed block" not in profile
        assert OPERATOR_LINE in profile
        assert (legacy_line in profile) is (path == windows.legacy_profile)
    gitconfig = windows.gitconfig.read_text(encoding="utf-8")
    assert "dotfiles managed block" not in gitconfig
    assert gitconfig.startswith(GIT_OVERRIDE)
    for target in SUBSET:
        assert not _present(windows.home / target), target
    # The Unix rm block never ran.
    for rel, path in users.items():
        assert path.read_text(encoding="utf-8") == f"the user's {rel}\n", rel


@pytest.mark.parametrize(
    ("tool", "error", "blocked"),
    [
        ("mktemp", "No such file or directory", True),
        ("mktemp", "Permission denied", True),
        ("mv", "Permission denied", True),
        ("mktemp", "No space left on device", False),
        ("mv", "Input/output error", False),
    ],
)
def test_clean_keeps_mise_while_the_profile_still_starts_starship(
    mingw: Host, tool: str, error: str, blocked: bool
) -> None:
    mingw.seed(str(mingw.profile.relative_to(mingw.home)), OPERATOR_LINE + "\n")
    _ok(mingw.run("deploy.sh"))
    profile = mingw.profile.read_bytes()
    mise = mingw.home / ".config/mise/config.toml"
    config = mise.read_bytes()
    _stub(mingw.bin, "powershell.exe", "echo 1\n")
    # Git Bash reports a missing file when Defender refuses the adjacent copy.
    _stub(
        mingw.bin,
        tool,
        f'case "$*" in *profile.ps1*) echo "{tool}: {error}" >&2; exit 1;; esac\n'
        f'PATH=/usr/bin:/bin exec {tool} "$@"\n',
    )

    done = mingw.run("clean.sh")

    assert mingw.profile.read_bytes() == profile
    assert list(mingw.profile.parent.iterdir()) == [mingw.profile]
    assert mise.read_bytes() == config
    assert not (mingw.home / ".config/git/ignore").exists()
    assert GIT_BLOCK not in mingw.gitconfig.read_text(encoding="utf-8")
    assert str(mingw.profile) not in done.stdout
    if blocked:
        _ok(done)
        assert "WARNING: PowerShell $PROFILE" in done.stderr
        assert "controlled folder access" in done.stderr
    else:
        assert done.returncode == 1
        assert "ERROR: PowerShell $PROFILE" in done.stderr
    assert error in done.stderr
    _ok(mingw.run("deploy.sh"))
    assert mingw.profile.read_bytes() == profile
    assert mingw.gitconfig.read_text(encoding="utf-8").count(GIT_BLOCK) == 1


@pytest.mark.parametrize("error", ["No such file or directory", "Permission denied"])
def test_a_failed_write_without_folder_protection_is_an_error(
    mingw: Host, error: str
) -> None:
    _ok(mingw.run("deploy.sh"))
    _stub(mingw.bin, "powershell.exe", "echo 0\n")
    _stub(mingw.bin, "mktemp", f'echo "mktemp: {error}" >&2\nexit 1\n')

    done = mingw.run("clean.sh")

    assert done.returncode == 1
    assert "ERROR: PowerShell $PROFILE" in done.stderr
    assert "ERROR: ~/.gitconfig" in done.stderr
    assert (mingw.home / ".config/mise/config.toml").is_file()


# ---------- dump -------------------------------------------------------

SCOOP_EXPORT = {
    "buckets": [
        {
            "Name": "main",
            "Source": "https://github.com/ScoopInstaller/Main",
            "Updated": "2026-11-26T01:02:03",
            "Manifests": 1400,
        },
        {
            "Name": "extras",
            "Source": "https://github.com/ScoopInstaller/Extras",
            "Updated": "2026-11-26T01:02:04",
            "Manifests": 2100,
        },
    ],
    "apps": [
        {
            "Name": "jq",
            "Version": "1.8.2",
            "Source": "main",
            "Updated": "2026-11-20T00:00:00",
            "Info": "",
        },
        {
            "Name": "git",
            "Version": "2.53.0",
            "Source": "main",
            "Updated": "2026-11-21T00:00:00",
            "Info": "",
        },
    ],
}
SCOOP_RECORD = {
    "buckets": [
        {"Name": "extras", "Source": "https://github.com/ScoopInstaller/Extras"},
        {"Name": "main", "Source": "https://github.com/ScoopInstaller/Main"},
    ],
    "apps": [
        {"Name": "git", "Version": "2.53.0", "Source": "main"},
        {"Name": "jq", "Version": "1.8.2", "Source": "main"},
    ],
}


class DumpRepo:
    """A copy of the justfile and dump_host.sh, run with `just dump`."""

    def __init__(self, tmp_path: Path, uname: str) -> None:
        self.just = shutil.which("just")
        jq = shutil.which("jq")
        if self.just is None or jq is None:
            pytest.skip("needs just and jq")
        self.repo = tmp_path / "repo"
        (self.repo / "scripts").mkdir(parents=True)
        shutil.copy(ROOT / "justfile", self.repo / "justfile")
        shutil.copy(ROOT / "scripts/dump_host.sh", self.repo / "scripts/dump_host.sh")
        self.home = tmp_path / "home"
        (self.home / ".config/git").mkdir(parents=True)
        (self.home / ".config/git/ignore").write_text("*.swp\n", encoding="utf-8")
        self.log = tmp_path / "calls"
        self.log.touch()
        self.bin = _fake_bin(tmp_path, uname, self.log)
        (self.bin / "jq").symlink_to(jq)
        export = json.dumps(SCOOP_EXPORT)
        _stub(
            self.bin,
            "scoop",
            f'echo "scoop $*" >> "{self.log}"\n'
            f"if [ \"$1\" = export ]; then printf '%s\\n' '{export}'; exit 0; fi\n"
            "exit 1\n",
        )
        _stub(
            self.bin,
            "gcloud",
            f'echo "gcloud $*" >> "{self.log}"\nprintf "beta\\nalpha\\n"\n',
        )

    def with_brew(self) -> None:
        _stub(
            self.bin,
            "brew",
            f'echo "brew $*" >> "{self.log}"\n'
            'if [ "$1 $2" = "bundle dump" ]; then echo \'brew "jq"\' > Brewfile; fi\n',
        )

    def dump(self) -> subprocess.CompletedProcess[str]:
        assert self.just is not None
        return subprocess.run(
            [self.just, "dump"],
            cwd=self.repo,
            env={
                "PATH": f"{self.bin}:/usr/bin:/bin",
                "HOME": str(self.home),
                "DOTFILES_HOST": "testhost",
            },
            capture_output=True,
            text=True,
            encoding="utf-8",
            errors="replace",
            check=False,
        )

    def calls(self) -> list[str]:
        return self.log.read_text(encoding="utf-8").splitlines()


@pytest.mark.parametrize("uname", WINDOWS_UNAMES)
def test_windows_dump_records_the_scoop_apps(tmp_path: Path, uname: str) -> None:
    repo = DumpRepo(tmp_path, uname)
    repo.with_brew()
    _ok(repo.dump())
    record = repo.repo / "dump/testhost/scoop.json"
    first = record.read_bytes()
    assert json.loads(first) == SCOOP_RECORD
    # Updated and Manifests change on every export; the record leaves them out.
    assert b"Updated" not in first
    assert b"Manifests" not in first
    _ok(repo.dump())
    assert record.read_bytes() == first
    # Record-only (ADR 0019), and the Mac/Linux tail never runs.
    assert repo.calls() == ["scoop export", "scoop export"]


def test_the_unix_dump_writes_host_manifests_and_a_shared_gitignore(
    tmp_path: Path,
) -> None:
    repo = DumpRepo(tmp_path, "Linux")
    repo.with_brew()
    _ok(repo.dump())
    host = repo.repo / "dump/testhost"
    assert (host / "Brewfile").read_text(encoding="utf-8") == 'brew "jq"\n'
    assert (host / "gcloud").read_text(encoding="utf-8") == "alpha\nbeta\n"
    # ADR 0030: gitignore-global is shared config, not a host's state.
    assert (repo.repo / "dump/gitignore-global").read_text(
        encoding="utf-8"
    ) == "*.swp\n"
    assert not (host / "gitignore-global").exists()


def test_a_brewless_host_still_dumps(tmp_path: Path) -> None:
    # WSL and mise-managed hosts have no Homebrew: skip the Brewfile, go on.
    repo = DumpRepo(tmp_path, "Linux")
    done = repo.dump()
    _ok(done)
    assert "skipping Brewfile dump" in done.stderr
    host = repo.repo / "dump/testhost"
    assert not (host / "Brewfile").exists()
    assert (host / "gcloud").read_text(encoding="utf-8") == "alpha\nbeta\n"
    assert (repo.repo / "dump/gitignore-global").read_text(
        encoding="utf-8"
    ) == "*.swp\n"


@pytest.mark.parametrize(
    ("uname", "tool", "record", "stub"),
    [
        ("MSYS_NT-10.0-26100", "scoop", "scoop.json", "exit 1\n"),
        (
            "MSYS_NT-10.0-26100",
            "scoop",
            "scoop.json",
            f"echo '{json.dumps(SCOOP_EXPORT)}'\nexit 1\n",
        ),
        ("MSYS_NT-10.0-26100", "scoop", "scoop.json", "exit 0\n"),
        (
            "MSYS_NT-10.0-26100",
            "scoop",
            "scoop.json",
            'echo \'{"buckets": [], "apps": []}\'\n',
        ),
        (
            "MSYS_NT-10.0-26100",
            "scoop",
            "scoop.json",
            'echo \'{"buckets": [], "apps": {}}\'\n',
        ),
        (
            "MSYS_NT-10.0-26100",
            "scoop",
            "scoop.json",
            'echo \'{"buckets": [], "apps": [null]}\'\n',
        ),
        ("Linux", "brew", "Brewfile", "exit 1\n"),
        ("Linux", "brew", "Brewfile", "echo 'brew \"jq\"' > Brewfile\nexit 1\n"),
        ("Linux", "brew", "Brewfile", "exit 0\n"),
        # What Homebrew writes when nothing is installed: one newline.
        ("Linux", "brew", "Brewfile", "echo > Brewfile\n"),
        ("Linux", "brew", "Brewfile", "printf ' \\t\\n' > Brewfile\n"),
        ("Linux", "brew", "Brewfile", "printf '\\r\\n' > Brewfile\n"),
    ],
    ids=[
        "scoop-failed",
        "scoop-failed-after-output",
        "scoop-silent",
        "scoop-empty",
        "scoop-empty-object",
        "scoop-null-app",
        "brew-failed",
        "brew-failed-after-output",
        "brew-silent",
        "brew-empty",
        "brew-blanks",
        "brew-cr",
    ],
)
def test_a_tool_that_fails_or_lists_nothing_keeps_the_record(
    tmp_path: Path, uname: str, tool: str, record: str, stub: str
) -> None:
    repo = DumpRepo(tmp_path, uname)
    _stub(repo.bin, tool, stub)
    host = repo.repo / "dump/testhost"
    host.mkdir(parents=True)
    (host / record).write_text("previous\n", encoding="utf-8")
    done = repo.dump()
    left = {path.name: path.read_text(encoding="utf-8") for path in host.iterdir()}
    assert left == {record: "previous\n"}
    assert done.returncode != 0
    assert "Dump complete" not in done.stdout
    assert f"dump/testhost/{record} left as-is" in done.stderr


@pytest.mark.parametrize(
    ("tool", "named"),
    [("scoop", "scoop"), ("jq", "jq"), ("tr", "write")],
    ids=["export", "normalize", "write"],
)
def test_the_scoop_error_covers_the_step_that_failed(
    tmp_path: Path, tool: str, named: str
) -> None:
    repo = DumpRepo(tmp_path, "MSYS_NT-10.0-26100")
    _stub(repo.bin, tool, "exit 1\n")
    done = repo.dump()
    assert done.returncode != 0
    error = next(line for line in done.stderr.splitlines() if "ERROR" in line)
    reason = error.partition(";")[0]
    assert named in reason
    assert not (repo.repo / "dump/testhost/scoop.json").exists()


def test_a_copy_that_fails_half_way_keeps_the_shared_gitignore(tmp_path: Path) -> None:
    repo = DumpRepo(tmp_path, "Linux")
    _stub(repo.bin, "cp", 'for to; do :; done\nprintf half > "$to"\nexit 1\n')
    record = repo.repo / "dump/gitignore-global"
    record.parent.mkdir()
    record.write_text("previous\n", encoding="utf-8")
    done = repo.dump()
    assert record.read_text(encoding="utf-8") == "previous\n"
    assert done.returncode != 0
    assert "Dump complete" not in done.stdout


def test_an_empty_gitignore_is_recorded(tmp_path: Path) -> None:
    repo = DumpRepo(tmp_path, "Linux")
    (repo.home / ".config/git/ignore").write_text("", encoding="utf-8")
    _ok(repo.dump())
    assert (repo.repo / "dump/gitignore-global").read_text(encoding="utf-8") == ""
