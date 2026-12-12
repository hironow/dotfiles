"""Opt-in Jev launcher: typed answers, host validation, and subscription order."""

import importlib.util
import io
import json
import os
import shutil
import subprocess
import sys
import urllib.error
import urllib.request
from collections.abc import Callable
from pathlib import Path
from typing import cast
from unittest.mock import Mock

import pytest

SCRIPTS = Path(__file__).resolve().parents[2] / "scripts"
sys.path.insert(0, str(SCRIPTS))  # jev_launch imports its sibling core
SCRIPT = SCRIPTS / "jev_launch.py"
spec = importlib.util.spec_from_file_location("jev_launch", SCRIPT)
assert spec is not None and spec.loader is not None
launcher = importlib.util.module_from_spec(spec)
spec.loader.exec_module(launcher)


@pytest.fixture(autouse=True)
def no_headroom_proxy(monkeypatch: pytest.MonkeyPatch) -> None:
    # main() would otherwise start a real headroom proxy on a machine that has
    # headroom (tests/unit/test_jev_headroom.py covers that path with fakes)
    monkeypatch.setattr(launcher, "ensure_proxy", lambda *_args, **_kwargs: None)


HARD = (
    b'{"answers":{"difficulty":{"type":"score","score":1.9,"confidence":0.9},'
    b'"strict_structure":{"type":"noul","noul":0.1}}}'
)


def test_jev_selects_high_without_exposing_key(monkeypatch: pytest.MonkeyPatch) -> None:
    def reply(request: urllib.request.Request, timeout: int) -> io.BytesIO:
        assert timeout == 5
        assert isinstance(request.data, bytes)
        assert "secret" not in request.data.decode("utf-8")
        assert json.loads(request.data)["questions"] == json.loads(
            Path(__file__).with_name("jev_questions.json").read_text(encoding="utf-8")
        )
        assert request.get_header("Authorization") == "Bearer secret"
        return io.BytesIO(HARD)

    monkeypatch.setattr(launcher.urllib.request, "urlopen", reply)
    assert launcher.choose_effort("fix a complex bug", "secret") == "high"


@pytest.mark.parametrize(
    "answer",
    [b'{"answers":{"difficulty":{"type":"choice"}}}', b'{"answers":{}}', b"[]"],
)
def test_unusable_answer_falls_back(
    monkeypatch: pytest.MonkeyPatch, answer: bytes
) -> None:
    monkeypatch.setattr(
        launcher.urllib.request, "urlopen", lambda *_args, **_kwargs: io.BytesIO(answer)
    )
    assert launcher.choose_effort("task", "secret") == "medium"


def test_private_home_env_key(monkeypatch: pytest.MonkeyPatch, tmp_path: Path) -> None:
    if os.name == "nt":
        pytest.skip(
            "Windows uses process env; POSIX ownership/mode checks do not apply"
        )
    secret = tmp_path / ".env"
    secret.write_text("TYPESAFE_API_KEY=secret\n", encoding="utf-8")
    monkeypatch.setattr(launcher.Path, "home", lambda: tmp_path)
    monkeypatch.delenv("TYPESAFE_API_KEY", raising=False)
    monkeypatch.delenv("TYPESAFE_AI_API_KEY", raising=False)
    secret.chmod(0o644)
    assert launcher.jev_key() is None
    secret.chmod(0o600)
    assert launcher.jev_key() == "secret"


def test_home_env_key_needs_a_private_file_on_every_platform(
    monkeypatch: pytest.MonkeyPatch,
    tmp_path: Path,
    capsys: pytest.CaptureFixture[str],
) -> None:
    # given a key in ~/.env and no key in the environment
    (tmp_path / ".env").write_text("TYPESAFE_API_KEY=secret\n", encoding="utf-8")
    monkeypatch.setattr(launcher.Path, "home", lambda: tmp_path)
    monkeypatch.delenv("TYPESAFE_API_KEY", raising=False)
    monkeypatch.delenv("TYPESAFE_AI_API_KEY", raising=False)

    # when the file is not private, then the key is refused with a hint
    monkeypatch.setattr(launcher, "env_file_is_private", lambda _path: False)
    assert launcher.jev_key() is None
    hint = capsys.readouterr().err
    assert "~/.env" in hint
    # the fix differs per machine (e.g. an ACL entry Codex's sandbox added)
    assert "docs/runbook/jev-launchers.md" in hint

    # when it is private, then the key is read (Windows included)
    monkeypatch.setattr(launcher, "env_file_is_private", lambda _path: True)
    assert launcher.jev_key() == "secret"


def _my_sid() -> str:
    """The current user's SID (CSV output, so it is locale-independent)."""
    row = subprocess.run(
        ["whoami", "/user", "/fo", "csv", "/nh"],
        check=True,
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
    ).stdout
    return row.strip().split(",")[-1].strip('"')


def _icacls(*args: str) -> None:
    subprocess.run(["icacls", *args], check=True, capture_output=True)


def _assert_private_windows_file(path: Path) -> None:
    if launcher.env_file_is_private(path):
        return
    # Only a failed synthetic-fixture check is probed. Never print key contents
    # or the environment; retain the original rejection if the probe also fails.
    try:
        result = subprocess.run(
            [
                shutil.which("powershell") or "powershell.exe",
                "-NoProfile",
                "-NonInteractive",
                "-Command",
                launcher._WINDOWS_ACL_SCRIPT,
            ],
            env={**os.environ, "JEV_ACL_PATH": str(path)},
            capture_output=True,
            text=True,
            timeout=10,
            check=False,
            encoding="utf-8",
            errors="replace",
        )
    except (OSError, subprocess.SubprocessError) as error:
        pytest.fail(
            "private Windows fixture was rejected; "
            f"diagnostic could not run: {type(error).__name__}"
        )
    pytest.fail(
        "private Windows fixture was rejected; "
        f"ACL probe exit={result.returncode}; "
        f"stdout={result.stdout!r}; stderr={result.stderr!r}"
    )


@pytest.mark.skipif(sys.platform != "win32", reason="reads a real Windows ACL")
def test_windows_acl_check_on_a_real_file(tmp_path: Path) -> None:
    # given a file made private the way the runbook says (a temp dir may grant
    # other accounts access, so its inherited ACL is not assumed)
    secret = tmp_path / ".env"
    secret.write_text("TYPESAFE_API_KEY=secret\n", encoding="utf-8")
    _icacls(
        str(secret),
        "/inheritance:r",
        "/grant:r",
        f"*{_my_sid()}:(F)",
        "*S-1-3-4:(R)",
    )
    _assert_private_windows_file(secret)

    # when Everyone (by SID, so the check is locale-independent) may read it
    _icacls(str(secret), "/grant", "*S-1-1-0:(R)")

    # then it is no longer private
    assert launcher.env_file_is_private(secret) is False


@pytest.mark.skipif(sys.platform != "win32", reason="reads a real Windows ACL")
def test_windows_acl_check_accepts_a_file_with_only_inherited_entries(
    tmp_path: Path,
) -> None:
    # given a folder shaped like a default profile home (the user, SYSTEM and
    # Administrators, inherited by new files)
    home = tmp_path / "home"
    home.mkdir()
    grants = [f"*{sid}:(OI)(CI)(F)" for sid in (_my_sid(), "S-1-5-18", "S-1-5-32-544")]
    grants.append("*S-1-3-4:(OI)(CI)(R)")
    _icacls(
        str(home), "/inheritance:r", *[g for sid in grants for g in ("/grant:r", sid)]
    )

    # when ~/.env is created there with no ACL of its own
    secret = home / ".env"
    secret.write_text("TYPESAFE_API_KEY=secret\n", encoding="utf-8")

    # then its inherited ACL is accepted as private without any repair
    _assert_private_windows_file(secret)


def test_network_error_falls_back(monkeypatch: pytest.MonkeyPatch) -> None:
    def fail(*_args: object, **_kwargs: object) -> None:
        raise urllib.error.URLError("offline")

    monkeypatch.setattr(launcher.urllib.request, "urlopen", fail)
    assert launcher.choose_effort("task", "secret") == "medium"


def test_pi_route_prefers_ready_subscription(monkeypatch: pytest.MonkeyPatch) -> None:
    seen: list[str] = []
    monkeypatch.setenv("TYPESAFE_API_KEY", "secret")

    def check(args: list[str], **kwargs: object) -> Mock:
        seen.append(args[-1])
        assert "TYPESAFE_API_KEY" not in cast("dict[str, str]", kwargs["env"])
        return Mock(
            returncode=0,
            stdout="ready" if args[-1] == "github-copilot" else "not_ready",
        )

    monkeypatch.setattr(launcher.subprocess, "run", check)
    assert launcher.pi_route() == "github-copilot/claude-sonnet-5.5"
    assert seen == ["github-copilot"]


def test_pi_route_uses_metered_only_after_subscriptions(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    seen: list[str] = []

    def check(args: list[str], **_kwargs: object) -> Mock:
        seen.append(args[-1])
        return Mock(
            returncode=0, stdout="ready" if args[-1] == "openrouter" else "not_ready"
        )

    monkeypatch.setattr(launcher.subprocess, "run", check)
    assert launcher.pi_route() == "openrouter/anthropic/claude-sonnet-5.5"
    assert seen == ["github-copilot", "anthropic", "openrouter"]


def test_pi_without_ready_provider_exits_with_a_message_not_a_traceback(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    monkeypatch.setattr(launcher.sys, "argv", ["jev_launch.py", "pi", "hello"])
    monkeypatch.setattr(launcher, "jev_key", lambda: None)
    monkeypatch.setattr(
        launcher.subprocess,
        "run",
        lambda args, **_kwargs: Mock(returncode=0, stdout="not_ready"),
    )
    monkeypatch.setattr(
        launcher.os,
        "execvpe",
        lambda *_args: pytest.fail("Pi must not start without a ready provider"),
    )
    with pytest.raises(SystemExit) as exited:
        launcher.main()
    assert exited.value.code == (
        "Jev: no authenticated Pi Sonnet 5.5 provider (run pi /login)"
    )


def _launch(
    monkeypatch: pytest.MonkeyPatch,
    host: str,
    args: tuple[str, ...] = ("hello",),
    choose: Callable[[str, str | None], str] | None = None,
) -> tuple[list[str], dict[str, str]]:
    """Run main() with the effects stubbed; return what would be executed."""
    seen: dict[str, tuple[list[str], dict[str, str]]] = {}
    monkeypatch.setattr(launcher.sys, "argv", ["jev_launch.py", host, *args])
    monkeypatch.setattr(launcher, "jev_key", lambda: "secret")
    monkeypatch.setattr(launcher, "choose_effort", choose or (lambda *_args: "high"))
    monkeypatch.setattr(launcher, "extension_installed", lambda: True)
    monkeypatch.setattr(launcher, "codex_agents_installed", lambda: True)
    monkeypatch.setattr(
        launcher, "pi_route", lambda: "github-copilot/claude-sonnet-5.5"
    )

    def child(argv: list[str], **kwargs: object) -> Mock:
        seen["run"] = (argv, cast("dict[str, str]", kwargs["env"]))
        return Mock(returncode=0)

    monkeypatch.setattr(launcher.subprocess, "run", child)
    monkeypatch.setattr(
        launcher.os,
        "execvpe",
        lambda _file, argv, env: seen.update(run=(argv, env)),
    )
    try:
        launcher.main()
    except SystemExit:
        pass
    return seen["run"]


def test_main_wires_key_effort_route_and_environment(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    argv, env = _launch(monkeypatch, "pi")
    assert Path(argv[0]).stem == "pi"
    assert argv[1:5] == [
        "--model",
        "github-copilot/claude-sonnet-5.5",
        "--thinking",
        "high",
    ]
    assert env["JEV_KEY_HANDOFF"] == "secret" and "TYPESAFE_API_KEY" not in env
    assert env["JEV_CODEX_AGENTS"] == "1"
    argv, env = _launch(monkeypatch, "claude")
    assert Path(argv[0]).stem == "claude"
    assert argv[1:5] == ["--model", launcher.SONNET, "--effort", "high"]
    assert "JEV_KEY_HANDOFF" not in env


def test_claude_gets_the_worker_hook_and_agents_but_pi_does_not(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    argv, _ = _launch(monkeypatch, "claude")
    settings = json.loads(argv[argv.index("--settings") + 1])
    command = settings["hooks"]["PreToolUse"][0]["hooks"][0]["command"]
    assert "jev_claude_hook.py" in command
    assert Path(sys.executable).as_posix() in command
    assert set(json.loads(argv[argv.index("--agents") + 1])) == {
        "worker-medium",
        "worker-high",
    }
    argv, _ = _launch(monkeypatch, "pi")
    assert "--settings" not in argv and "--agents" not in argv


def test_a_resumed_j_cc_session_keeps_the_jev_wiring_but_not_the_worker_hook(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    """Lived 2026-11-18: Claude Code reads no --agents when it resumes, but it
    keeps the --settings hook, which then moved every Agent launch onto a
    worker-<effort> type that did not exist ("Agent type 'worker-high' not
    found"). A resumed session gets neither; its subagents start as Claude
    Code defines them."""
    asked: list[str] = []

    def choose(task: str, _key: str | None) -> str:
        asked.append(task)
        return "high"

    argv, _ = _launch(monkeypatch, "claude", ("-r", "abc", "do", "more"), choose)
    assert asked == ["do more"]  # Jev judges the new prompt, as for a new task
    assert argv[1:5] == ["--model", launcher.SONNET, "--effort", "high"]
    assert "--settings" not in argv and "--agents" not in argv
    assert "--append-system-prompt" in argv
    assert argv[-3:] == ["--resume", "abc", "do more"]
    argv, _ = _launch(monkeypatch, "claude", ("-c",), choose)
    assert "--settings" not in argv and "--agents" not in argv
    assert argv[-1] == "--continue"


def test_a_resumed_j_pi_session_without_a_prompt_skips_jev(
    monkeypatch: pytest.MonkeyPatch, capsys: pytest.CaptureFixture[str]
) -> None:
    def must_not_ask(*_args: object) -> str:
        raise AssertionError("Jev has no prompt to judge")

    argv, env = _launch(monkeypatch, "pi", ("-c",), must_not_ask)
    assert argv[3:5] == ["--thinking", "medium"]
    assert argv[-1] == "--continue"
    # The key still reaches the extension, which asks Jev for each worker
    assert env["JEV_KEY_HANDOFF"] == "secret"
    assert "resuming without a prompt" in capsys.readouterr().err


@pytest.mark.parametrize("installed", [True, False])
def test_extension_is_detected_in_the_pi_agent_dir(
    monkeypatch: pytest.MonkeyPatch, tmp_path: Path, installed: bool
) -> None:
    (tmp_path / "extensions").mkdir()
    if installed:
        (tmp_path / "extensions/jev-sonnet-fallback.ts").write_text(
            "x", encoding="utf-8"
        )
    monkeypatch.setenv("PI_CODING_AGENT_DIR", str(tmp_path))
    assert launcher.extension_installed() is installed


CODEX_HARD = (
    b'{"answers":{"difficulty":{"type":"score","score":2.0,"confidence":1.0},'
    b'"strict_structure":{"type":"noul","noul":0.1},'
    b'"well_scoped":{"type":"noul","noul":0.1},'
    b'"end_to_end":{"type":"noul","noul":0.95}}}'
)


def test_choose_codex_asks_the_four_questions_and_returns_a_model_and_effort(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    sent: list[dict[str, object]] = []

    def reply(request: urllib.request.Request, timeout: int) -> io.BytesIO:
        assert isinstance(request.data, bytes)
        sent.append(json.loads(request.data))
        return io.BytesIO(CODEX_HARD)

    monkeypatch.setattr(launcher.urllib.request, "urlopen", reply)
    assert launcher.choose_codex("redesign it", "secret") == ("gpt-6-astra", "low")
    assert set(cast("dict[str, object]", sent[0]["questions"])) == {
        "difficulty",
        "strict_structure",
        "well_scoped",
        "end_to_end",
    }


def test_choose_codex_falls_back_to_sol_medium_without_a_key_or_answer(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    assert launcher.choose_codex("task", None) == ("gpt-6.1-sol", "medium")

    def offline(*_args: object, **_kwargs: object) -> None:
        raise urllib.error.URLError("offline")

    monkeypatch.setattr(launcher.urllib.request, "urlopen", offline)
    assert launcher.choose_codex("task", "secret") == ("gpt-6.1-sol", "medium")


@pytest.mark.parametrize(
    "names", [("codex-jev.md", "codex-jev-writer.md"), ("codex-jev.md",), ()]
)
def test_the_codex_agents_count_as_installed_only_when_both_are_present(
    monkeypatch: pytest.MonkeyPatch, tmp_path: Path, names: tuple[str, ...]
) -> None:
    (tmp_path / "agents").mkdir()
    for name in names:
        (tmp_path / "agents" / name).write_text("x", encoding="utf-8")
    monkeypatch.setenv("PI_CODING_AGENT_DIR", str(tmp_path))
    assert launcher.codex_agents_installed() is (len(names) == 2)


def test_the_claude_code_subscription_is_kept_for_last_before_the_metered_route(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    seen: list[str] = []

    def check(args: list[str], **_kwargs: object) -> Mock:
        seen.append(args[-1])
        ready = args[-1] in {"anthropic", "openrouter"}
        return Mock(returncode=0, stdout="ready" if ready else "not_ready")

    monkeypatch.setattr(launcher.subprocess, "run", check)
    assert launcher.pi_route() == "anthropic/claude-sonnet-5-5"
    assert seen == ["github-copilot", "anthropic"]


def test_cursor_is_never_a_pi_route(monkeypatch: pytest.MonkeyPatch) -> None:
    # Pi hands the cursor provider no tools ("Tool not available"), so a
    # session there cannot run a worker, a shell command or an edit
    seen: list[str] = []

    def check(args: list[str], **_kwargs: object) -> Mock:
        seen.append(args[-1])
        return Mock(
            returncode=0, stdout="ready" if args[-1] == "cursor" else "not_ready"
        )

    monkeypatch.setattr(launcher.subprocess, "run", check)
    with pytest.raises(SystemExit):
        launcher.pi_route()
    assert "cursor" not in seen


def test_an_unknown_home_directory_means_no_key_not_a_crash(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    def no_home() -> Path:
        raise RuntimeError("Could not determine home directory.")

    monkeypatch.setattr(launcher.Path, "home", no_home)
    monkeypatch.delenv("TYPESAFE_API_KEY", raising=False)
    monkeypatch.delenv("TYPESAFE_AI_API_KEY", raising=False)
    assert launcher.jev_key() is None


def _hook_shell() -> str:
    """The bash Claude Code runs hook commands with: Git Bash on Windows."""
    if sys.platform != "win32":
        return shutil.which("bash") or "bash"
    # Never a bare "bash" from a native process: System32's WSL bash wins.
    # git may be <root>/cmd/git.exe or <root>/mingw64/bin/git.exe.
    git = shutil.which("git")
    for root in Path(git).resolve().parents if git else []:
        if (root / "bin" / "bash.exe").is_file():
            return str(root / "bin" / "bash.exe")
    pytest.skip("Git for Windows bash.exe not found")


def test_the_worker_hook_command_runs_in_the_hook_shell() -> None:
    # given the command Claude Code is told to run for the worker hook
    command = launcher.hook_command()

    # when the hook shell runs it with an empty payload
    result = subprocess.run(
        [_hook_shell(), "-c", command],
        input="{}",
        capture_output=True,
        text=True,
        timeout=60,
        check=False,
        encoding="utf-8",
        errors="replace",
    )

    # then the hook itself started (it ignores the payload and exits 0)
    assert result.returncode == 0, result.stderr


def test_utf8_stdio_overrides_a_non_utf8_locale() -> None:
    # given a child whose stdio would default to cp932 (Japanese Windows)
    probe = (
        "import sys; sys.path.insert(0, sys.argv[1]); import jev_launch; "
        "jev_launch.use_utf8_stdio(); "
        "sys.stdout.write(sys.stdin.read())"
    )
    text = "日本語のプロンプト ✅"

    # when it echoes UTF-8 bytes from stdin back to stdout
    result = subprocess.run(
        [sys.executable, "-c", probe, str(SCRIPTS)],
        input=text.encode("utf-8"),
        capture_output=True,
        env={**os.environ, "PYTHONIOENCODING": "cp932"},
        check=False,
    )

    # then the text survives both ways
    assert result.returncode == 0, result.stderr.decode("utf-8", "replace")
    assert result.stdout.decode("utf-8") == text


@pytest.mark.parametrize("name", ["jev_claude_hook.py", "jev_codex_exec.py"])
@pytest.mark.parametrize("output_newline", ["\n", "\r\n"], ids=["lf", "crlf"])
def test_stdio_scripts_switch_to_utf8_before_reading(
    name: str, output_newline: str
) -> None:
    probe = r"""
import os, runpy, subprocess, sys
from pathlib import Path
sys.stdout.reconfigure(newline=os.environ["PROBE_NEWLINE"])
sys.path.insert(0, sys.argv[1])
import jev_launch, jev_headroom
text = os.environ["PROBE_TEXT"]
def choose(prompt, *_):
    assert prompt == text, repr(prompt)
    sys.stdout.write(prompt + "\n")
    return ("gpt-6.1-sol", "high")
def run(command, **kwargs):
    assert kwargs["input"] == text
    final = command[command.index("--output-last-message") + 1]
    Path(final).write_text(text, encoding="utf-8")
    return subprocess.CompletedProcess(command, 0)
jev_launch.jev_key = lambda: "fake-key"
jev_launch.choose_effort = lambda prompt, *_: choose(prompt)[1]
jev_launch.choose_codex = choose
jev_headroom.proxy_port = lambda *_args, **_kwargs: None
subprocess.run = run
script = Path(sys.argv[1]) / sys.argv[2]
sys.argv = [str(script)]
runpy.run_path(str(script), run_name="__main__")
"""
    text = "日本語のプロンプト ✅"
    payload = (
        json.dumps(
            {"tool_name": "Agent", "tool_input": {"prompt": text}},
            ensure_ascii=False,
        )
        if name == "jev_claude_hook.py"
        else text
    )
    result = subprocess.run(
        [sys.executable, "-B", "-c", probe, str(SCRIPTS), name],
        input=payload.encode("utf-8"),
        capture_output=True,
        env={
            **os.environ,
            "PYTHONIOENCODING": "cp932",
            "PROBE_TEXT": text,
            "PROBE_NEWLINE": output_newline,
            "JEV_HOOK_LOG": "",
        },
        check=False,
        timeout=30,
    )
    assert result.returncode == 0, result.stderr.decode("utf-8", "replace")
    echoed, output = result.stdout.decode("utf-8").split("\n", 1)
    assert echoed.removesuffix("\r") == text
    if name == "jev_claude_hook.py":
        assert (
            json.loads(output)["hookSpecificOutput"]["updatedInput"]["subagent_type"]
            == "worker-high"
        )
    else:
        assert output == text


def _key_files(
    monkeypatch: pytest.MonkeyPatch,
    home: Path,
    *,
    config: str | None,
    legacy: str | None,
) -> Path:
    """Lay out ~/.config/jev/env and ~/.env under a fake home without a key in env."""
    monkeypatch.setattr(launcher.Path, "home", lambda: home)
    monkeypatch.delenv("TYPESAFE_API_KEY", raising=False)
    monkeypatch.delenv("TYPESAFE_AI_API_KEY", raising=False)
    config_file = home / ".config" / "jev" / "env"
    if config is not None:
        config_file.parent.mkdir(parents=True)
        config_file.write_text(f"TYPESAFE_API_KEY={config}\n", encoding="utf-8")
    if legacy is not None:
        (home / ".env").write_text(f"TYPESAFE_API_KEY={legacy}\n", encoding="utf-8")
    return config_file


def test_the_key_file_under_config_wins(
    monkeypatch: pytest.MonkeyPatch, tmp_path: Path
) -> None:
    # Codex's Windows sandbox grants itself read access to every entry directly
    # under the profile except a fixed list that includes .config, so the key
    # lives there; ~/.env stays readable for machines that have not moved it
    _key_files(monkeypatch, tmp_path, config="new", legacy="old")
    monkeypatch.setattr(launcher, "env_file_is_private", lambda _path: True)
    assert launcher.jev_key() == "new"


def test_home_env_is_read_while_the_config_file_does_not_exist(
    monkeypatch: pytest.MonkeyPatch, tmp_path: Path
) -> None:
    _key_files(monkeypatch, tmp_path, config=None, legacy="old")
    monkeypatch.setattr(launcher, "env_file_is_private", lambda _path: True)
    assert launcher.jev_key() == "old"


def test_a_shared_config_key_file_is_refused_without_falling_back(
    monkeypatch: pytest.MonkeyPatch,
    tmp_path: Path,
    capsys: pytest.CaptureFixture[str],
) -> None:
    config_file = _key_files(monkeypatch, tmp_path, config="new", legacy="old")
    monkeypatch.setattr(
        launcher, "env_file_is_private", lambda path: path != config_file
    )
    assert launcher.jev_key() is None
    assert "~/.config/jev/env" in capsys.readouterr().err
