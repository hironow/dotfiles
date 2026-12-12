#!/usr/bin/env bash
# Pa11y exits 2 for findings and 1 for a technical error.
set -euo pipefail
target=${1:?expected URL or file}
if [[ ! "$target" =~ ^https?:// ]]; then
  target=$(python3 -c 'import sys; from pathlib import Path; print(Path(sys.argv[1]).resolve(strict=True).as_uri())' "$target")
fi
status=0
report=$(bun x pa11y "$target" --reporter json --runner axe --runner htmlcs) || status=$?
if (( status != 0 && status != 2 )); then echo "Pa11y failed ($status)" >&2; exit "$status"; fi
printf '%s' "$report" | PA11Y_STATUS="$status" bun -e '
  const data = JSON.parse(await Bun.stdin.text());
  const issues = Array.isArray(data) ? data : data?.issues;
  if (!Array.isArray(issues) || issues.some(i => !["error","warning","notice"].includes(i?.type)) ||
      (process.env.PA11Y_STATUS === "2" && !issues.length)) throw Error("invalid Pa11y report");
  const n = issues.filter(i => i.type === "error").length;
  console.log("structure_errors: " + n + "\nstructure_score: " + Math.max(0, 100 - n * 5));
'
