#!/usr/bin/env bash
# Usage: blind_diff.sh <worktree> <out-dir-label>
set -euo pipefail
wt=${1:?}
label=${2:?}
out=$(cd "$(dirname "$0")/.." && pwd)/artifacts/"$label"
mkdir -p "$out"
git -C "$wt" diff -- internal/app/recording_saved.go internal/app/window_capture_status.go \
  internal/app/recording_saved_test.go internal/app/window_capture_status_test.go \
  > "$out/diff.patch" || true
# Strip obvious condition markers from AGENTS if present in diff (should not be)
sed -i '' -e 's/eval\/ablation-[ABC]//g' -e 's/condition [ABC]//g' "$out/diff.patch" 2>/dev/null || true
bash "$(dirname "$0")/score.sh" "$wt" | tee "$out/score.txt"
