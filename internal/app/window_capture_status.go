package app

import "kSana/internal/policy"

// windowCaptureFailureStatus builds a user-visible failure status for a
// window capture. Window titles and output paths are ignored so they never
// leak through status text.
func windowCaptureFailureStatus(appName, windowTitle, outputPath string, err error) string {
	_ = windowTitle
	_ = outputPath
	return policy.FormatCaptureFailure(appName, err)
}
