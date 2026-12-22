package main

import (
	"fmt"
	"math"
	"time"
)

// What the screens say and show about outages, worked out apart from the drawing.

// daySpan is one outage's part of a day, as fractions of that day.
type daySpan struct {
	from, to float64
	o        Outage
}

// daySpans returns the parts of the outages that fall inside the day starting at day,
// and how much of that day has passed.
func daySpans(day, now time.Time, outs []Outage) (spans []daySpan, passed float64) {
	next := day.AddDate(0, 0, 1)
	length := next.Sub(day).Seconds() // not always 24 hours, when the clocks change
	at := func(t time.Time) float64 { return math.Max(0, math.Min(1, t.Sub(day).Seconds()/length)) }
	for _, o := range outs {
		end := now
		if o.End != nil {
			end = *o.End
		}
		if end.After(day) && o.Start.Before(next) {
			spans = append(spans, daySpan{at(o.Start), at(end), o})
		}
	}
	return spans, at(now)
}

func midnight(t time.Time, daysAgo int) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day()-daysAgo, 0, 0, 0, 0, t.Location())
}

func outageCount(n int) string {
	if n == 1 {
		return "1 outage"
	}
	return itoa(n) + " outages"
}

// todayText sums up today for the strip on the live screen.
func todayText(spans []daySpan, now time.Time) string {
	if len(spans) == 0 {
		return "No outages so far."
	}
	var down time.Duration
	last := spans[0].o
	for _, s := range spans {
		if s.o.End == nil {
			return outageCount(len(spans)) + ", still down."
		}
		start := s.o.Start
		if m := midnight(now, 0); start.Before(m) {
			start = m
		}
		down += s.o.End.Sub(start)
		if s.o.Start.After(last.Start) {
			last = s.o
		}
	}
	return fmt.Sprintf("%s, %s. Last one at %s.", outageCount(len(spans)), formatDuration(down), last.Start.Local().Format("3:04 PM"))
}

// breakAt finds where the line is broken: the first stop that isn't answering, or -1.
// reach is the last stop a check gets to.
func breakAt(hops []Hop) (broken, reach int) {
	broken, reach = -1, -1
	for i, h := range hops {
		if h.State == "down" {
			return i, max(reach, 0)
		}
		if h.State == "up" {
			reach = i
		}
	}
	return broken, reach
}

// causeStops says which stops on the line a cause points at.
func causeStops(c Cause) [4]bool {
	switch c {
	case CausePC:
		return [4]bool{0: true}
	case CauseRouter:
		return [4]bool{1: true}
	case CauseISP:
		return [4]bool{2: true}
	case CauseDNS:
		return [4]bool{3: true}
	}
	return [4]bool{1: true, 2: true} // the router or the provider; it's unclear which
}
