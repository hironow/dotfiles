"""Canonical Windows Ollama ownership and fail-closed WSL sharing policy."""

from __future__ import annotations

import asyncio
import base64
import contextlib
import copy
import json
import os
import socket
import struct
import subprocess
import sys
import threading
import time
from pathlib import Path
from typing import Any

import pytest

sys.path.insert(0, str(Path(__file__).resolve().parents[2] / "scripts"))

import ollama_host as host

_DECLARED_PATH = host.RETAINED_DISTROS

# The batched PowerShell classifier tests (_powershell_cases) share one worker
# under pytest-xdist (--dist loadgroup), so each module-scoped batch runs once.
powershell_batch = pytest.mark.xdist_group("ollama-powershell-classifiers")


@pytest.fixture(autouse=True)
def _no_retained_distros(monkeypatch: pytest.MonkeyPatch, tmp_path: Path) -> None:
    """The host's own declaration (ADR-0077) must not change any test."""
    monkeypatch.setattr(host, "RETAINED_DISTROS", tmp_path / "absent")


def _windows() -> dict:
    root = r"C:\Users\dev\scoop\apps\ollama-full\0.40.10"
    return {
        "full_dir": root,
        "full_bucket": "extras",
        "duplicates": [],
        "listeners": [
            {"address": "127.0.0.1", "pid": 42, "path": root + r"\ollama.exe"}
        ],
        "python": r"C:\Users\dev\mise\installs\python\3.15.0\python.exe",
        "version": "0.40.10",
        "errors": [],
    }


def _wsl() -> dict:
    return {
        "native": [],
        "services": [],
        "models": False,
        "errors": [],
        "client_managed": True,
        "bridge_managed": True,
        "bridge_active": True,
        "bridge_owned": True,
        "loopback_only": True,
        "version": "0.40.10",
    }


def _has(rows: list, severity: str, name: str) -> bool:
    return any(row[0] == severity and row[1] == name for row in rows)


@pytest.mark.parametrize(
    ("system", "release", "expected"),
    [
        ("win32", "", "windows-full"),
        ("linux", "6.6-microsoft-standard-WSL2", "wsl-client"),
        ("linux", "6.8-generic", None),
        ("darwin", "", None),
    ],
)
def test_platform_policy(system: str, release: str, expected: str | None) -> None:
    assert host.host_policy(system, release) == expected


@pytest.mark.parametrize("system", ["darwin", "linux"])
def test_check_is_silent_with_exit_3_where_the_policy_does_not_apply(
    monkeypatch: pytest.MonkeyPatch, capsys: pytest.CaptureFixture[str], system: str
) -> None:
    """doctor reads a silent exit 3 as "not this host" and prints nothing."""
    monkeypatch.setattr(host.sys, "platform", system)
    monkeypatch.setattr(host.platform, "release", lambda: "6.8.0-45-generic")
    monkeypatch.setattr(host.sys, "argv", ["ollama_host.py", "--check"])
    assert host.main() == 3
    assert capsys.readouterr().out == ""


def test_check_is_silent_in_a_container_on_a_wsl_kernel(
    monkeypatch: pytest.MonkeyPatch, capsys: pytest.CaptureFixture[str]
) -> None:
    monkeypatch.setattr(host.sys, "platform", "linux")
    monkeypatch.setattr(host.platform, "release", lambda: "6.6-microsoft-standard-WSL2")
    monkeypatch.setattr(host, "_in_container", lambda: True)
    monkeypatch.setattr(host.sys, "argv", ["ollama_host.py", "--check"])
    assert host.main() == 3
    assert capsys.readouterr().out == ""


def test_checker_and_stable_deployment_can_have_different_paths(tmp_path: Path) -> None:
    checker = tmp_path / "checkout.py"
    deployed = tmp_path / "stable.py"
    content = f"#!/usr/bin/python3\n{host.HELPER_MARKER}\nprint('same')\n"
    checker.write_text(content, encoding="utf-8")
    deployed.write_text(content, encoding="utf-8", newline="\n")
    assert host.deployment_matches(deployed, checker)
    deployed.write_text(content + "# altered\n", encoding="utf-8", newline="\n")
    assert not host.deployment_matches(deployed, checker)


def test_canonical_windows_owner_is_healthy() -> None:
    rows = host.windows_findings(_windows())
    assert not any(row[0] != "OK" for row in rows)


def test_installs_outside_path_still_violate_policy() -> None:
    data = _windows()
    data["duplicates"] = ["scoop/ollama"]
    assert _has(host.windows_findings(data), "ERR", "ollama-install")


@pytest.mark.parametrize(
    "path",
    [
        r"C:\other\ollama.exe",
        r"C:\Users\dev\scoop\apps\ollama-full\0.40.10-evil\ollama.exe",
        "",
    ],
)
def test_healthy_http_is_not_canonical_ownership(path: str) -> None:
    data = _windows()
    data["listeners"][0]["path"] = path
    assert _has(host.windows_findings(data), "ERR", "ollama-owner")
    assert not host.backend_owned(data)


@pytest.mark.parametrize("address", ["0.0.0.0", "::", "172.21.64.1"])
def test_non_loopback_exposure_is_an_error(address: str) -> None:
    data = _windows()
    data["listeners"][0]["address"] = address
    assert _has(host.windows_findings(data), "ERR", "ollama-exposure")
    assert not host.backend_owned(data)


def test_backend_down_cannot_forward_back_into_wsl() -> None:
    data = _windows()
    data["listeners"] = []
    assert not host.backend_owned(data)
    assert _has(host.windows_findings(data), "WARN", "ollama-owner")


def test_missing_full_or_wrong_bucket_is_not_accepted() -> None:
    for key, value in [("full_dir", ""), ("full_bucket", "main")]:
        data = _windows()
        data[key] = value
        assert _has(host.windows_findings(data), "ERR", "ollama-install")
        assert not host.backend_owned(data)


def test_canonical_scoop_shim_launcher_is_not_a_second_backend() -> None:
    data = _windows()
    data["processes"] = [
        {
            "path": r"C:\Users\dev\scoop\shims\ollama.exe",
            "pid": 100,
            "trusted_shim": True,
        }
    ]
    assert host.backend_owned(data)
    data["processes"][0]["trusted_shim"] = False
    assert not host.backend_owned(data)
    data["processes"][0]["trusted_shim"] = True
    data["listeners"].append(
        {
            "path": data["processes"][0]["path"],
            "pid": 100,
            "address": "127.0.0.1",
            "port": 11435,
        }
    )
    assert not host.backend_owned(data)


# Stand-ins for the file and signature reads; $script:mode picks the fault.
FORWARDER_STUBS = r"""
function Get-Item {
 param([string]$LiteralPath,[string]$ErrorAction)
 if($script:mode -eq 'inspection-error'){throw 'uninspectable'}
 $attributes=32
 if(($script:mode -eq 'link-file' -and $LiteralPath.EndsWith('.exe')) -or ($script:mode -eq 'link-parent' -and -not $LiteralPath.EndsWith('.exe'))){$attributes=1024}
 [pscustomobject]@{FullName=$LiteralPath;Attributes=[IO.FileAttributes]$attributes}
}
function Get-AuthenticodeSignature {
 param([string]$FilePath,[string]$ErrorAction)
 if($script:mode -eq 'signature-error'){throw 'signature unavailable'}
 $status=if($script:mode -eq 'unsigned'){'NotSigned'}else{'Valid'}
 $subject=if($script:mode -eq 'wrong-signer'){'CN=Unrelated, O=Other'}else{'CN=Microsoft Corporation, O=Microsoft Corporation, C=US'}
 [pscustomobject]@{Status=$status;SignerCertificate=[pscustomobject]@{Subject=$subject}}
}
"""
FORWARDER_CASES = [
    ("valid", True),
    ("unsigned", False),
    ("wrong-signer", False),
    ("wrong-path", False),
    ("wrong-port", False),
    ("wildcard", False),
    ("ipv4", False),
    ("link-file", False),
    ("link-parent", False),
    ("inspection-error", False),
    ("signature-error", False),
]


def _forwarder_case(mode: str) -> str:
    return (
        f"$script:mode='{mode}'\n"
        + r"""$path=Join-Path ([Environment]::GetFolderPath('ProgramFiles')) 'WSL\wslrelay.exe'
if($script:mode -eq 'wrong-path'){$path=Join-Path $env:TEMP 'wslrelay.exe'}
$address=if($script:mode -eq 'wildcard'){'::'}elseif($script:mode -eq 'ipv4'){'127.0.0.1'}else{'::1'}
$port=if($script:mode -eq 'wrong-port'){11435}else{11434}
Test-DotfilesWslForwarder $path $address $port"""
    )


@pytest.fixture(scope="module")
def forwarder_results() -> dict[str, Any]:
    return _powershell_cases(
        "$env:PSModulePath='C:/nonexistent-powershell7-modules'\n"
        + host.WINDOWS_FORWARDER_CLASSIFIER
        + FORWARDER_STUBS,
        [_forwarder_case(mode) for mode, _ in FORWARDER_CASES],
    )


@pytest.mark.skipif(
    sys.platform != "win32",
    reason="exercise the Windows classifier, not a Python reimplementation",
)
@powershell_batch
@pytest.mark.parametrize("mode,expected", FORWARDER_CASES)
def test_powershell_forwarder_classifier_is_narrow(
    forwarder_results: dict[str, Any], mode: str, expected: bool
) -> None:
    assert forwarder_results[_forwarder_case(mode)] is expected


@pytest.mark.skipif(sys.platform != "win32", reason="Windows builtin module isolation")
def test_windows_security_module_ignores_inherited_powershell7_paths() -> None:
    script = (
        "$env:PSModulePath='C:/nonexistent-powershell7-modules'\n"
        + host.WINDOWS_FORWARDER_CLASSIFIER
        + "\n(Get-AuthenticodeSignature -FilePath (Join-Path $PSHOME 'powershell.exe')).Status -eq 'Valid' | ConvertTo-Json"
    )
    encoded = base64.b64encode(script.encode("utf-16-le")).decode("ascii")
    result = subprocess.run(
        [
            host.powershell(),
            "-NoProfile",
            "-NonInteractive",
            "-EncodedCommand",
            encoded,
        ],
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
        timeout=15,
        check=True,
    )
    assert json.loads(result.stdout) is True


windows_only = pytest.mark.skipif(
    sys.platform != "win32",
    reason="exercise the Windows PowerShell code, not a Python reimplementation",
)


def _ipv6_loopback_bindable() -> bool:
    """True when this host can listen on ::1 (some containers disable IPv6)."""
    try:
        with socket.socket(socket.AF_INET6, socket.SOCK_STREAM) as probe:
            probe.bind(("::1", 0))
    except OSError:
        return False
    return True


# serve() binds 127.0.0.1 and ::1 and refuses to run on one of them alone, so
# a test that really binds needs both; without IPv6 it is untested, not broken.
requires_ipv6_loopback = pytest.mark.skipif(
    not _ipv6_loopback_bindable(), reason="this host cannot bind ::1 (IPv6 disabled)"
)


def _powershell(script: str) -> str:
    """Runs Windows PowerShell 5.1 the way the probe does; returns stdout."""
    result = host.run_powershell(script, timeout=60)
    assert result.returncode == 0, result.stderr
    return result.stdout


def _powershell_cases(prelude: str, bodies: list[str]) -> dict[str, Any]:
    """Runs every case body in one Windows PowerShell 5.1; returns each one's value.

    Starting PowerShell costs about half a second, and the classifiers are
    pure, so one process serves a whole parametrized test. The prelude (the
    classifier and any stubs) is defined once. Each body runs in a child scope
    of its own (`& { }`), so what one case sets or changes, such as $facts, is
    gone before the next starts; and under try/catch with errors stopping, so a
    case that throws gets "ERROR: <message>" and fails only its own assertion.
    """
    keys = {body: str(index) for index, body in enumerate(dict.fromkeys(bodies))}
    lines = ["$ErrorActionPreference='Stop'", prelude, "$results=[ordered]@{}"]
    for body, key in keys.items():
        lines.append(
            f"try {{ $results['{key}'] = & {{\n{body}\n}} }}"
            f" catch {{ $results['{key}'] = 'ERROR: ' + $_.Exception.Message }}"
        )
    lines.append("$results | ConvertTo-Json -Compress -Depth 4")
    values = json.loads(_powershell("\n".join(lines)).lstrip("﻿"))
    return {body: values[key] for body, key in keys.items()}


# A generic serve configuration with the shapes a GPU box carries: an HTTPS
# web proxy on 443, unrelated TCP forwards, and the declared 11434 forward.
SERVE: dict[str, Any] = {
    "TCP": {
        "443": {"HTTPS": True},
        "8775": {"TCPForward": "localhost:8775"},
        "11434": {"TCPForward": "localhost:11434"},
        "18021": {"TCPForward": "localhost:18020"},
    },
    "Web": {
        "node.example.ts.net:443": {
            "Handlers": {"/": {"Proxy": "http://127.0.0.1:8188"}}
        }
    },
}


def _serve(**changes: Any) -> dict[str, Any]:
    config: dict[str, Any] = copy.deepcopy(SERVE)
    for key, value in changes.items():
        if key == "forward":
            config["TCP"]["11434"] = value
        elif key == "tcp":
            config["TCP"].update(value)
        elif key == "web":
            config["Web"].update(value)
        else:
            config[key] = value
    return config


SERVE_CASES = [
    pytest.param(_serve(), False, True, id="the-declared-shape"),
    pytest.param(
        _serve(forward={"TCPForward": "127.0.0.1:11434"}),
        True,
        True,
        id="ipv4-target",
    ),
    pytest.param(_serve(), True, False, id="localhost-with-a-v6-listener"),
    pytest.param(
        _serve(AllowFunnel={"node.example.ts.net:443": True}),
        False,
        False,
        id="funnel-on-443",
    ),
    pytest.param(
        _serve(AllowFunnel={"node.example.ts.net:443": False}),
        False,
        True,
        id="funnel-off",
    ),
    pytest.param(
        _serve(Foreground={"s": {"AllowFunnel": {"node.example.ts.net:8443": True}}}),
        False,
        False,
        id="funnel-in-a-foreground-session",
    ),
    pytest.param(
        _serve(Foreground={"s": {"TCP": {"11434": {"TCPForward": "localhost:9999"}}}}),
        False,
        False,
        id="foreground-takes-11434",
    ),
    pytest.param(
        _serve(forward={"TCPForward": "localhost:8080"}),
        False,
        False,
        id="other-target",
    ),
    pytest.param(
        _serve(forward={"TCPForward": "0.0.0.0:11434"}),
        False,
        False,
        id="wildcard-target",
    ),
    pytest.param(_serve(forward={"HTTPS": True}), False, False, id="web-not-tcp"),
    pytest.param(
        _serve(forward={"TCPForward": "localhost:11434", "TerminateTLS": "n.example"}),
        False,
        False,
        id="tls-terminated",
    ),
    pytest.param(
        _serve(forward={"TCPForward": "localhost:11434", "ProxyProtocol": 1}),
        False,
        False,
        id="proxy-protocol",
    ),
    pytest.param(
        _serve(tcp={"18000": {"TCPForward": "localhost:11434"}}),
        False,
        False,
        id="second-forward-to-11434",
    ),
    pytest.param(
        _serve(
            web={
                "n.example.ts.net:8443": {
                    "Handlers": {"/": {"Proxy": "http://127.0.0.1:11434"}}
                }
            }
        ),
        False,
        False,
        id="web-proxy-to-11434",
    ),
    pytest.param(
        _serve(web={"n.example.ts.net:8443": {"Handlers": {"/": {"Proxy": "11434"}}}}),
        False,
        False,
        id="bare-port-proxy-to-11434",
    ),
    pytest.param(
        _serve(web={"n.example.ts.net:11434": {"Handlers": {"/": {"Text": "hi"}}}}),
        False,
        False,
        id="web-site-on-11434",
    ),
    pytest.param(
        _serve(
            Services={"svc:x": {"TCP": {"11434": {"TCPForward": "localhost:11434"}}}}
        ),
        False,
        False,
        id="service-takes-11434",
    ),
    pytest.param(
        _serve(Services={"svc:x": {"Tun": True}}), False, False, id="tun-service"
    ),
    pytest.param(
        {"TCP": {"8775": {"TCPForward": "localhost:8775"}}},
        False,
        False,
        id="no-forward",
    ),
]


@windows_only
@powershell_batch
@pytest.mark.parametrize("config,v6_taken,accepted", SERVE_CASES)
def test_powershell_serve_config_rules(
    tailnet_results: dict[str, Any], config: dict, v6_taken: bool, accepted: bool
) -> None:
    reason = tailnet_results[_serve_case(config, v6_taken)]
    assert (reason == "") is accepted, reason


ADDRESS_CASES = [
    ("100.64.12.34", ["100.64.12.34", "fd7a:115c:a1e0::5678"], True),
    ("fd7a:115c:a1e0::5678", ["100.64.12.34", "fd7a:115c:a1e0::5678"], True),
    ("fd7a:115c:a1e0:0:0:0:0:5678", ["fd7a:115c:a1e0::5678"], True),
    ("100.64.12.35", ["100.64.12.34"], False),
    ("192.168.1.20", ["192.168.1.20"], False),
    ("100.128.0.1", ["100.128.0.1"], False),
    ("fd7a:115c:a1e1::1", ["fd7a:115c:a1e1::1"], False),
    ("0.0.0.0", ["0.0.0.0"], False),
    ("not-an-address", ["100.64.12.34"], False),
]


@windows_only
@powershell_batch
@pytest.mark.parametrize("address,nodes,accepted", ADDRESS_CASES)
def test_powershell_tailnet_address_rules(
    tailnet_results: dict[str, Any], address: str, nodes: list[str], accepted: bool
) -> None:
    assert tailnet_results[_address_case(address, nodes)] is accepted


# The service process (pid 70) and its tailscaled child (pid 100), as
# Win32_Process reports them; a normal user cannot see their paths.
LINEAGE = r"""
$facts=@{
  Service=@{State='Running';ProcessId=70}
  Processes=@{
    70=@{ParentProcessId=4;Name='tailscaled.exe';CreationDate=[datetime]'2026-01-01T00:00:00'}
    100=@{ParentProcessId=70;Name='tailscaled.exe';CreationDate=[datetime]'2026-01-01T00:00:01'}
  }
}
"""


LINEAGE_CASES = [
    ("", 100, True),
    ("", 70, True),
    ("$facts.Service.State='Stopped'", 100, False),
    ("$facts.Service.ProcessId=0", 0, False),
    ("$facts.Processes[100].ParentProcessId=71", 100, False),
    ("$facts.Processes[100].Name='other.exe'", 100, False),
    ("$facts.Processes[70].CreationDate=[datetime]'2026-01-02'", 100, False),
    ("$facts.Processes[100].CreationDate=$null", 100, False),
    ("", 999, False),
]


@windows_only
@powershell_batch
@pytest.mark.parametrize("change,owner,accepted", LINEAGE_CASES)
def test_powershell_tailnet_lineage_rules(
    tailnet_results: dict[str, Any], change: str, owner: int, accepted: bool
) -> None:
    assert tailnet_results[_lineage_case(change, owner)] is accepted


FORWARD_CASES = [
    ("", 11434, True),
    ("$facts.Declared=$false", 11434, False),
    ("$facts.Error='could not inspect'", 11434, False),
    ("", 11435, False),
    ("$facts.ServiceBinaryTrusted=$false", 11434, False),
    ("$facts.NodeAddresses=@('100.64.99.99')", 11434, False),
    ("$facts.Serve=$null", 11434, False),
]


def _serve_case(config: dict, v6_taken: bool) -> str:
    return (
        "$config=@'\n"
        + json.dumps(config)
        + "\n'@|ConvertFrom-Json\n"
        + f"[string](Test-DotfilesServeConfig $config ${str(v6_taken).lower()})"
    )


def _address_case(address: str, nodes: list[str]) -> str:
    return (
        f"Test-DotfilesTailnetAddress '{address}' @({','.join(repr(n) for n in nodes)})"
    )


def _lineage_case(change: str, owner: int) -> str:
    return LINEAGE + change + f"\nTest-DotfilesTailnetLineage $facts {owner}"


def _forward_case(change: str, port: int) -> str:
    return (
        LINEAGE
        + "\n$facts.Declared=$true;$facts.Error='';$facts.ServiceBinaryTrusted=$true"
        + "\n$facts.NodeAddresses=@('100.64.12.34');$facts.LoopbackV6Taken=$false"
        + "\n$facts.Serve=@'\n"
        + json.dumps(SERVE)
        + "\n'@|ConvertFrom-Json\n"
        + change
        + f"\n[string](Test-DotfilesTailnetForward $facts '100.64.12.34' {port} 100)"
    )


@pytest.fixture(scope="module")
def tailnet_results() -> dict[str, Any]:
    """Every case of the four tailnet classifier tests, in one PowerShell."""
    bodies = []
    for case in SERVE_CASES:
        config, v6_taken, _ = case.values
        assert isinstance(config, dict) and isinstance(v6_taken, bool)
        bodies.append(_serve_case(config, v6_taken))
    bodies += [_address_case(a, n) for a, n, _ in ADDRESS_CASES]
    bodies += [_lineage_case(c, o) for c, o, _ in LINEAGE_CASES]
    bodies += [_forward_case(c, p) for c, p, _ in FORWARD_CASES]
    return _powershell_cases(
        host.WINDOWS_FORWARDER_CLASSIFIER + host.WINDOWS_TAILNET_CLASSIFIER, bodies
    )


@windows_only
@powershell_batch
@pytest.mark.parametrize("change,port,accepted", FORWARD_CASES)
def test_powershell_tailnet_forward_needs_every_condition(
    tailnet_results: dict[str, Any], change: str, port: int, accepted: bool
) -> None:
    reason = tailnet_results[_forward_case(change, port)]
    assert (reason == "") is accepted, reason


@windows_only
@pytest.mark.parametrize(
    "content,declared",
    [("11434\r\n", True), ("11434", True), ("11435\n", False), (None, False)],
)
def test_powershell_tailnet_declaration_is_one_exact_line(
    tmp_path: Path, content: str | None, declared: bool
) -> None:
    if content is not None:
        (tmp_path / ".config/dotfiles").mkdir(parents=True)
        (tmp_path / ".config/dotfiles/ollama-tailnet-forward").write_text(
            content, encoding="utf-8"
        )
    script = (
        host.WINDOWS_FORWARDER_CLASSIFIER
        + host.WINDOWS_TAILNET_CLASSIFIER
        + host.WINDOWS_PROBE_FUNCTIONS
        + f"\n$env:USERPROFILE='{tmp_path}'\nRead-DotfilesTailnetDeclaration|ConvertTo-Json"
    )
    assert json.loads(_powershell(script)) is declared


# Stand-ins for what the facts collector reads: the service, the processes,
# the signature check and the Tailscale CLI. $script:* switches change them.
FACT_STUBS = r"""
$ErrorActionPreference='Stop'
$script:declared=$true;$script:serviceCalls=0;$script:cliCalls=0;$script:cliFails=$false
$script:servicePids=@(70);$script:pathName='"C:\Program Files\Tailscale\tailscaled.exe"'
$script:serve='{"TCP":{"11434":{"TCPForward":"localhost:11434"}}}'
function Read-DotfilesTailnetDeclaration{$script:declared}
function Test-DotfilesSignedBinary{param($Path,$Organization) $true}
function Invoke-DotfilesTailscale{
  param([string[]]$Arguments)
  $script:cliCalls++
  if($script:cliFails){throw 'tailscale failed'}
  switch($Arguments -join ' '){'ip -4'{'100.64.12.34'} 'ip -6'{'fd7a:115c:a1e0::5678'} 'serve status --json'{$script:serve}}
}
function Get-CimInstance{
  param([string]$ClassName,[string]$Filter,$ErrorAction)
  if($ClassName -eq 'Win32_Service'){
    $index=[Math]::Min($script:serviceCalls,$script:servicePids.Count-1);$script:serviceCalls++
    return [pscustomobject]@{Name='Tailscale';State='Running';ProcessId=$script:servicePids[$index];PathName=$script:pathName}
  }
  if($Filter -like "*tailscaled.exe*"){return @(
    [pscustomobject]@{ProcessId=70;ParentProcessId=4;Name='tailscaled.exe';CreationDate=[datetime]'2026-01-01T00:00:00'},
    [pscustomobject]@{ProcessId=100;ParentProcessId=70;Name='tailscaled.exe';CreationDate=[datetime]'2026-01-01T00:00:01'})}
  return @([pscustomobject]@{ProcessId=42;Name='ollama.exe';CommandLine='"C:\fake\scoop\apps\ollama-full\current\ollama.exe" serve';ExecutablePath='C:\fake\scoop\apps\ollama-full\0.40.10\ollama.exe'})
}
"""


@windows_only
@pytest.mark.parametrize(
    "change,expect",
    [
        ("", "trusted"),
        ("$script:declared=$false", "undeclared"),
        ("$script:pathName='C:\\Temp\\tailscaled.exe'", "untrusted"),
        ("$script:cliFails=$true", "error"),
    ],
)
def test_powershell_tailnet_facts_collector(change: str, expect: str) -> None:
    script = (
        host.WINDOWS_FORWARDER_CLASSIFIER
        + host.WINDOWS_TAILNET_CLASSIFIER
        + host.WINDOWS_PROBE_FUNCTIONS
        + FACT_STUBS
        + change
        + "\n$facts=Get-DotfilesTailnetFacts $false"
        + "\n@{declared=[bool]$facts.Declared;error=[string]$facts.Error;trusted=[bool]$facts.ServiceBinaryTrusted"
        + ";addresses=@($facts.NodeAddresses);child=$(if($facts.Processes){[int]$facts.Processes[100].ParentProcessId}else{0});cli=$script:cliCalls"
        + ";confirmed=(Confirm-DotfilesTailnetFacts $facts)}|ConvertTo-Json -Compress"
    )
    result = json.loads(_powershell(script))
    if expect == "undeclared":
        assert result["declared"] is False and result["cli"] == 0
        return
    assert result["declared"] is True
    if expect == "error":
        assert result["error"]
        return
    assert result["error"] == ""
    assert result["addresses"] == ["100.64.12.34", "fd7a:115c:a1e0::5678"]
    assert result["child"] == 70
    assert result["confirmed"] is True
    assert result["trusted"] is (expect == "trusted")


# The probe body around the stubs: one canonical backend on 127.0.0.1 and
# tailscaled's child on both tailnet addresses.
PROBE_STUBS = (
    FACT_STUBS
    + r"""
$env:SCOOP='C:\fake\scoop';$script:versionCalls=0;$script:netError=$false
function Get-DotfilesBackendVersion{$script:versionCalls++;'0.40.10'}
function Test-Path{param([string]$Path) $Path -in @('C:\fake\scoop\apps\ollama-full\current','C:\fake\scoop\apps\ollama-full\current\scoop-install.json')}
function Get-Item{param([string]$Path,[string]$LiteralPath,$ErrorAction) [pscustomobject]@{Target='C:\fake\scoop\apps\ollama-full\0.40.10';FullName=$Path;Attributes=[IO.FileAttributes]::Directory}}
function Get-Content{param([string]$Path,[switch]$Raw) '{"bucket":"extras"}'}
function Get-ChildItem{param($Path,[switch]$Directory,$ErrorAction) @()}
function Get-ItemProperty{param($Path,$ErrorAction) @()}
function Get-NetTCPConnection{param($State,$ErrorAction) @(
  [pscustomobject]@{LocalAddress='127.0.0.1';LocalPort=11434;OwningProcess=42},
  [pscustomobject]@{LocalAddress='100.64.12.34';LocalPort=11434;OwningProcess=100},
  [pscustomobject]@{LocalAddress='fd7a:115c:a1e0::5678';LocalPort=11434;OwningProcess=100})
  # Like the real cmdlet, the caller's -ErrorAction decides whether this stops it.
  if($script:netError){Write-Error 'the listener table was cut short' -ErrorAction $ErrorAction}}
function Get-Process{param($Id,$ErrorAction) [pscustomobject]@{Path=$(if($Id -eq 42){'C:\fake\scoop\apps\ollama-full\0.40.10\ollama.exe'}else{$null})}}
"""
)


@windows_only
@pytest.mark.parametrize(
    "change,forwards,refused,versions",
    [
        ("", 2, "", 1),
        (
            '$script:serve=\'{"TCP":{"11434":{"TCPForward":"localhost:11434"}},"AllowFunnel":{"n:443":true}}\'',
            0,
            "Funnel is on",
            0,
        ),
        ("$script:declared=$false", 0, "", 0),
        ("$script:servicePids=@(70,71)", 0, "changed during the check", 0),
        ("$script:netError=$true", 0, "", 0),
    ],
)
def test_windows_probe_wires_the_tailnet_forward(
    change: str, forwards: int, refused: str, versions: int
) -> None:
    script = (
        host.WINDOWS_FORWARDER_CLASSIFIER
        + host.WINDOWS_TAILNET_CLASSIFIER
        + host.WINDOWS_PROBE_FUNCTIONS
        + PROBE_STUBS
        + change
        + host.WINDOWS_PROBE_BODY
        + '\n"VERSION_CALLS=$script:versionCalls"'
    )
    lines = _powershell(script).strip().splitlines()
    data = json.loads(lines[0].lstrip("\ufeff"))
    assert lines[1] == f"VERSION_CALLS={versions}"
    assert (
        sum(row.get("tailnet_forward") is True for row in data["listeners"]) == forwards
    )
    reasons = [refusal["reason"] for refusal in data.get("tailnet_refusals", [])]
    if refused:
        assert len(reasons) == 2 and all(refused in reason for reason in reasons), (
            reasons
        )
    else:
        assert reasons == []
    assert host.backend_owned(data) is (forwards == 2)


def test_signed_windows_ipv6_forwarder_is_not_a_second_ollama() -> None:
    data = _windows()
    data["listeners"].append(
        {
            "address": "::1",
            "port": 11434,
            "pid": 99,
            "path": r"C:\Program Files\WSL\wslrelay.exe",
            "windows_forwarder": True,
        }
    )
    assert host.backend_owned(data)
    assert not _has(host.windows_findings(data), "ERR", "ollama-owner")


def test_healthy_ipv6_backend_cannot_authorize_a_forwarded_ipv4_target() -> None:
    data = _windows()
    data["listeners"][0]["address"] = "::1"
    data["listeners"].append(
        {
            "address": "127.0.0.1",
            "port": 11434,
            "pid": 99,
            "path": r"C:\Program Files\WSL\wslrelay.exe",
            "windows_forwarder": True,
        }
    )
    assert not host.backend_owned(data)


def test_ipv6_only_backend_does_not_own_the_fixed_ipv4_transport_target() -> None:
    data = _windows()
    data["listeners"][0]["address"] = "::1"
    assert not host.backend_owned(data)


def test_unsigned_or_exposed_forwarder_is_not_exempted() -> None:
    for address, trusted in [("::1", False), ("::", True)]:
        data = _windows()
        data["listeners"].append(
            {
                "address": address,
                "port": 11434,
                "pid": 99,
                "path": r"C:\Program Files\WSL\wslrelay.exe",
                "windows_forwarder": trusted,
            }
        )
        assert not host.backend_owned(data)


def _tailnet_listeners(verified: bool, port: int = 11434) -> list[dict]:
    # tailscaled's own listeners on the machine's tailnet addresses; the probe
    # cannot see a service child's path without elevation.
    return [
        {"address": address, "port": port, "pid": 7, "path": None}
        | ({"tailnet_forward": True} if verified else {})
        for address in ("100.64.12.34", "fd7a:115c:a1e0::5678")
    ]


def test_declared_tailnet_forward_is_neither_a_backend_nor_an_exposure() -> None:
    data = _windows()
    data["listeners"] += _tailnet_listeners(verified=True)
    rows = host.windows_findings(data)
    assert _has(rows, "OK", "ollama-owner")
    assert _has(rows, "OK", "ollama-exposure")
    assert _has(rows, "OK", "ollama-tailnet-forward")
    assert host.backend_owned(data)


def test_unverified_tailnet_listener_stays_a_second_owner_and_an_exposure() -> None:
    data = _windows()
    data["listeners"] += _tailnet_listeners(verified=False)
    rows = host.windows_findings(data)
    assert _has(rows, "ERR", "ollama-owner")
    assert _has(rows, "ERR", "ollama-exposure")
    assert not any(row[1] == "ollama-tailnet-forward" for row in rows)
    assert not host.backend_owned(data)


def test_tailnet_flag_exempts_only_port_11434() -> None:
    data = _windows()
    data["listeners"] += _tailnet_listeners(verified=True, port=11435)
    assert _has(host.windows_findings(data), "ERR", "ollama-owner")
    assert not host.backend_owned(data)


def test_a_refused_declared_forward_is_an_error_with_its_reason() -> None:
    data = _windows()
    data["listeners"] += _tailnet_listeners(verified=False)
    data["tailnet_refusals"] = [{"address": "100.64.12.34", "reason": "Funnel is on"}]
    rows = host.windows_findings(data)
    assert any(
        row[0] == "ERR"
        and row[1] == "ollama-tailnet-forward"
        and "Funnel is on" in row[2]
        for row in rows
    )
    assert not host.backend_owned(data)


def test_additional_serving_backend_is_rejected() -> None:
    data = _windows()
    data["listeners"].append(
        {"address": "::1", "pid": 43, "path": data["full_dir"] + r"\ollama.exe"}
    )
    assert _has(host.windows_findings(data), "ERR", "ollama-owner")
    assert not host.backend_owned(data)


def test_uninspected_is_never_healthy() -> None:
    data = _windows()
    data["errors"] = ["stopped distribution: Ubuntu"]
    assert _has(host.windows_findings(data), "WARN", "ollama-inspection")


@pytest.mark.parametrize(
    "key,value,name",
    [
        ("native", ["/usr/local/bin/ollama"], "ollama-wsl-native"),
        ("services", ["system:ollama.service:enabled:inactive"], "ollama-wsl-native"),
        ("models", True, "ollama-wsl-models"),
        ("bridge_owned", False, "ollama-bridge"),
        ("bridge_managed", False, "ollama-bridge"),
        ("loopback_only", False, "ollama-exposure"),
        ("conflicting_config", True, "ollama-exposure"),
    ],
)
def test_wsl_violations_are_visible(key: str, value: object, name: str) -> None:
    data = _wsl()
    data[key] = value
    assert _has(host.wsl_findings(data), "ERR", name)


def test_wsl_bridge_version_must_match_canonical_backend() -> None:
    data = _wsl()
    data["version"] = "different"
    assert _has(
        host.wsl_findings(data, windows_version="0.40.10"), "ERR", "ollama-bridge"
    )


def test_backend_outage_is_warned_but_identity_failure_stays_err() -> None:
    data = _wsl()
    data["version"] = ""
    assert _has(host.wsl_findings(data, windows_version=""), "WARN", "ollama-bridge")
    data["bridge_active"] = False
    assert _has(host.wsl_findings(data, windows_version=""), "ERR", "ollama-bridge")


def test_wsl_kernel_container_is_never_a_wsl_client(
    monkeypatch: pytest.MonkeyPatch, tmp_path: Path
) -> None:
    assert (
        host.host_policy("linux", "6.6-microsoft-standard-WSL2", container=True) is None
    )
    assert (
        host.host_policy("linux", "6.6-microsoft-standard-WSL2", container=False)
        == "wsl-client"
    )
    sentinels = (tmp_path / "dockerenv", tmp_path / "containerenv")
    monkeypatch.setattr(host, "_CONTAINER_SENTINELS", sentinels)
    monkeypatch.setattr(host.sys, "platform", "linux")
    monkeypatch.setattr(host.platform, "release", lambda: "6.6-microsoft-standard-WSL2")
    assert host.host_policy() == "wsl-client"
    sentinels[0].write_text("", encoding="utf-8")
    assert host.host_policy() is None


def test_missing_transport_and_invalid_version_fail_closed() -> None:
    data = _windows()
    data["python"] = ""
    assert _has(host.windows_findings(data), "WARN", "ollama-transport")
    assert host.backend_owned(data)  # Backend ownership is independent of transport.
    data = _windows()
    data["version"] = {"not": "a version"}
    assert not host.backend_owned(data)


@pytest.mark.parametrize(
    "args",
    [
        ["serve"],
        ["launch"],
        ["--verbose", "serve"],
        ["future-command"],
        ["--host=remote", "list"],
    ],
)
def test_client_refuses_daemon_menu_and_unknown_entrypoints(
    args: list[str], monkeypatch: pytest.MonkeyPatch
) -> None:
    monkeypatch.setattr(host, "host_policy", lambda: "wsl-client")
    monkeypatch.setattr(
        host,
        "windows_snapshot",
        lambda: pytest.fail("must reject before probing/launch"),
    )
    with pytest.raises(RuntimeError):
        host.client_command(args)


def test_managed_client_accepts_the_ls_alias(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    monkeypatch.setattr(host, "host_policy", lambda: "wsl-client")
    monkeypatch.setattr(host, "windows_snapshot", _windows)
    monkeypatch.setattr(host, "interop_environment", lambda: {"WSLENV": ""})
    calls = []

    def run(command, **kwargs):
        calls.append(command)
        return subprocess.CompletedProcess(command, 0)

    monkeypatch.setattr(host.subprocess, "run", run)
    assert host.client_command(["ls"]) == 0
    assert calls[0][0].endswith("ollama.exe")
    assert calls[0][1:] == ["ls"]


def test_client_preserves_args_and_wslenv_but_pins_windows_loopback(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    monkeypatch.setattr(host, "host_policy", lambda: "wsl-client")
    monkeypatch.setattr(host, "windows_snapshot", _windows)
    monkeypatch.setattr(
        host,
        "interop_environment",
        lambda: {"WSLENV": "KEEP/p:OLLAMA_HOST/p:OTHER/u", "OLLAMA_HOST": "remote"},
    )
    calls = []

    def run(command, **kwargs):
        calls.append((command, kwargs))
        return subprocess.CompletedProcess(command, 0)

    monkeypatch.setattr(host.subprocess, "run", run)
    args = ["run", "a-model", "a quote ' and space; $(not-a-shell)"]
    assert host.client_command(args) == 0
    command, kwargs = calls[0]
    assert command[1:] == args
    assert command[0].endswith("ollama.exe")
    assert kwargs["env"]["OLLAMA_HOST"] == "http://127.0.0.1:11434"
    assert kwargs["env"]["WSLENV"] == "KEEP/p:OTHER/u:OLLAMA_HOST"


def test_client_backend_down_never_autostarts_a_replacement(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    data = _windows()
    data["listeners"] = []
    monkeypatch.setattr(host, "host_policy", lambda: "wsl-client")
    monkeypatch.setattr(host, "windows_snapshot", lambda: data)
    monkeypatch.setattr(
        host.subprocess,
        "run",
        lambda *args, **kwargs: pytest.fail("unexpected replacement/CLI launch"),
    )
    with pytest.raises(RuntimeError, match="no daemon or native fallback"):
        host.client_command(["list"])


def test_stable_client_install_is_idempotent_and_preserves_user_edits(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    monkeypatch.setattr(host.Path, "home", lambda: tmp_path)
    monkeypatch.setattr(host, "DURABLE_PYTHON", sys.executable)
    host.install_client_files()
    helper = host.deployment_source()
    shim = tmp_path / ".local/bin/ollama"
    assert host.deployment_matches(helper, host.SOURCE)
    assert host.managed_cli(shim, helper)
    unit = tmp_path / ".config/systemd/user" / host.UNIT
    assert host.managed_unit(unit.read_text(encoding="utf-8"), str(helper))
    first = helper.read_bytes(), shim.read_bytes(), unit.read_bytes()
    host.install_client_files()
    assert first == (helper.read_bytes(), shim.read_bytes(), unit.read_bytes())
    shim.write_text("# user changed this", encoding="utf-8")
    with pytest.raises(RuntimeError, match="refusing"):
        host.install_client_files()
    assert shim.read_text(encoding="utf-8") == "# user changed this"


def test_client_files_precede_backend_probe(monkeypatch: pytest.MonkeyPatch) -> None:
    order = []
    monkeypatch.setattr(host, "host_policy", lambda: "wsl-client")
    monkeypatch.setattr(host, "wsl_networking_mode", lambda: "nat")
    monkeypatch.setattr(
        host, "install_client_files", lambda **kwargs: order.append(("files", kwargs))
    )

    def unavailable():
        assert order == [("files", {"bridge_unit_file": True})]
        raise RuntimeError("interop unavailable")

    monkeypatch.setattr(host, "windows_snapshot", unavailable)
    with pytest.raises(RuntimeError, match="interop unavailable"):
        host.setup()


def test_owned_write_refuses_unrelated_files_and_updates_matching_hash(
    tmp_path: Path,
) -> None:
    path = tmp_path / "owned"
    path.write_text("user-owned", encoding="utf-8")
    with pytest.raises(RuntimeError, match="refusing"):
        host._write_owned(path, "managed", None, 0o600)
    assert path.read_text(encoding="utf-8") == "user-owned"
    previous = host._source_hash(path)
    host._write_owned(path, "managed", previous, 0o600)
    assert path.read_text(encoding="utf-8") == "managed"


def test_probe_errors_fail_closed() -> None:
    data = _windows()
    data["errors"] = ["could not inspect listeners"]
    assert not host.backend_owned(data)


def test_systemd_unit_has_fixed_loopback_transport_and_managed_identity() -> None:
    unit = host.bridge_unit(
        "/usr/bin/python3", "/home/user/dotfiles/scripts/ollama_host.py"
    )
    assert host.UNIT_MARKER in unit
    assert "--serve" in unit
    assert "Restart=on-failure" in unit
    assert "ollama serve" not in unit
    assert "WSL_INTEROP=" not in unit  # Session-specific sockets must not be pinned.


def test_managed_unit_rejects_extra_commands_and_wrong_source() -> None:
    source = "/home/user/dotfiles/scripts/ollama_host.py"
    unit = host.bridge_unit("/usr/bin/python3", source)
    assert host.managed_unit(unit, source)
    assert not host.managed_unit(unit + "ExecStartPre=touch /tmp/side-effect\n", source)
    assert not host.managed_unit(unit, "/other/source.py")


@pytest.mark.parametrize(
    "address,trusted,allowed",
    [
        (None, False, True),
        ("::1", True, True),
        ("::1", False, False),
        ("127.0.0.1", True, False),
        ("::", True, False),
    ],
)
def test_windows_startup_distinguishes_forwarder_from_backend(
    monkeypatch: pytest.MonkeyPatch, address: str | None, trusted: bool, allowed: bool
) -> None:
    data = _windows()
    data["version"] = ""
    data["listeners"] = (
        []
        if address is None
        else [
            {
                "address": address,
                "port": 11434,
                "pid": 99,
                "path": r"C:\Program Files\WSL\wslrelay.exe",
                "windows_forwarder": trusted,
            }
        ]
    )
    monkeypatch.setattr(host, "host_policy", lambda: "windows-full")
    monkeypatch.setattr(host, "windows_snapshot", lambda: data)
    calls = []
    monkeypatch.setattr(
        host.subprocess, "Popen", lambda args, **kwargs: calls.append(args)
    )
    if allowed:
        host.setup()
        assert calls == [[str(Path(data["full_dir"]) / "ollama app.exe")]]
    else:
        with pytest.raises(RuntimeError, match="violations"):
            host.setup()
        assert not calls


def test_windows_startup_does_not_launch_another_healthy_backend(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    monkeypatch.setattr(host, "host_policy", lambda: "windows-full")
    monkeypatch.setattr(host, "windows_snapshot", _windows)
    calls = []
    monkeypatch.setattr(
        host.subprocess, "Popen", lambda *args, **kwargs: calls.append(args)
    )
    host.setup()
    assert not calls


def test_non_windows_non_wsl_setup_never_probes_windows(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    monkeypatch.setattr(host, "host_policy", lambda: None)
    monkeypatch.setattr(
        host, "windows_snapshot", lambda: pytest.fail("unexpected Windows probe")
    )
    host.setup()


def test_no_arbitrary_windows_transport_target() -> None:
    command = host.transport_command("/mnt/c/python.exe")
    assert command[-2:] == ["127.0.0.1", "11434"]
    assert all(flag in command for flag in ("-I", "-S", "-B", "-u"))
    compile(host.WINDOWS_STREAM, "<fixed-windows-transport>", "exec")


@pytest.mark.skipif(sys.platform != "win32", reason="the byte adapter runs in Windows")
def test_fixed_windows_code_refuses_noncanonical_target_without_connecting() -> None:
    command = host.transport_command(sys.executable)
    command[-1] = "9"
    result = subprocess.run(command, capture_output=True, timeout=10, check=False)
    assert result.returncode == 2
    assert result.stdout == b""


@pytest.mark.skipif(
    sys.platform != "win32", reason="Windows byte adapter timeout semantics"
)
def test_receive_timeout_also_applies_during_active_upload() -> None:
    listener = socket.socket()
    listener.bind(("127.0.0.1", 0))
    listener.listen(1)
    port = listener.getsockname()[1]
    received = []

    def consume_without_response():
        try:
            connection, _address = listener.accept()
            with connection:
                while data := connection.recv(1024):
                    received.append(data)
        except OSError:
            pass

    server = threading.Thread(target=consume_without_response, daemon=True)
    server.start()
    command = host.transport_command(sys.executable)
    command[-1] = str(port)
    command[-3] = (
        command[-3]
        .replace("11434", str(port))
        .replace("backend.settimeout(300)", "backend.settimeout(0.2)")
    )
    process = subprocess.Popen(
        command, stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.PIPE
    )
    input_pipe = process.stdin
    assert input_pipe is not None

    def upload():
        try:
            for _ in range(100):
                input_pipe.write(b"x")
                input_pipe.flush()
                time.sleep(0.02)
        except (OSError, ValueError):
            pass

    sender = threading.Thread(target=upload, daemon=True)
    sender.start()
    try:
        assert process.wait(timeout=5) != 0
        assert received, "the upload must have started before receive timeout"
    finally:
        if process.poll() is None:
            process.kill()
            process.wait(timeout=5)
        sender.join(timeout=2)
        process.communicate(timeout=5)
        listener.close()
        server.join(timeout=2)


def test_findings_do_not_mutate_input() -> None:
    data = _windows()
    original = copy.deepcopy(data)
    host.windows_findings(data)
    assert data == original


def test_conflicting_effective_host_configuration_is_an_error() -> None:
    data = _windows()
    data["conflicting_config"] = True
    assert _has(host.windows_findings(data), "ERR", "ollama-exposure")
    assert not host.backend_owned(data)


def test_port_conflict_does_not_remove_an_existing_bridge_state(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    state = tmp_path / "state.json"
    state.write_text('{"pid":123}', encoding="utf-8")
    monkeypatch.setattr(host, "host_policy", lambda: "wsl-client")
    monkeypatch.setattr(host, "wsl_networking_mode", lambda: "nat")
    monkeypatch.setattr(host, "_state_path", lambda: state)

    async def conflict(*args, **kwargs):
        raise OSError("port occupied")

    monkeypatch.setattr(host.asyncio, "start_server", conflict)
    with pytest.raises(OSError, match="port occupied"):
        asyncio.run(host.serve())
    assert json.loads(state.read_text(encoding="utf-8"))["pid"] == 123


@pytest.mark.parametrize("backend", ["up", "down"])
def test_opaque_relay_streaming_eof_and_backend_down(
    backend: str, monkeypatch: pytest.MonkeyPatch
) -> None:
    data = _windows()
    if backend == "down":
        data["listeners"] = []
    monkeypatch.setattr(host, "windows_snapshot", lambda: data)
    monkeypatch.setattr(host, "interop_environment", os.environ.copy)
    original_spawn = asyncio.create_subprocess_exec
    children = []

    async def spawn(*args, **kwargs):
        assert list(args)[-2:] == ["127.0.0.1", "11434"]
        process = await original_spawn(
            sys.executable,
            "-u",
            "-c",
            "import sys\nwhile data := sys.stdin.buffer.read1(32768):\n sys.stdout.buffer.write(data); sys.stdout.buffer.flush()\n",
            **kwargs,
        )
        children.append(process)
        return process

    monkeypatch.setattr(host.asyncio, "create_subprocess_exec", spawn)

    async def exercise():
        done = asyncio.Event()

        async def handle(reader, writer):
            try:
                await host._relay(reader, writer, asyncio.Semaphore(1))
            finally:
                done.set()

        server = await asyncio.start_server(handle, "127.0.0.1", 0)
        try:
            reader, writer = await asyncio.open_connection(
                "127.0.0.1", server.sockets[0].getsockname()[1]
            )
            writer.write(b"first")
            await writer.drain()
            if backend == "up":
                # Incremental response must arrive BEFORE stdin EOF/full body.
                assert await asyncio.wait_for(reader.readexactly(5), 5) == b"first"
                payload = bytes(range(256)) * 8192

                async def receive():
                    return await reader.readexactly(len(payload))

                incoming = asyncio.create_task(receive())
                writer.write(payload)
                await writer.drain()
                assert await asyncio.wait_for(incoming, 10) == payload
            else:
                # Linux may reset a refused connection with unread request
                # bytes; both EOF and reset are valid fail-closed outcomes.
                with contextlib.suppress(ConnectionResetError):
                    assert await asyncio.wait_for(reader.read(), 5) == b""
            writer.close()
            with contextlib.suppress(ConnectionResetError):
                await writer.wait_closed()
            await asyncio.wait_for(done.wait(), 10)
        finally:
            server.close()
            await server.wait_closed()
        assert all(child.returncode is not None for child in children)
        assert len(children) == (1 if backend == "up" else 0)

    asyncio.run(exercise())


def test_client_reset_reaps_a_helper_blocked_without_response(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    monkeypatch.setattr(host, "windows_snapshot", _windows)
    monkeypatch.setattr(host, "interop_environment", os.environ.copy)
    original_spawn = asyncio.create_subprocess_exec
    children = []

    async def exercise():
        started = asyncio.Event()
        done = asyncio.Event()
        slots = asyncio.Semaphore(1)

        async def spawn(*args, **kwargs):
            process = await original_spawn(
                sys.executable, "-u", "-c", "import time; time.sleep(300)", **kwargs
            )
            children.append(process)
            started.set()
            return process

        async def handle(reader, writer):
            try:
                await host._relay(reader, writer, slots)
            finally:
                done.set()

        monkeypatch.setattr(host.asyncio, "create_subprocess_exec", spawn)
        server = await asyncio.start_server(handle, "127.0.0.1", 0)
        client = socket.socket()
        try:
            client.connect(("127.0.0.1", server.sockets[0].getsockname()[1]))
            client.sendall(b"request")
            await asyncio.wait_for(started.wait(), 5)
            # Use closesocket without asyncio's shutdown-before-close path:
            # a graceful FIN deliberately keeps the response half alive.
            linger = struct.pack("HH" if os.name == "nt" else "ii", 1, 0)
            client.setsockopt(socket.SOL_SOCKET, socket.SO_LINGER, linger)
            client.close()
            await asyncio.wait_for(done.wait(), 10)
            assert len(children) == 1 and children[0].returncode is not None
            assert slots._value == 1
        finally:
            client.close()
            server.close()
            # Surface assertion/time-out failures, never hang in Server cleanup.
            for child in children:
                if child.returncode is None:
                    child.kill()
                    await asyncio.wait_for(child.wait(), 5)
            await asyncio.wait_for(server.wait_closed(), 10)

    asyncio.run(exercise())


@requires_ipv6_loopback
def test_service_shutdown_reaps_active_helper_before_server_closure(
    monkeypatch: pytest.MonkeyPatch, tmp_path: Path
) -> None:
    monkeypatch.setattr(host, "host_policy", lambda: "wsl-client")
    monkeypatch.setattr(host, "wsl_networking_mode", lambda: "nat")
    monkeypatch.setattr(host, "windows_snapshot", _windows)
    monkeypatch.setattr(host, "interop_environment", os.environ.copy)
    state = tmp_path / "bridge-state.json"
    monkeypatch.setattr(host, "_state_path", lambda: state)
    original_server = asyncio.start_server
    original_spawn = asyncio.create_subprocess_exec
    servers, children = [], []

    async def exercise():
        started = asyncio.Event()

        async def start(callback, address, port, **kwargs):
            server = await original_server(callback, address, 0, **kwargs)
            servers.append(server)
            return server

        async def spawn(*args, **kwargs):
            process = await original_spawn(
                sys.executable, "-u", "-c", "import time; time.sleep(300)", **kwargs
            )
            children.append(process)
            started.set()
            return process

        monkeypatch.setattr(host.asyncio, "start_server", start)
        monkeypatch.setattr(host.asyncio, "create_subprocess_exec", spawn)
        service = asyncio.create_task(host.serve())
        client = None
        try:
            async with asyncio.timeout(5):
                while not state.exists():
                    await asyncio.sleep(0.01)
            assert len(servers) == 2
            _reader, client = await asyncio.open_connection(
                "127.0.0.1", servers[0].sockets[0].getsockname()[1]
            )
            client.write(b"request")
            await client.drain()
            await asyncio.wait_for(started.wait(), 5)
            service.cancel()
            with pytest.raises(asyncio.CancelledError):
                await asyncio.wait_for(service, 15)
            assert not state.exists()
            assert len(children) == 1 and children[0].returncode is not None
            assert all(not server.is_serving() for server in servers)
        finally:
            if client:
                client.close()
                with contextlib.suppress(OSError):
                    await client.wait_closed()
            for child in children:
                if child.returncode is None:
                    child.kill()
                    await asyncio.wait_for(child.wait(), 5)
            if not service.done():
                service.cancel()
                with contextlib.suppress(asyncio.CancelledError, TimeoutError):
                    await asyncio.wait_for(service, 15)

    asyncio.run(exercise())


@requires_ipv6_loopback
def test_service_forces_closed_backpressured_client_during_shutdown(
    monkeypatch: pytest.MonkeyPatch, tmp_path: Path
) -> None:
    monkeypatch.setattr(host, "host_policy", lambda: "wsl-client")
    monkeypatch.setattr(host, "wsl_networking_mode", lambda: "nat")
    monkeypatch.setattr(host, "windows_snapshot", _windows)
    monkeypatch.setattr(host, "interop_environment", os.environ.copy)
    state = tmp_path / "bridge-state.json"
    monkeypatch.setattr(host, "_state_path", lambda: state)
    original_server = asyncio.start_server
    original_spawn = asyncio.create_subprocess_exec
    servers, children, writers = [], [], []
    drain_state = {"inside": 0}

    async def exercise():
        started = asyncio.Event()

        async def start(callback, address, port, **kwargs):
            async def capturing(reader, writer):
                writers.append(writer)
                original_drain = writer.drain

                async def instrumented():
                    drain_state["inside"] += 1
                    try:
                        await original_drain()
                    finally:
                        drain_state["inside"] -= 1

                # accepted is a plain callback; only await an awaitable.
                writer.drain = instrumented
                result = callback(reader, writer)
                if result is not None:
                    await result

            server = await original_server(capturing, address, 0, **kwargs)
            servers.append(server)
            return server

        async def spawn(*args, **kwargs):
            # Stream far more than socket buffers hold while the client
            # never reads, so graceful drain could never finish.
            process = await original_spawn(
                sys.executable,
                "-u",
                "-c",
                "import sys\nfor _ in range(512):\n sys.stdout.buffer.write(b'x' * 32768)\n",
                **kwargs,
            )
            children.append(process)
            started.set()
            return process

        monkeypatch.setattr(host.asyncio, "start_server", start)
        monkeypatch.setattr(host.asyncio, "create_subprocess_exec", spawn)
        service = asyncio.create_task(host.serve())
        client = None
        try:
            async with asyncio.timeout(5):
                while not state.exists():
                    await asyncio.sleep(0.01)
            reader, client = await asyncio.open_connection(
                "127.0.0.1", servers[0].sockets[0].getsockname()[1]
            )
            client.write(b"request")
            await client.drain()
            await asyncio.wait_for(started.wait(), 5)
            # Prove the download reached a genuinely blocked drain: the
            # instrumented drain must stay suspended across a settle delay
            # (16 MiB backlog, this client never reads), otherwise shutdown
            # would exercise no backpressure path.
            async with asyncio.timeout(10):
                while True:
                    if drain_state["inside"]:
                        await asyncio.sleep(0.2)
                        if drain_state["inside"]:
                            break
                    await asyncio.sleep(0.01)
            service.cancel()
            # The forced close must keep shutdown far inside TimeoutStopSec.
            with pytest.raises(asyncio.CancelledError):
                await asyncio.wait_for(service, 15)
            assert not state.exists()
            assert len(children) == 1 and children[0].returncode is not None
            # The forced close discards the backlog instead of draining all
            # 16 MiB before EOF; a graceful close would only finish after
            # this read loop drained everything. Kernel auto-tuning may
            # deliver a few MiB that were already in flight, so only the
            # full-stream amount would prove a graceful drain.
            loop = asyncio.get_running_loop()
            deadline = loop.time() + 10
            received = 0
            while True:
                remaining = deadline - loop.time()
                chunk = await asyncio.wait_for(reader.read(1 << 16), remaining)
                if not chunk:
                    break
                received += len(chunk)
            assert 0 < received < (15 << 20), received
        finally:
            if client:
                client.close()
                with contextlib.suppress(OSError):
                    await client.wait_closed()
            for child in children:
                if child.returncode is None:
                    child.kill()
                    await asyncio.wait_for(child.wait(), 5)
            if not service.done():
                service.cancel()
                with contextlib.suppress(asyncio.CancelledError, TimeoutError):
                    await asyncio.wait_for(service, 15)

    asyncio.run(exercise())


def test_service_closes_client_cancelled_before_handler_first_step(
    monkeypatch: pytest.MonkeyPatch, tmp_path: Path
) -> None:
    monkeypatch.setattr(host, "host_policy", lambda: "wsl-client")
    monkeypatch.setattr(host, "wsl_networking_mode", lambda: "nat")
    state = tmp_path / "early-cancel-state.json"
    monkeypatch.setattr(host, "_state_path", lambda: state)
    callbacks, entered = [], []
    original_create = asyncio.create_task

    class Writer:
        closed = False
        transport = None

        def close(self):
            self.closed = True

    writer = Writer()

    class Server:
        def close(self):
            pass

        async def wait_closed(self):
            assert writer.closed

    async def start(callback, *args, **kwargs):
        callbacks.append(callback)
        return Server()

    async def blocked_relay(*args):
        entered.append(True)
        await asyncio.Future()

    def create(coroutine):
        task = original_create(coroutine)
        task.cancel()  # before the coroutine can install its finally
        return task

    monkeypatch.setattr(host.asyncio, "start_server", start)
    monkeypatch.setattr(host.asyncio, "create_task", create)
    monkeypatch.setattr(host, "_relay", blocked_relay)

    async def exercise():
        service = original_create(host.serve())
        try:
            async with asyncio.timeout(5):
                while not state.exists():
                    await asyncio.sleep(0.01)
            callbacks[0](None, writer)
            await asyncio.sleep(0)
            await asyncio.sleep(0)
            assert not entered and writer.closed
            service.cancel()
            with pytest.raises(asyncio.CancelledError):
                await asyncio.wait_for(service, 2)
            assert not state.exists()
        finally:
            writer.close()
            if not service.done():
                service.cancel()
                with contextlib.suppress(asyncio.CancelledError):
                    await asyncio.wait_for(service, 2)

    asyncio.run(exercise())


def test_doctor_inspects_only_running_distros_and_never_repairs(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    monkeypatch.setattr(host, "host_policy", lambda: "windows-full")
    monkeypatch.setattr(host, "windows_snapshot", _windows)
    calls = []

    def run(command, **kwargs):
        calls.append(command)
        names = (
            "Ubuntu\n"
            if "--running" in command
            else "Ubuntu\nStopped\ndocker-desktop\n"
        )
        return subprocess.CompletedProcess(command, 0, names.encode("utf-16-le"), b"")

    def run_text(command, **kwargs):
        calls.append(command)
        output = "/mapped/checker.py" if "wslpath" in command else json.dumps(_wsl())
        return subprocess.CompletedProcess(command, 0, output, "")

    monkeypatch.setattr(host.subprocess, "run", run)
    monkeypatch.setattr(host, "_run", run_text)
    rows = host.check()
    assert any(
        row[0] == "WARN" and "Stopped" in row[2] and "uninspected" in row[2]
        for row in rows
    )
    assert not any(
        "Stopped" in command or "docker-desktop" in command for command in calls
    )
    assert not any(
        arg
        in {"--install", "install", "enable", "start", "stop", "restart", "uninstall"}
        for command in calls
        for arg in command
    )


@pytest.mark.parametrize("docker_desktop_running", [False, True])
def test_the_platform_managed_distro_is_shown_as_info(
    monkeypatch: pytest.MonkeyPatch, docker_desktop_running: bool
) -> None:
    """docker-desktop belongs to Docker Desktop and is never an Ollama client
    (ADR-0062), so leaving it uninspected is a fact, not a warning. The runbook
    keeps a stopped distro of the operator's own as a WARN."""
    monkeypatch.setattr(host, "host_policy", lambda: "windows-full")
    monkeypatch.setattr(host, "windows_snapshot", _windows)
    calls = []
    running = "Ubuntu\ndocker-desktop\n" if docker_desktop_running else "Ubuntu\n"

    def run(command, **kwargs):
        calls.append(command)
        names = (
            running if "--running" in command else "Ubuntu\nStopped\ndocker-desktop\n"
        )
        return subprocess.CompletedProcess(command, 0, names.encode("utf-16-le"), b"")

    def run_text(command, **kwargs):
        calls.append(command)
        output = "/mapped/checker.py" if "wslpath" in command else json.dumps(_wsl())
        return subprocess.CompletedProcess(command, 0, output, "")

    monkeypatch.setattr(host.subprocess, "run", run)
    monkeypatch.setattr(host, "_run", run_text)
    rows = host.check()
    docker = [row for row in rows if "docker-desktop" in row[2]]
    stopped = [row for row in rows if "Stopped" in row[2]]
    assert [row[0] for row in docker] == ["INFO"]
    assert "platform-managed" in docker[0][2] and "not inspected" in docker[0][2]
    assert [row[0] for row in stopped] == ["WARN"]
    assert "uninspected" in stopped[0][2]
    assert not any("docker-desktop" in command for command in calls if "-d" in command)


def _distro_inventory(
    monkeypatch: pytest.MonkeyPatch,
    listed: str,
    running: str,
    wsl: dict | None = None,
) -> list[list[str]]:
    monkeypatch.setattr(host, "host_policy", lambda: "windows-full")
    monkeypatch.setattr(host, "windows_snapshot", _windows)
    calls: list[list[str]] = []

    def run(command, **kwargs):
        calls.append(command)
        names = running if "--running" in command else listed
        return subprocess.CompletedProcess(command, 0, names.encode("utf-16-le"), b"")

    def run_text(command, **kwargs):
        calls.append(command)
        output = (
            "/mapped/checker.py"
            if "wslpath" in command
            else json.dumps(_wsl() if wsl is None else wsl)
        )
        return subprocess.CompletedProcess(command, 0, output, "")

    monkeypatch.setattr(host.subprocess, "run", run)
    monkeypatch.setattr(host, "_run", run_text)
    return calls


def test_a_declared_retained_distro_that_is_stopped_is_shown_as_info(
    monkeypatch: pytest.MonkeyPatch, tmp_path: Path
) -> None:
    """ADR-0077: a distro the operator keeps stopped on purpose (a rollback
    copy) is not an action item. Only the names in the declaration change;
    another stopped distro stays a WARN, and nothing is started."""
    declaration = tmp_path / "wsl-retained-distros"
    declaration.write_text(
        "# kept stopped as a rollback\n\nOld\n", encoding="utf-8", newline="\n"
    )
    monkeypatch.setattr(host, "RETAINED_DISTROS", declaration)
    calls = _distro_inventory(monkeypatch, "New\nOld\nStopped\n", "New\n")
    rows = host.check()
    old = [row for row in rows if "WSL Old" in row[2]]
    stopped = [row for row in rows if "WSL Stopped" in row[2]]
    assert [row[0] for row in old] == ["INFO"]
    assert "declared retained" in old[0][2] and "not inspected" in old[0][2]
    assert [row[0] for row in stopped] == ["WARN"]
    assert not any("Old" in command or "Stopped" in command for command in calls)


def test_a_declared_retained_distro_that_is_running_is_inspected(
    monkeypatch: pytest.MonkeyPatch, tmp_path: Path
) -> None:
    """The declaration covers only the stopped state: a running distro can
    serve or call Ollama, so it gets the full inspection."""
    declaration = tmp_path / "wsl-retained-distros"
    declaration.write_text("Old\n", encoding="utf-8", newline="\n")
    monkeypatch.setattr(host, "RETAINED_DISTROS", declaration)
    calls = _distro_inventory(monkeypatch, "New\nOld\n", "New\nOld\n")
    rows = host.check()
    assert not any("declared retained" in row[2] for row in rows)
    assert any(command[:3] == ["wsl.exe", "-d", "Old"] for command in calls)


@pytest.mark.parametrize("content", ["\ufeffOld\r\n", "New\r\n  Old  \r\n"])
def test_a_declaration_written_by_windows_tools_counts(
    monkeypatch: pytest.MonkeyPatch, tmp_path: Path, content: str
) -> None:
    """Notepad and Windows PowerShell 5.1 write a BOM and CRLF."""
    declaration = tmp_path / "wsl-retained-distros"
    declaration.write_bytes(content.encode("utf-8"))
    monkeypatch.setattr(host, "RETAINED_DISTROS", declaration)
    _distro_inventory(monkeypatch, "New\nOld\n", "New\n")
    rows = host.check()
    assert [row[0] for row in rows if "WSL Old" in row[2]] == ["INFO"]


@pytest.mark.parametrize(
    "raw",
    [
        "Old\r\n".encode("utf-16"),  # Windows PowerShell 5.1 `>` and Out-File
        "# 戻し先\r\nOld\r\n".encode("cp932"),  # 5.1 Add-Content on a Japanese host
    ],
)
def test_an_undecodable_declaration_declares_nothing(
    monkeypatch: pytest.MonkeyPatch, tmp_path: Path, raw: bytes
) -> None:
    """A declaration that is not UTF-8 must not stop the inspection of the
    running distros (their ERRs would be lost); it only declares nothing."""
    declaration = tmp_path / "wsl-retained-distros"
    declaration.write_bytes(raw)
    monkeypatch.setattr(host, "RETAINED_DISTROS", declaration)
    calls = _distro_inventory(monkeypatch, "New\nOld\n", "New\n")
    rows = host.check()
    assert [row[0] for row in rows if "WSL Old" in row[2]] == ["WARN"]
    assert any(command[:3] == ["wsl.exe", "-d", "New"] for command in calls)


def test_the_declaration_lives_in_the_documented_place() -> None:
    assert (
        _DECLARED_PATH == Path.home() / ".config" / "dotfiles" / "wsl-retained-distros"
    )


@pytest.mark.parametrize("content", [None, "", "old\n", " Old2\n", "# Old\n"])
def test_only_an_exact_name_in_the_declaration_counts(
    monkeypatch: pytest.MonkeyPatch, tmp_path: Path, content: str | None
) -> None:
    """No file, an empty file, another case, or another name keeps the WARN."""
    declaration = tmp_path / "wsl-retained-distros"
    if content is not None:
        declaration.write_text(content, encoding="utf-8", newline="\n")
    monkeypatch.setattr(host, "RETAINED_DISTROS", declaration)
    _distro_inventory(monkeypatch, "New\nOld\n", "New\n")
    rows = host.check()
    old = [row for row in rows if "WSL Old" in row[2]]
    assert [row[0] for row in old] == ["WARN"]
    assert "uninspected" in old[0][2]


def test_the_probe_travels_on_stdin_not_the_command_line(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    # Windows caps a command line at 32,767 characters, and -EncodedCommand
    # doubles and base64-expands the script; the probe is longer than that.
    calls = []

    def run(args: list[str], **kwargs: object) -> subprocess.CompletedProcess[str]:
        calls.append((args, kwargs.get("input")))
        return subprocess.CompletedProcess(args, 0, '{"listeners":[],"errors":[]}', "")

    monkeypatch.setattr(host, "_run", run)
    monkeypatch.setattr(host, "powershell", lambda: "powershell.exe")
    host.windows_snapshot()
    args, sent = calls[0]
    assert sent == host.WINDOWS_PROBE
    assert sum(len(arg) + 1 for arg in args) < 8191
    assert host.WINDOWS_PROBE.isascii()


# --- WSL under mirrored networking: one loopback shared with Windows --------


@pytest.mark.parametrize(
    "result,mode",
    [
        (subprocess.CompletedProcess([], 0, "mirrored\n", ""), "mirrored"),
        (subprocess.CompletedProcess([], 0, "nat\n", ""), "nat"),
        (subprocess.CompletedProcess([], 0, "virtioproxy\n", ""), "unknown"),
        (subprocess.CompletedProcess([], 1, "", "unknown option"), "unknown"),
        (FileNotFoundError("wslinfo"), "unknown"),
    ],
)
def test_networking_mode_comes_from_wslinfo(
    monkeypatch: pytest.MonkeyPatch, result: object, mode: str
) -> None:
    def run(args: list[str], **kwargs: object) -> object:
        assert args == ["wslinfo", "--networking-mode"]
        if isinstance(result, Exception):
            raise result
        return result

    monkeypatch.setattr(host, "_run", run)
    assert host.wsl_networking_mode() == mode


def _mirrored(**changes: object) -> dict:
    local = _wsl() | {
        "networking_mode": "mirrored",
        "listener_inventory_ok": True,
        "service_inventory_ok": True,
        "process_inventory_ok": True,
        "listening": False,
        "bridge_enabled": False,
        "bridge_running": False,
        "serve_running": False,
        "bridge_managed": False,
        "bridge_active": False,
        "bridge_owned": False,
        "loopback_only": False,
        "version": "",
    }
    local.update(changes)
    return local


def _setup_without_changes(monkeypatch: pytest.MonkeyPatch, local: dict) -> list:
    """Runs setup() on WSL with `local` as the snapshot; returns what it did."""
    done: list = []
    monkeypatch.setattr(host, "host_policy", lambda: "wsl-client")
    monkeypatch.setattr(host, "wsl_networking_mode", lambda: local["networking_mode"])
    monkeypatch.setattr(
        host, "install_client_files", lambda **kwargs: done.append(("files", kwargs))
    )
    monkeypatch.setattr(host, "wsl_snapshot", lambda **kwargs: local)
    monkeypatch.setattr(
        host,
        "windows_snapshot",
        lambda: pytest.fail("a shared-loopback setup needs no Windows probe"),
    )
    monkeypatch.setattr(
        host.subprocess, "run", lambda args, **kwargs: done.append(("run", args))
    )
    return done


def test_mirrored_setup_places_only_the_client(monkeypatch: pytest.MonkeyPatch) -> None:
    done = _setup_without_changes(monkeypatch, _mirrored())
    host.setup()
    assert done == [("files", {"bridge_unit_file": False})]


@pytest.mark.parametrize(
    "change",
    [
        {"listening": True},
        {"bridge_enabled": True},
        {"bridge_running": True},
        {"serve_running": True},
        {"listener_inventory_ok": False},
        {"service_inventory_ok": False},
        {"process_inventory_ok": False},
        {"native": ["/usr/local/bin/ollama"]},
        {"networking_mode": "unknown"},
    ],
)
def test_shared_loopback_setup_refuses_and_changes_nothing(
    monkeypatch: pytest.MonkeyPatch, change: dict
) -> None:
    done = _setup_without_changes(monkeypatch, _mirrored(**change))
    with pytest.raises(RuntimeError):
        host.setup()
    assert done == []


def test_client_files_without_the_bridge_unit_leave_an_old_unit_alone(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    monkeypatch.setattr(host.Path, "home", lambda: tmp_path)
    monkeypatch.setattr(host, "DURABLE_PYTHON", sys.executable)
    host.install_client_files(bridge_unit_file=False)
    unit = tmp_path / ".config/systemd/user" / host.UNIT
    assert not unit.exists()
    assert host.managed_cli(tmp_path / ".local/bin/ollama", host.deployment_source())
    host.install_client_files()
    before = unit.read_bytes()
    host.install_client_files(bridge_unit_file=False)
    assert unit.read_bytes() == before


@pytest.mark.parametrize("mode", ["mirrored", "unknown"])
def test_the_bridge_never_listens_on_a_shared_loopback(
    monkeypatch: pytest.MonkeyPatch, mode: str
) -> None:
    monkeypatch.setattr(host, "host_policy", lambda: "wsl-client")
    monkeypatch.setattr(host, "wsl_networking_mode", lambda: mode)

    async def bind(*args: object, **kwargs: object) -> None:
        pytest.fail("the bridge bound a port")

    monkeypatch.setattr(host.asyncio, "start_server", bind)
    asyncio.run(host.serve())


@pytest.mark.parametrize(
    "change,windows_owned,severity",
    [
        ({"loopback_version": "0.40.10"}, True, "OK"),
        ({}, True, "OK"),  # the Windows doctor's view: no HTTP from WSL
        ({}, False, "WARN"),
        ({"loopback_version": ""}, True, "ERR"),
        ({"loopback_version": "0.39.0"}, True, "ERR"),
        ({"listening": True}, True, "ERR"),
        ({"bridge_enabled": True}, True, "ERR"),
        ({"bridge_running": True}, True, "ERR"),
        ({"serve_running": True}, True, "ERR"),
        ({"client_managed": False}, True, "ERR"),
        ({"listener_inventory_ok": False}, True, "WARN"),
    ],
)
def test_mirrored_doctor_checks_the_shared_loopback(
    change: dict, windows_owned: bool, severity: str
) -> None:
    rows = host.wsl_findings(
        _mirrored(**change), windows_version="0.40.10", windows_owned=windows_owned
    )
    assert _has(rows, severity, "ollama-loopback"), rows
    assert not any(row[1] == "ollama-bridge" for row in rows)


def test_mirrored_exposure_is_about_wsl_listeners_and_the_host_setting() -> None:
    clean = _mirrored(loopback_version="0.40.10")
    assert _has(host.wsl_findings(clean, "0.40.10", True), "OK", "ollama-exposure")
    conflicting = _mirrored(conflicting_config=True)
    assert _has(
        host.wsl_findings(conflicting, "0.40.10", True), "ERR", "ollama-exposure"
    )


def test_unknown_networking_is_a_warning_without_a_bridge_row() -> None:
    rows = host.wsl_findings(_mirrored(networking_mode="unknown"), "0.40.10", True)
    assert _has(rows, "WARN", "ollama-network")
    assert not any(row[1] in {"ollama-bridge", "ollama-loopback"} for row in rows)


@pytest.mark.parametrize(
    "local,windows_owned,calls",
    [
        (_mirrored(), True, 1),
        (_mirrored(), False, 0),
        (_mirrored(listening=True), True, 0),
        (_mirrored(listener_inventory_ok=False), True, 0),
        (_mirrored(networking_mode="nat"), True, 0),
        (_mirrored(networking_mode="unknown"), True, 0),
    ],
)
def test_the_shared_loopback_is_asked_only_after_every_precondition(
    monkeypatch: pytest.MonkeyPatch, local: dict, windows_owned: bool, calls: int
) -> None:
    asked = []
    monkeypatch.setattr(host, "_version", lambda: asked.append(1) or "0.40.10")
    seen = host.mirrored_loopback_version(local, windows_owned)
    assert len(asked) == calls
    assert seen == ("0.40.10" if calls else None)


def test_an_unanswered_shared_loopback_is_an_empty_version(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    def refused() -> str:
        raise OSError("connection refused")

    monkeypatch.setattr(host, "_version", refused)
    assert host.mirrored_loopback_version(_mirrored(), True) == ""


def test_wsl_doctor_asks_the_shared_loopback_once_windows_is_owned(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    asked = []
    monkeypatch.setattr(host, "host_policy", lambda: "wsl-client")
    monkeypatch.setattr(host, "windows_snapshot", _windows)
    monkeypatch.setattr(host, "wsl_snapshot", lambda **kwargs: _mirrored())
    monkeypatch.setattr(host, "_version", lambda: asked.append(1) or "0.40.10")
    rows = host.check()
    assert asked == [1]
    assert _has(rows, "OK", "ollama-loopback")


def test_wsl_doctor_never_asks_when_windows_is_not_owned(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    monkeypatch.setattr(host, "host_policy", lambda: "wsl-client")

    def unavailable():
        raise RuntimeError("interop unavailable")

    monkeypatch.setattr(host, "windows_snapshot", unavailable)
    monkeypatch.setattr(host, "wsl_snapshot", lambda **kwargs: _mirrored())
    monkeypatch.setattr(host, "_version", lambda: pytest.fail("asked without an owner"))
    assert _has(host.check(), "WARN", "ollama-loopback")


def test_wsl_snapshot_reads_the_mode_and_never_asks_a_bridge_when_mirrored(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    monkeypatch.setattr(host.Path, "home", lambda: tmp_path)
    monkeypatch.setenv("XDG_RUNTIME_DIR", str(tmp_path))
    monkeypatch.setattr(host, "_version", lambda: pytest.fail("asked a bridge"))
    listening = (
        'LISTEN 0 4096 127.0.0.1:11434 0.0.0.0:* users:(("python3",pid=9,fd=3))\n'
    )
    bridge = "ActiveState=active\nExecMainPID=9\nUnitFileState=enabled\n"
    serving = "/usr/bin/python3 /home/u/.local/lib/dotfiles/ollama_host.py --serve\n"

    def run(args: list[str], **kwargs: object) -> subprocess.CompletedProcess[str]:
        out = ""
        if args[:1] == ["wslinfo"]:
            out = "mirrored\n"
        elif args[:1] == ["ss"]:
            out = listening
        elif args[:3] == ["systemctl", "--user", "show"] and host.UNIT in args:
            out = bridge
        elif args == ["ps", "-eo", "args="]:
            out = serving
        return subprocess.CompletedProcess(args, 0, out, "")

    monkeypatch.setattr(host, "_run", run)
    local = host.wsl_snapshot()
    assert local["networking_mode"] == "mirrored"
    assert local["listener_inventory_ok"] and local["listening"]
    assert (
        local["bridge_enabled"] and local["bridge_running"] and local["serve_running"]
    )
    assert local["service_inventory_ok"] and local["process_inventory_ok"]
    assert _has(host.wsl_findings(local, "0.40.10", True), "ERR", "ollama-loopback")


def _undeclared(**change: object) -> dict:
    """A Windows machine without Ollama and without a declaration (ADR-0109)."""
    data = {
        "declared": False,
        "full_dir": "",
        "full_bucket": "",
        "duplicates": [],
        "listeners": [],
        "processes": [],
        "python": "",
        "python_error": "no validated Windows mise Python >=3.12 available",
        "version": "",
        "errors": [],
    }
    return data | change


def _bare_wsl(**change: object) -> dict:
    """A WSL that no one ever set up as an Ollama client."""
    data = _wsl() | {
        "client_managed": False,
        "bridge_managed": False,
        "bridge_active": False,
        "bridge_owned": False,
        "loopback_only": False,
        "version": "",
        "networking_mode": "nat",
        "listening": False,
        "bridge_enabled": False,
        "bridge_running": False,
        "serve_running": False,
    }
    return data | change


_RELAY = r"C:\Program Files\WSL\wslrelay.exe"
_RELAYED = [
    {"address": "127.0.0.1", "port": 11434, "pid": 7, "path": _RELAY},
    {
        "address": "::1",
        "port": 11434,
        "pid": 7,
        "path": _RELAY,
        "windows_forwarder": True,
    },
]


def _doctor(
    monkeypatch: pytest.MonkeyPatch, policy: str, windows: dict, wsl: dict
) -> list:
    """The rows of the whole check, on Windows (with one running distro) or in WSL."""
    if policy == "windows-full":
        _distro_inventory(monkeypatch, "Ubuntu\n", "Ubuntu\n", wsl)
    monkeypatch.setattr(host, "host_policy", lambda: policy)
    monkeypatch.setattr(host, "windows_snapshot", lambda: windows)
    monkeypatch.setattr(host, "wsl_snapshot", lambda **kwargs: wsl)
    monkeypatch.setattr(host, "_version", lambda: pytest.fail("asked the network"))
    return host.check()


both_doctors = pytest.mark.parametrize("policy", ["windows-full", "wsl-client"])


@both_doctors
@pytest.mark.parametrize("mode", ["nat", "mirrored", "unknown"])
def test_a_machine_that_does_not_use_ollama_has_nothing_to_fix(
    monkeypatch: pytest.MonkeyPatch, policy: str, mode: str
) -> None:
    rows = _doctor(monkeypatch, policy, _undeclared(), _bare_wsl(networking_mode=mode))
    assert not [row for row in rows if row[0] in {"ERR", "WARN"}]
    said = [row for row in rows if row[:2] == ("INFO", "ollama-policy")]
    assert len(said) == 1 and "ollama-enabled" in said[0][2]


@both_doctors
def test_a_client_of_another_machine_is_not_a_conflict(
    monkeypatch: pytest.MonkeyPatch, policy: str
) -> None:
    """Without an Ollama of its own, a machine may point OLLAMA_HOST elsewhere."""
    rows = _doctor(
        monkeypatch,
        policy,
        _undeclared(conflicting_config=True),
        _bare_wsl(conflicting_config=True),
    )
    assert not [row for row in rows if row[0] in {"ERR", "WARN"}]


@both_doctors
def test_a_bridge_left_behind_is_named_with_the_command_that_removes_it(
    monkeypatch: pytest.MonkeyPatch, policy: str
) -> None:
    """Issue 860: the bridge in WSL makes wslrelay.exe hold Windows' 11434. No
    Ollama runs, so nothing may say that one does."""
    rows = _doctor(
        monkeypatch,
        policy,
        _undeclared(listeners=_RELAYED),
        _bare_wsl(
            bridge_managed=True,
            bridge_enabled=True,
            bridge_running=True,
            serve_running=True,
            listening=True,
            loopback_only=True,
        ),
    )
    assert not [row for row in rows if row[0] == "ERR"]
    assert [row[1] for row in rows if row[0] == "WARN"] == ["ollama-bridge"]
    assert any(
        f"systemctl --user disable --now {host.UNIT}" in row[2]
        for row in rows
        if row[1] == "ollama-bridge"
    )


@pytest.mark.parametrize("sign", ["bridge_enabled", "bridge_running", "serve_running"])
def test_each_sign_of_a_bridge_counts(sign: str) -> None:
    rows = host.undeclared_wsl_findings(_bare_wsl(**{sign: True}))
    assert _has(rows, "WARN", "ollama-bridge")


def test_ollama_that_runs_undeclared_is_a_warning_that_names_the_declaration() -> None:
    running = _windows()
    server = running["listeners"][0]
    data = _undeclared(
        full_dir=running["full_dir"],
        full_bucket="extras",
        listeners=[server],
        processes=[{"pid": server["pid"], "path": server["path"]}],
    )
    rows = host.undeclared_windows_findings(data)
    assert not [row for row in rows if row[0] == "ERR"]
    warned = [row for row in rows if row[0] == "WARN"]
    assert [row[1] for row in warned] == ["ollama-owner"]
    assert "ollama-enabled" in warned[0][2]


def test_ollama_that_is_installed_but_stopped_needs_no_action() -> None:
    data = _undeclared(full_dir=_windows()["full_dir"], full_bucket="extras")
    rows = host.undeclared_windows_findings(data)
    assert {row[0] for row in rows} == {"INFO"}


@pytest.mark.parametrize(
    "change,name",
    [
        ({"duplicates": [r"C:\Program Files\Ollama"]}, "ollama-install"),
        (
            {"processes": [{"pid": 9, "path": r"C:\Program Files\Ollama\ollama.exe"}]},
            "ollama-install",
        ),
        (
            {"full_dir": _windows()["full_dir"], "full_bucket": "main"},
            "ollama-install",
        ),
        (
            {"listeners": [{"address": "0.0.0.0", "port": 11434, "pid": 9}]},
            "ollama-exposure",
        ),
    ],
)
def test_what_no_windows_machine_may_have_stays_an_error(
    change: dict, name: str
) -> None:
    assert _has(host.undeclared_windows_findings(_undeclared(**change)), "ERR", name)


@pytest.mark.parametrize(
    "change,name",
    [
        ({"native": ["/usr/local/bin/ollama"]}, "ollama-wsl-native"),
        ({"services": ["--system:LoadState=loaded"]}, "ollama-wsl-native"),
        ({"models": True}, "ollama-wsl-models"),
        ({"listening": True, "loopback_only": False}, "ollama-exposure"),
    ],
)
def test_what_no_wsl_may_have_stays_an_error(change: dict, name: str) -> None:
    assert _has(host.undeclared_wsl_findings(_bare_wsl(**change)), "ERR", name)


def test_an_inventory_that_failed_is_said_without_a_declaration_too() -> None:
    failed = {"errors": ["inventory unavailable"]}
    windows = host.undeclared_windows_findings(_undeclared(**failed))
    wsl = host.undeclared_wsl_findings(_bare_wsl(**failed))
    assert _has(windows, "WARN", "ollama-inspection")
    assert _has(wsl, "WARN", "ollama-inspection")


@pytest.mark.parametrize("change", [{}, {"declared": None}, {"declared": True}])
def test_only_a_clear_no_is_undeclared(
    monkeypatch: pytest.MonkeyPatch, change: dict
) -> None:
    """An answer that is missing or unclear gets the full check."""
    broken = _bare_wsl(client_managed=False)
    rows = _doctor(monkeypatch, "wsl-client", _windows() | change, broken)
    assert _has(rows, "OK", "ollama-owner")
    assert _has(rows, "ERR", "ollama-bridge")


def test_a_failed_windows_probe_gets_the_full_check(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    def unavailable() -> dict:
        raise RuntimeError("interop unavailable")

    monkeypatch.setattr(host, "host_policy", lambda: "wsl-client")
    monkeypatch.setattr(host, "windows_snapshot", unavailable)
    monkeypatch.setattr(host, "wsl_snapshot", lambda **kwargs: _bare_wsl())
    rows = host.check()
    assert _has(rows, "WARN", "ollama-inspection")
    assert _has(rows, "ERR", "ollama-bridge")


@windows_only
@pytest.mark.parametrize(
    "name,content,declared",
    [
        (None, "", False),
        ("ollama-enabled", "", True),
        ("ollama-enabled", "anything\r\n", True),
        ("ollama-tailnet-forward", "11434\r\n", True),
        ("ollama-tailnet-forward", "11435\r\n", False),
    ],
)
def test_powershell_reads_the_declaration_of_use(
    tmp_path: Path, name: str | None, content: str, declared: bool
) -> None:
    if name is not None:
        (tmp_path / ".config/dotfiles").mkdir(parents=True)
        (tmp_path / ".config/dotfiles" / name).write_text(content, encoding="utf-8")
    script = (
        host.WINDOWS_FORWARDER_CLASSIFIER
        + host.WINDOWS_TAILNET_CLASSIFIER
        + host.WINDOWS_PROBE_FUNCTIONS
        + f"\n$env:USERPROFILE='{tmp_path}'\nRead-DotfilesOllamaDeclaration|ConvertTo-Json"
    )
    assert json.loads(_powershell(script)) is declared


@windows_only
@pytest.mark.parametrize("declared", [True, False])
def test_windows_probe_reports_the_declaration_of_use(declared: bool) -> None:
    script = (
        host.WINDOWS_FORWARDER_CLASSIFIER
        + host.WINDOWS_TAILNET_CLASSIFIER
        + host.WINDOWS_PROBE_FUNCTIONS
        + PROBE_STUBS
        + f"function Read-DotfilesOllamaDeclaration{{${str(declared).lower()}}}\n"
        + host.WINDOWS_PROBE_BODY
    )
    data = json.loads(_powershell(script).strip().splitlines()[0].lstrip("\ufeff"))
    assert data["declared"] is declared
