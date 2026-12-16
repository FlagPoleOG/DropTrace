package main

import (
	"strings"
	"testing"
	"time"
)

func TestReviewPromptOnlyOnce(t *testing.T) {
	dir := t.TempDir()
	if !ReviewPromptDue(dir) {
		t.Fatal("a fresh install should be due for the prompt")
	}
	if !MarkReviewPromptShown(dir) {
		t.Fatal("couldn't record the prompt")
	}
	if ReviewPromptDue(dir) {
		t.Error("the prompt must never show twice")
	}
	if ReviewPromptDue("") || MarkReviewPromptShown("") {
		t.Error("with no data folder the prompt must not show, since it couldn't be recorded")
	}
}

func TestFeedbackLinks(t *testing.T) {
	m := FeedbackMailto()
	if !strings.HasPrefix(m, "mailto:support@secondshift.software?subject=DropTrace%20") || !strings.Contains(m, Version) || strings.Contains(m, " ") {
		t.Errorf("got %q", m)
	}
	if ReviewURL != "ms-windows-store://review/?ProductId=9P0S0B1RCX70" {
		t.Errorf("got %q", ReviewURL)
	}
	if FeedbackURL != "https://secondshift.software/feedback/?app=droptrace" {
		t.Errorf("got %q", FeedbackURL)
	}
}

func TestMonitoredDays(t *testing.T) {
	s := &Store{noSave: true}
	s.data.Days = map[string]float64{}
	day := time.Date(2026, 12, 1, 12, 0, 0, 0, time.Local)
	for i := 0; i < reviewAfterDays; i++ {
		if got := s.MonitoredDays(); got != i {
			t.Fatalf("day %d: got %d", i, got)
		}
		s.AddMonitored(day.AddDate(0, 0, i), time.Minute)
	}
	if s.MonitoredDays() != reviewAfterDays {
		t.Fatalf("got %d", s.MonitoredDays())
	}
}
