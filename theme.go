package main

import "math"

// The look the trace apps share: a field of the app's own color across the top,
// mint for DropTrace, over a working area that's the same in all of them. The field
// turns red in an outage and yellow while a failed check is being repeated. The words
// and the broken line always say the same thing, so nothing rests on color alone.
// Colors are 0xRRGGBB.

type palette struct {
	field, fieldInk, fieldSoft, fieldLine uint32 // the color field: ground, text, quiet text, outlines
	fieldMark                             uint32 // an outage marked on the field
	bg, surface, inset, line, ink, muted  uint32 // the working area
	accent, accentInk, bad                uint32
	dark, hc                              bool
}

var (
	darkGround = palette{
		bg: 0x0D1117, surface: 0x161D27, inset: 0x1F2834, line: 0x2B3545, ink: 0xE6E9EF, muted: 0xA3ADBD,
		accent: 0x9FE3C4, accentInk: 0x0D1117, bad: 0xFF8378, dark: true,
	}
	lightGround = palette{
		bg: 0xF3F5F8, surface: 0xFFFFFF, inset: 0xE1E6ED, line: 0xD5DCE4, ink: 0x0D1117, muted: 0x4C5868,
		accent: 0x14634A, accentInk: 0xFFFFFF, bad: 0xB02E1D,
	}
)

// fieldColors are the field, its text, and an outage mark on it, for one state.
type fieldColors struct{ ground, ink, mark uint32 }

var (
	fullFields = map[string]fieldColors{
		"online":   {0x9FE3C4, 0x0D1117, 0xBE3A2A},
		"checking": {0xF1D06A, 0x0D1117, 0xB03020},
		"outage":   {0xBE3A2A, 0xFFFFFF, 0xFFFFFF},
	}
	dimFields = map[string]fieldColors{
		"online":   {0x0E2A22, 0xB9F0D7, 0xFF8378},
		"checking": {0x3A2F0E, 0xFBE7AE, 0xFF8378},
		"outage":   {0x431511, 0xFFD9D3, 0xFFD9D3},
	}
)

func (p palette) with(f fieldColors) palette {
	p.field, p.fieldInk, p.fieldMark = f.ground, f.ink, f.mark
	p.fieldSoft, p.fieldLine = mix(f.ground, f.ink, 0.9), mix(f.ground, f.ink, 0.5)
	return p
}

// fieldDark says whether the field is dark, which decides if Windows draws light or
// dark buttons in the title bar.
func (p palette) fieldDark() bool {
	return contrastRatio(p.field, 0xFFFFFF) > contrastRatio(p.field, 0x000000)
}

// choosePalette picks the colors: Windows High Contrast always wins, then the saved
// choice, then Windows' own app mode. state is the connection's state.
func choosePalette(choice, state string, sysDark, highContrast bool, hc palette) palette {
	if highContrast {
		return hc
	}
	ground, fields := lightGround, fullFields
	switch normalizeTheme(choice) {
	case ThemeLight:
	case ThemeDark:
		ground = darkGround
	case ThemeDim:
		ground, fields = darkGround, dimFields
	default:
		if sysDark {
			ground = darkGround
		}
	}
	f, ok := fields[state]
	if !ok {
		f = fields["online"] // the first check hasn't finished
	}
	return ground.with(f)
}

// mix blends a toward b; f=0 gives a, f=1 gives b.
func mix(a, b uint32, f float64) uint32 {
	ch := func(s uint) uint32 {
		x, y := float64((a>>s)&0xFF), float64((b>>s)&0xFF)
		return uint32(math.Round(x+(y-x)*f)) << s
	}
	return ch(16) | ch(8) | ch(0)
}

// contrastRatio is the WCAG contrast ratio between two colors, 1 to 21.
func contrastRatio(a, b uint32) float64 {
	lum := func(rgb uint32) float64 {
		lin := func(v uint32) float64 {
			c := float64(v) / 255
			if c <= 0.03928 {
				return c / 12.92
			}
			return math.Pow((c+0.055)/1.055, 2.4)
		}
		return 0.2126*lin((rgb>>16)&0xFF) + 0.7152*lin((rgb>>8)&0xFF) + 0.0722*lin(rgb&0xFF)
	}
	la, lb := lum(a), lum(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// hcPalette maps Windows' High Contrast system colors onto the app's palette.
func hcPalette(win, text, hi, hiText uint32) palette {
	return palette{
		field: win, fieldInk: text, fieldSoft: text, fieldLine: text, fieldMark: hi,
		bg: win, surface: win, inset: win, line: text, ink: text, muted: text,
		accent: hi, accentInk: hiText, bad: text,
		dark: contrastRatio(win, 0xFFFFFF) > contrastRatio(win, 0x000000), hc: true,
	}
}
