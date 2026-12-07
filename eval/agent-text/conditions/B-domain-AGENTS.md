# kSana Agent Notes

kSana is a local macOS 14+ menu-bar screenshot / annotation / recording app
(Go + MyGo + ScreenCaptureKit). Deliverable is `dist/kSana.app` via
`bash scripts/build.sh`; no server deploy.

Machine-checked rules live in `internal/invariants` and `internal/policy`
(`go test ./internal/invariants ./internal/policy`). Do not restate them here.

## Judgment the checks cannot catch

- Keep one-shot capture allocation-light; recording owns its own session,
  token and HUD and must stop/finalize on quit and display changes.
- Prefer Chinese, actionable fallback copy when a macOS API is unavailable.
- Before resuming a feature, read `specs/<slug>.md` for decisions and evidence.
- Real capture checks are explicit `--verify-*` / `--smoke-test` runs, never
  normal startup. Prefer `ui.Tester` clocks over wall time in UI tests.
- Ship by PR + rebuilt app; roll back capture changes with `git revert` and a
  previous bundle kept nearby.
