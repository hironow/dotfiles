"""Codex and Antigravity get EGM from `just deploy`, like Claude Code and Pi.

Claude Code and Pi read EGM from their declarations (claude-plugins.json,
pi-packages.json). Codex and Antigravity have none, so codex_agy_plugins.py
follows the Pi pin: Codex's marketplace at the same tag, and Antigravity from
the verified Pi bundle. A machine without the CLI is skipped, not failed.
"""

import json
import subprocess
import sys
from pathlib import Path

import pytest

sys.path.insert(0, str(Path(__file__).resolve().parents[2] / "scripts"))
import codex_agy_plugins as plugins

# The pin itself lives in Go (tools/jev/internal/piagent) and is checked there.
# Here it is a fixture, so this test says nothing about which tag is current.
TAG = "v0.2.0"
VERSION = TAG.removeprefix("v")
COMMIT = "c" * 40
EGM_RELATIVE = Path("git/github.com/google/elephant-goldfish-model")


@pytest.fixture(autouse=True)
def _release(monkeypatch: pytest.MonkeyPatch) -> None:
    """Answer as the Jev binary would, without building it."""
    monkeypatch.setattr(
        plugins,
        "egm_release",
        lambda: {
            "tag": TAG,
            "commit": COMMIT,
            "from": "pinned",
            "relative": EGM_RELATIVE.as_posix(),
        },
    )
    monkeypatch.setattr(plugins, "egm_relative", lambda: EGM_RELATIVE)


def _installed(version: str = VERSION, enabled: bool = True) -> dict:
    return {"pluginId": "egm@egm", "version": version, "enabled": enabled}


ADD = [
    ["plugin", "marketplace", "add", plugins.EGM_REPO, "--ref", TAG, "--json"],
    ["plugin", "add", "egm@egm", "--json"],
]
REMOVE = ["plugin", "marketplace", "remove", "egm", "--json"]


@pytest.mark.parametrize(
    ("head", "installed", "steps"),
    [
        (COMMIT, _installed(), []),  # already there
        (None, None, ADD),  # first install
        ("0" * 40, _installed("0.0.9"), [REMOVE, *ADD]),  # a moved tag
        (COMMIT, None, ADD[1:]),  # marketplace there, plugin missing
        (COMMIT, _installed(enabled=False), ADD[1:]),
    ],
)
def test_codex_steps_do_only_what_is_missing(
    head: str | None, installed: dict | None, steps: list[list[str]]
) -> None:
    assert plugins.codex_steps(head, installed, TAG, COMMIT) == steps


class FakeCli:
    """Codex as far as this step sees it: one marketplace checkout and one
    plugin, changed by the commands it runs."""

    def __init__(self, head: str | None, installed: dict | None) -> None:
        self.head, self.installed, self.ran = head, installed, []

    def run(self, args: list[str], **_kwargs: object) -> subprocess.CompletedProcess:
        tail = args[1:]
        out = ""
        if tail[:3] == ["plugin", "marketplace", "list"]:
            listed = [] if self.head is None else [{"name": "egm", "root": "/egm"}]
            out = json.dumps({"marketplaces": listed})
        elif tail[:2] == ["plugin", "list"]:
            out = json.dumps({"installed": [self.installed] if self.installed else []})
        elif args[:3] == ["git", "-C", "/egm"]:
            out = (self.head or "") + "\n"
        else:
            self.ran.append(args)
            if tail[:3] == ["plugin", "marketplace", "add"]:
                self.head = COMMIT
            if tail[:2] == ["plugin", "add"]:
                self.installed = _installed()
        return subprocess.CompletedProcess(args, 0, stdout=out)


def _which(found: set[str]):
    return lambda name: f"/bin/{name}" if name in found else None


def test_install_moves_codex_to_the_pinned_tag_and_then_has_nothing_to_do(
    tmp_path: Path,
) -> None:
    cli = FakeCli("0" * 40, _installed("0.0.9"))
    plugins.install(tmp_path, which=_which({"codex", "git"}), run=cli.run)
    assert cli.ran == [["/bin/codex", *step] for step in [REMOVE, *ADD]]
    assert plugins.missing(tmp_path, which=_which({"codex", "git"}), run=cli.run) == []


def test_a_machine_without_codex_or_agy_is_skipped(tmp_path: Path) -> None:
    def run(*_args: object, **_kwargs: object) -> subprocess.CompletedProcess:
        pytest.fail("nothing to run")

    plugins.install(tmp_path, which=_which(set()), run=run)
    assert plugins.missing(tmp_path, which=_which(set()), run=run) == []


class FakeAntigravity:
    """Antigravity as far as this step sees it: `plugin list --json` prints an
    array of plugins (shape recorded from antigravity 1.5.5 on 2026-11-12),
    and `plugin install <bundle>` replaces the egm entry."""

    def __init__(self, egm: dict | None) -> None:
        self.egm, self.ran = egm, []

    def run(self, args: list[str], **_kwargs: object) -> subprocess.CompletedProcess:
        if args[1:] == ["plugin", "list", "--json"]:
            listed = [] if self.egm is None else [{"name": "egm", **self.egm}]
            return subprocess.CompletedProcess(args, 0, stdout=json.dumps(listed))
        self.ran.append(args)
        if args[1:3] == ["plugin", "install"]:
            self.egm = {"version": VERSION, "enabled": True}
        return subprocess.CompletedProcess(args, 0, stdout="")


@pytest.mark.parametrize(
    ("egm", "installs"),
    [
        (None, True),  # first install
        ({"version": "0.1.0", "enabled": True}, True),  # a moved tag
        ({"version": VERSION, "enabled": True}, False),  # already there
    ],
)
def test_antigravity_gets_the_verified_pi_bundle_only_when_it_lacks_it(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch, egm: dict | None, installs: bool
) -> None:
    verified: list[Path] = []
    monkeypatch.setattr(plugins, "verify_egm", verified.append)
    cli = FakeAntigravity(egm)
    # mise names the executable `antigravity` (config/mise/config.toml).
    plugins.install(tmp_path, which=_which({"antigravity"}), run=cli.run)
    bundle = tmp_path / EGM_RELATIVE
    want = [["/bin/antigravity", "plugin", "install", str(bundle)]] if installs else []
    assert cli.ran == want
    assert verified == ([bundle] if installs else [])
    assert plugins.missing(tmp_path, which=_which({"antigravity"}), run=cli.run) == []


def test_the_agy_name_still_works(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    monkeypatch.setattr(plugins, "verify_egm", lambda _bundle: None)
    cli = FakeAntigravity(None)
    plugins.install(tmp_path, which=_which({"agy"}), run=cli.run)
    assert cli.ran == [["/bin/agy", "plugin", "install", str(tmp_path / EGM_RELATIVE)]]


def test_check_reports_what_antigravity_lacks(tmp_path: Path) -> None:
    cli = FakeAntigravity({"version": "0.1.0", "enabled": True})
    needed = plugins.missing(tmp_path, which=_which({"antigravity"}), run=cli.run)
    assert needed == [f"antigravity plugin install {tmp_path / EGM_RELATIVE}"]
    assert cli.ran == []  # --check changes nothing


def test_a_current_but_disabled_egm_is_enabled_not_reinstalled(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    monkeypatch.setattr(
        plugins, "verify_egm", lambda _bundle: pytest.fail("no install")
    )
    cli = FakeAntigravity({"version": VERSION, "enabled": False})
    plugins.install(tmp_path, which=_which({"antigravity"}), run=cli.run)
    assert cli.ran == [["/bin/antigravity", "plugin", "enable", "egm"]]


def test_an_unreadable_antigravity_list_reinstalls_and_warns(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    def broken(args: list[str], **_kwargs: object) -> subprocess.CompletedProcess:
        if args[1:] == ["plugin", "list", "--json"]:
            return subprocess.CompletedProcess(args, 1, stdout="")
        ran.append(args)
        return subprocess.CompletedProcess(args, 0, stdout="")

    ran: list[list[str]] = []
    monkeypatch.setattr(plugins, "verify_egm", lambda _bundle: None)
    plugins.install(tmp_path, which=_which({"antigravity"}), run=broken)
    assert ran == [
        [
            "/bin/antigravity",
            "plugin",
            "install",
            str(tmp_path / EGM_RELATIVE),
        ]
    ]
    needed = plugins.missing(tmp_path, which=_which({"antigravity"}), run=broken)
    assert needed == [
        "antigravity plugin list --json (could not read the installed plugins)"
    ]


# Codex runs a plugin hook that has no `commandWindows` through `pwsh -Command`
# on Windows. pwsh then hands the `.sh` path to the shell, which opens it with
# the file association (git-bash or an editor) and steals focus. The warp
# plugins only serve the Warp terminal, so Codex must not keep them. The
# antigravity plugin (v0.31.3 too) has the same flaw in its hooks.json.
BANNED = [
    "warp@claude-code-warp",
    "warp@codex-warp",
    "antigravity@antigravity-for-claude-code",
]


def test_codex_removals_name_only_the_banned_plugins_that_are_installed() -> None:
    assert plugins.codex_removals(["egm@egm", *BANNED]) == [
        ["plugin", "remove", pid] for pid in BANNED
    ]
    assert plugins.codex_removals(["egm@egm"]) == []


class FakeCodexWithWarp(FakeCli):
    """Serve individual marketplaces while global discovery is unavailable."""

    def __init__(self) -> None:
        super().__init__(COMMIT, _installed())
        self.warp = list(BANNED)

    def run(self, args: list[str], **kwargs: object) -> subprocess.CompletedProcess:
        tail = args[1:]
        if tail[:2] == ["plugin", "list"] and "egm" not in tail:
            if "-m" not in tail:
                raise subprocess.TimeoutExpired(args, 180)
            market = tail[tail.index("-m") + 1]
            ids = [pid for pid in self.warp if pid.endswith("@" + market)]
            listed = [{"pluginId": pid, "enabled": True} for pid in ids]
            return subprocess.CompletedProcess(
                args, 0, stdout=json.dumps({"installed": listed})
            )
        if tail[:2] == ["plugin", "remove"]:
            self.ran.append(args)
            self.warp.remove(tail[2])
            return subprocess.CompletedProcess(args, 0, stdout="")
        return super().run(args, **kwargs)


def test_install_removes_the_banned_plugins_from_codex_and_then_has_nothing_to_do(
    tmp_path: Path,
) -> None:
    cli = FakeCodexWithWarp()
    which = _which({"codex", "git"})
    assert len(plugins.missing(tmp_path, which=which, run=cli.run)) == len(BANNED)
    plugins.install(tmp_path, which=which, run=cli.run)
    assert cli.ran == [["/bin/codex", "plugin", "remove", pid] for pid in BANNED]
    assert plugins.missing(tmp_path, which=which, run=cli.run) == []


def test_the_resolved_release_drives_both_plugin_installers(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    # What `jev pi egm-release` answers is what both installers follow.
    monkeypatch.setattr(
        plugins,
        "egm_release",
        lambda: {
            "tag": "v8.9.7",
            "commit": "a" * 40,
            "from": "deploy",
            "relative": EGM_RELATIVE.as_posix(),
        },
    )
    codex = FakeCli(COMMIT, _installed())
    which = _which({"codex", "git"})
    assert any(
        "--ref v8.9.7" in step
        for step in plugins.missing(tmp_path, which=which, run=codex.run)
    )
    plugins.install(tmp_path, which=which, run=codex.run)
    assert [
        "/bin/codex",
        "plugin",
        "marketplace",
        "add",
        plugins.EGM_REPO,
        "--ref",
        "v8.9.7",
        "--json",
    ] in codex.ran
    current = FakeCli("a" * 40, _installed("8.9.7"))
    assert plugins.missing(tmp_path, which=which, run=current.run) == []
    agy = FakeAntigravity({"version": VERSION, "enabled": True})
    verified: list[Path] = []
    monkeypatch.setattr(plugins, "verify_egm", verified.append)
    plugins.install(tmp_path, which=_which({"antigravity"}), run=agy.run)
    assert verified == [tmp_path / EGM_RELATIVE]
    assert agy.ran == [["/bin/antigravity", "plugin", "install", str(verified[0])]]
