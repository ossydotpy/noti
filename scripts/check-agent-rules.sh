#!/usr/bin/env bash
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"

trees=(
  server/internal
  server/cmd
  server/tests
  packages/sdk-ts/src
  packages/sdk-ts/tests
  packages/client-web/src
  packages/client-web/tests
  sdk-python/src
  sdk-python/tests
  packages/scripts
)

files=()
for tree in "${trees[@]}"; do
  if [[ ! -d "$tree" ]]; then
    printf 'missing tree: %s\n' "$tree"
    exit 1
  fi
  tree_file_count="${#files[@]}"
  while IFS= read -r -d '' file; do
    files+=("$file")
  done < <(find "$tree" -type f -print0)
  if [[ "${#files[@]}" -eq "$tree_file_count" ]]; then
    printf 'tree contains no files: %s\n' "$tree"
    exit 1
  fi
done

status=0

violation() {
  printf '%s\n' "$1"
  status=1
}

is_test_file() {
  case "$1" in
    *_test.go | *.test.ts | */test_*.py) return 0 ;;
  esac
  return 1
}

report_lines() {
  while IFS= read -r hit; do
    violation "$1: $hit"
  done <<< "$2"
}

header_style() {
  case "$1" in
    *.go) printf 'go' ;;
    *.ts) printf 'ts' ;;
    *.py) printf 'py' ;;
  esac
}

test_files=()
for file in "${files[@]}"; do
  if is_test_file "$file"; then
    test_files+=("$file")
  fi
done

markers="$(grep -nHEI '\b(TODO|FIXME|XXX|HACK)\b' "${files[@]}" || true)"
if [[ -n "$markers" ]]; then
  report_lines "forbidden marker" "$markers"
fi

header_check='
function content(s) {
  sub(/^[ \t]+/, "", s)
  sub(/[ \t]+$/, "", s)
  if (s ~ /^go:/) return 0
  if (s ~ /^\+build/) return 0
  if (s ~ /^Code generated .* DO NOT EDIT\.$/) return 0
  return length(s) > 0
}
BEGIN { phase = "start"; seen = 0; bad = 0 }
{
  line = $0
  if (phase == "done") next
  if (phase == "start") {
    if (line ~ /^[ \t]*$/) next
    if (style == "py" && line ~ /^[ \t]*#/) phase = "hash"
    else if (style != "py" && line ~ /^[ \t]*\/\*/) phase = "block"
    else if (style != "py" && line ~ /^[ \t]*\/\//) phase = "slash"
    else { bad = 1; phase = "done"; next }
  }
  if (phase == "slash") {
    if (line !~ /^[ \t]*\/\//) { phase = "done"; next }
    body = line
    sub(/^[ \t]*\/\//, "", body)
    if (content(body)) seen = 1
    next
  }
  if (phase == "hash") {
    if (line !~ /^[ \t]*#/) { phase = "done"; next }
    body = line
    sub(/^[ \t]*#/, "", body)
    if (content(body)) seen = 1
    next
  }
  if (phase == "block") {
    body = line
    sub(/^[ \t]*\/\*/, "", body)
    if (body ~ /\*\//) {
      sub(/\*\/.*/, "", body)
      if (content(body)) seen = 1
      phase = "done"
      next
    }
    if (content(body)) seen = 1
    next
  }
}
END {
  if (phase == "block") bad = 1
  if (bad || !seen) {
    printf "%s: missing failure-mode header\n", FILENAME
    exit 1
  }
}
'

for file in "${test_files[@]}"; do
  if ! awk -v style="$(header_style "$file")" "$header_check" "$file"; then
    status=1
  fi
done

exit "$status"
