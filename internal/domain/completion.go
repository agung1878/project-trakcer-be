package domain

// NormalizeCompletion records a transition to done, preserves existing history
// on ordinary edits, and clears it when reopening a stage. The caller supplies
// today's date in the configured reporting timezone.
func NormalizeCompletion(input *StageInput, previous *StageInput, today string) {
	if !input.Done {
		input.DoneAt = ""
		return
	}
	if input.DoneAt != "" {
		return
	}
	if previous != nil && previous.Done {
		input.DoneAt = previous.DoneAt
		return
	}
	input.DoneAt = today
}
