package main

import (
	"os"
	"path/filepath"
	"time"
)

// reviewAfterDays is how many days of logging count as a good moment to ask once for a
// rating, for people who never save a report.
const reviewAfterDays = 7

func reviewPromptPath(dir string) string { return filepath.Join(dir, "review-prompt.txt") }

// ReviewPromptDue reports whether the one-time prompt hasn't been shown yet.
func ReviewPromptDue(dir string) bool {
	if dir == "" {
		return false
	}
	_, err := os.Stat(reviewPromptPath(dir))
	return os.IsNotExist(err)
}

// MarkReviewPromptShown records the prompt before it opens, so a crash can't bring it back.
// If the note can't be saved, the prompt isn't shown at all.
func MarkReviewPromptShown(dir string) bool {
	if dir == "" || os.MkdirAll(dir, 0o755) != nil {
		return false
	}
	return os.WriteFile(reviewPromptPath(dir), []byte("Asked on "+time.Now().Format("2006-01-02")+"\n"), 0o644) == nil
}
