//go:build windows

package main

import "testing"

func TestChoosePalette(t *testing.T) {
	hc := palette{
		bg: 0x000000, surface: 0x000000, panel: 0x000000, input: 0x000000,
		ink: 0xFFFFFF, line: 0xFFFFFF, dark: true, hc: true,
	}

	cases := []struct {
		name    string
		choice  string
		sysDark bool
		hcOn    bool
		want    palette
	}{
		{"light overrides dark system", ThemeLight, true, false, lightTheme},
		{"dark overrides light system", ThemeDark, false, false, darkTheme},
		{"system follows light", ThemeSystem, false, false, lightTheme},
		{"system follows dark", ThemeSystem, true, false, darkTheme},
		{"empty follows system", "", true, false, darkTheme},
		{"unknown falls back to system", "neon", false, false, lightTheme},
		{"high contrast overrides light", ThemeLight, false, true, hc},
		{"high contrast overrides dark", ThemeDark, true, true, hc},
		{"high contrast overrides system", ThemeSystem, false, true, hc},
	}
	for _, c := range cases {
		if got := choosePalette(c.choice, c.sysDark, c.hcOn, hc); got != c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}

	if lightTheme.input != lightTheme.bg {
		t.Fatalf("lightTheme.input = %#x, want bg %#x", lightTheme.input, lightTheme.bg)
	}
	if lightTheme.input == lightTheme.surface {
		t.Fatalf("lightTheme.input (%#x) must differ from surface", lightTheme.input)
	}
	if darkTheme.input == darkTheme.surface {
		t.Fatalf("darkTheme.input (%#x) must differ from surface", darkTheme.input)
	}
	if colorLuminance(darkTheme.input) >= colorLuminance(darkTheme.surface) {
		t.Fatalf("darkTheme.input (%#x) should be darker than surface (%#x)", darkTheme.input, darkTheme.surface)
	}
}

func TestPaletteContrast(t *testing.T) {
	for _, p := range []struct {
		name string
		pal  palette
	}{{"light", lightTheme}, {"dark", darkTheme}} {
		th := p.pal
		need := func(what string, fg, bg uint32, min float64) {
			t.Helper()
			if got := contrastRatio(fg, bg); got < min {
				t.Errorf("%s: %s contrast %.2f:1 (%#06x on %#06x), want at least %.1f:1", p.name, what, got, fg, bg, min)
			}
		}
		need("accent vs accentInk", th.accent, th.accentInk, 4.5)
		need("accent on card", th.accent, th.surface, 4.5)
		need("accent on window", th.accent, th.bg, 4.5)
		need("ink on card", th.ink, th.surface, 7)
		need("muted on card", th.muted, th.surface, 4.5)
		need("muted on window", th.muted, th.bg, 4.5)
		need("ink on input", th.ink, th.input, 7)
		for _, tint := range []uint32{th.upTint, th.warnTint, th.downTint} {
			need("ink on hero tint", th.ink, tint, 7)
			need("muted on hero tint", th.muted, tint, 4.5)
			need("down on hero tint", th.down, tint, 4.5)
		}
		// Tonal button and badge fills at their strongest (pressed) step.
		need("accent on tonal button", th.accent, th.tone(th.accent, th.surface, 0.14), 4.5)
		need("accent on tonal button (window)", th.accent, th.tone(th.accent, th.bg, 0.14), 4.5)
		need("down on tonal danger button", th.down, th.tone(th.down, th.surface, 0.14), 4.5)
		need("ink on pressed chip", th.ink, th.tone(th.ink, th.bg, 0.16), 7)
		need("down on readout pill", th.down, th.tone(th.down, th.surface, 0.12), 4.5)
		need("muted on KPI tile", th.muted, th.tone(th.ink, th.surface, 0.04), 4.5)
		need("ink on selected row", th.ink, mix(th.surface, th.accent, 0.16), 7)
		need("muted on selected row", th.muted, mix(th.surface, th.accent, 0.16), 4.5)
		need("muted on alternate row", th.muted, mix(th.surface, th.bg, 0.45), 4.5)
		need("state ink on hero tint", th.up, th.upTint, 3)
		need("primary hover", th.accentInk, mix(th.accent, th.ink, 0.12), 4.5)

		// Cards must stand clearly off the window background.
		if gap := contrastRatio(th.surface, th.bg); gap < 1.15 {
			t.Errorf("%s: card vs window contrast %.3f:1, want at least 1.15:1", p.name, gap)
		}
		if th.hc || th.shadow == th.surface {
			t.Errorf("%s: shadow color must differ from the card", p.name)
		}
	}
}

func TestToneKeepsHighContrastSystemColors(t *testing.T) {
	hc := palette{bg: 0x000000, surface: 0x000000, ink: 0xFFFFFF, accent: 0x1AEBFF, hc: true}
	if got := hc.tone(hc.accent, hc.surface, 0.5); got != hc.surface {
		t.Fatalf("tone in high contrast = %#x, want the plain background %#x", got, hc.surface)
	}
	if got := hc.stateTint("outage"); got != hc.surface {
		t.Fatalf("stateTint in high contrast = %#x, want surface %#x", got, hc.surface)
	}
}

func TestMix(t *testing.T) {
	if got := mix(0x000000, 0xFFFFFF, 0); got != 0x000000 {
		t.Fatalf("mix f=0 = %#x", got)
	}
	if got := mix(0x000000, 0xFFFFFF, 1); got != 0xFFFFFF {
		t.Fatalf("mix f=1 = %#x", got)
	}
	if got := mix(0x102030, 0x304050, 0.5); got != 0x203040 {
		t.Fatalf("mix f=0.5 = %#x, want 0x203040", got)
	}
	if got := contrastRatio(0x000000, 0xFFFFFF); got < 20.9 || got > 21.1 {
		t.Fatalf("contrastRatio black/white = %.2f, want 21", got)
	}
}
