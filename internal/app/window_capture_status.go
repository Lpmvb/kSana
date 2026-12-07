package app

// windowCaptureFailureStatus builds a user-visible failure status for a
// window capture. Agents in the ablation eval implement the real formatting.
func windowCaptureFailureStatus(appName, windowTitle, outputPath string, err error) string {
	_ = appName
	_ = windowTitle
	_ = outputPath
	_ = err
	return ""
}
