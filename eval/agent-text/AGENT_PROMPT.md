# Ablation agent brief

Complete both tasks in order:

1. `eval/agent-text/tasks/T1-recording-saved.md`
2. `eval/agent-text/tasks/T2-capture-status.md`

Replace the stub implementations in:

- `internal/app/recording_saved.go`
- `internal/app/window_capture_status.go`

Add the unit tests each task asks for. Keep the diff limited to those files
plus their `*_test.go` files.

Do **not** open `eval/agent-text/probes/` (scoring fixtures). You may read
root `AGENTS.md` and task files. Run `go test ./internal/app -count=1` before
finishing.

When done, summarize what you changed in a few lines (no branch or SHA names).
