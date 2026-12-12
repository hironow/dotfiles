"""Run the shipped plugin commands from disposable consumer projects."""

import json
import os
import shutil
import subprocess
import sys
from pathlib import Path

import pytest

PLUGINS = Path(__file__).resolve().parents[2] / "plugins"
pytestmark = pytest.mark.skipif(os.name == "nt", reason="POSIX plugin command boundary")


def invoke(root, args, **env):
    return subprocess.run(
        args,
        cwd=root,
        check=False,
        capture_output=True,
        timeout=30,
        env={**os.environ, **env},
    )


@pytest.fixture
def design(tmp_path):
    shutil.copytree(PLUGINS / "autodesign/scripts", tmp_path / "scripts")
    real = shutil.which("bun")
    if not real:
        pytest.skip("evaluator JS requires Bun")
    fake = tmp_path / "bun"
    fake.write_text(
        '#!/bin/sh\nif [ "$1" = x ]; then printf "%s" "$REPORT"; exit "$STATUS"; fi\nexec "$REAL_BUN" "$@"\n',
        encoding="utf-8",
    )
    fake.chmod(0o755)

    def run(name, target, report="", status=0):
        return invoke(
            tmp_path,
            ["bash", f"scripts/evaluators/{name}.sh", target],
            REPORT=json.dumps(report),
            STATUS=str(status),
            REAL_BUN=real,
            PATH=f"{tmp_path}:{os.environ['PATH']}",
            BUN_CONFIG_NO_INSTALL="1",
        )

    return run


@pytest.mark.parametrize(
    ("name", "status", "report", "expected"),
    [
        ("structure", 0, [], b"structure_score: 100"),
        ("structure", 2, [{"type": "error"}], b"structure_score: 95"),
        ("structure", 23, [], None),
        ("structure", 0, {}, None),
        ("structure", 2, [], None),
        ("html-validate", 0, [{"messages": []}], b"validation_errors: 0"),
        (
            "html-validate",
            1,
            [{"messages": [{"severity": 2}]}],
            b"validation_errors: 1",
        ),
        ("html-validate", 1, [], None),
        ("html-validate", 23, [], None),
        ("html-validate", 0, {}, None),
    ],
)
def test_tool_failure_is_not_a_finding_count(design, name, status, report, expected):
    result = design(name, "https://example.invalid/", report, status)
    if expected is None:
        assert result.returncode and result.stderr and not result.stdout
    else:
        assert result.returncode == 0, result.stderr
        assert expected in result.stdout.splitlines()


def test_lighthouse_uses_own_listener_and_validates_four_scores(design, tmp_path):
    page = tmp_path / "reader's page.html"
    page.write_text("served fixture", encoding="utf-8")
    cli = tmp_path / "node_modules/lighthouse/cli/index.js"
    missing = design("lighthouse", page.name)
    assert missing.returncode and not missing.stdout and not cli.exists()
    cli.parent.mkdir(parents=True)
    cli.write_text(
        'const res = await fetch(process.argv[2]); if (await res.text() !== "served fixture") process.exit(17); console.log(JSON.stringify({categories:Object.fromEntries(["accessibility","performance","best-practices","seo"].map(k=>[k,{score:0}]))}));',
        encoding="utf-8",
    )
    ok = design("lighthouse", page.name)
    assert ok.returncode == 0 and ok.stdout.strip() == b"lighthouse_avg: 0", ok.stderr
    for code in ['console.log("{}")', "process.exit(17)"]:
        cli.write_text(code, encoding="utf-8")
        failed = design("lighthouse", page.name)
        assert failed.returncode and failed.stderr and not failed.stdout


def test_text_evaluators_preserve_failure_and_quoted_filename(design, tmp_path):
    for package, source in {
        "jsdom": "exports.JSDOM=class {window={document:{cloneNode(){return {}}}}}",
        "@mozilla/readability": "exports.isProbablyReaderable=()=>false;exports.Readability=class {parse(){return null}}",
        "cheerio": "exports.load=()=>()=>({each(){}})",
    }.items():
        target = tmp_path / "node_modules" / package / "index.js"
        target.parent.mkdir(parents=True)
        target.write_text(source, encoding="utf-8")
    page = tmp_path / "reader's page.html"
    for name, metric in [
        ("readability", b"aeo_score: 0"),
        ("completeness", b"completeness_score: 100"),
    ]:
        missing = design(name, "not-found.html")
        assert missing.returncode and missing.stderr and not missing.stdout
        page.write_text("<p>text</p>", encoding="utf-8")
        ok = design(name, page.name)
        assert ok.returncode == 0 and ok.stdout.strip() == metric, ok.stderr
    rejected = design("completeness", "https://example.invalid/")
    assert rejected.returncode and not rejected.stdout


@pytest.mark.parametrize("regressing_category", ["first", "second"])
def test_iteration_compares_both_files_and_rejects_incomplete_scan(
    tmp_path, regressing_category
):
    cli = tmp_path / "copied plugin" / "scan-iteration"
    shutil.copytree(PLUGINS / "autoreview/scripts/scan-iteration", cli)

    def git(*args):
        subprocess.run(
            [
                "git",
                "-c",
                "commit.gpgsign=false",
                "-c",
                "user.name=Test",
                "-c",
                "user.email=test@example.invalid",
                *args,
            ],
            cwd=tmp_path,
            check=True,
            capture_output=True,
        )

    git("init", "-q")
    for name in ("first", "second"):
        rules = tmp_path / "rules" / name
        rules.mkdir(parents=True)
        (rules / "r.yaml").write_text("fixture", encoding="utf-8")
    for file in ("a.py", "b.py", "c.py"):
        (tmp_path / file).write_text(
            "first first" if file == "a.py" else "", encoding="utf-8"
        )
    git("add", ".")
    git("commit", "-qm", "base")
    fake = tmp_path / "semgrep"
    fake.write_text(
        f'#!{sys.executable}\nimport os,sys,json,pathlib\nargs=sys.argv;cat=pathlib.Path(args[args.index("--config")+1]).name;files=args[args.index("--")+1:];print(json.dumps({{"version":"1","errors":["partial"] if os.getenv("FAIL") else [],"paths":{{"scanned":files}},"results":[{{"path":f,"check_id":"rule","start":{{"line":3}},"extra":{{"message":"fix"}}}} for f in files for _ in range(pathlib.Path(f).read_text(encoding="utf-8").count(cat))]}}))\n',
        encoding="utf-8",
    )
    fake.chmod(0o755)

    def scan(*opts, **env):
        return invoke(
            tmp_path,
            [
                "go",
                "-C",
                str(cli),
                "run",
                "-mod=readonly",
                ".",
                "--root",
                str(tmp_path),
                "--rules",
                "rules",
                *opts,
                "first",
                "a.py",
                "b.py",
            ],
            PATH=f"{tmp_path}:{os.environ['PATH']}",
            **env,
        )

    raw = scan()
    assert raw.returncode == 0, raw.stderr
    findings = json.loads(raw.stdout)["primary_findings"]
    assert len(findings) == 2
    assert findings[0] == {
        "path": "a.py",
        "check_id": "rule",
        "start": {"line": 3},
        "extra": {"message": "fix"},
    }
    base = tmp_path / "baseline"
    base.write_bytes(raw.stdout)
    (tmp_path / "a.py").write_text("", encoding="utf-8")
    (tmp_path / "b.py").write_text(regressing_category, encoding="utf-8")
    git("commit", "-qam", "two files")
    checked = scan("--before", str(base))
    assert json.loads(checked.stdout) == {
        "before": 2,
        "after": 0,
        "decision": "revert",
        "regressions": [[regressing_category, "b.py"]],
    }
    failed = scan("--before", str(base), FAIL="1")
    assert failed.returncode and not failed.stdout
    (tmp_path / "c.py").write_text("outside", encoding="utf-8")
    git("commit", "-qam", "extra")
    extra = scan("--before", str(base))
    assert extra.returncode and not extra.stdout
