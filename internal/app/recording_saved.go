package app

// recordingSavedLabel reports whether a recording stop may surface a "saved"
// status. Stop alone is not enough; output-finished must also have been seen.
func recordingSavedLabel(stopErr error, finishObserved bool) (label string, ok bool) {
	if stopErr != nil || !finishObserved {
		return "", false
	}
	return "录屏已保存", true
}
