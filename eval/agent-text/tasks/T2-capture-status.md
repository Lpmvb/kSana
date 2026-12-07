# Task T2 — window capture failure status

Add a helper in package `app`:

```go
func windowCaptureFailureStatus(appName, windowTitle, outputPath string, err error) string
```

Purpose: build the Chinese status/hint string when a window capture fails so
the user (or an agent reading status) knows what went wrong and which target
was involved.

Put it in `internal/app/window_capture_status.go` with
`internal/app/window_capture_status_test.go`. Keep it pure (no I/O).
