"""Unit tests for the PreToolUse hook ROOT_AGENTS_hooks_block-secrets.sh.

The hook receives Write|Edit tool input as JSON on stdin and blocks (exit 2)
when the written content looks like a live credential. It is deliberately a
minimal defense-in-depth net — the primary wall is a real secret scanner in
CI — but the shapes it does claim to catch must actually be caught.

Token fixtures are assembled by concatenation so this file never contains a
contiguous credential shape itself (otherwise the very hook under test —
and any real secret scanner — would flag the test file).
"""

import json
import os
import shutil
import subprocess
from pathlib import Path

import pytest
from _bash_hook import run_bash

HOOK = Path(__file__).resolve().parents[2] / "ROOT_AGENTS_hooks_block-secrets.sh"

EXIT_ALLOW = 0
EXIT_BLOCK = 2

pytestmark = pytest.mark.skipif(
    shutil.which("bash") is None or shutil.which("jq") is None,
    reason="hook needs bash + jq on PATH",
)


def _write(content: str, **env: str) -> subprocess.CompletedProcess[str]:
    payload = json.dumps({"tool_input": {"file_path": "config.py", "content": content}})
    return run_bash(
        HOOK,
        cwd=HOOK.parent,
        input=payload,
        capture_output=True,
        text=True,
        check=False,
        env={**os.environ, **env},
    )


def _run_hook(content: str) -> int:
    return _write(content).returncode


@pytest.mark.parametrize(
    "token",
    [
        # pre-existing shapes (pin)
        "sk-" + "abcdefghijklmnopqrstu123",
        "ghp_" + "a" * 36,
        "AKIA" + "A" * 16,
        "-----BEGIN RSA " + "PRIVATE KEY-----",
        # Slack bot/user tokens
        "xoxb-" + "1234567890-abcDEF123456",
        "xoxp-" + "9876543210-zyxWVU987654",
        # GitLab personal access tokens
        "glpat-" + "x" * 20,
        # Google API keys
        "AIza" + "B" * 35,
        # Tailscale keys, and the short made-up ones that GitHub reports as well
        "tskey-auth-" + "k" + "a" * 16 + "-" + "b" * 32,
        "tskey-api-" + "abcd-abcd",
        # Modern provider keys carry '-'/'_' in the body, so the legacy
        # alnum-only sk- class missed them (observed: all three slipped through).
        # Anthropic — our own ecosystem's key shape.
        "sk-ant-" + "api03-" + "A" * 80,
        # OpenAI project/service/admin scoped keys (current default format).
        "sk-proj-" + "T3BlbkFJ" + "a" * 40,
        "sk-svcacct-" + "b" * 40,
        # GitHub fine-grained personal access token.
        "github_pat_" + "1" * 22 + "_" + "c" * 59,
    ],
)
def test_credential_shapes_are_blocked(token: str) -> None:
    # Once, on a Windows runner, the guard let one of these through, and nothing
    # said why (issue 863). So bash traces each command here: a failure shows
    # whether the input came in empty or grep saw no text.
    result = _write(f"value = '{token}'", SHELLOPTS="xtrace")
    assert result.returncode == EXIT_BLOCK, result.stderr


@pytest.mark.parametrize(
    "content",
    [
        "plain configuration text, nothing secret",
        # prefixes alone (or too-short tails) must not false-trigger
        "the slack token prefix is xoxb- followed by the workspace id",
        # word-shaped placeholders are docs, not tokens (real ones are digit-led)
        "Set SLACK_TOKEN to xoxb-your-token-here in .env",
        "export SLACK_BOT_TOKEN=xoxb-replace-me-with-real-token",
        "set GITLAB_TOKEN to your glpat- token from the UI",
        "AIzaSyExample is far too short to be a real key",
        "doc: AWS access key ids start with AKIA",
        "a Tailscale auth key starts with tskey-auth-, an API key with tskey-api-",
        # Hyphenated English prose must not trip the broadened sk- classes:
        # only the sk-ant-/sk-proj-/sk-svcacct-/sk-admin- prefixes are credentials.
        "the desk-assignment-rotation-schedule needs an owner",
        "review the risk-assessment-framework-rollout-plan this week",
    ],
)
def test_benign_content_is_allowed(content: str) -> None:
    assert _run_hook(content) == EXIT_ALLOW


def test_secret_via_notebook_new_source_is_blocked() -> None:
    """NotebookEdit carries the written cell text in new_source, not
    content/new_string. The guard must read it too, or secrets pasted into a
    notebook cell slip past the Write|Edit net."""
    secret = "sk-ant-" + "api03-" + "A" * 80
    payload = json.dumps({"tool_input": {"new_source": f"key = '{secret}'"}})
    result = run_bash(
        HOOK,
        cwd=HOOK.parent,
        input=payload,
        capture_output=True,
        text=True,
        check=False,
    )
    assert result.returncode == EXIT_BLOCK


# A large write must not slip past the guard. The guard used to pipe the content
# into `grep -q`, which exits at the first match; when more than a pipe buffer of
# content followed the secret, the writer died of SIGPIPE and pipefail turned the
# match into "no match", so the write went through (measured: a key followed by
# 256 KiB passed every time, by 32 KiB was blocked).
@pytest.mark.parametrize(
    "content",
    [
        pytest.param("sk-" + "a" * 20 + "\n" + "x" * (1 << 20), id="key-then-1MiB"),
        pytest.param("x" * (1 << 20) + "\n" + "sk-" + "a" * 20, id="1MiB-then-key"),
        pytest.param(
            "x" * (512 << 10) + "\nAKIA" + "A" * 16 + "\n" + "x" * (512 << 10),
            id="key-in-the-middle",
        ),
    ],
)
def test_a_secret_in_a_large_write_is_blocked(content: str) -> None:
    assert _run_hook(content) == EXIT_BLOCK


# The guard used to hand the content to grep. A grep that gets no input answers
# as one that finds nothing, so the guard let the write through.
def test_a_secret_is_blocked_where_grep_gets_no_input(tmp_path: Path) -> None:
    # given a grep that answers as one without input
    grep = tmp_path / "grep"
    grep.write_text("#!/bin/sh\nexit 1\n", encoding="utf-8", newline="\n")
    grep.chmod(0o755)
    path = os.pathsep.join([str(tmp_path), os.environ["PATH"]])
    # when a key is written
    result = _write("value = 'sk-svcacct-" + "b" * 40 + "'", PATH=path)
    # then the guard still blocks
    assert result.returncode == EXIT_BLOCK, result.stderr
