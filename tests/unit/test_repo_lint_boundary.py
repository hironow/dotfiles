"""The symbol preflight and the process granted package exceptions see the same module."""

from __future__ import annotations

import hashlib
import importlib
import os
import shutil
import subprocess
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[2]


@pytest.fixture(scope="module")
def binaries(tmp_path_factory):
    tmp = tmp_path_factory.mktemp("boundary-binaries")
    go = shutil.which("go")
    assert go
    ext = ".exe" if os.name == "nt" else ""
    lint, spy = tmp / ("lint" + ext), tmp / ("spy" + ext)
    # The ordinary CI shard can have an older Go launcher. Only the fixture
    # build may select the module's toolchain; the boundary runs offline.
    module = ROOT / "tools/repo-lint"
    env = {**os.environ, "GOWORK": "off", "GOFLAGS": "", "GOTOOLCHAIN": "auto"}
    subprocess.run(
        [go, "build", "-o", lint, "."],
        cwd=module,
        env=env,
        check=True,
    )
    source = tmp / "spy.go"
    source.write_text(
        """package main
import("flag";"os";"path/filepath";"slices";"strings")
func main(){mod:=flag.String("module","","");flag.String("go","","");flag.String("decisions","","");var allowed []string;flag.Func("allow-import","",func(s string)error{allowed=append(allowed,s);return nil});flag.Func("core","",func(string)error{return nil});flag.Func("shell","",func(string)error{return nil});flag.Parse()
 if !slices.Equal(allowed,[]string{"go/version","html"})||os.Getenv("GOWORK")!="off"||strings.Contains(os.Getenv("GOFLAGS"),"overlay"){os.Exit(31)}
 b,err:=os.ReadFile(filepath.Join(*mod,"internal","rules","new.go"));if err!=nil{panic(err)};if err=os.WriteFile(os.Getenv("GATE_RECEIPT"),append([]byte(*mod+"\\n"),b...),0600);err!=nil{panic(err)} }
""",
        encoding="utf-8",
    )
    subprocess.run([go, "build", "-o", spy, source], cwd=module, env=env, check=True)
    return lint, spy, Path(go), hashlib.sha256(spy.read_bytes()).hexdigest()


def test_preflight_controls_checker_launch(tmp_path, monkeypatch, binaries):
    monkeypatch.syspath_prepend(str(ROOT / "scripts"))
    check_repo_lint = importlib.import_module("cli_boundary").check_repo_lint
    lint, spy, go, digest = binaries
    module = tmp_path / "module with spaces"
    original = b'package sample\nimport h "html"\nvar x=h.UnescapeString("x")\n'
    for pkg in ("rules", "jsonc", "hclblocks"):
        folder = module / "internal" / pkg
        folder.mkdir(parents=True)
        (folder / "new.go").write_bytes(original)
    (module / "shell-decisions.txt").write_bytes(b"")
    receipt = tmp_path / "receipt"
    monkeypatch.setenv("GATE_RECEIPT", str(receipt))
    monkeypatch.setenv("GOFLAGS", "-overlay=fictional")
    result = check_repo_lint(module, lint, spy, digest, go)
    assert result == 0
    location, data = receipt.read_bytes().split(b"\n", 1)
    assert data == original and Path(os.fsdecode(location)) != module
    assert not Path(os.fsdecode(location)).exists()
    receipt.unlink()
    for pkg in ("rules", "jsonc", "hclblocks"):
        forbidden = module / "internal" / pkg / "unstaged.go"
        forbidden.write_bytes(original.replace(b"UnescapeString", b"EscapeString"))
        assert check_repo_lint(module, lint, spy, digest, go) == 1
        assert not receipt.exists()
        forbidden.unlink()
    with pytest.raises(ValueError, match="digest"):
        check_repo_lint(module, lint, spy, "0" * 64, go)
    assert not receipt.exists()
    shutil.rmtree(module / "internal/jsonc")
    assert check_repo_lint(module, lint, spy, digest, go) == 2
    assert not receipt.exists()


def test_cli_inventory_covers_every_decision_and_survivor_list(monkeypatch):
    monkeypatch.syspath_prepend(str(ROOT / "scripts"))
    targets = importlib.import_module("cli_boundary").TARGETS
    decisions = {Path(t.module) / t.decisions for t in targets}
    survivors = {
        Path(t.module) / "internal" / name / "mutation-survivors.txt"
        for t in targets
        for name in t.sweeps
    }
    assert len(decisions) == len(targets) == 22
    assert len(survivors) == 65
    assert {
        t.module
        for t in targets
        if "bashsubst" in t.cores and "bashsubst" not in t.sweeps
    } == {"tools/agent-hooks"}
    for files, name in [
        (decisions, "shell-decisions.txt"),
        (survivors, "mutation-survivors.txt"),
    ]:
        assert files == {
            p.relative_to(ROOT)
            for directory in ("tools", "templates/agent-baseline/tools")
            for p in (ROOT / directory).glob(f"*/**/{name}")
        }


@pytest.mark.parametrize(
    "mode,key", [("check", "CORE_SHELL_GATE"), ("mutation", "MUTATION_SWEEP")]
)
def test_gate_requires_admin_digest_and_executable(monkeypatch, tmp_path, mode, key):
    monkeypatch.syspath_prepend(str(ROOT / "scripts"))
    gate = importlib.import_module("cli_boundary")
    monkeypatch.setattr(gate, "_revision", lambda: b"fixture")
    monkeypatch.delenv(key + "_SHA256", raising=False)
    with pytest.raises(KeyError, match="SHA256"):
        gate.run(mode, 1)
    monkeypatch.setenv(key + "_SHA256", "0" * 64)
    path = tmp_path / "missing"
    monkeypatch.setenv(key, str(path))
    with pytest.raises(FileNotFoundError):
        gate.run(mode, 1)
    path.write_bytes(b"not an approved tool")
    with pytest.raises(ValueError, match="digest"):
        gate.run(mode, 1)


def test_launch_gate_pairs_target_platform_and_decisions(monkeypatch, tmp_path):
    monkeypatch.syspath_prepend(str(ROOT / "scripts"))
    gate = importlib.import_module("cli_boundary")
    calls = {}
    binary = tmp_path / "checker"
    binary.write_bytes(b"spy")

    def record(args, *, cwd, env, check, **kwargs):
        if args[0] == str(binary):
            assert cwd == ROOT / "tools/agent-hooks"
            platform = env["GOOS"], env["GOARCH"]
            rows = Path(args[args.index("-decisions") + 1]).read_text(encoding="utf-8")
            assert "internal/rtkjson/answer.go" in rows
            assert ("machine_windows.go" in rows) == (platform[0] == "windows")
            assert ("machine_unix.go" in rows) == (platform[0] != "windows")
            calls[platform] = rows
        return subprocess.CompletedProcess(args, 0)

    monkeypatch.setattr(subprocess, "run", record)
    # Which files a build takes in is a question for the real Go; this test
    # watches the platform and the decision list that the checker is given.
    monkeypatch.setattr(gate, "unjudged_core_files", lambda *_: [])
    digest = hashlib.sha256(binary.read_bytes()).hexdigest()
    assert gate.check_target(gate.HOOKS, binary, digest, tmp_path / "go") == []
    assert set(calls) == {
        ("linux", "amd64"),
        ("linux", "arm64"),
        ("darwin", "amd64"),
        ("darwin", "arm64"),
        ("windows", "amd64"),
    }


def test_checker_does_not_run_on_changed_snapshot(monkeypatch, tmp_path):
    monkeypatch.syspath_prepend(str(ROOT / "scripts"))
    gate = importlib.import_module("cli_boundary")
    module = tmp_path / "tools/repo-lint"
    module.mkdir(parents=True)

    def change(args, **kwargs):
        assert "--check-core-imports" in args
        (Path(args[-1]) / "tools/repo-lint/changed.go").write_bytes(b"package changed")
        return subprocess.CompletedProcess(args, 0)

    monkeypatch.setattr(subprocess, "run", change)
    with pytest.raises(ValueError, match="snapshot changed"):
        gate.check_repo_lint(
            module,
            tmp_path / "preflight",
            Path(__file__).resolve(),
            hashlib.sha256(Path(__file__).read_bytes()).hexdigest(),
            tmp_path / "go",
        )
