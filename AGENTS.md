# kSana Agent Notes

kSana is a macOS menu-bar screenshot, annotation and screen-recording app
written in Go with MyGo native UI, Metal and ScreenCaptureKit. It targets macOS 14+ and is
ad-hoc signed for local use; there is no App Store or server deployment.

## Commands

```sh
go test ./...                 # unit and headless UI tests
go test -race ./...
go vet ./...
bash scripts/build.sh         # writes dist/kSana.app
```

Real capture / native checks need a graphical session and screen-recording
permission:

```sh
dist/kSana.app/Contents/MacOS/kSana --smoke-test --smoke-output artifacts/native-capture.png
dist/kSana.app/Contents/MacOS/kSana --verify-window --smoke-output artifacts/native-window.png
dist/kSana.app/Contents/MacOS/kSana --verify-editor --smoke-output artifacts/native-editor.png
dist/kSana.app/Contents/MacOS/kSana --verify-overlay
dist/kSana.app/Contents/MacOS/kSana --verify-record --smoke-output artifacts/native-recording-full.mp4
dist/kSana.app/Contents/MacOS/kSana --verify-record-region --smoke-output artifacts/native-recording-region.mp4
dist/kSana.app/Contents/MacOS/kSana --verify-record --record-audio --smoke-output artifacts/native-recording-audio.mp4
```

For a full HUD/region run, keep the output inside the workspace:

```sh
dist/kSana.app/Contents/MacOS/kSana --record --record-seconds 10 --record-output artifacts/manual-recording.mp4
dist/kSana.app/Contents/MacOS/kSana --record-region --record-seconds 5 --record-output artifacts/manual-region.mp4
```

`--record-output` is a verification convenience; normal menu/tray recording uses
the settings directory.

## Conventions

- Keep capture native code in `internal/capture`; the app layer owns UI and
  session state. One-shot capture must stay allocation-light and must not
  leave an idle recording stream or timer running. Recording has its own
  session object, token and HUD; it must stop/finalize on quit and display
  changes.
- Never rename a `.part.mp4` or show "saved" until
  `recordingOutputDidFinishRecording:` has fired. Stop completion only means
  capture stopped. Serialize start/stop/finalize through the app session and
  the native idempotent stop path.
- Recording is macOS 15+ only; screenshots must keep working on macOS 14.
  System audio uses the screen-recording permission; do not add a microphone
  usage string or microphone capture to v1.
- `specs/<slug>.md` is the source of truth for a feature's state, decisions
  and evidence. Read it before resuming work.
- macOS APIs newer than the deployment target use `@available` guards and a
  clear Chinese fallback message; screenshots must keep working on macOS 14.
- Tests may not depend on wall-clock durations; use `ui.Tester`'s clock and
  condition-based waits. Real capture checks are explicit `--verify-*` runs,
  never normal app startup.
- Never log window titles, recorded pixels or user paths beyond what the
  existing status/tooltip already shows.

## Ship

- Deploy: `bash scripts/build.sh`; the deliverable is `dist/kSana.app` plus a
  pull request. This project has no server deployment.
- Smoke: `--smoke-test`, `--verify-window`, `--verify-editor`,
  `--verify-overlay`, `--verify-record`, and `--verify-record-region`; each
  must exit 0. Use `--record-audio` for the audio-track variant.
- Observe: stderr/log output and the menu-bar status/tooltip; no metrics
  backend.
- Rollback: `git revert` the merge commit and rebuild `dist/kSana.app`; keep
  the previous app bundle available if the change touched capture.
