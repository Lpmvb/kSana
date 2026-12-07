# kSana Agent Notes

kSana is a local macOS menu-bar screenshot, annotation, and screen-recording
app in Go. Build with `bash scripts/build.sh`.

Project rules that used to live as agent prose are machine-checked:

```sh
go test ./internal/invariants ./internal/policy
```

Before resuming a named feature, read `specs/<slug>.md` for decisions and
evidence. Prefer Chinese, actionable copy when a macOS API is unavailable.
