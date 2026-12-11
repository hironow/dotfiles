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
    for pkg in ("rules", "jsonc"):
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
    for pkg in ("rules", "jsonc"):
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
