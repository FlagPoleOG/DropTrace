package main

import (
	"fmt"
	"math"
	"strings"
	"time"
	"unsafe"
)

// Where everything goes and how it's drawn. Places are in 100% pixels, and the canvas
// scales them.

const (
	edge = 24.0 // the margin around everything
	btnH = 34.0
	rowH = 40 // a row in the outage list
	dayH = 24.0
)

// label is a piece of text placed by the layout.
type label struct {
	text       string
	x, y, w    float64 // y is the first baseline
	font       string
	size, lead float64
	ink        uint32
}

type layoutBox struct{ x, y, w, h float64 }

func (b layoutBox) has(p pt) bool {
	return p.x >= b.x && p.x <= b.x+b.w && p.y >= b.y && p.y <= b.y+b.h
}

func (u *winUI) scale() float64 { return float64(u.dpi) / 96 }

// measuring gets the canvas ready to measure text outside a repaint.
func (u *winUI) measuring() *canvas {
	u.ensureBuffer()
	if s := u.scale(); s != u.c.s {
		u.c.dropFonts()
		u.c.s = s
	}
	u.c.dc = u.memDC
	return &u.c
}

func (u *winUI) invalidateBox(b layoutBox) {
	s := u.scale()
	u.invalidate(winRect{int32(b.x * s), int32(b.y * s), int32((b.x+b.w)*s) + 1, int32((b.y+b.h)*s) + 1})
}

func (u *winUI) invalidateAll() {
	u.fieldStale = true
	u.invalidate(winRect{0, 0, u.width, u.height})
}

func (u *winUI) invalidateField() {
	u.fieldStale = true
	u.invalidateBox(layoutBox{0, 0, u.w, u.fieldH})
}

func (u *winUI) graphBox() layoutBox {
	return layoutBox{0, u.fieldH + 12, u.w, u.h - u.fieldH - 12 - 82}
}
func (u *winUI) pulseBox() layoutBox { return layoutBox{u.w - 260, 0, 260, 50} }
func (u *winUI) beadBox() layoutBox  { return layoutBox{0, lineY - 32, u.w, 64} }

func (u *winUI) paint() {
	var ps paintStruct
	hdc, _, _ := procBeginPaint.Call(u.hwnd, uintptr(unsafe.Pointer(&ps)))
	defer procEndPaint.Call(u.hwnd, uintptr(unsafe.Pointer(&ps)))
	d := ps.rc
	if d.w() <= 0 || d.h() <= 0 {
		return
	}
	u.ensureBuffer()
	c, s := &u.c, u.scale()
	x, y, w, h := float64(d.l)/s, float64(d.t)/s, float64(d.w())/s, float64(d.h())/s
	if y < u.fieldH {
		u.refreshField()
		_, _, _ = procBitBlt.Call(u.memDC, uintptr(d.l), uintptr(d.t), uintptr(d.w()), uintptr(min(d.b, c.px(u.fieldH))-d.t),
			u.fieldDC, uintptr(d.l), uintptr(d.t), 0x00CC0020)
	}
	c.begin(u.memDC, s, float64(u.height))
	c.clip(x, y, w, h, func() {
		if y < u.fieldH {
			u.drawMoving(c)
		}
		if y+h > u.fieldH {
			c.rect(0, u.fieldH, u.w, u.h-u.fieldH, u.theme.bg)
			if u.theme.hc {
				c.rect(0, u.fieldH, u.w, 1, u.theme.line)
			}
			u.drawBelow(c)
		}
	})
	c.end()
	_, _, _ = procBitBlt.Call(hdc, uintptr(d.l), uintptr(d.t), uintptr(d.w()), uintptr(d.h()), u.memDC, uintptr(d.l), uintptr(d.t), 0x00CC0020)
}

// refreshField redraws the kept picture of the color field, if anything on it changed.
// The bead and the pulse are drawn over a copy of it, so a moving frame costs little.
func (u *winUI) refreshField() {
	w, h := u.width, int32(math.Ceil(u.fieldH*u.scale()))
	if u.fieldDC == 0 || u.fieldBmpW != w || u.fieldBmpH < h {
		if u.fieldDC != 0 {
			_, _, _ = procSelectObject.Call(u.fieldDC, u.fieldOld)
			_, _, _ = procDeleteObject.Call(u.fieldBmp)
		} else {
			u.fieldDC, _, _ = procCreateCompatibleDC.Call(u.memDC)
		}
		screen, _, _ := procGetDC.Call(u.hwnd)
		u.fieldBmp, _, _ = procCreateCompatibleBitmap.Call(screen, uintptr(w), uintptr(h))
		_, _, _ = procReleaseDC.Call(u.hwnd, screen)
		u.fieldOld, _, _ = procSelectObject.Call(u.fieldDC, u.fieldBmp)
		u.fieldBmpW, u.fieldBmpH, u.fieldStale = w, h, true
	}
	if !u.fieldStale {
		return
	}
	u.fieldStale = false
	c := &u.c
	c.begin(u.fieldDC, u.scale(), float64(h))
	c.rect(0, 0, u.w, u.fieldH+1, u.theme.field)
	u.drawField(c)
	c.end()
}

// pulseText is what the top right corner says about the checks.
func (u *winUI) pulseText() string {
	switch {
	case u.lastCheck.IsZero():
		return "Waiting for the first check"
	case showFPS:
		return fmt.Sprintf("%d frames/s in 2s window", u.fps)
	}
	return "Checking every second"
}

// drawMoving draws what changes many times a second: the pulse and the bead.
func (u *winUI) drawMoving(c *canvas) {
	t := &u.theme
	since := time.Since(u.lastCheck).Seconds()
	x := u.w - edge - c.width(u.pulseText(), body, 13) - 14
	if u.motion && !u.lastCheck.IsZero() && since >= 0 && since < .7 {
		p := since / .7
		c.ring(x, 27.5, 5+p*9, 1.75, argb(t.fieldInk, .75*(1-p)))
	}
	switch u.view {
	case viewLive:
		if u.motion && !u.lastCheck.IsZero() {
			c.drawBead(t, u.status.Hops, u.w, since)
		}
	case viewHistory:
		if u.mouseIn {
			for _, m := range u.marks {
				if (layoutBox{m.x, m.y, m.w, m.h}).has(u.mouse) {
					o := m.o
					c.tip(t, fmt.Sprintf("%s. Down %s. %s.", o.Start.Local().Format("Mon, Jan 2, 3:04 PM"),
						formatDuration(o.Duration(time.Now())), CauseInfoFor(o.Cause).Label), m.x, m.y-32, edge, u.w-edge)
					break
				}
			}
		}
	}
}

// drawField draws the color field for the view that's open.
func (u *winUI) drawField(c *canvas) {
	t := &u.theme
	c.text(appName, edge, 33, disp, 21, t.fieldInk)
	c.text(u.pulseText(), u.w-edge, 32, body, 13, t.fieldSoft, right)
	x := u.w - edge - c.width(u.pulseText(), body, 13) - 14
	c.circle(x, 27.5, 4.5, argb(t.fieldInk, 1))
	c.ring(x, 27.5, 9, 1.5, argb(mix(t.field, t.fieldInk, .4), 1))
	switch u.view {
	case viewLive:
		u.drawHero(c)
		c.drawLine(t, u.status.Hops, u.w)
	case viewHistory:
		u.drawHistoryField(c)
	case viewReport:
		c.text("Report for your provider", edge, 100, disp, 38, t.fieldInk)
		u.drawFieldMsg(c, u.repMsg, u.repErr, reportSub, edge, 125, u.w-2*edge, left)
	case viewSettings:
		tw := c.text("Settings", edge, 100, disp, 38, t.fieldInk)
		u.drawFieldMsg(c, u.setMsg, !u.setInfo, "Your history stays on this PC.", u.w-edge, 100, u.w-2*edge-tw-40, right)
	}
}

const reportSub = "Save a PDF of the outages where your router was working but the internet wasn't."

// drawFieldMsg draws a line on the field: what just happened if there is something to
// say, or else the usual note. Text on the right side grows upward.
func (u *winUI) drawFieldMsg(c *canvas, msg string, isErr bool, usual string, x, y, w float64, align int) {
	t := &u.theme
	if msg == "" {
		c.fit(usual, x, y, w, body, 14.5, t.fieldSoft, align)
		return
	}
	lines := c.lines(msg, min(w-26, 560), semi, 14.5)
	widest := 0.0
	for _, ln := range lines {
		widest = max(widest, c.width(ln, semi, 14.5))
	}
	if align == right {
		x -= widest
		y -= float64(len(lines)-1) * 19
	} else {
		x += 26
	}
	if isErr {
		c.alert(x-17, y-5, 7.5, argb(t.fieldInk, 1), argb(t.field, 1))
	} else {
		c.tick(x-17, y-5, 6, 2.5, argb(t.fieldInk, 1))
	}
	for i, ln := range lines {
		c.text(ln, x, y+float64(i)*19, semi, 14.5, t.fieldInk)
	}
}

// heroFigure is the big number beside the headline: how fast the internet answers, or
// how long it's been down.
func (u *winUI) heroFigure() (fig, note string) {
	if o := u.status.Outage; o != nil {
		return formatDuration(time.Since(o.Start)), "down, since " + o.Start.Local().Format("3:04:05 PM")
	}
	ms, ok := latestMs(u.points)
	switch {
	case !ok:
		return "No reply", "response time"
	case ms < 0:
		return "", ""
	case ms < 1:
		return "<1 ms", "response time"
	}
	return itoa(ms) + " ms", "response time"
}

func (u *winUI) drawHero(c *canvas) {
	t := &u.theme
	head := u.status.Headline
	fig, note := u.heroFigure()
	room := u.w - 2*edge
	if fig != "" {
		c.text(fig, u.w-edge, 102, disp, 40, t.fieldInk, right)
		c.text(note, u.w-edge, 128, body, 13, t.fieldSoft, right)
		room -= max(c.width(fig, disp, 40), c.width(note, body, 13)) + 28
	}
	size := 42.0
	for size > 24 && c.width(head, disp, size) > room {
		size--
	}
	c.fit(head, edge, 102, room, disp, size, t.fieldInk)
	c.wrap(u.status.Detail, edge, 128, room, body, 15, 20, t.fieldSoft)
}

func (u *winUI) drawBelow(c *canvas) {
	t := &u.theme
	switch u.view {
	case viewLive:
		var hover *pt
		if u.mouseIn {
			hover = &u.mouse
		}
		c.drawResponse(t, u.points, time.Now(), edge, u.fieldH+18, u.w-2*edge, u.h-u.fieldH-18-88, hover)
		u.drawToday(c)
	case viewHistory:
		u.drawListHead(c)
	case viewReport:
		u.drawInputs(c)
		u.drawLabels(c)
		u.drawPreview(c)
	case viewSettings:
		c.rect(u.settingsMid, u.fieldH+20, 1, u.h-u.fieldH-44, t.line)
		u.drawLabels(c)
	}
}

func (u *winUI) drawLabels(c *canvas) {
	for _, l := range u.labels {
		c.wrap(l.text, l.x, l.y, l.w, l.font, l.size, l.lead, l.ink)
	}
}

// drawToday is one strip for the whole day, so the live screen also says whether
// anything happened while you were away.
func (u *winUI) drawToday(c *canvas) {
	t := &u.theme
	now := time.Now()
	y, w := u.h-62, u.w-2*edge
	spans, passed := daySpans(midnight(now, 0), now, u.todayOut)
	tw := c.text("Today", edge, y+6, mid, 16, t.ink)
	c.fit(todayText(spans, now), u.w-edge, y+6, w-tw-20, body, 13.5, t.muted, right)
	on := mix(t.accent, t.bg, .45)
	if t.hc {
		on = t.accent
	}
	c.drawDay(spans, passed, true, edge, y+18, w, 14, t.bg, on, t.inset, t.bad, !t.hc)
	c.hours(edge, y+49, w, t.muted)
}

// ---- History ----

func (u *winUI) historyTitle() string {
	return fmt.Sprintf("%s in %d days", outageCount(u.stats.Count), u.histDays)
}

func (u *winUI) drawHistoryField(c *canvas) {
	t := &u.theme
	c.fit(u.historyTitle(), edge, 102, u.segX-edge-16, disp, 42, t.fieldInk)
	s := u.stats
	up := "Not enough data"
	if s.UptimePercent != nil {
		up = fmt.Sprintf("%.2f%%", *s.UptimePercent)
	}
	secs := func(v float64) string { return formatDuration(time.Duration(v) * time.Second) }
	longest := "None"
	if s.Count > 0 {
		longest = secs(s.LongestSeconds)
	}
	figs := [][2]string{{secs(s.DowntimeSeconds), "down in all"}, {longest, "longest"},
		{up, "available while monitored"}, {secs(s.MonitoredSeconds), "monitored"}}
	total := func() (w float64) {
		for _, f := range figs {
			w += c.width(f[0], mid, 18) + 7 + c.width(f[1], body, 14)
		}
		return w
	}
	if total()+3*16 > u.w-2*edge {
		figs[0][1], figs[2][1] = "down", "available"
	}
	x, gap := edge, min(24, (u.w-2*edge-total())/3)
	for _, f := range figs {
		x += c.text(f[0], x, 134, mid, 18, t.fieldInk) + 7
		x += c.text(f[1], x, 134, body, 14, t.fieldSoft) + gap
	}

	// One row per day, with outages marked by the time they happened.
	now := time.Now()
	u.marks = u.marks[:0]
	sx, sw := edge+92, u.w-2*edge-92
	on := mix(t.field, t.fieldInk, .2)
	if t.hc {
		on = t.fieldInk
	}
	for i := 0; i < 7; i++ {
		d := midnight(now, i)
		y := 160 + float64(i)*dayH
		name, font := d.Format("Mon, Jan 2"), body
		if i == 0 {
			name, font = "Today", semi
		}
		c.text(name, edge, y+13, font, 13.5, t.fieldInk)
		spans, passed := daySpans(d, now, u.weekOut)
		watched := u.coverage[d.Format("2006-01-02")] > 0 || len(spans) > 0
		u.marks = append(u.marks, c.drawDay(spans, passed, watched, sx, y+1.5, sw, 14, t.field, on, t.fieldLine, t.fieldMark, false)...)
	}
	c.hours(sx, 160+7*dayH+12, sw, t.fieldSoft)
}

func (u *winUI) drawListHead(c *canvas) {
	t := &u.theme
	y := u.fieldH + 12
	if len(u.outages) == 0 {
		cx, cy := u.w/2, u.fieldH+(u.h-u.fieldH)/2
		c.circle(cx, cy-34, 22, argb(t.accent, 1))
		c.tick(cx, cy-34, 9, 3, argb(t.accentInk, 1))
		c.text("No outages logged", cx, cy+18, disp, 24, t.ink, center)
		c.fit("DropTrace adds them here when your connection drops.", cx, cy+42, u.w-2*edge, body, 15, t.muted, center)
		return
	}
	for i, s := range listTitles {
		c.text(s, edge+u.colX[i], y+17, body, 13, t.muted)
	}
	c.rect(edge, y+26, u.w-2*edge, 1, t.line)
}

func (u *winUI) drawListRow(dc uintptr, i int, r winRect, selected, focus bool) {
	if i < 0 || i >= len(u.outages) {
		return
	}
	u.c.onto(dc, r, u.scale(), func(w, h float64) { u.paintListRow(&u.c, i, w, h, selected, focus) })
}

// paintListRow draws an outage's row w wide and h tall, from the top left corner.
func (u *winUI) paintListRow(c *canvas, i int, w, h float64, selected, focus bool) {
	t, o, now := &u.theme, u.outages[i], time.Now()
	x, y := 0.0, 0.0
	c.rect(x, y, w, h, t.bg)
	if i > 0 {
		c.rect(x, y, w, 1, t.line)
	}
	under := t.bg
	if selected {
		under = mix(t.bg, t.accent, .1)
		if t.hc {
			under = t.bg
		}
		ew := 1.25
		if focus {
			ew = 2
		}
		c.box(x+1, y+3, w-2, h-5, 8, argb(under, 1), argb(t.accent, 1), ew)
	}
	base := y + h/2 + 6
	row := u.rows[i]
	c.fit(row[0], x+u.colX[0], base, u.colX[1]-u.colX[0]-10, body, 14.5, t.ink)
	c.fit(row[1], x+u.colX[1], base, 80, semi, 14.5, t.ink)
	if bw := u.colX[2] - u.colX[1] - 84 - 22; bw > 24 && u.longest > 0 {
		bx := x + u.colX[1] + 84
		c.box(bx, y+h/2-2, bw, 6, 3, argb(t.inset, 1), 0, 0)
		if t.hc {
			c.box(bx, y+h/2-2, bw, 6, 3, 0, argb(t.line, 1), 1)
		}
		c.box(bx, y+h/2-2, max(5, bw*float64(o.Duration(now))/float64(u.longest)), 6, 3, argb(t.bad, 1), 0, 0)
	}
	c.causeMark(t, o.Cause, x+u.colX[2], y+h/2+1, under)
	cw := w - u.colX[2] - 31 - 8
	cause := row[2]
	if c.width(cause, body, 14.5) > cw { // the note matters less than the cause
		cause = strings.Replace(cause, "(end time approximate)", "(rough end time)", 1)
	}
	c.fit(cause, x+u.colX[2]+31, base, cw, body, 14.5, t.ink)
}

// ---- Report ----

func (u *winUI) drawInputs(c *canvas) {
	t := &u.theme
	focus, _, _ := procGetFocus.Call()
	for id, b := range u.inputs {
		k, w := t.muted, 1.0
		if focus == u.edits[id] {
			k, w = t.accent, 2
		}
		c.box(b.x, b.y, b.w, b.h, 8, argb(t.surface, 1), argb(k, 1), w)
	}
}

// drawPreview shows what the PDF will hold, as a small page.
func (u *winUI) drawPreview(c *canvas) {
	b, d := u.previewBox, &u.preview
	if b.w < 150 {
		return
	}
	const ink, quiet, line, bar, bad = 0x0D1117, 0x4C5868, 0xD5DCE4, 0xB9C3CF, 0xBE3A2A
	c.box(b.x, b.y, b.w, b.h, 6, argb(0xFFFFFF, 1), argb(u.theme.line, 1), 1)
	x, w := b.x+20, b.w-40
	c.fit("Internet outage report", x, b.y+38, w, disp, 20, ink)
	who := strings.TrimSpace(d.Name)
	if p := strings.TrimSpace(d.Provider); p != "" {
		if who != "" {
			who += " · "
		}
		who += p
	}
	y := b.y + 58
	if who != "" {
		c.fit(who, x, y, w, body, 12, quiet)
		y += 16
	}
	c.fit(u.previewWhen, x, y, w, body, 12, quiet)
	y += 44
	nw := c.text(itoa(d.Count), x, y, disp, 32, ink)
	what := "outages past your router"
	if !d.ProviderOnly {
		what = "outages, of every kind"
	}
	if d.Count == 1 {
		what = strings.Replace(what, "outages", "outage", 1)
	}
	c.fit(what, x+nw+8, y-1, w-nw-8, body, 12, quiet)
	y += 24
	for i, ln := range u.previewBars {
		ry := y + float64(i)*24
		if ry+24 > b.y+b.h-8 {
			break
		}
		c.rect(x, ry, w, 1, line)
		c.box(x, ry+9, w*.29, 5, 2.5, argb(bar, 1), 0, 0)
		c.box(x+w*.35, ry+9, max(5, w*.65*ln), 5, 2.5, argb(bad, 1), 0, 0)
	}
}

// refreshPreview works out what the report would hold right now.
func (u *winUI) refreshPreview() {
	now := time.Now()
	u.preview = BuildReport(u.store, ReportOptions{Name: u.editText(idEditName), Provider: u.editText(idEditProvider),
		Days: u.repDays, ProviderOnly: !u.repAll}, now)
	from := now.Add(-time.Duration(u.repDays) * 24 * time.Hour)
	u.previewWhen = from.Format("Jan 2, 2006") + " to " + now.Format("Jan 2, 2006")
	u.previewBars = u.previewBars[:0]
	longest := time.Duration(1)
	var all []time.Duration
	for _, o := range u.store.Outages(from) {
		if u.repAll || o.Cause == CauseISP {
			all = append(all, o.Duration(now))
			longest = max(longest, o.Duration(now))
		}
	}
	for _, d := range all {
		u.previewBars = append(u.previewBars, float64(d)/float64(longest))
	}
	u.invalidateBox(u.previewBox)
}

// ---- Buttons ----

func (u *winUI) buttonW(id int) float64 {
	b, c := u.controls[id], &u.c
	w := c.width(plain(b.text), semi, 14)
	switch b.kind {
	case kindNav:
		return w + 28
	case kindSeg:
		return w + 26
	}
	return w + 32
}

func (u *winUI) drawButton(di *drawItemStruct) {
	b := u.byHwnd[di.hwndItem]
	if b == nil {
		return
	}
	w, h := di.rc.w(), di.rc.h()
	mem, _, _ := procCreateCompatibleDC.Call(di.hDC)
	bmp, _, _ := procCreateCompatibleBitmap.Call(di.hDC, uintptr(w), uintptr(h))
	old, _, _ := procSelectObject.Call(mem, bmp)
	c := &u.c
	c.begin(mem, u.scale(), float64(h))
	u.drawFace(c, b, float64(w)/c.s, float64(h)/c.s, di.itemState&odsSelected != 0,
		di.itemState&odsFocus != 0 && di.itemState&odsNoFocusRect == 0)
	c.end()
	_, _, _ = procBitBlt.Call(di.hDC, 0, 0, uintptr(w), uintptr(h), mem, 0, 0, 0x00CC0020)
	_, _, _ = procSelectObject.Call(mem, old)
	_, _, _ = procDeleteObject.Call(bmp)
	gd("SelectObject", mem, gd("GetStockObject", 13)) // let go of our font
	_, _, _ = procDeleteDC.Call(mem)
}

func (u *winUI) drawFace(c *canvas, b *control, w, h float64, pressed, focus bool) {
	t := &u.theme
	under, ink := t.bg, t.ink
	if b.onField {
		under, ink = t.field, t.fieldInk
	}
	c.rect(0, 0, w, h, under)
	// What a press or the mouse does to a button: a step toward its text color.
	step := 0.0
	if b.hover {
		step = .1
	}
	if pressed {
		step = .22
	}
	switch b.kind {
	case kindCheck:
		u.drawSwitch(c, b, w, h, step, focus)
		return
	case kindTheme:
		u.drawThemeCard(c, b, w, h, step, focus)
		return
	}
	var fill, line uintptr
	r := 8.0
	tint := func(k uint32) { // a hovered or pressed button that isn't solid
		if step > 0 && !t.hc {
			fill = argb(mix(under, k, step), 1)
		} else if step > 0 {
			line = argb(t.accent, 1)
		}
	}
	solidFill := func(k, on uint32) {
		ink = on
		fill = argb(mix(k, on, step*.6), 1)
	}
	switch b.kind {
	case kindNav, kindSeg:
		r = h / 2
		switch {
		case b.on && b.onField:
			solidFill(t.fieldInk, t.field)
		case b.on:
			solidFill(t.accent, t.accentInk)
		default:
			if b.kind == kindSeg {
				line = argb(mix(under, ink, .5), 1)
			}
			tint(ink)
		}
	case kindPrimary:
		solidFill(t.accent, t.accentInk)
	case kindSecondary:
		if !t.hc {
			ink = t.accent
		}
		line = argb(ink, 1)
		tint(ink)
	case kindDanger:
		ink = t.bad
		line = argb(ink, 1)
		tint(ink)
	default: // quiet
		line = argb(mix(t.line, t.muted, .6), 1)
		tint(ink)
	}
	c.box(0, 0, w, h, r, fill, line, 1.25)
	c.fit(plain(b.text), w/2, h/2+5, w-12, semi, 14, ink, center)
	if focus {
		c.box(2.5, 2.5, w-5, h-5, max(2, r-2.5), 0, argb(ink, 1), 1.5)
	}
}

func (u *winUI) drawSwitch(c *canvas, b *control, w, h, step float64, focus bool) {
	t := &u.theme
	y := h/2 - 11
	if b.on {
		c.box(2, y, 40, 22, 11, argb(mix(t.accent, t.ink, step*.6), 1), 0, 0)
		c.circle(31, y+11, 7.5, argb(t.accentInk, 1))
		c.tick(31, y+11, 3.6, 1.7, argb(t.accent, 1))
	} else {
		k := t.muted
		if step > 0 {
			k = t.ink
		}
		c.box(2, y, 40, 22, 11, 0, argb(k, 1), 1.5)
		c.circle(13, y+11, 6, argb(k, 1))
	}
	size, font := 15.0, semi
	if b.id == idRepAll {
		font = body
	}
	for size > 13 && c.width(b.text, font, size) > w-60 {
		size -= .5
	}
	c.fit(b.text, 56, h/2+5, w-60, font, size, t.ink)
	if focus {
		c.box(0, 0, w, h, 6, 0, argb(t.accent, 1), 1.5)
	}
}

// drawThemeCard shows what a theme looks like, with its name underneath.
func (u *winUI) drawThemeCard(c *canvas, b *control, w, h, step float64, focus bool) {
	t := &u.theme
	choice := map[int]string{idThemeSystem: ThemeSystem, idThemeLight: ThemeLight, idThemeDark: ThemeDark, idThemeDim: ThemeDim}[b.id]
	p := choosePalette(choice, "online", true, false, palette{})
	const ph = 54.0
	x, y, pw := 3.0, 3.0, w-6
	c.box(x, y, pw, ph, 8, argb(p.bg, 1), 0, 0)
	if b.id == idThemeSystem { // half dark, half light: it follows Windows
		c.clip(x+pw/2, y, pw/2, ph, func() { c.box(x, y, pw, ph, 8, argb(lightGround.bg, 1), 0, 0) })
	}
	c.clip(x, y, pw, 24, func() { c.box(x, y, pw, ph, 8, argb(p.field, 1), 0, 0) })
	c.line(argb(p.fieldInk, 1), 2.5, []pt{{x + 10, y + 13}, {x + pw - 10, y + 13}})
	bars := func(k, q uint32) {
		c.box(x+10, y+33, pw-34, 5, 2.5, argb(k, 1), 0, 0)
		c.box(x+10, y+42, pw-50, 4, 2, argb(q, 1), 0, 0)
	}
	bars(p.ink, p.muted)
	if b.id == idThemeSystem {
		c.clip(x+pw/2, y+24, pw/2, ph-24, func() { bars(lightGround.ink, lightGround.muted) })
	}
	k, ew, font, ink := mix(t.line, t.muted, .3), 1.25, body, t.muted
	if t.hc {
		k, ink = t.ink, t.ink
	}
	if step > 0 {
		k, ink = t.ink, t.ink
	}
	if b.on {
		k, ew, font, ink = t.accent, 2.5, semi, t.ink
	}
	c.box(0, 0, w, ph+6, 10, 0, argb(k, 1), ew)
	name := b.text
	if c.width(name, font, 13) > w {
		name = strings.TrimPrefix(name, "Match ")
	}
	if b.on {
		tw := c.width(name, font, 13)
		c.tick(w/2-tw/2-3, ph+20, 3.8, 1.8, argb(t.ink, 1))
		c.fit(name, w/2+6, ph+24, w-12, font, 13, ink, center)
	} else {
		c.fit(name, w/2, ph+24, w, font, 13, ink, center)
	}
	if focus {
		c.box(5, 5, w-10, ph-4, 6, 0, argb(t.accent, 1), 1.75)
	}
}

// ---- Layout ----

// layout gives everything its place for the window's size and what's being shown.
func (u *winUI) layout() {
	var rc winRect
	_, _, _ = procGetClientRect.Call(u.hwnd, uintptr(unsafe.Pointer(&rc)))
	u.width, u.height = rc.r, rc.b
	if u.width <= 0 || u.height <= 0 || u.list == 0 {
		return
	}
	c := u.measuring()
	u.w, u.h = float64(rc.r)/c.s, float64(rc.b)/c.s
	x := edge + c.width(appName, disp, 21) + 26
	for i := 0; i < viewCount; i++ {
		w := u.buttonW(idNavBase + i)
		u.place(idNavBase+i, x, 10, w, btnH)
		x += w + 4
	}
	u.labels = u.labels[:0]
	was := u.fieldH
	switch u.view {
	case viewLive:
		// Notes under the stops can need a third line in a narrow window.
		u.fieldH = 308 + max(0, float64(c.hopLines(u.status.Hops, u.w)-2)*18)
	case viewHistory:
		u.layoutHistory(c)
	case viewReport:
		u.layoutReport(c)
	case viewSettings:
		u.layoutSettings(c)
	}
	if u.fieldH != was {
		u.invalidateAll()
	}
	u.fieldStale = true
}

func (u *winUI) place(id int, x, y, w, h float64) {
	c := &u.c
	if u.dryPlace {
		return
	}
	u.move(id, winRect{c.px(x), c.px(y), c.px(x + w), c.px(y + h)})
}

func (u *winUI) say(s string, x, y, w float64, font string, size, lead float64, ink uint32) float64 {
	u.labels = append(u.labels, label{s, x, y, w, font, size, lead, ink})
	return y + float64(max(0, len(u.c.lines(s, w, font, size))-1))*lead
}

func (u *winUI) layoutHistory(c *canvas) {
	u.fieldH = 360
	u.segX = u.w - edge
	for _, id := range []int{idHist90, idHist30, idHist7} {
		w := u.buttonW(id)
		u.place(id, u.segX-w, 72, w, 32)
		u.segX -= w + 6
	}
	lw := u.w - 2*edge
	y := u.fieldH + 39
	_, _, _ = procMoveWindow.Call(u.list, uintptr(c.px(edge)), uintptr(c.px(y)), uintptr(c.px(edge+lw)-c.px(edge)), uintptr(c.px(u.h-8)-c.px(y)), 1)
	// Column places are worked out here, and drawListRow draws to them.
	u.colX = [3]float64{12, max(202, lw*.29), max(202+84+22+60, lw*.565)}
	at := []float64{0, u.colX[1], u.colX[2], lw - 20} // room for the scroll bar
	for i := 0; i < 3; i++ {
		send(u.list, lvmSetColumnWidth, uintptr(i), uintptr(c.px(at[i+1])-c.px(at[i])))
	}
}

func (u *winUI) layoutReport(c *canvas) {
	t := &u.theme
	u.fieldH = 148
	if u.repMsg != "" {
		u.fieldH += float64(len(c.lines(u.repMsg, min(u.w-2*edge-26, 560), semi, 14.5))-1) * 19
	}
	w := max(380, min(470, (u.w-2*edge)*.565))
	y := u.fieldH + 22
	step := max(64, min(74, (u.h-y-76-34-24-62)/3))
	for _, it := range []struct {
		id   int
		name string
	}{{idEditName, "Your name"}, {idEditProvider, "Internet provider"}, {idEditAcct, "Account number (optional)"}} {
		u.say(it.name, edge, y+14, w, semi, 14, 18, t.ink)
		b := layoutBox{edge, y + 22, w, 36}
		u.inputs[it.id] = b
		_, _, _ = procMoveWindow.Call(u.edits[it.id], uintptr(c.px(b.x+12)), uintptr(c.px(b.y+8)), uintptr(c.px(b.w-24)), uintptr(c.px(b.h-16)), 1)
		y += step
	}
	u.say("Period", edge, y+14, w, semi, 14, 18, t.ink)
	x := edge
	for _, id := range []int{idRep7, idRep30, idRep90, idRep365} {
		bw := u.buttonW(id)
		u.place(id, x, y+22, bw, 32)
		x += bw + 8
	}
	u.place(idRepAll, edge-2, y+64, w+2, 30)
	by := max(y+106, u.h-edge-38)
	x = edge
	for _, id := range []int{idSavePDF, idSaveCSV, idDonateReport} {
		if u.controls[id] != nil {
			bw := u.buttonW(id)
			u.place(id, x, by, bw, 38)
			x += bw + 10
		}
	}
	px := max(edge+w+40, x+10) // clear of the buttons in a narrow window
	u.previewBox = layoutBox{px, u.fieldH + 22, u.w - edge - px, u.h - u.fieldH - 46}
}

// layoutSettings lays out two columns. In a short window everything moves closer.
func (u *winUI) layoutSettings(c *canvas) {
	u.fieldH = 126
	u.dryPlace = true // try each spacing before moving anything
	k := 1.0
	for ; k > .3 && u.flowSettings(c, k) > u.h-16; k -= .2 {
	}
	u.dryPlace = false
	u.flowSettings(c, k)
}

func (u *winUI) flowSettings(c *canvas, k float64) float64 {
	t := &u.theme
	u.labels = u.labels[:0]
	cw := (u.w - 2*edge - 40) / 2
	note := func(s string, x, y, w float64) float64 { return u.say(s, x, y, w, body, 13.5, 18, t.muted) }
	head := func(s string, x, y float64) { u.say(s, x, y, cw, semi, 15, 20, t.ink) }

	// Left: how DropTrace behaves and looks.
	x, y := edge, u.fieldH+16+8*k
	if isPackaged() {
		u.place(idStartupSettings, x, y, min(cw, u.buttonW(idStartupSettings)), btnH)
		y = note("Turn on DropTrace in Windows' Startup apps so it doesn't miss outages after a restart.", x, y+btnH+19, cw) + 8 + 12*k
	} else {
		u.place(idAuto, x-2, y, cw+2, 30)
		y = note("DropTrace starts quietly in the tray when you sign in, so it doesn't miss outages after a restart.", x+54, y+40, cw-54) + 6 + 12*k
	}
	u.place(idNotify, x-2, y, cw+2, 30)
	y = note("Shows how long the outage lasted and its likely cause.", x+54, y+40, cw-54) + 12 + 18*k
	head("Appearance", x, y+6)
	y += 18
	aw := (cw - 24) / 4
	for i, id := range []int{idThemeSystem, idThemeLight, idThemeDark, idThemeDim} {
		u.place(id, x+float64(i)*(aw+8), y, aw, 84)
	}
	y += 84 + 8 + 14*k
	y = note("Closing this window keeps DropTrace logging in the tray, where it checks every 3 seconds.", x, y+10, cw)
	y = note("DropTrace checks your router, 1.1.1.1, 8.8.8.8 and 9.9.9.9, and looks up three website names, but sends none of your data anywhere.", x, y+20+6*k, cw)
	leftEnd := y

	// Right: your history, and everything about the app itself.
	x = edge + cw + 40
	u.settingsMid = x - 20
	y = u.fieldH + 26 + 8*k
	head("History", x, y)
	if h := historyLine(); h != "" {
		y = note(strings.TrimSpace(h), x, y+21, cw)
	} else {
		y = note("It's kept in this app's own folder on this PC.", x, y+21, cw)
	}
	y += 13
	u.place(idDelete, x, y, u.buttonW(idDelete), btnH)
	y += btnH + 16 + 24*k
	head("Need more detail?", x, y)
	y = note("DropTrace Pro adds packet loss and jitter tracking, problem patterns, and Wi-Fi and route tools.", x, y+21, cw) + 13
	u.place(idProStore, x, y, u.buttonW(idProStore), btnH)
	y += btnH + 16 + 24*k
	head("Second Shift Software", x, y)
	y = note("Questions or problems? Email "+SupportEmail+".", x, y+21, cw) + 13
	bx := x
	for _, id := range []int{idRate, idFeedback, idMoreApps, idDonateSettings} {
		if u.controls[id] == nil {
			continue
		}
		bw := u.buttonW(id)
		if bx > x && bx+bw > x+cw {
			bx = x
			y += btnH + 8
		}
		u.place(id, bx, y, bw, btnH)
		bx += bw + 8
	}
	y += btnH + 14 + 10*k
	by := max(y, u.h-edge-btnH)
	u.place(idExit, x, by, u.buttonW(idExit), btnH)
	v := "Version " + Version
	u.say(v, u.w-edge-c.width(v, body, 13), by+22, 200, body, 13, 18, t.muted)
	return max(leftEnd, by+btnH)
}
