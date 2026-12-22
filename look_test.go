package main

import (
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

func testHC() palette { return hcPalette(0x000000, 0xFFFFFF, 0x1AEBFF, 0x000000) }

func TestChoosePalette(t *testing.T) {
	for _, c := range []struct {
		name, choice, state string
		sysDark, hc         bool
		want                palette
	}{
		{"light overrides dark system", ThemeLight, "online", true, false, lightGround.with(fullFields["online"])},
		{"dark overrides light system", ThemeDark, "online", false, false, darkGround.with(fullFields["online"])},
		{"system follows light", ThemeSystem, "online", false, false, lightGround.with(fullFields["online"])},
		{"system follows dark", ThemeSystem, "online", true, false, darkGround.with(fullFields["online"])},
		{"empty follows system", "", "online", true, false, darkGround.with(fullFields["online"])},
		{"unknown falls back to system", "neon", "online", false, false, lightGround.with(fullFields["online"])},
		{"dim is dark with a quiet field", ThemeDim, "online", false, false, darkGround.with(dimFields["online"])},
		{"an outage changes the field", ThemeDark, "outage", false, false, darkGround.with(fullFields["outage"])},
		{"a failed check changes the field", ThemeDim, "checking", false, false, darkGround.with(dimFields["checking"])},
		{"starting looks like the app", ThemeLight, "starting", false, false, lightGround.with(fullFields["online"])},
		{"high contrast wins", ThemeLight, "outage", false, true, testHC()},
	} {
		if got := choosePalette(c.choice, c.state, c.sysDark, c.hc, testHC()); got != c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
}

// Every pair of colors that text is drawn in has to be easy to read (WCAG AA, 4.5 to 1),
// and shapes that carry meaning need 3 to 1.
func TestColorsAreReadable(t *testing.T) {
	pals := map[string]palette{"high contrast": testHC()}
	for state := range fullFields {
		pals["dark "+state] = darkGround.with(fullFields[state])
		pals["light "+state] = lightGround.with(fullFields[state])
		pals["dim "+state] = darkGround.with(dimFields[state])
	}
	for name, p := range pals {
		picked := mix(p.bg, p.accent, .1)
		for _, c := range []struct {
			what    string
			ink, on uint32
			least   float64
		}{
			{"headline", p.fieldInk, p.field, 4.5}, {"line under it", p.fieldSoft, p.field, 4.5},
			{"picked tab", p.field, p.fieldInk, 4.5}, {"outage on the field", p.fieldMark, p.field, 3},
			{"outage on a watched day", p.fieldMark, mix(p.field, p.fieldInk, .2), 1.8},
			{"text", p.ink, p.bg, 7}, {"quiet text", p.muted, p.bg, 4.5}, {"text in a box", p.ink, p.surface, 7},
			{"text on the picked row", p.ink, picked, 7}, {"button", p.accentInk, p.accent, 4.5}, {"outlined button", p.accent, p.bg, 4.5},
			{"delete button", p.bad, p.bg, 4.5}, {"response time", p.accent, mix(p.bg, p.accent, .15), 4.5},
			{"no response", p.bad, mix(p.bg, p.bad, .15), 4.5}, {"tooltip", p.bg, p.ink, 7},
			{"switch that's off", p.muted, p.bg, 3},
		} {
			if name == "high contrast" && (c.on != p.bg && c.on != p.ink && c.on != p.accent) {
				continue // it uses no shades
			}
			if r := contrastRatio(c.ink, c.on); r < c.least {
				t.Errorf("%s, %s: %.2f to 1, want %.1f", name, c.what, r, c.least)
			}
		}
	}
}

func TestMix(t *testing.T) {
	if mix(0x000000, 0xFFFFFF, 0) != 0 || mix(0x000000, 0xFFFFFF, 1) != 0xFFFFFF || mix(0x102030, 0x304050, 0.5) != 0x203040 {
		t.Fatal("mix is off")
	}
	if r := contrastRatio(0, 0xFFFFFF); r < 20.9 || r > 21.1 {
		t.Fatalf("black on white = %.2f, want 21", r)
	}
}

func outageAt(start time.Time, d time.Duration, c Cause) Outage {
	end := start.Add(d)
	return Outage{Start: start, End: &end, Cause: c}
}

func TestDaySpans(t *testing.T) {
	now := time.Date(2026, 12, 21, 18, 0, 0, 0, time.UTC)
	day := midnight(now, 0)
	near := func(got, want float64) bool { return math.Abs(got-want) < 1e-9 }
	overnight := outageAt(day.Add(-time.Hour), 3*time.Hour, CauseISP)
	yesterday := outageAt(day.Add(-5*time.Hour), time.Hour, CauseISP)
	open := Outage{Start: day.Add(12 * time.Hour)}
	spans, passed := daySpans(day, now, []Outage{overnight, yesterday, open})
	if len(spans) != 2 || !near(passed, .75) {
		t.Fatalf("got %d spans, %.3f of the day", len(spans), passed)
	}
	if !near(spans[0].from, 0) || !near(spans[0].to, 2.0/24) {
		t.Errorf("an outage from last night should start at midnight: %+v", spans[0])
	}
	if !near(spans[1].from, .5) || !near(spans[1].to, .75) {
		t.Errorf("an open outage should reach now: %+v", spans[1])
	}
	if spans, passed = daySpans(midnight(now, 1), now, []Outage{overnight, yesterday}); len(spans) != 2 || passed != 1 || spans[0].to != 1 {
		t.Errorf("yesterday: %+v, %.2f", spans, passed)
	}
}

func TestTodayText(t *testing.T) {
	now := time.Date(2026, 12, 21, 21, 0, 0, 0, time.Local)
	day := midnight(now, 0)
	say := func(outs ...Outage) string {
		spans, _ := daySpans(day, now, outs)
		return todayText(spans, now)
	}
	if got := say(); got != "No outages so far." {
		t.Error(got)
	}
	a := outageAt(day.Add(20*time.Hour+49*time.Minute), 212*time.Second, CauseISP)
	if got := say(a); got != "1 outage, 3m 32s. Last one at 8:49 PM." {
		t.Error(got)
	}
	b := outageAt(day.Add(-time.Minute), 2*time.Minute, CauseISP) // only the part after midnight counts
	if got := say(a, b); got != "2 outages, 4m 32s. Last one at 8:49 PM." {
		t.Error(got)
	}
	if got := say(a, Outage{Start: now.Add(-time.Minute)}); got != "2 outages, still down." {
		t.Error(got)
	}
}

func TestBreakAt(t *testing.T) {
	hops := func(s ...string) (h []Hop) {
		for _, x := range s {
			h = append(h, Hop{State: x})
		}
		return h
	}
	for _, c := range []struct {
		hops          []Hop
		broken, reach int
	}{
		{hops("up", "up", "up", "up"), -1, 3},
		{hops("up", "unknown", "up", "up"), -1, 3}, // a router that ignores these checks isn't a break
		{hops("unknown", "unknown", "unknown", "unknown"), -1, -1},
		{hops("down", "unknown", "unknown", "unknown"), 0, 0},
		{hops("up", "down", "down", "unknown"), 1, 0},
		{hops("up", "up", "down", "unknown"), 2, 1},
		{hops("up", "unknown", "down", "unknown"), 2, 0},
		{hops("up", "up", "up", "down"), 3, 2},
	} {
		if b, r := breakAt(c.hops); b != c.broken || r != c.reach {
			t.Errorf("%v: broken %d, reach %d", c.hops, b, r)
		}
	}
}

func TestDimThemeIsSaved(t *testing.T) {
	if normalizeTheme(ThemeDim) != ThemeDim {
		t.Fatal("dim isn't kept")
	}
}

// Everything is drawn on our own bitmaps, each time through a fresh device context. GDI+
// changes a context it draws on, and on real Windows not all of it was put back: words in
// lists moved, and once a kept context had lost its clip, old pages stayed on the screen.
func TestCanvasAlwaysStartsFresh(t *testing.T) {
	files, _ := filepath.Glob("*_windows.go")
	bad := regexp.MustCompile(`\.begin\(|"CreateFromHDC"|"SaveDC"|"RestoreDC"|"IntersectClipRect"`)
	for _, name := range files {
		if name == "canvas_windows.go" || name == "canvas_sim_windows.go" {
			continue
		}
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if m := bad.Find(data); m != nil {
			t.Errorf("%s uses %s; draw with on or onto", name, m)
		}
	}
	data, err := os.ReadFile("canvas_windows.go")
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(data), "c.begin("); n != 1 {
		t.Errorf("the canvas starts drawing in %d places, want only on", n)
	}
	for _, gone := range []string{"SaveDC", "RestoreDC"} {
		if strings.Contains(string(data), `"`+gone+`"`) {
			t.Errorf("the canvas uses %s, which GDI+ gets mixed up with", gone)
		}
	}
}
