"""The Windows GC script with process/clock/engine I/O fakes, never copied
selectors. The Go tests of tools/disk-gc hold the Linux side.

Every engine boundary checks actual deletion witnesses with an independent
arbitrary-precision oracle. Failed assertions include the scenario and full trace.
"""

from __future__ import annotations

import functools
import json
import os
import re
import subprocess
import sys
from pathlib import Path

import pytest
from _pwsh import NO_STARTUP_PROFILE, powershell_identity, resolve_pwsh

ROOT = Path(__file__).resolve().parents[2]
PWSH = resolve_pwsh(os.environ)
IMAGE = "a" * 64
PARENT = "b" * 64
NOW = "2030-01-01T00:00:00Z"
OLD = "2020-01-01T00:00:00Z"

FAKE = r"""
import datetime, json, os, re, sys
from pathlib import Path
sys.stdout.reconfigure(newline='\n')  # Podman writes LF, also on Windows
p = Path(os.environ['GC_STATE'])
s = json.loads(p.read_text(encoding='utf-8'))
a = sys.argv[1:]
s['trace'].append(a)
def identity(value):
    # Wire adapter/oracle identity only. This never selects candidates.
    if not isinstance(value, str) or not re.fullmatch(r'(sha256:)?[a-f0-9]{64}', value):
        raise ValueError('invalid image identity')
    return value.removeprefix('sha256:')
def expected_cutoff():
    # Independent Python arbitrary precision, not the production conversion.
    raw = os.environ['RUNNER_GC_RETENTION']
    if not re.fullmatch(r'[0-9]+[smhd]?', raw): raise ValueError('invalid retention')
    clock = s.get('clock', '1893456000')
    if s.get('clock_error') or not re.fullmatch(r'[0-9]+', clock): raise ValueError('invalid clock')
    now = int(clock)
    if now > 2**63 - 1: raise ValueError('clock outside signed arithmetic')
    unit = raw[-1] if raw[-1].isalpha() else 's'
    seconds = int(raw[:-1] if raw[-1].isalpha() else raw) * {'s': 1, 'm': 60, 'h': 3600, 'd': 86400}[unit]
    if seconds > now: raise ValueError('retention before epoch')
    return now - seconds

def check_age(witness):
    created = datetime.datetime.fromisoformat(witness['Created'])
    epoch = datetime.datetime(1970, 1, 1, tzinfo=datetime.timezone.utc)
    delta = created - epoch
    assert delta.days * 86400 + delta.seconds < expected_cutoff()

def done(value='', rc=0):
    # Check witnesses after EVERY engine I/O, including refused removals.
    for iid in s['removed']:
        try:
            assert not any(identity(c['Image']) == iid for c in s['containers'].values())
            assert not s.get('foreign_job')
            witness = s['deleted_metadata'][iid]
            assert identity(witness['Id']) == iid
            assert isinstance(witness['RepoTags'], list)
            assert all(isinstance(t, str) and t for t in witness['RepoTags'])
            check_age(witness)
            prefix = os.environ['RUNNER_GC_KEEP_TAG_PREFIX'].removeprefix('localhost/')
            assert not any(t.removeprefix('localhost/').startswith(prefix) for t in witness['RepoTags'])
        except (AssertionError, KeyError, TypeError, ValueError):
            s['violations'].append('DeletePrecondition/Age/Metadata/ObservedKeep/Reference/ForeignJob')
    for cid in s['removed_containers']:
        try:
            witness = s['deleted_container_metadata'][cid]
            assert witness['Id'] == cid
            assert witness['State']['Status'] in ['exited', 'created', 'stopped']
            check_age(witness)
            assert not s.get('foreign_job')
        except (AssertionError, KeyError, TypeError, ValueError):
            s['violations'].append('ContainerDeletePrecondition/Age/Metadata/ForeignJob')
    if s.get('protected_parent') and s['protected_parent'] not in s['images']:
        s['violations'].append('ParentProtection')
    p.write_text(json.dumps(s), encoding='utf-8')
    print(value)
    sys.exit(rc)
if a[:1] == ['--version']: done('podman version ' + s.get('client', '6.1.4'))
if a[:1] == ['info']:
    done(json.dumps(s.get('info', {'version': {'Version': s.get('server', '5.6.2'), 'APIVersion': '5.6.2'},
                     'host': {'serviceIsRemote': False}})))
if a[:1] == ['ps']:
    if s.get('container_enumeration_error'): done(rc=1)
    done('\n'.join(s['containers']))
if a[:1] == ['images']:
    if s.get('image_enumeration_error'): done(rc=1)
    done('\n'.join(s.get('enumeration_ids', list(s['images']))))
if a[:2] == ['container', 'inspect']:
    cid = a[-1]
    if cid not in s['containers'] or s.get('reference_error'): done(rc=1)
    done(json.dumps([s['containers'][cid]]))
if a[:2] == ['image', 'inspect']:
    try: iid = identity(a[-1])
    except ValueError: done(rc=1)
    if iid not in s['images']: done(rc=1)
    s['reads'][iid] = s['reads'].get(iid, 0) + 1
    img = s['images'][iid]
    if s['reads'][iid] >= 2 and s.get('late_keep'):
        img['RepoTags'] = ['ordinary:latest', 'localhost/keep/model:latest']
    if s['reads'][iid] >= 2 and s.get('late_invalid'): img['Created'] = 'invalid'
    if s.get('inspect_error'): done(rc=1)
    done(json.dumps(img if s.get('object_inspect') else [img]))
if a[:1] == ['rmi']:
    iid = identity(a[-1])
    if a != ['rmi', '--no-prune', a[-1]]:
        s['unsafe'].append(a)
        done(rc=1)
    if s['reads'].get(iid, 0) < 2 or s['trace'][-2] != ['image', 'inspect', a[-1]]:
        s['violations'].append('missing immediate final inspection')
    if s.get('new_reference'):
        s['containers']['cafe'] = {'Id': 'cafe', 'Image': 'sha256:' + iid,
            'Created': '2020-01-01T00:00:00Z', 'State': {'Status': 'running'}}
    if any(identity(c['Image']) == iid for c in s['containers'].values()) or len(s['images'][iid]['RepoTags']) > 1:
        s['refused'].append(iid)
        done(rc=1)
    s['removed'].append(iid)
    s['deleted_metadata'][iid] = s['images'][iid]
    del s['images'][iid]
    done()
if a[:1] == ['rm']:
    cid = a[-1]
    if a != ['rm', cid] or s['containers'][cid]['State']['Status'] not in ['exited', 'created', 'stopped']:
        s['unsafe'].append(a)
        done(rc=1)
    s['removed_containers'].append(cid)
    s['deleted_container_metadata'][cid] = s['containers'][cid]
    del s['containers'][cid]
    done()
s['unsafe'].append(a)
done(rc=1)
"""


def inventory(**overrides):
    state = {
        "images": {
            IMAGE: {
                "Id": "sha256:" + IMAGE,
                "Created": OLD,
                "RepoTags": ["ordinary:latest"],
            }
        },
        "enumeration_ids": ["sha256:" + IMAGE],
        "containers": {},
        "trace": [],
        "reads": {},
        "unsafe": [],
        "removed": [],
        "removed_containers": [],
        "refused": [],
        "violations": [],
        "deleted_metadata": {},
        "deleted_container_metadata": {},
    }
    state.update(overrides)
    return state


def container(*, reference="sha256:" + IMAGE, created=OLD, status="running"):
    return {
        "Id": "def",
        "Image": reference,
        "Created": created,
        "State": {"Status": status},
    }


def replay_powershell(
    tmp_path,
    state,
    *,
    dry=False,
    legacy_skip=False,
    timeout=False,
    busy=False,
    prefix="keep/",
    retention="2h",
):
    """Whole script, with only process/clock I/O overridden; never selectors."""
    assert PWSH is not None
    tmp_path.mkdir(parents=True, exist_ok=True)
    state_path = tmp_path / "state.json"
    state["foreign_job"] = bool(busy and busy != "own")
    state_path.write_text(json.dumps(state), encoding="utf-8")
    engine = tmp_path / "engine.py"
    engine.write_text(FAKE, encoding="utf-8")
    wrapper = tmp_path / "replay.ps1"
    quote = lambda value: str(value).replace("'", "''")
    switches = "-DryRun" if dry else ""
    if legacy_skip:
        switches += " -SkipDocker"
    wrapper.write_text(
        f"""$ErrorActionPreference = 'Stop'
function Get-Date {{
    param($Format)
    if ($Format) {{ return 'simulated' }}
    {"throw 'clock query failed'" if state.get("clock_error") else ""}
    return [DateTimeOffset]::Parse('{state.get("ps_clock", NOW)}').UtcDateTime
}}
function Get-Command {{ return @{{ Name = 'podman' }} }}
function Get-CimInstance {{ return @{{ ParentProcessId = 0 }} }}
function Get-Process {{ {"return @([pscustomobject]@{ Id = $PID })" if busy == "own" else "return @([pscustomobject]@{ Id = 999999 })" if busy else "return @()"} }}
function taskkill {{ [IO.File]::WriteAllText('{quote(tmp_path / "killed")}', ($args -join ' ')) }}
function Start-Process {{
    param($FilePath, $ArgumentList, [switch]$NoNewWindow, [switch]$PassThru,
          $RedirectStandardOutput, $RedirectStandardError)
    if ($FilePath -ne 'podman') {{ throw 'Unexpected executable' }}
    $code = 0
    if (-not ${str(timeout).lower()}) {{
        $output = & '{quote(sys.executable)}' '{quote(engine)}' @ArgumentList
        $code = $LASTEXITCODE
        [IO.File]::WriteAllText($RedirectStandardOutput, ($output -join "`n"))
    }}
    $process = [pscustomobject]@{{ Id = 12345; ExitCode = $code }}
    $process | Add-Member ScriptMethod WaitForExit {{ param($budget) return (-not ${str(timeout).lower()}) }}
    $process | Add-Member ScriptMethod Refresh {{ }}
    $process | Add-Member ScriptMethod Dispose {{ }}
    return $process
}}
& '{quote(ROOT / "scripts/runner_gc_win.ps1")}' -PodmanOnly -PodmanTimeoutSec 1 {switches}
""",
        encoding="utf-8",
    )
    # Windows writes caches under %SystemDrive% and the profile folders; give
    # it every one of them inside tmp_path, or they land in the cwd.
    scratch = tmp_path / "windows-profile"
    scratch.mkdir(exist_ok=True)
    env = {
        "PATH": os.defpath,
        "GC_STATE": str(state_path),
        "HOME": str(tmp_path),
        "USERPROFILE": str(tmp_path),
        "SystemRoot": os.environ.get("SystemRoot", ""),
        "SystemDrive": os.environ.get("SystemDrive", ""),
        # Without PATHEXT, PowerShell on Windows does not run python.exe as a
        # program: it opens it in a new window, and the replay gets no output.
        "PATHEXT": os.environ.get("PATHEXT", ".COM;.EXE;.BAT;.CMD"),
        "TEMP": str(scratch),
        "TMP": str(scratch),
        "LOCALAPPDATA": str(scratch),
        "APPDATA": str(scratch),
        "RUNNER_GC_KEEP_TAG_PREFIX": prefix,
        "RUNNER_GC_RETENTION": retention,
        **NO_STARTUP_PROFILE,
    }
    # Where a machine keeps a prebuilt module analysis cache (the
    # windows-latest runner does), use it: without it Windows PowerShell 5.1
    # analyses every installed module at each start.
    cache = os.environ.get("PSModuleAnalysisCachePath")
    if cache:
        env["PSModuleAnalysisCachePath"] = cache
    proc = subprocess.run(
        # As disk-gc starts it: a machine policy (AllSigned) must not
        # decide whether the replay runs.
        [
            PWSH,
            "-NoProfile",
            "-NonInteractive",
            "-ExecutionPolicy",
            "Bypass",
            "-File",
            str(wrapper),
        ],
        cwd=tmp_path,
        env=env,
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
        timeout=15,
        check=False,
    )
    final = json.loads(state_path.read_text(encoding="utf-8"))
    assert proc.returncode == 0 and not proc.stderr, (proc.stdout, proc.stderr, final)
    assert final["violations"] == [], final
    assert final["unsafe"] == [], final
    return final


@pytest.fixture(scope="module", autouse=True)
def report_powershell_runtime(request):
    reporter = request.config.pluginmanager.get_plugin("terminalreporter")
    line = (
        "PowerShell GC replays: none (no DOTFILES_TEST_PWSH, no pwsh on PATH)"
        if PWSH is None
        else f"PowerShell GC replays: {PWSH} {powershell_identity(PWSH)}"
    )
    if reporter is not None:
        reporter.write_line(line)
    else:
        print(line)


def run_platform(platform, tmp_path, state, **kwargs):
    # The row name selects these tests: `-k powershell`.
    assert platform == "powershell"
    if PWSH is None:
        pytest.skip("PowerShell runtime absent; public-script replay unverified here")
    return replay_powershell(tmp_path, state, **kwargs)


@functools.cache
def powershell_reads_dates():
    """Whether this is PowerShell 7.0 to 7.4: ConvertFrom-Json has no -DateKind."""
    return re.match(r"7\.[0-4]\.", powershell_identity(PWSH)) is not None


def ages(platform, created=OLD):
    """Whether the GC can tell the age of an item with this Created.

    PowerShell 7.0 to 7.4, which the GC does not support, turns a date into a
    DateTime, and the GC keeps that item. Nanoseconds stay a string there.
    """
    return "." in created or not powershell_reads_dates()


@pytest.mark.parametrize("platform", ["powershell"])
@pytest.mark.parametrize(
    "enum_prefix,inspect_prefix",
    [(True, False), (False, True), (True, True), (False, False)],
)
def test_native_full_image_identity_collects(
    tmp_path, platform, enum_prefix, inspect_prefix
):
    state = inventory(enumeration_ids=[("sha256:" if enum_prefix else "") + IMAGE])
    state["images"][IMAGE]["Id"] = ("sha256:" if inspect_prefix else "") + IMAGE
    final = run_platform(platform, tmp_path, state)
    # Positive collection, never retain-all.
    assert final["removed"] == ([IMAGE] if ages(platform) else []), final


@pytest.mark.parametrize("platform", ["powershell"])
@pytest.mark.parametrize("reference", [IMAGE, "sha256:" + IMAGE])
def test_mixed_native_reference_protection(tmp_path, platform, reference):
    state = inventory(
        enumeration_ids=["sha256:" + IMAGE],
        containers={"def": container(reference=reference)},
    )
    state["images"][IMAGE]["Id"] = IMAGE
    final = run_platform(platform, tmp_path, state)
    assert final["removed"] == final["removed_containers"] == [], final
    assert not any(cmd[0] == "rmi" for cmd in final["trace"]), final


@pytest.mark.parametrize("platform", ["powershell"])
@pytest.mark.parametrize(
    "field,value",
    [
        ("enumeration", "abc"),
        ("enumeration", "sha512:" + IMAGE),
        ("enumeration", "A" * 64),
        ("enumeration", "sha256:" + IMAGE + "0"),
        ("inspect", "abc"),
        ("reference", "abc"),
    ],
)
def test_malformed_or_different_full_image_identity_retained(
    tmp_path, platform, field, value
):
    state = inventory()
    if field == "enumeration":
        state["enumeration_ids"] = [value]
    elif field == "inspect":
        state["images"][IMAGE]["Id"] = value
    else:
        state["containers"]["def"] = container(reference=value)
    final = run_platform(platform, tmp_path, state)
    assert final["removed"] == final["removed_containers"] == [], final


@pytest.mark.parametrize("platform", ["powershell"])
@pytest.mark.parametrize(
    "retention",
    [
        "5124095576030431h",
        "9" * 100 + "s",
        "1893456001s",
        "-1h",
        "7200s\n",
    ],
)
def test_invalid_or_excessive_retention_retains_both_inventories(
    tmp_path, platform, retention
):
    state = inventory(containers={"def": container(created=OLD, status="exited")})
    state["images"][IMAGE]["Created"] = OLD
    final = run_platform(platform, tmp_path, state, retention=retention)
    assert final["removed"] == final["removed_containers"] == [], final
    assert not any(cmd[0] in {"rm", "rmi"} for cmd in final["trace"]), final


@pytest.mark.parametrize("platform", ["powershell"])
@pytest.mark.parametrize("retention", ["08h", "000120m", "0001d", "0", "000s", "7200"])
def test_decimal_leading_zeros_and_explicit_zero_collect(tmp_path, platform, retention):
    state = inventory(containers={"def": container(status="exited")})
    final = run_platform(platform, tmp_path, state, retention=retention)
    assert final["removed"] == ([IMAGE] if ages(platform) else []), final
    assert final["removed_containers"] == (["def"] if ages(platform) else []), final


@pytest.mark.parametrize("platform", ["powershell"])
@pytest.mark.parametrize("retention", ["1893456000s", "31557600m", "525960h", "21915d"])
def test_retention_reaching_unix_epoch_retains_old_resources(
    tmp_path, platform, retention
):
    state = inventory(containers={"def": container(status="exited")})
    final = run_platform(platform, tmp_path, state, retention=retention)
    assert final["removed"] == final["removed_containers"] == [], final


@pytest.mark.parametrize("platform", ["powershell"])
@pytest.mark.parametrize("field", ["inspect", "reference"])
@pytest.mark.parametrize("suffix", ["\n", "\x00"])
def test_image_metadata_identity_rejects_control_suffix(
    tmp_path, platform, field, suffix
):
    state = inventory()
    if field == "inspect":
        state["images"][IMAGE]["Id"] = IMAGE + suffix
    else:
        state["containers"]["def"] = container(reference=PARENT + suffix)
    assert run_platform(platform, tmp_path, state)["removed"] == []


@pytest.mark.parametrize("platform", ["powershell"])
@pytest.mark.parametrize("field", ["enumeration", "inspect"])
def test_different_full_image_identity_fails_closed(tmp_path, platform, field):
    state = inventory()
    if field == "enumeration":
        state["enumeration_ids"] = ["sha256:" + PARENT]
    else:
        state["images"][IMAGE]["Id"] = PARENT
    assert run_platform(platform, tmp_path, state)["removed"] == []


@pytest.mark.parametrize("platform", ["powershell"])
@pytest.mark.parametrize("reference", [PARENT, "sha256:" + PARENT])
def test_other_native_reference_allows_positive_collection(
    tmp_path, platform, reference
):
    state = inventory(containers={"def": container(reference=reference)})
    final = run_platform(platform, tmp_path, state)
    assert final["removed"] == ([IMAGE] if ages(platform) else []), final
    assert final["removed_containers"] == [], final


def test_powershell_runtime_required_when_selected():
    if os.environ.get("PODMAN_GC_REQUIRE_PWSH") == "1":
        assert PWSH is not None, (
            "selected mandatory PowerShell fake-I/O acceptance needs pwsh"
        )


@pytest.mark.skipif(
    PWSH is None,
    reason="PowerShell runtime absent; PS real-script replay unverified here",
)
@pytest.mark.parametrize(
    "scenario",
    [
        "keep",
        "late_keep",
        "new_reference",
        "metadata_error",
        "dry",
        "legacy_skip",
        "timeout",
        "foreign",
        "own",
        "custom_keep",
        "late_invalid",
        "object_inspect",
        "image_enumeration_error",
        "client_old",
        "server_old",
        "clock_error",
        "negative_clock",
    ],
)
def test_powershell_public_gc_replay(tmp_path, scenario):
    state = inventory()
    if scenario == "keep":
        state["images"][IMAGE]["RepoTags"] = [
            "normal:latest",
            "localhost/keep/model:latest",
        ]
    if scenario == "metadata_error":
        state["images"][IMAGE]["RepoTags"] = None
    if scenario in {
        "late_keep",
        "new_reference",
        "late_invalid",
        "object_inspect",
        "image_enumeration_error",
        "clock_error",
    }:
        state[scenario] = True
    if scenario == "negative_clock":
        state["ps_clock"] = "1969-12-31T23:59:59Z"
    if scenario == "client_old":
        state["client"] = "4.9.0"
    if scenario == "server_old":
        state["server"] = "4.9.0"
    if scenario == "custom_keep":
        state["images"][IMAGE]["RepoTags"] = [
            "ordinary:latest",
            "registry.example/archive/model:latest",
        ]
    final = replay_powershell(
        tmp_path,
        state,
        dry=scenario == "dry",
        legacy_skip=scenario == "legacy_skip",
        timeout=scenario == "timeout",
        busy="own" if scenario == "own" else scenario == "foreign",
        prefix="registry.example/archive/" if scenario == "custom_keep" else "keep/",
    )
    collects = scenario == "own" and ages("powershell")
    assert final["removed"] == ([IMAGE] if collects else []), final
    if scenario == "timeout":
        assert (tmp_path / "killed").read_text(encoding="utf-8") == "/PID 12345 /T /F"


@pytest.mark.parametrize(
    "created,deleted",
    [
        ("2029-12-31T21:59:59Z", True),
        ("2029-12-31T22:00:00Z", False),
        ("2029-12-31T22:00:01Z", False),
    ],
)
@pytest.mark.parametrize("platform", ["powershell"])
def test_real_script_two_hour_boundary(tmp_path, created, deleted, platform):
    state = inventory(containers={"def": container(created=created, status="exited")})
    state["images"][IMAGE]["Created"] = created
    final = run_platform(platform, tmp_path, state)
    deleted = deleted and ages(platform, created)
    assert final["removed"] == ([IMAGE] if deleted else []), final
    assert final["removed_containers"] == (["def"] if deleted else []), final


FAULTS = (
    "none",
    "late_keep",
    "late_invalid",
    "new_reference",
    "inspect_error",
    "container_enumeration_error",
)


def _replay_scenarios():
    """(fault, keep, fresh, sha256-prefixed enumeration ID, sha256-prefixed Id).

    By default a covering set: the removal path under all four ID spellings,
    each fault on its own (so the fault alone decides the outcome), and keep
    and fresh on their own. PODMAN_GC_FULL_SWEEP=1 runs every combination.
    """
    if os.environ.get("PODMAN_GC_FULL_SWEEP") == "1":
        flags = (False, True)
        return [
            (fault, keep, fresh, enum, ident)
            for fault in FAULTS
            for keep in flags
            for fresh in flags
            for enum in flags
            for ident in flags
        ]
    removal = [
        ("none", False, False, enum, ident)
        for enum in (False, True)
        for ident in (False, True)
    ]
    faults = [
        (fault, False, False, i % 2 == 0, i % 2 == 1)
        for i, fault in enumerate(FAULTS[1:])
    ]
    return [
        *removal,
        *faults,
        ("none", True, False, True, True),
        ("none", False, True, True, True),
    ]


@pytest.mark.parametrize("platform", ["powershell"])
@pytest.mark.parametrize(
    ("fault", "keep", "fresh", "enum_prefixed", "id_prefixed"), _replay_scenarios()
)
def test_real_script_replay_scenarios(
    tmp_path, platform, fault, keep, fresh, enum_prefixed, id_prefixed
):
    if platform == "powershell" and PWSH is None:
        pytest.skip("PowerShell runtime absent; scenario PS replay unverified here")
    state = inventory(**{fault: True})
    state["enumeration_ids"] = [("sha256:" if enum_prefixed else "") + IMAGE]
    state["images"][IMAGE]["Id"] = ("sha256:" if id_prefixed else "") + IMAGE
    if keep:
        state["images"][IMAGE]["RepoTags"] = [
            "normal:latest",
            "localhost/keep/model:latest",
        ]
    if fresh:
        state["images"][IMAGE]["Created"] = NOW
    final = run_platform(platform, tmp_path, state)
    kept = keep or fresh or fault != "none" or not ages(platform)
    assert final["removed"] == ([] if kept else [IMAGE]), {
        "trace": final["trace"],
        "state": final,
    }


def test_fake_engine_writes_lf_like_podman(tmp_path):
    # Podman writes LF. Python on Windows would write CRLF.
    state_path = tmp_path / "state.json"
    state_path.write_text(json.dumps(inventory()), encoding="utf-8")
    engine = tmp_path / "engine.py"
    engine.write_text(FAKE, encoding="utf-8")
    proc = subprocess.run(
        [sys.executable, str(engine), "images"],
        env={**os.environ, "GC_STATE": str(state_path)},
        capture_output=True,
        check=False,
        timeout=15,
    )
    assert proc.returncode == 0, proc.stderr
    assert proc.stdout == f"sha256:{IMAGE}\n".encode()


def test_powershell_replay_runs_inside_its_temp_dir_like_production(
    tmp_path, monkeypatch
):
    seen = {}

    def record(command, **kwargs):
        seen.update(command=command, **kwargs)
        raise RuntimeError("recorded")

    module = sys.modules[__name__]
    monkeypatch.setattr(module, "PWSH", "pwsh-under-test")
    monkeypatch.setattr(module.subprocess, "run", record)
    monkeypatch.setenv("PATHEXT", ".COM;.EXE")
    monkeypatch.setenv("PSModuleAnalysisCachePath", r"C:\cache\ModuleAnalysisCache")
    with pytest.raises(RuntimeError, match="recorded"):
        replay_powershell(tmp_path, inventory())
    command, env = seen["command"], seen["env"]
    # Without PATHEXT, Windows PowerShell does not treat python.exe as a
    # program: it opens the fake engine in a new window and gets no output.
    assert env["PATHEXT"] == ".COM;.EXE"
    # The windows-latest runner points this at a prebuilt module analysis
    # cache. Without it, Windows PowerShell 5.1 analyses every installed
    # module (Az among them) at each start: 18-32 s instead of 0.3 s.
    assert env["PSModuleAnalysisCachePath"] == r"C:\cache\ModuleAnalysisCache"
    # disk-gc starts the GC with -ExecutionPolicy Bypass; a machine
    # policy such as AllSigned must not decide the replay either.
    assert command[command.index("-ExecutionPolicy") + 1] == "Bypass"
    # Windows writes caches under %SystemDrive% and %LOCALAPPDATA%; without
    # them, and with no cwd, they landed in the checkout.
    assert Path(seen["cwd"]) == tmp_path
    assert env["SystemDrive"] == os.environ.get("SystemDrive", "")
    for name in ("TEMP", "TMP", "LOCALAPPDATA", "APPDATA"):
        assert Path(env[name]).is_relative_to(tmp_path), name
    assert env.items() >= NO_STARTUP_PROFILE.items()


def test_powershell_override_must_name_an_executable(tmp_path):
    for override in (str(tmp_path / "missing"), str(tmp_path), ""):
        with pytest.raises(RuntimeError, match="PODMAN_GC_TEST_PWSH"):
            resolve_pwsh({"PODMAN_GC_TEST_PWSH": override})


def test_powershell_override_replaces_path_discovery():
    chosen = resolve_pwsh({"PODMAN_GC_TEST_PWSH": sys.executable})
    assert chosen is not None and Path(chosen).samefile(sys.executable)
    assert resolve_pwsh({}, which=lambda name: f"/found/{name}") == "/found/pwsh"


# Podman writes Created as Go's RFC 3339 time: nanoseconds, and Z or the
# engine's own offset. The age check must see that string, offset included.
@pytest.mark.parametrize(
    "created,deleted",
    [
        ("2020-01-01T00:00:00.123456789Z", True),
        ("2029-12-31T23:59:59+02:00", True),  # 21:59:59Z
        ("2029-12-31T21:59:59-01:00", False),  # 22:59:59Z: not two hours old
    ],
)
def test_powershell_ages_created_as_the_wire_string(tmp_path, created, deleted):
    state = inventory(containers={"def": container(created=created, status="exited")})
    state["images"][IMAGE]["Created"] = created
    final = run_platform("powershell", tmp_path, state)
    deleted = deleted and ages("powershell", created)
    assert final["removed"] == ([IMAGE] if deleted else []), final
    assert final["removed_containers"] == (["def"] if deleted else []), final


@pytest.mark.parametrize("platform", ["powershell"])
@pytest.mark.parametrize("created", [1577836800, None])
def test_non_string_created_is_kept(tmp_path, platform, created):
    state = inventory()
    state["images"][IMAGE]["Created"] = created
    assert run_platform(platform, tmp_path / "image", state)["removed"] == []
    state = inventory(containers={"def": container(created=created, status="exited")})
    final = run_platform(platform, tmp_path / "container", state)
    assert final["removed"] == [] and final["removed_containers"] == [], final
