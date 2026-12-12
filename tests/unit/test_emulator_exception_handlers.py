"""Keep exception handling in helpers, not emulator unit tests."""

import ast
from pathlib import Path


def _handlers(source: str) -> list[int]:
    return [
        node.lineno
        for test in ast.walk(ast.parse(source))
        if isinstance(test, (ast.FunctionDef, ast.AsyncFunctionDef))
        and test.name.startswith("test_")
        for node in ast.walk(test)
        if isinstance(node, (ast.Try, ast.TryStar)) and node.handlers
    ]


def test_handlers_distinguish_cleanup_from_recovery():
    assert _handlers("""
def helper():
    try: work()
    except OSError: retry()

async def test_example():
    with pytest.raises(ValueError): work()
    try:
        if ready:
            try: work()
            except* ValueError: retry()
    finally: cleanup()
""") == [10]


def test_emulator_unit_tests_do_not_catch_exceptions():
    root = Path(__file__).resolve().parents[2] / "emulator/tests"
    sources = [
        p for p in root.rglob("test_*.py") if "e2e" not in p.relative_to(root).parts
    ]
    assert sources
    assert not [
        f"{path}:{line}"
        for path in sources
        for line in _handlers(path.read_text(encoding="utf-8"))
    ]
