#!/usr/bin/env bash
set -euo pipefail
status=0
report=$(bun x html-validate "${1:?expected HTML file}" --formatter json) || status=$?
if (( status != 0 && status != 1 )); then echo "html-validate failed ($status)" >&2; exit "$status"; fi
printf '%s' "$report" | VALIDATE_STATUS="$status" bun -e '
  const data = JSON.parse(await Bun.stdin.text());
  const results = Array.isArray(data) ? data : data?.results;
  if (!Array.isArray(results) || !results.length ||
      results.some(r => !Array.isArray(r?.messages) || r.messages.some(m => ![1,2].includes(m?.severity)))) {
    throw Error("invalid html-validate report");
  }
  const count = results.flatMap(r => r.messages).filter(m => m.severity === 2).length;
  if (process.env.VALIDATE_STATUS === "1" && !count) throw Error("html-validate failed without a reported error");
  console.log("validation_errors: " + count);
'
