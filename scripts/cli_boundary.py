"""Run the CLI and hook boundaries or the local mutation sweep (see docs/cli-gates.md)."""

from __future__ import annotations

import argparse
import ast
import hashlib
import os
import re
import shutil
import stat
import subprocess
import sys
import tempfile
from collections import Counter
from collections.abc import Callable
from dataclasses import dataclass
from functools import partial
from pathlib import Path, PurePosixPath

ROOT = Path(__file__).resolve().parents[1]
# One line for each Go package and Python script that does not have to pass.
EXCEPTIONS = "scripts/core-shell-gate-exceptions.txt"


@dataclass(frozen=True)
class Target:
    module: str
    cores: tuple[str, ...]
    shells: tuple[str, ...] = (".",)
    decisions: str = "shell-decisions.txt"
    extra_sweeps: tuple[str, ...] = ()
    boundary_only: tuple[str, ...] = ()
    pure_imports: tuple[str, ...] = ()
    # every_platform: the module has code for each system, so the gate runs
    # once per platform and reads the decisions of that family as well.
    every_platform: bool = False

    @property
    def name(self) -> str:
        """The folder of its decision list; a module can hold more than one."""
        return str(PurePosixPath(self.module, self.decisions).parent)

    @property
    def parts(self) -> tuple[str, ...]:
        """The path of every package that it judges."""
        packages = (*self.shells, *("internal/" + core for core in self.cores))
        return tuple(str(PurePosixPath(self.module, path)) for path in packages)

    @property
    def sweeps(self) -> tuple[str, ...]:
        return (
            tuple(name for name in self.cores if name not in self.boundary_only)
            + self.extra_sweeps
        )


HOOKS = Target(
    "tools/agent-hooks",
    (
        "applypatch",
        "bashsubst",
        "commandguard",
        "fileguard",
        "formatter",
        "hookpolicy",
        "ir",
        "pipath",
        "project",
        "pyshlex",
        "rtkpolicy",
        "secretguard",
    ),
    ("./internal/launch", "./internal/rtkjson", "./internal/manifestjson"),
    # Output only strips NULs and trailing newlines; no supported mutation sites.
    boundary_only=("bashsubst",),
    every_platform=True,
)
EVERY_PLATFORM = (
    ("linux", "amd64"),
    ("linux", "arm64"),
    ("darwin", "amd64"),
    ("darwin", "arm64"),
    ("windows", "amd64"),
)


REPO_LINT = Target(
    "tools/repo-lint", ("rules", "jsonc", "hclblocks"), (".", "./internal/load")
)
TARGETS = (
    HOOKS,
    Target(
        "tools/agent-bump",
        ("bump",),
        (".", "./internal/update"),
        extra_sweeps=("update",),
    ),
    Target("tools/agent-home-refs", ("homerefs",)),
    Target("tools/bump-tool", ("pins",)),
    Target("tools/ci-audit", ("jobaudit", "shardcheck"), (".", "./internal/ghrest")),
    Target(
        "tools/agent-hooks",
        ("latency",),
        ("./cmd/hooklatency",),
        "cmd/hooklatency/shell-decisions.txt",
    ),
    Target(
        "tools/agent-hooks",
        (
            "binarypath",
            "codexpolicy",
            "homeplan",
            "hookown",
            "registrationfile",
            "releasecleanup",
            "shellchoice",
            "switchjournal",
        ),
        ("./cmd/homesync", "./internal/homeswitch"),
        "cmd/homesync/shell-decisions.txt",
        # Turn bytes into values and back; they read nothing themselves.
        pure_imports=(
            "github.com/goccy/go-json/jsontext",
            "github.com/goccy/go-json/v2",
        ),
    ),
    Target(
        "tools/disk-gc",
        ("cleanup", "runner", "podman", "status"),
        (".", "./internal/folders"),
        # Each turns bytes into values and back; none of them reads
        # anything itself.
        pure_imports=("github.com/goccy/go-json", "encoding/csv", "encoding/xml"),
        every_platform=True,
    ),
    Target(
        "tools/dns-records",
        ("dnsreport", "wire"),
        # Packs and parses bytes; it opens no connection.
        pure_imports=("golang.org/x/net/dns/dnsmessage",),
    ),
    Target(
        "tools/doctor",
        (
            "aitools",
            "codexhooks",
            "diagnosis",
            "guards",
            "homes",
            "machine",
            "mcp",
            "npmrogue",
            "plugins",
            "pythonretired",
            "reconcile",
            "report",
            "skills",
            "winhost",
        ),
        (".", "./cmd/agent-plugins", "./cmd/skills-lock", "./internal/system"),
        # Turn bytes into values and back; they read nothing themselves.
        pure_imports=("github.com/BurntSushi/toml", "github.com/goccy/go-json"),
        every_platform=True,
    ),
    Target("tools/forbidden-tokens", ("tokenscan",)),
    Target("tools/gcloud-auth-check", ("authcheck",)),
    Target(
        "tools/jev",
        ("effort", "keyfile", "launch", "piagent", "proxy", "verdict"),
        # Turns bytes into values and back; it reads nothing itself.
        pure_imports=("github.com/goccy/go-json",),
        every_platform=True,
    ),
    Target("tools/gcp-cost-audit", ("costaudit",)),
    Target(
        "tools/headroom-compress-measure",
        ("compression",),
        # Turns bytes into values and back; it reads nothing itself.
        pure_imports=("github.com/goccy/go-json",),
    ),
    Target("tools/mise-versions", ("generation",)),
    Target("tools/text-hygiene", ("hygiene",)),
    Target("tools/tofu-plan-summary", ("planreview",)),
    REPO_LINT,
    Target("templates/agent-baseline/tools/commitmarkers", ("markers",)),
    Target("templates/agent-baseline/tools/draftci", ("draft",)),
    Target("templates/agent-baseline/tools/consumerpolicy", ("policy",)),
)


def _snapshot(source: Path, destination: Path) -> None:
    mode = source.lstat().st_mode
    if source.is_junction() or stat.S_ISLNK(mode):
        raise ValueError(f"not a snapshot input: {source}")
    if stat.S_ISDIR(mode):
        destination.mkdir(mode=0o700, parents=True)
        for entry in source.iterdir():
            if entry.name not in {".git", ".pi"}:
                _snapshot(entry, destination / entry.name)
    elif stat.S_ISREG(mode):
        shutil.copyfile(source, destination)
    else:
        raise ValueError(f"not a snapshot input: {source}")


def _digest(path: Path) -> str:
    if not stat.S_ISREG(path.lstat().st_mode):
        raise ValueError(f"expected a regular file: {path}")
    with path.open("rb") as handle:
        return hashlib.file_digest(handle, "sha256").hexdigest()


def _manifest(root: Path) -> dict[Path, str]:
    result = {}
    for folder, dirs, files in root.walk(on_error=_raise_walk_error):
        for name in dirs:
            if (folder / name).is_junction():
                raise ValueError(f"unexpected junction: {folder / name}")
        for name in files:
            result[folder / name] = _digest(folder / name)
    return result


def _raise_walk_error(error: OSError) -> None:
    raise error


def _verify(binary: Path, trusted: str) -> None:
    if _digest(binary) != trusted:
        raise ValueError(f"inspection tool digest mismatch: {binary}")


def _go_env() -> dict[str, str]:
    env = dict(
        os.environ,
        GOENV="off",
        GOWORK="off",
        GOFLAGS="-mod=readonly",
        GOTOOLCHAIN="local",
    )
    for key in ("GOOS", "GOARCH"):
        env.pop(key, None)
    return env


def _check(
    target: Target,
    module: Path,
    binary: Path,
    digest: str,
    go: Path,
    preflight: Path | None = None,
    *,
    platform: tuple[str, str] = ("linux", "amd64"),
    decisions: Path | None = None,
) -> int:
    env = dict(_go_env(), GOPROXY="off", GOOS=platform[0], GOARCH=platform[1])
    args = [str(binary), "-go", str(go), "-module", str(module)]
    for core in target.cores:
        args.extend(["-core", "./internal/" + core])
    for shell in target.shells:
        args.extend(["-shell", shell])
    for path in target.pure_imports:
        args.extend(["-allow-import", path])
    if target == REPO_LINT:
        if preflight is None:
            raise ValueError("repo-lint requires an import preflight")
        root = module.parents[1]
        before = _manifest(module)
        pre = subprocess.run(
            [preflight, "--check-core-imports", "--root", root],
            cwd=root,
            env=env,
            check=False,
        )
        if pre.returncode:
            return pre.returncode
        if before != _manifest(module):
            raise ValueError("snapshot changed during import preflight")
        args.extend(["-allow-import", "go/version", "-allow-import", "html"])
    _verify(binary, digest)
    return subprocess.run(
        [*args, "-decisions", decisions or module / target.decisions],
        cwd=module,
        env=env,
        check=False,
    ).returncode


def _copy_tool(checker: Path, digest: str, private: Path) -> Path:
    if not checker.is_absolute():
        raise ValueError("inspection tool path must be absolute")
    binary = private / ("checker.exe" if os.name == "nt" else "checker")
    _snapshot(checker, binary)
    _verify(binary, digest)
    binary.chmod(0o700)
    return binary


def check_repo_lint(
    module: Path, preflight: Path | None, checker: Path, trusted_digest: str, go: Path
) -> int:
    if (preflight is not None and not preflight.is_absolute()) or not go.is_absolute():
        raise ValueError("preflight and go paths must be absolute")
    with tempfile.TemporaryDirectory(prefix="repo-lint-gate-") as tmp:
        private = Path(tmp)
        binary = _copy_tool(checker, trusted_digest, private)
        captured = private / "snapshot" / REPO_LINT.module
        _snapshot(module, captured)
        if preflight is None:
            preflight = private / ("lint.exe" if os.name == "nt" else "lint")
            subprocess.run(
                [go, "build", "-o", preflight, "."],
                cwd=captured,
                env=_go_env(),
                check=True,
            )
        return _check(REPO_LINT, captured, binary, trusted_digest, go, preflight)


def check_packages(
    target: Target, binary: Path, digest: str, go: Path, *, platform: tuple[str, str]
) -> int:
    module = ROOT / target.module
    packages = [*target.shells, *("./internal/" + core for core in target.cores)]
    system, arch = platform
    # Warm dependencies for the build tags used by the offline inspector.
    subprocess.run(
        [go, "list", "-deps", *packages],
        cwd=module,
        env=dict(_go_env(), GOOS=system, GOARCH=arch),
        stdout=subprocess.DEVNULL,
        check=True,
    )
    with tempfile.TemporaryDirectory(prefix="cli-decisions-") as tmp:
        decisions = module / target.decisions
        if target.every_platform:
            family = "windows" if system == "windows" else "unix"
            extra = module / f"shell-decisions-{family}.txt"
            combined = Path(tmp) / "shell-decisions.txt"
            combined.write_bytes(
                decisions.read_bytes().rstrip(b"\r\n") + b"\n" + extra.read_bytes()
            )
            decisions = combined
        return _check(
            target, module, binary, digest, go, platform=platform, decisions=decisions
        )


def _platforms(target: Target) -> tuple[tuple[str, str], ...]:
    return EVERY_PLATFORM if target.every_platform else EVERY_PLATFORM[:1]


def _built_files(
    target: Target, go: Path, platform: tuple[str, str]
) -> dict[str, set[str]]:
    """The Go files of each core that this platform's build takes in."""
    module = ROOT / target.module
    packages = ["./internal/" + core for core in target.cores]
    # -e: a package whose build leaves out every file is listed, not an error.
    listed = subprocess.check_output(
        [
            go,
            "list",
            "-e",
            "-f",
            '{{join .GoFiles "|"}}|{{join .CgoFiles "|"}}',
            *packages,
        ],
        cwd=module,
        env=dict(_go_env(), GOOS=platform[0], GOARCH=platform[1]),
        encoding="utf-8",
        errors="replace",
    ).splitlines()
    if len(listed) != len(packages):
        raise ValueError(f"{target.module}: go list named {len(listed)} packages")
    return {
        core: set(filter(None, line.split("|")))
        for core, line in zip(target.cores, listed)
    }


def unjudged_core_files(target: Target, go: Path) -> list[str]:
    """Go files of a core that no judged build takes in, so nobody reads them.

    The inspector judges one build of a package at a time, and a target names
    the platforms it is judged on. A file that every one of them leaves out,
    `io_windows.go` in a core that only Linux judges, is code without a gate.
    Only cores are judged this way: a shell may hold a build of its own.
    """
    platforms = _platforms(target)
    built: dict[str, set[str]] = {core: set() for core in target.cores}
    for platform in platforms:
        for core, names in _built_files(target, go, platform).items():
            built[core] |= names
    judged = ", ".join("/".join(platform) for platform in platforms)
    problems = []
    for core in target.cores:
        folder = ROOT / target.module / "internal" / core
        if not folder.is_dir():
            continue  # The inventory says that a core has moved or gone.
        here = {
            entry.name
            for entry in folder.iterdir()
            # A folder can be called x.go; only a file holds Go code.
            if entry.suffix == ".go"
            and not entry.name.endswith("_test.go")
            and entry.is_file()
        }
        problems += [
            f"{target.module}/internal/{core}/{name}: no judged platform builds "
            f"it, so the gate reads none of its code. Judged: {judged} "
            "(docs/cli-gates.md)"
            for name in sorted(here - built[core])
        ]
    return problems


def _judge(name: str, check: Callable[[], int | list[str]]) -> list[str]:
    """Why a check is red, or nothing. What cannot be judged is red too."""
    print(name, flush=True)
    try:
        result = check()
    except (OSError, SyntaxError, ValueError, subprocess.CalledProcessError) as exc:
        result = [f"not judged: {exc}"]
    if isinstance(result, int):
        result = [f"exit {result}"] if result else []
    return [f"RED {name}: {problem}" for problem in result]


def check_target(target: Target, binary: Path, digest: str, go: Path) -> list[str]:
    """Judge a target on each of its platforms, also after a red one."""
    red = _judge(f"{target.name} core files", partial(unjudged_core_files, target, go))
    if target == REPO_LINT:
        module = ROOT / target.module
        check = partial(check_repo_lint, module, None, binary, digest, go)
        return red + _judge(target.name, check)
    for platform in _platforms(target):
        check = partial(check_packages, target, binary, digest, go, platform=platform)
        red += _judge(f"{target.name} {'/'.join(platform)}", check)
    return red


PYTHON_TESTS = {
    "account_home_policy": "account_home_policy",
    "doctor_lines": "doctor_lines",
    "agent_hook_policy": "agent_hook_plan",
    "agent_hook_codex_policy": "agent_hook_codex_plan",
    "agent_hook_retirement_policy": "agent_hook_retirement_policy",
    "agent_hook_retirement_facts": "agent_hook_retirement_facts",
}
PYTHON_ADAPTERS = (
    "agent_hook_plan",
    "agent_hook_codex_plan",
)


def python_parts() -> tuple[str, ...]:
    return tuple(f"scripts/{name}.py" for name in (*PYTHON_TESTS, *PYTHON_ADAPTERS))


def find_code() -> set[str]:
    """The folder of every Go package and the path of every Python script in scope."""
    # Go counts in the first two places, Python only directly in scripts/.
    places = ("tools", "templates/agent-baseline/tools", ":(glob)scripts/*.py")
    listing = ["git", "ls-files", "-z", "--cached", "--others", "--exclude-standard"]
    names = subprocess.check_output([*listing, "--", *places], cwd=ROOT)
    code = set()
    for name in filter(None, os.fsdecode(names).split("\0")):
        path = PurePosixPath(name)
        if "testdata" in path.parent.parts:
            continue
        try:
            mode = (ROOT / path).lstat().st_mode
        except (FileNotFoundError, NotADirectoryError):
            continue  # It was deleted, and the index still has it.
        if stat.S_ISDIR(mode):
            continue  # Another repository, such as a submodule.
        if not (ROOT / path).is_file():
            raise ValueError(f"{name}: no regular file, and no link to one")
        if path.suffix == ".go" and not path.name.endswith("_test.go"):
            code.add(str(path.parent))
        elif path.suffix == ".py" and str(path.parent) == "scripts":
            code.add(name)
    if not code:
        raise ValueError("found no Go package and no Python script")
    return code


def read_exceptions(text: str) -> set[str]:
    """The paths in EXCEPTIONS; each stands there once, with a reason."""
    paths: set[str] = set()
    for number, line in enumerate(text.split("\n"), 1):
        if not line.strip() or line.startswith("#"):
            continue
        fields = re.fullmatch(r"(\S+)\s+\S.*", line.rstrip())
        if not fields or fields[1] in paths:
            why = "stands here twice" if fields else "is not a path and its reason"
            raise ValueError(f"{EXCEPTIONS}:{number}: {line.strip()!r} {why}")
        paths.add(fields[1])
    return paths


def inventory(excused: set[str]) -> list[str]:
    """What has no place in a target or in EXCEPTIONS, or a wrong one."""
    code = find_code()
    print(f"found {len(code)} Go packages and Python scripts", flush=True)
    targets = [("scripts", python_parts()), *((t.name, t.parts) for t in TARGETS)]
    names = Counter(name for name, _ in targets)
    judged = Counter(path for _, parts in targets for path in parts)
    required = {p for _, parts in targets if not excused & set(parts) for p in parts}
    left_out = f"{len(code - required)} of {len(code)}"
    print(f"{left_out} are not judged by a required target", flush=True)
    problems = [
        f"{name}: two targets have this name" for name in names if names[name] > 1
    ]
    problems += [f"{path}: judged twice" for path in judged if judged[path] > 1]
    problems += [
        f"{path}: in no target and not in {EXCEPTIONS}. New, moved or renamed code "
        "has to pass the gate as a part of a target, or a person changes the rule "
        "(docs/cli-gates.md)"
        for path in sorted(code - set(judged) - excused)
    ]
    problems += [
        f"{path}: has a line in {EXCEPTIONS}, but is not the path of one Go package "
        "or Python script"
        for path in sorted(excused - code)
    ]
    for name, parts in targets:
        if excused.intersection(parts) and (rest := set(parts) - excused):
            problems.append(
                f"{name}: only a part of it has a line in {EXCEPTIONS}; "
                f"without one: {', '.join(sorted(rest))}"
            )
    return problems


def new_exceptions(excused: set[str]) -> list[str]:
    """The paths in EXCEPTIONS that it did not have where HEAD left main."""

    def git(*args: str) -> str:
        return subprocess.check_output(["git", *args], cwd=ROOT).decode("utf-8")

    if git("rev-parse", "--is-shallow-repository").strip() != "false":
        raise ValueError(
            "this clone is shallow, so the history of main is missing: "
            "git fetch --unshallow (in a workflow: fetch-depth: 0)"
        )
    # The full name: a tag or a branch could be called origin/main too.
    base = git("merge-base", "refs/remotes/origin/main", "HEAD").strip()
    main = read_exceptions(git("cat-file", "blob", f"{base}:{EXCEPTIONS}"))
    return [
        f"{path}: a new line in {EXCEPTIONS}, and lines only go away. The code has to "
        "pass the gate, or a person changes the rule (docs/cli-gates.md)"
        for path in sorted(excused - main)
    ]


def judge_or_leave_out(
    name: str, judge: Callable[[], list[str]], lines: set[str], *, required: bool
) -> list[str]:
    """Judge a target. One with lines in EXCEPTIONS does not have to pass yet."""
    if lines and required:
        print("not required yet:", name, flush=True)
        return []
    red = judge()
    if lines and not red:
        return [f"RED {name}: green, so its lines in {EXCEPTIONS} are no longer needed"]
    return red


def check_python_imports(path: Path) -> None:
    """Narrow the checker's two module-wide exceptions to the APIs used here."""
    tree = ast.parse(path.read_bytes(), filename=str(path))
    parents = {
        child: parent
        for parent in ast.walk(tree)
        for child in ast.iter_child_nodes(parent)
    }
    allowed_types = {"Iterable", "Mapping", "Sequence"}
    bindings: dict[str, ast.alias] = {}
    for node in ast.walk(tree):
        if not isinstance(node, (ast.Import, ast.ImportFrom)):
            continue
        for alias in node.names:
            module = node.module if isinstance(node, ast.ImportFrom) else alias.name
            if module not in {"collections.abc", "re"}:
                continue
            valid = (
                isinstance(node, ast.Import)
                and module == "re"
                or isinstance(node, ast.ImportFrom)
                and node.level == 0
                and module == "collections.abc"
                and alias.name in allowed_types
            )
            if (
                not valid
                or alias.asname
                or alias.name in bindings
                or parents[node] is not tree
            ):
                raise ValueError(
                    f"{path}:{node.lineno}: unsupported import of {module}"
                )
            bindings[alias.name] = alias

    for name in ast.walk(tree):
        # Parameters, declarations and pattern captures bind without a Name(Store).
        match name:
            case ast.alias():
                bound = name.asname or name.name.partition(".")[0]
                if bindings.get(bound) is name:
                    continue
            case ast.arg():
                bound = name.arg
            case ast.MatchMapping():
                bound = name.rest
            case (
                ast.FunctionDef()
                | ast.AsyncFunctionDef()
                | ast.ClassDef()
                | ast.ExceptHandler()
                | ast.MatchAs()
                | ast.MatchStar()
                | ast.TypeVar()
                | ast.TypeVarTuple()
                | ast.ParamSpec()
            ):
                bound = name.name
            case _:
                bound = None
        if bound in bindings or (bound == "*" and bindings):
            raise ValueError(f"{path}: shadows an import exception: {bound}")
        if not isinstance(name, ast.Name) or name.id not in bindings:
            continue
        parent = parents[name]
        if name.id == "re":
            call = parents.get(parent)
            if (
                isinstance(parent, ast.Attribute)
                and parent.attr == "compile"
                and isinstance(call, ast.Call)
                and call.func is parent
                and not call.keywords
                and len(call.args) == 1
                and isinstance(call.args[0], ast.Constant)
                and isinstance(call.args[0].value, str)
            ):
                continue
        else:
            annotation: ast.AST = name
            while isinstance(parent, (ast.Subscript, ast.Tuple, ast.BinOp)):
                annotation = parent
                parent = parents[annotation]
            if isinstance(parent, ast.arg) and parent.annotation is annotation:
                continue
        raise ValueError(f"{path}:{name.lineno}: unsupported use of {name.id}")


def check_python(binary: Path, digest: str, module: Path) -> int:
    module.mkdir()
    args = [str(binary), "-lang", "python", "-module", str(module)]
    for role, names in (("-core", PYTHON_TESTS), ("-shell", PYTHON_ADAPTERS)):
        for name in names:
            source = name + ".py"
            _snapshot(ROOT / "scripts" / source, module / source)
            args.extend([role, source])
    decisions = module / "shell-decisions.txt"
    _snapshot(ROOT / "scripts" / decisions.name, decisions)
    before = _manifest(module)
    for name in PYTHON_TESTS:
        check_python_imports(module / (name + ".py"))
    if _manifest(module) != before:
        raise ValueError("Python snapshot changed during import preflight")
    _verify(binary, digest)
    return subprocess.run(
        [
            *args,
            "-allow-import",
            "collections.abc",
            "-allow-import",
            "re",
            "-decisions",
            decisions,
        ],
        cwd=module,
        env=python_env(),
        check=False,
    ).returncode


def sweep_python(binary: Path, digest: str, module: Path, workers: int) -> None:
    stage_python(module)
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
        cwd=module,
        env=python_env(),
        check=True,
    )
    for core, suite in PYTHON_TESTS.items():
        print("mutation", core, flush=True)
        survivors = ROOT / "scripts" / "mutation" / core / "mutation-survivors.txt"
        _verify(binary, digest)
        subprocess.run(
            [
                binary,
                "-lang",
                "python",
                "-python",
                sys.executable,
                "-module",
                module,
                "-package",
                f"scripts/{core}.py",
                "-tests",
                f"tests/unit/test_{suite}.py",
                "-survivors",
                survivors,
                "-workers",
                str(workers),
            ],
            cwd=module,
            env=python_env(),
            check=True,
        )


def stage_python(destination: Path) -> None:
    scripts = destination / "scripts"
    tests = destination / "tests/unit"
    harness = destination / "dump/harness"
    scripts.mkdir(parents=True)
    tests.mkdir(parents=True)
    harness.mkdir(parents=True)
    # The adapters read the declared agent homes when they are imported.
    _snapshot(ROOT / "dump/harness/agent-homes.json", harness / "agent-homes.json")
    # Include the adapters and their sibling imports, never cached bytecode.
    for source in (ROOT / "scripts").iterdir():
        if source.suffix == ".py":
            _snapshot(source, scripts / source.name)
    for name in (
        "conftest.py",
        "_checkout_guard.py",
        "_pwsh.py",
        *(f"test_{target}.py" for target in PYTHON_TESTS.values()),
    ):
        _snapshot(ROOT / "tests/unit" / name, tests / name)


def python_env() -> dict[str, str]:
    env = os.environ.copy()
    for key in ("PYTHONPATH", "PYTHONHOME", "PYTEST_ADDOPTS", "PYTEST_PLUGINS"):
        env.pop(key, None)
    return dict(env, PYTHONDONTWRITEBYTECODE="1", PYTEST_DISABLE_PLUGIN_AUTOLOAD="1")


def _revision() -> bytes:
    if subprocess.check_output(["git", "status", "--porcelain"], cwd=ROOT):
        raise ValueError("mutation sweep requires a clean checkout")
    return subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=ROOT).strip()


def run(mode: str, workers: int) -> int:
    mutation = mode == "mutation"
    key = "MUTATION_SWEEP" if mutation else "CORE_SHELL_GATE"
    digest = os.environ[key + "_SHA256"]
    revision = _revision() if mutation else None
    launcher = shutil.which("go")
    if not launcher:
        raise ValueError("go not found")
    env = _go_env()
    goroot = subprocess.check_output([launcher, "env", "GOROOT"], cwd=ROOT, env=env)
    go = (
        Path(os.fsdecode(goroot.strip()))
        / "bin"
        / ("go.exe" if os.name == "nt" else "go")
    )
    with tempfile.TemporaryDirectory(prefix="cli-gates-") as tmp:
        private = Path(tmp)
        binary = _copy_tool(Path(os.environ[key]), digest, private)
        red: list[str] = []
        excused: set[str] = set()
        required = mode == "check-required"
        if mutation:
            sweep_python(binary, digest, private / "python", workers)
        else:
            excused = read_exceptions((ROOT / EXCEPTIONS).read_text(encoding="utf-8"))
            red += _judge("inventory", partial(inventory, excused))
            red += _judge("comparison with main", partial(new_exceptions, excused))
            check = partial(check_python, binary, digest, private / "python")
            judge = partial(_judge, "scripts", check)
            lines = excused.intersection(python_parts())
            red += judge_or_leave_out("scripts", judge, lines, required=required)
        for target in TARGETS:
            module = ROOT / target.module
            print(mode, target.module, flush=True)
            if mutation:
                for core in target.sweeps:
                    pkg = "./internal/" + core
                    survivors = module / pkg / "mutation-survivors.txt"
                    if not survivors.is_file():
                        raise ValueError(f"missing survivor list: {survivors}")
                    _verify(binary, digest)
                    subprocess.run(
                        [
                            binary,
                            "-go",
                            go,
                            "-module",
                            module,
                            "-package",
                            pkg,
                            "-survivors",
                            survivors,
                            "-workers",
                            str(workers),
                        ],
                        cwd=ROOT,
                        env=env,
                        check=True,
                    )
                continue

            judge = partial(check_target, target, binary, digest, go)
            lines = excused.intersection(target.parts)
            red += judge_or_leave_out(target.name, judge, lines, required=required)
    if red:
        print("\n".join(red), flush=True)
        return 1
    if mutation and _revision() != revision:
        raise ValueError("HEAD changed during mutation sweep")
    return 0


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("mode", choices=("check", "check-required", "mutation"))
    parser.add_argument("--workers", type=int, default=2)
    args = parser.parse_args()
    try:
        sys.exit(run(args.mode, args.workers))
    except (KeyError, OSError, ValueError, subprocess.CalledProcessError) as exc:
        sys.exit(f"CLI gate failed: {exc}")
