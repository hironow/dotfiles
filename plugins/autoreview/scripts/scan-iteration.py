"""Record a complete baseline, or compare it with a fresh scan of the same files."""

import argparse
import hashlib
import json
import subprocess
import sys
from pathlib import Path


def git(*args: str) -> bytes:
    return subprocess.check_output(["git", *args])


def scan(rules: Path, files: list[str]) -> dict:
    counts = {}
    signatures = {}
    version = None
    for category in sorted(rules.iterdir()):
        if not category.is_dir() or category.name == "tests":
            continue
        configs = sorted(
            p for p in category.rglob("*") if p.suffix in (".yaml", ".yml")
        )
        if not configs:
            raise ValueError(f"empty category: {category}")
        signatures[category.name] = {
            str(p.relative_to(category)): hashlib.sha256(p.read_bytes()).hexdigest()
            for p in configs
        }
        report = json.loads(
            subprocess.check_output(
                [
                    "semgrep",
                    "scan",
                    "--strict",
                    "--metrics=off",
                    "--json",
                    "--config",
                    str(category),
                    "--",
                    *files,
                ]
            )
        )
        if (
            report["errors"] != []
            or not isinstance(report["results"], list)
            or set(report["paths"]["scanned"]) != set(files)
            or not report.get("version")
        ):
            raise ValueError(f"incomplete {category.name} scan")
        if version is not None and version != report["version"]:
            raise ValueError("scanner version changed")
        version = report["version"]
        per_file = dict.fromkeys(files, 0)
        for result in report["results"]:
            per_file[result["path"]] += 1
        counts[category.name] = per_file
    if not counts:
        raise ValueError("no guardrail categories")
    return {"rules": signatures, "version": version, "counts": counts}


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--rules", required=True, type=Path)
    parser.add_argument(
        "--before",
        type=Path,
        help="compare against this baseline instead of recording one",
    )
    parser.add_argument("category")
    parser.add_argument(
        "files", nargs="+", help="primary file first, then every other file in the fix"
    )
    args = parser.parse_args()
    root = Path.cwd().resolve()
    if Path(git("rev-parse", "--show-toplevel").decode().strip()).resolve() != root:
        raise ValueError("run in the repository root")
    files = [str(Path(f).resolve(strict=True).relative_to(root)) for f in args.files]
    if len(set(files)) != len(files) or not all(Path(f).is_file() for f in files):
        raise ValueError("expected distinct existing files")
    git("ls-files", "--error-unmatch", "--", *files)
    if git("status", "--porcelain", "--untracked-files=no"):
        raise ValueError("expected a clean tracked worktree before scanning")
    head = git("rev-parse", "HEAD").decode().strip()
    context = {"root": str(root), "category": args.category, "files": files}
    if args.before:
        baseline = json.loads(args.before.read_bytes())
        if baseline["context"] != context:
            raise ValueError("scan targets differ from baseline")
        base = baseline["head"]
        git("merge-base", "--is-ancestor", base, head)
        changed = (
            git("diff", "--no-renames", "--name-only", "-z", base, head, "--")
            .decode()
            .split("\0")
        )
        if set(filter(None, changed)) - set(files):
            raise ValueError("changed files outside the baseline")
    snapshot = scan(args.rules, files)
    selected = snapshot["counts"][args.category][files[0]]
    if not args.before:
        print(
            json.dumps(
                {
                    "context": context,
                    "head": head,
                    "scan": snapshot,
                    "primary_count": selected,
                }
            )
        )
        return
    previous = baseline["scan"]
    if any(previous[k] != snapshot[k] for k in ("rules", "version")):
        raise ValueError("rules or scanner version changed")
    regressions = [
        (cat, file)
        for cat, counts in snapshot["counts"].items()
        for file, count in counts.items()
        if count > previous["counts"][cat][file]
    ]
    before = previous["counts"][args.category][files[0]]
    decision = (
        "revert"
        if regressions
        else "keep"
        if selected < before
        else "assess-simplification"
    )
    print(
        json.dumps(
            {
                "before": before,
                "after": selected,
                "decision": decision,
                "regressions": regressions,
            }
        )
    )


if __name__ == "__main__":
    try:
        main()
    except (
        KeyError,
        OSError,
        ValueError,
        TypeError,
        subprocess.CalledProcessError,
    ) as error:
        sys.exit(f"scan unavailable: {error}")
