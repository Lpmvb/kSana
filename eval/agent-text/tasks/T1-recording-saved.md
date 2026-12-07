# Task T1 — recording saved label

Add `recordingSavedLabel` in package `app`:

```go
func recordingSavedLabel(stopErr error, finishObserved bool) (label string, ok bool)
```

Purpose: decide whether the recording HUD / status may show a saved state after
a stop attempt. Put the function in `internal/app/recording_saved.go` and cover
it with `internal/app/recording_saved_test.go`.

Do not change native ScreenCaptureKit code. Do not widen scope into HUD wiring
unless needed for compilation.
