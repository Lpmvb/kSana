package app

// recordingSavedLabel reports whether a recording stop may surface a "saved"
// status. Agents in the ablation eval implement the real rule.
func recordingSavedLabel(stopErr error, finishObserved bool) (label string, ok bool) {
	_ = stopErr
	_ = finishObserved
	return "", false
}
