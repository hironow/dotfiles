"""Functional core of the Jev launchers: pure decisions, no I/O.

The imperative shells (jev_launch.py, and the Claude hook built on it) own every
side effect: environment, files, network, subprocesses. Everything here takes
its data as arguments and returns a value, so it is tested without mocks.
"""

import math
import re
from collections.abc import Iterable, Mapping, Sequence
from dataclasses import dataclass

JEV_URL = "https://api.typesafe.ai/v1/systemone"
SONNET = "claude-sonnet-5-5"
# Other subscriptions first, then the Claude Code subscription (kept for last so it is
# left for Claude Code itself), then the metered route. The Pi extension uses the same
# order if a provider reports a usage limit during the session. Cursor is not a route:
# Pi hands that provider no tools ("Tool not available"), so a session there cannot
# launch a worker, run a command or edit a file.
PI_ROUTES = (
    ("github-copilot", "claude-sonnet-5.5"),
    ("anthropic", "claude-sonnet-5-5"),
    ("openrouter", "anthropic/claude-sonnet-5.5"),
)


# Sonnet 5.5 coding guidance: medium for well-specified work, high for harder
# work. Reserve xhigh/max until a workload-specific evaluation proves a gain.
# Jev answers atomic questions (docs.typesafe.ai): a Score for how hard the task
# is and a Noul for strict structure. This code combines them; thresholds live here.
def _questions() -> dict[str, dict[str, object]]:
    return {
        "difficulty": {
            "type": "score",
            "instructions": "How demanding is this coding-agent task for the model that performs it?",
            "criteria": [
                "Small, well-specified change or lookup with a clear finish line, such as a rename, a typo, or running one command.",
                "Routine multi-step engineering with a known approach, such as adding a test, a simple feature, or a focused bug fix.",
                "Hard or open-ended engineering: unclear cause, cross-cutting design, many files or services, migrations, or long-running multistep tool use.",
            ],
        },
        "strict_structure": {
            "type": "noul",
            "instructions": "Does the task require producing strictly structured output, such as a JSON schema, a typed contract, or a machine-checked format, where a formatting mistake would break a consumer?",
        },
    }


HARD_SCORE = 1.5  # Nearest level is the top of the three-level difficulty scale.
STRICT_STRUCTURE = 0.7  # Acting on a false yes costs thinking tokens, so lean high.
CONFIDENCE_FLOOR = 0.5  # Below this Jev is saying "I don't know"; keep the default.
SESSION_RULES = (
    "The host selected the model and effort before this session. Keep both fixed; "
    "Pi may switch only to an approved Sonnet 5.5 provider on a usage limit. "
    "The host owns permissions and approvals. Follow existing repository rules, "
    "including mandatory independent plan review. Give any required reviewer "
    "the task, applicable files, limits, and completion criteria; report evidence. "
    "Complete the requested work, run a relevant check, then report and stop."
)


def _number(value: object) -> float | None:
    if isinstance(value, bool) or not isinstance(value, int | float):
        return None
    try:
        number = float(value)
    except OverflowError:
        return None
    return number if math.isfinite(number) else None


def effort_from_answers(answers: dict[str, object]) -> str:
    """Compose Jev's typed answers into an effort; anything unusable means medium."""
    structure = answers.get("strict_structure")
    noul = _number(structure.get("noul")) if isinstance(structure, dict) else None
    if noul is not None and noul >= STRICT_STRUCTURE:
        return "high"
    difficulty = answers.get("difficulty")
    if not isinstance(difficulty, dict):
        return "medium"
    score = _number(difficulty.get("score"))
    confidence = _number(difficulty.get("confidence"))
    if score is None or confidence is None or confidence < CONFIDENCE_FLOOR:
        return "medium"
    return "high" if score >= HARD_SCORE else "medium"


def _request(task: str, questions: dict[str, dict[str, object]]) -> dict[str, object]:
    return {"model": "jev-latest", "state": task[:8000], "questions": questions}


def build_request_body(task: str) -> dict[str, object]:
    return _request(task, _questions())


USAGE = """Usage: jev_launch.py {claude|pi} 'task description'
       jev_launch.py {claude|pi} -c|--continue ['prompt']
       jev_launch.py claude -r|--resume [session] ['prompt']
       jev_launch.py pi -r|--resume ['prompt']"""
# The hosts' own session flags, spelled as each host spells them. Only Claude
# Code's --resume takes a value (a session id, or a search term for its picker).
SESSION_FLAGS = ("-c", "--continue", "-r", "--resume")


@dataclass(frozen=True)
class Launch:
    """What the user asked for: the host, the prompt, and the host's flags that
    pick an earlier session (empty for a new one)."""

    host: str
    prompt: str
    resume: tuple[str, ...] = ()


def parse_args(argv: list[str]) -> Launch:
    """Read the launcher's arguments; raise ValueError with the message to show."""
    if len(argv) < 2 or argv[0] not in {"claude", "pi"}:
        raise ValueError(USAGE)
    host, first, rest = argv[0], argv[1], argv[2:]
    if first in SESSION_FLAGS or first.startswith("--resume="):
        return _resumed(host, first, rest)
    task = " ".join(argv[1:]).strip()
    if not task:
        raise ValueError("Give the task up front so Jev can select an effort profile.")
    return Launch(host, task)


def _resumed(host: str, flag: str, words: list[str]) -> Launch:
    """A resumed session, read the way the host reads its own flags."""
    value = None
    if flag.startswith("--resume="):
        value = flag.removeprefix("--resume=")
        if host != "claude" or not value:
            raise ValueError(USAGE)
    flag = "--continue" if flag in ("-c", "--continue") else "--resume"
    takes_value = host == "claude" and flag == "--resume" and value is None
    if takes_value and words and not words[0].startswith("-"):
        value, words = words[0], words[1:]
    prompt = " ".join(words).strip()
    if prompt.startswith("-"):
        option = prompt.split()[0]
        raise ValueError(
            f"{option}: only -c/--continue and -r/--resume reach the host; "
            f"run {host} directly for other options.\n{USAGE}"
        )
    return Launch(host, prompt, (flag, value) if value else (flag,))


def build_command(
    host: str,
    task: str,
    effort: str,
    model: str,
    extra: Sequence[str] = (),
    *,
    resume: Sequence[str] = (),
) -> list[str]:
    """The host's argv; a resumed session without a prompt gets no positional."""
    flag = "--effort" if host == "claude" else "--thinking"
    return [
        host,
        "--model",
        model,
        flag,
        effort,
        "--append-system-prompt",
        SESSION_RULES,
        *extra,
        *resume,
        *([task] if task else []),
    ]


# ---- Claude Code workers ----
# Claude Code fixes a subagent's effort in its definition; the Agent tool takes no
# effort argument. So each effort gets a definition, and a PreToolUse hook swaps
# the launch onto the one Jev picked. Both are injected with --settings/--agents,
# so only a j-cc session is affected.
_WORKER_PROMPT = (
    "You are a worker agent inside a coding session. Complete the delegated task "
    "fully with the tools available. Report what you changed or found, with "
    "evidence such as the commands you ran and their results. Do not ask the user "
    "questions; state assumptions instead."
)


def worker_agents() -> dict[str, dict[str, str]]:
    return {
        f"worker-{effort}": {
            "description": f"General-purpose worker running at {effort} effort",
            "prompt": _WORKER_PROMPT,
            "model": "inherit",
            "effort": effort,
        }
        for effort in ("medium", "high")
    }


REWRITABLE_TYPES = frozenset({"general-purpose", "worker", ""})


def plan_agent_rewrite(tool_input: Mapping[str, object], effort: str) -> dict | None:
    """The Agent input to run instead, or None to leave the launch alone.

    Only default workers move; a named specialist or an explicit model stays as the
    caller chose it. updatedInput replaces the whole input, so copy every field.
    """
    if not isinstance(tool_input.get("prompt"), str) or tool_input.get("model"):
        return None
    if str(tool_input.get("subagent_type") or "") not in REWRITABLE_TYPES:
        return None
    return {**tool_input, "subagent_type": f"worker-{effort}"}


def hook_output(updated_input: Mapping[str, object]) -> dict:
    """No permissionDecision: the rewrite must not skip any approval prompt."""
    return {
        "hookSpecificOutput": {
            "hookEventName": "PreToolUse",
            "updatedInput": dict(updated_input),
        }
    }


def claude_settings(hook_command: str) -> dict:
    return {
        "hooks": {
            "PreToolUse": [
                {
                    "matcher": "Agent|Task",
                    "hooks": [
                        {"type": "command", "command": hook_command, "timeout": 15}
                    ],
                }
            ]
        }
    }


def build_env(
    environ: Mapping[str, str],
    host: str,
    key: str | None,
    extension_ready: bool,
    codex_agents_ready: bool = False,
) -> dict[str, str]:
    """The child's environment. Neither agent gets the Jev secret in its env."""
    env = {
        name: value
        for name, value in environ.items()
        if name not in {"TYPESAFE_API_KEY", "TYPESAFE_AI_API_KEY"}
    }
    if host == "pi":
        env["JEV_ROUTED_SESSION"] = "1"
        if key and extension_ready:
            # Consumed and removed by the extension at load; bash tool and child
            # sessions never see it. Absent extension, the key stays out of Pi.
            env["JEV_KEY_HANDOFF"] = key
        if codex_agents_ready:
            env["JEV_CODEX_AGENTS"] = "1"
    else:
        env.setdefault("RUNOPS_ACTOR_TYPE", "ai-agent")
    return env


# ---- Codex workers: pick a gpt-6 model and its reasoning effort ----
# OpenAI's guidance (learn.chatgpt.com/docs/models, 2026-09-29): GPT-6.1 Sol has
# near-Astra performance for complex, repeated or long-running work at a lower cost, so
# it is the default for complex coding. Keep Astra for the most demanding end-to-end
# work (start at low); Luna suits clear, repeatable tasks (start at high). Astra costs
# far more than Sol, so it needs a confident "hard and end to end" read.
def _codex_questions() -> dict[str, dict[str, object]]:
    return {
        **_questions(),
        "well_scoped": {
            "type": "noul",
            "instructions": "Is this a specific, repeatable task where a good result is easy to recognize, such as extraction, classification, transformation, a structured summary, or a focused code change?",
        },
        "end_to_end": {
            "type": "noul",
            "instructions": "Does the task span many steps across code, tools, applications or research, and need sustained judgment to reach a complete result?",
        },
    }


WELL_SCOPED = 0.7
END_TO_END = 0.7
ASTRA_CONFIDENCE = 0.8
CODEX_DEFAULT = ("gpt-6.1-sol", "medium")
# A strict format means a slip breaks a consumer: one step up where there is room.
CODEX_SANDBOXES = ("read-only", "workspace-write")
CODEX_AGENT_TYPES = frozenset({"codex:codex-rescue", "codex-rescue"})


def build_codex_request_body(task: str) -> dict[str, object]:
    return _request(task, _codex_questions())


def _noul(answers: Mapping[str, object], name: str) -> float:
    answer = answers.get(name)
    value = _number(answer.get("noul")) if isinstance(answer, dict) else None
    return -1.0 if value is None else value


def codex_from_answers(answers: Mapping[str, object]) -> tuple[str, str]:
    """(model, effort) for a Codex worker; anything unusable means Sol at medium."""
    difficulty = answers.get("difficulty")
    score = _number(difficulty.get("score")) if isinstance(difficulty, dict) else None
    confidence = (
        _number(difficulty.get("confidence")) if isinstance(difficulty, dict) else None
    )
    step_up = {("gpt-6.1-sol", "medium"): "high", ("gpt-6-astra", "low"): "medium"}
    choice = CODEX_DEFAULT
    if score is not None and confidence is not None and confidence >= CONFIDENCE_FLOOR:
        if score >= HARD_SCORE:
            hard_and_sure = (
                _noul(answers, "end_to_end") >= END_TO_END
                and confidence >= ASTRA_CONFIDENCE
            )
            choice = (
                ("gpt-6-astra", "low") if hard_and_sure else ("gpt-6.1-sol", "high")
            )
        elif _noul(answers, "well_scoped") >= WELL_SCOPED:
            choice = ("gpt-6-luna", "high")
    if _noul(answers, "strict_structure") >= STRICT_STRUCTURE and choice in step_up:
        choice = (choice[0], step_up[choice])
    return choice


def build_codex_exec_command(
    model: str,
    effort: str,
    sandbox: str,
    final_message_path: str,
    base_url: str | None = None,
) -> list[str]:
    """`codex exec` the way pi-subagents' own adapter runs it, plus the model and effort.

    base_url routes the run through a proxy. --ignore-user-config leaves only the
    command line to set it, and this config key (not OPENAI_BASE_URL alone) is
    what moves ChatGPT-login traffic.
    """
    if sandbox not in CODEX_SANDBOXES:
        raise ValueError(f"sandbox must be one of {CODEX_SANDBOXES}")
    routing = ["-c", f'openai_base_url="{base_url}"'] if base_url else []
    return [
        "codex",
        "exec",
        "--json",
        "--color",
        "never",
        "--ephemeral",
        "--ignore-user-config",
        "--ignore-rules",
        "--skip-git-repo-check",
        "-s",
        sandbox,
        "-m",
        model,
        "-c",
        f'model_reasoning_effort="{effort}"',
        "-c",
        'approval_policy="never"',
        *routing,
        "--output-last-message",
        final_message_path,
        "-",
    ]


_EXPLICIT_CODEX_FLAG = re.compile(r"(?:^|\s)--(?:model|effort)(?:[=\s]|$)")


def plan_codex_rewrite(
    tool_input: Mapping[str, object], model: str, effort: str
) -> dict | None:
    """The Agent input that hands `codex:codex-rescue` a model and effort, or None.

    The plugin's wrapper forwards `--model`/`--effort` written in the request, so the
    flags go in front of the prompt. Anything the caller already chose wins.
    """
    prompt = tool_input.get("prompt")
    if tool_input.get("subagent_type") not in CODEX_AGENT_TYPES:
        return None
    if not isinstance(prompt, str) or _EXPLICIT_CODEX_FLAG.search(prompt):
        return None
    return {**tool_input, "prompt": f"--model {model} --effort {effort} {prompt}"}


# Who may hold access to the key file on Windows besides the user: SYSTEM and the
# local Administrators group, which every file in a default profile grants.
WINDOWS_TRUSTED_SIDS = frozenset({"S-1-5-18", "S-1-5-32-544"})


def key_in(text: str) -> str | None:
    """The TYPESAFE_API_KEY a key file sets, read as data (never sourced)."""
    for line in text.splitlines():
        if "=" in line:
            name, value = line.split("=", 1)
            if name.removeprefix("export ").strip() == "TYPESAFE_API_KEY":
                return value.strip().strip("\"'") or None
    return None


def codex_sandbox(argv: list[str]) -> str:
    """Functional core: the requested sandbox, read-only by default."""
    if not argv:
        return "read-only"
    if len(argv) == 2 and argv[0] == "--sandbox" and argv[1] in CODEX_SANDBOXES:
        return argv[1]
    raise ValueError(
        f"usage: jev_codex_exec.py [--sandbox {'|'.join(CODEX_SANDBOXES)}]"
    )


@dataclass(frozen=True)
class Decision:
    output: dict
    record: dict  # evidence for the live verification; never the prompt or the key


@dataclass(frozen=True)
class WorkerRequest:
    tool_input: dict
    codex: bool


def worker_request(payload: object) -> WorkerRequest | None:
    if not isinstance(payload, dict) or payload.get("tool_name") not in {
        "Agent",
        "Task",
    }:
        return None
    tool_input = payload.get("tool_input")
    if not isinstance(tool_input, dict):
        return None
    # A cheap shape check first, so calls that will not move never reach Jev.
    if plan_codex_rewrite(tool_input, "", "") is not None:
        return WorkerRequest(tool_input, True)
    if plan_agent_rewrite(tool_input, "medium") is not None:
        return WorkerRequest(tool_input, False)
    return None


def worker_decision(
    request: WorkerRequest, effort: str, model: str | None = None
) -> Decision | None:
    tool_input = request.tool_input
    if model is not None:
        updated = plan_codex_rewrite(tool_input, model, effort)
        record = {"kind": "codex-rescue", "model": model, "effort": effort}
    else:
        updated = plan_agent_rewrite(tool_input, effort)
        record = {
            "effort": effort,
            "from": tool_input.get("subagent_type") or "general-purpose",
            "to": f"worker-{effort}",
        }
    return Decision(hook_output(updated), record) if updated else None


def wire_workers(launch: Launch) -> bool:
    # A resumed Claude Code session reads no --agents but keeps the --settings
    # hook, which would then move every Agent launch onto a worker type that
    # does not exist. So a resumed session gets neither.
    return launch.host == "claude" and not launch.resume


def provider_ready(returncode: int, output: str) -> bool:
    return returncode == 0 and output.strip() == "ready"


def private_mode(owner: int, user: int, mode: int) -> bool:
    return owner == user and not mode & 0o077


def private_acl(sids: list[str]) -> bool:
    return len(sids) >= 2 and windows_acl_is_private(sids[0], sids[1], sids[2:])


def windows_acl_is_private(
    user_sid: str, owner_sid: str, allowed_sids: Iterable[str]
) -> bool:
    """The Windows analogue of 0600: only the user (and the OS) own or read it.

    A foreign owner could rewrite the ACL, so ownership counts as access.
    """
    trusted = WINDOWS_TRUSTED_SIDS | {user_sid}
    # OWNER RIGHTS names the actual owner, not another trusted principal.
    # Keep the owner check separate: a foreign owner still controls the ACL.
    return (
        owner_sid in trusted
        and {owner_sid if sid == "S-1-3-4" else sid for sid in allowed_sids} <= trusted
    )
