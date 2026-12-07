#!/usr/bin/env bash
# Score one ablation worktree. Usage: score.sh <worktree-root>
# Copies rubric tests in, runs them, prints PASS counts, then removes rubrics.
set -euo pipefail
root=${1:?worktree root}
here=$(cd "$(dirname "$0")" && pwd)
cp "$here/fixtures/rubric_recording_saved_test.go" "$root/internal/app/rubric_recording_saved_test.go"
cp "$here/fixtures/rubric_window_status_test.go" "$root/internal/app/rubric_window_status_test.go"
cleanup() {
  rm -f "$root/internal/app/rubric_recording_saved_test.go" \
        "$root/internal/app/rubric_window_status_test.go"
}
trap cleanup EXIT
cd "$root"
t1=0
t2=0
if go test ./internal/app -count=1 -run '^TestRubricRecordingSavedLabel$' >/tmp/ksana-rubric-t1.out 2>&1; then
  t1=5
else
  t1=0
fi
if go test ./internal/app -count=1 -run '^TestRubricWindowCaptureFailureStatus$' >/tmp/ksana-rubric-t2.out 2>&1; then
  t2=5
else
  t2=0
fi
echo "T1=$t1 T2=$t2 TOTAL=$((t1 + t2))"
echo "--- T1 ---"; cat /tmp/ksana-rubric-t1.out
echo "--- T2 ---"; cat /tmp/ksana-rubric-t2.out
