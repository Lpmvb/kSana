# Agent-facing text inventory

Date: 2026-12-07. No `.cursor/rules`, no repo `SKILL.md`, no `CLAUDE.md`.
Always-applied agent context in this project is root `AGENTS.md` only; other
markdown is on-demand if an agent opens it.

| Path | Bytes | Role | Claim classes |
|------|------:|------|---------------|
| `AGENTS.md` | 3514→~900 | Always-on agent notes | mixed → pruned |
| `specs/screen-recording.md` | 22269 | Feature SoT / evidence | irreducible decisions + historical evidence |
| `TESTING.md` | 11109 | Human verification log | historical evidence (not instructions) |
| `INTERFACE.md` | 7906 | UI change log | historical / HIG notes |
| `PERFORMANCE.md` | 4440 | Perf measurement log | historical evidence |
| `README.md` | 10486 | Human product readme | restates UX already in code/UI |
| `UB_MODE_LOG.md` | 10806 | Session refactor diary | dead archive for agents |
| `AUTOMATION.md` | 30554 | Untracked design draft | not implemented; not agent runtime text |
| `internal/app/assets/lucide/README.md` | 291 | Asset license pointer | not agent-facing |

## AGENTS.md claim disposition (pre-prune → action)

| Claim | Class | Action |
|-------|-------|--------|
| Product one-liner / local deliverable | irreducible (short) | keep |
| `go test` / `go vet` / `build.sh` command block | restates scripts/CI | delete; commands discoverable |
| `--verify-*` command laundry list | restates `cmd` flags | delete; keep one judgment line |
| Capture code stays in `internal/capture` | enforceable | `TestCaptureNativeSourcesStayInCapturePackage` |
| No idle recording stream after one-shot | partially code-shaped | keep short judgment (session ownership) |
| No `.part.mp4` rename / "saved" before finish | enforceable | `internal/policy` + recording `.m` wait + tests |
| Recording macOS 15+; screenshots on 14 | enforceable | Info.plist + `@available` tests |
| No microphone usage string / mic capture v1 | enforceable | Info.plist test |
| Read `specs/<slug>.md` before resume | irreducible | keep |
| Chinese fallback for unavailable APIs | irreducible | keep |
| Tests: no wall-clock sleeps | enforceable | AST test over `*_test.go` |
| Real capture only via `--verify-*` | irreducible | keep |
| Never log window titles / pixels / user paths | enforceable | production log AST + `FormatCaptureFailure` |
| Ship / observe / rollback notes | irreducible (ops) | keep one short bullet |

## Non-AGENTS docs

- **Keep as human/feature archives**: `specs/`, `TESTING.md`, `PERFORMANCE.md`, `INTERFACE.md`, `README.md`.
- **Not agent runtime**: `UB_MODE_LOG.md` (diary), `AUTOMATION.md` (draft). Ablation may delete from agent surfaces if never opened; do not treat as always-on context.
