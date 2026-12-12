"""Run the same isolated imports as the Python mutation runner."""

import subprocess
import sys
from pathlib import Path

import pytest


@pytest.mark.parametrize(
    "source",
    [
        "import re as regex",
        'import re\ndef f(re): return re.compile("x")',
        "import re\ndef re(): pass",
        "import re\nclass re: pass",
        "import re\nimport math as re",
        "import re\ntry: pass\nexcept Exception as re: pass",
        "import re\nmatch data:\n    case re: pass",
        "from collections.abc import Mapping\ndef f[Mapping](x: Mapping): pass",
        "from re import purge",
        "import re\nf = re.compile",
        "import re\nre.purge()",
        "import re\nre.compile(pattern)",
        "import re\nimport re",
        "from collections.abc import Callable",
        "from collections.abc import Mapping as Alias",
        "from collections.abc import Mapping\nvalue = Mapping",
        "from collections.abc import Mapping\ndef f(x: Mapping()): pass",
    ],
)
def test_import_exceptions_only_allow_annotations_and_literal_regexes(
    tmp_path, monkeypatch, source
):
    monkeypatch.syspath_prepend(str(Path(__file__).resolve().parents[2] / "scripts"))
    import cli_boundary as gate

    path = tmp_path / "core.py"
    path.write_text(source, encoding="utf-8")
    with pytest.raises(ValueError, match="core.py"):
        gate.check_python_imports(path)


ROOT = Path(__file__).resolve().parents[2]


def test_python_decisions_run_without_checkout_imports(tmp_path, monkeypatch):
    monkeypatch.syspath_prepend(str(ROOT / "scripts"))
    import cli_boundary as gate

    snapshot = tmp_path / "snapshot"
    gate.stage_python(snapshot)
    assert gate.PYTHON_TESTS == {
        "doctor_lines": "doctor_lines",
        "jev_core": "jev_core",
        "agent_hook_policy": "agent_hook_plan",
        "agent_hook_codex_policy": "agent_hook_codex_plan",
    }
    assert set(gate.PYTHON_ADAPTERS) == {
        "doctor_output",
        "jev_launch",
        "jev_claude_hook",
        "jev_codex_exec",
        "agent_hook_plan",
        "agent_hook_codex_plan",
    }
    expected = {
        *gate.PYTHON_TESTS.values(),
        "jev_launch",
        "jev_claude_hook",
        "jev_codex_exec",
    }
    assert {file.stem for file in (snapshot / "tests/unit").glob("test_*.py")} == {
        f"test_{name}" for name in expected
    }
    assert not list(snapshot.rglob("*.pyc"))
    for name in ("conftest.py", "_checkout_guard.py"):
        assert (snapshot / "tests/unit" / name).is_file()
    subprocess.run(
        [
            sys.executable,
            "-I",
            "-B",
            "-m",
            "pytest",
            "-q",
            "-p",
            "no:cacheprovider",
            "tests/unit",
        ],
        cwd=snapshot,
        env=gate.python_env(),
        check=True,
    )
