package main

import (
	"math"
	"strings"
	"time"
)

// The live screen's three pictures: the line your connection runs along, the response
// time, and the day so far.

const (
	lineW = 7.0  // how thick the line is
	stopR = 17.0 // a stop on it
	lineY = 196.0
)

func stopX(i int, w float64) float64 { return edge + stopR + 3 + float64(i)*(w-2*edge)/4 }

// cross is an X.
func (c *canvas) cross(x, y, s, w float64, k uintptr) {
	c.line(k, w, []pt{{x - s, y - s}, {x + s, y + s}})
	c.line(k, w, []pt{{x + s, y - s}, {x - s, y + s}})
}

// brokenMid is the middle of the gap when the stop at i isn't answering. If that's this
// PC, the gap comes right after it.
func brokenMid(i int, w float64) float64 {
	a := stopX(max(i-1, 0), w)
	return a + (w-2*edge)/4*.56
}

// drawLine draws the connection from edge to edge. When a stop stops answering, the line
// parts there and hangs loose, so the break shows without any color.
func (c *canvas) drawLine(t *palette, hops []Hop, w float64) {
	if len(hops) != 4 {
		return
	}
	const y = lineY
	k := argb(t.fieldInk, 1)
	faint := argb(mix(t.field, t.fieldInk, .5), 1)
	if t.hc {
		faint = k
	}
	broken, reach := breakAt(hops)
	switch {
	case broken >= 0:
		m := brokenMid(broken, w)
		c.line(k, lineW, []pt{{-10, y}, {m - 34, y}})
		drop := func(x0, dir float64) []pt {
			var o []pt
			for i := 0.0; i <= 14; i++ {
				q := i / 14
				o = append(o, pt{x0 + dir*(q*30-q*q*4), y + 26*math.Pow(q, 2.1)})
			}
			return o
		}
		l, r := drop(m-34, 1), drop(m+40, -1)
		c.line(k, lineW, l)
		c.line(faint, lineW, r)
		next := stopX(max(broken, 1), w)
		c.line(faint, lineW, []pt{{m + 40, y}, {next, y}})
		c.line(faint, lineW, []pt{{next, y}, {w + 10, y}}, 1.1, 1.3)
		fray := func(p pt, dir float64, k uintptr) {
			for _, d := range []pt{{5, 8}, {9, 4}, {1, 10}} {
				c.line(k, 1.8, []pt{p, {p.x + dir*d.x, p.y + d.y}})
			}
		}
		fray(l[len(l)-1], 1, k)
		fray(r[len(r)-1], -1, faint)
	case reach < 0: // nothing has answered yet
		c.line(faint, lineW, []pt{{-10, y}, {w + 10, y}}, 1.1, 1.3)
	default:
		c.line(k, lineW, []pt{{-10, y}, {w + 10, y}})
	}
	for i, h := range hops {
		x := stopX(i, w)
		switch h.State {
		case "up":
			c.circle(x, y, stopR+4, argb(t.field, 1))
			c.circle(x, y, stopR, k)
			c.tick(x, y, 7, 3, argb(t.field, 1))
		case "down":
			c.circle(x, y, stopR+7, argb(t.field, 1))
			c.circle(x, y, stopR+4, k)
			c.cross(x, y, 7, 4, argb(t.field, 1))
		default:
			c.circle(x, y, stopR+4, argb(t.field, 1))
			c.ring(x, y, stopR-1.5, 3, faint)
			c.text("?", x, y+6, semi, 17, t.fieldInk, center)
		}
		x -= stopR + 3
		c.fit(h.Name, x, y+53, (w-2*edge)/4-10, mid, 16.5, t.fieldInk)
		c.wrap(h.Detail, x, y+72, (w-2*edge)/4-14, body, 13.5, 18, t.fieldSoft)
	}
}

// hopLines is how many lines the longest note under a stop needs.
func (c *canvas) hopLines(hops []Hop, w float64) int {
	n := 1
	for _, h := range hops {
		n = max(n, len(c.lines(h.Detail, (w-2*edge)/4-14, body, 13.5)))
	}
	return n
}

const (
	animSeconds = 0.9  // how long frames are drawn after each check
	beadTravel  = 0.7  // how long the bead takes to run along the line
	rippleTime  = 0.35 // how long a stop's ring lasts
)

// beadProgress eases the bead in and out, which reads as smoother than a constant speed.
func beadProgress(t float64) float64 { return (1 - math.Cos(math.Pi*t)) / 2 }

// beadTimeAt returns when the bead reaches a fraction of its trip.
func beadTimeAt(frac float64) float64 {
	return math.Acos(1-2*math.Max(0, math.Min(1, frac))) / math.Pi
}

// drawBead shows a check running along the line, since seconds after it finished: as far
// as the check got, and no further.
func (c *canvas) drawBead(t *palette, hops []Hop, w, since float64) {
	if len(hops) != 4 || since < 0 || since >= animSeconds {
		return
	}
	broken, reach := breakAt(hops)
	if reach < 0 || broken == 0 {
		return
	}
	start, end := stopX(0, w), stopX(reach, w)
	if broken > 0 {
		end = brokenMid(broken, w) - 40
	}
	const y = lineY
	k, bg := t.fieldInk, argb(t.field, 1)
	for i := 0; i <= reach; i++ {
		age := since - beadTravel*beadTimeAt((stopX(i, w)-start)/(end-start))
		if age >= 0 && age < rippleTime {
			q := age / rippleTime
			c.ring(stopX(i, w), y, stopR+3+q*8, 2, argb(k, .6*(1-q)))
		}
	}
	if since >= beadTravel {
		return
	}
	x := start + (end-start)*beadProgress(since/beadTravel)
	for i := 0; i < 4; i++ { // the bead passes behind the stops
		if h := hops[i].State; h != "down" && math.Abs(x-stopX(i, w)) < stopR+6 {
			return
		}
	}
	c.circle(x, y, 9, bg)
	c.circle(x, y, 5.5, argb(k, 1))
}

// latestMs returns the newest response time and whether the newest check got a reply.
func latestMs(points []CheckPoint) (ms int, ok bool) {
	ms, ok = -1, true
	for _, p := range points {
		if p.Ms >= 0 || !p.OK {
			ms, ok = p.Ms, p.OK
		}
	}
	return ms, ok
}

// drawResponse graphs the last two minutes. hover is where the mouse is, if it's inside.
func (c *canvas) drawResponse(t *palette, points []CheckPoint, now time.Time, x, y, w, h float64, hover *pt) {
	ms, ok := latestMs(points)
	say, k := "Waiting for checks", t.muted
	if !ok {
		say, k = "No response", t.bad
	} else if ms >= 0 {
		say, k = msText(ms)+" now", t.accent
	}
	pw := c.width(say, semi, 14) + 24
	pill, pillEdge := argb(mix(t.bg, k, .15), 1), uintptr(0)
	if t.hc {
		k, pill, pillEdge = t.ink, argb(t.bg, 1), argb(t.ink, 1)
	}
	c.box(x+w-pw, y-3, pw, 27, 13.5, pill, pillEdge, 1)
	c.text(say, x+w-12, y+15.5, semi, 14, k, right)
	c.fit("Internet response time, last 2 minutes", x, y+16, w-pw-16, mid, 16, t.ink)

	const window = 120.0
	pl, pr, top, bot := x+52, x+w, y+42, y+h-24
	if bot-top < 20 || pr-pl < 50 {
		return
	}
	scale := GraphScale(points, now)
	xOf := func(tm time.Time) float64 { return pr - now.Sub(tm).Seconds()/window*(pr-pl) }
	yOf := func(ms int) float64 { return bot - float64(min(ms, scale))/float64(scale)*(bot-top) }
	for i, v := range []int{0, scale / 2, scale} {
		gy := yOf(v)
		if i == 0 || t.hc {
			c.rect(pl, gy, pr-pl, 1, mix(t.line, t.muted, .25))
		} else {
			c.line(argb(t.line, 1), 1, []pt{{pl, gy}, {pr, gy}}, 4, 5)
		}
		c.text(itoa(v)+" ms", pl-9, gy+4.5, body, 12.5, t.muted, right)
	}
	c.text("2 min ago", pl, bot+18, body, 12.5, t.muted)
	c.text("1 min ago", (pl+pr)/2, bot+18, body, 12.5, t.muted, center)
	c.text("Now", pr, bot+18, body, 12.5, t.muted, right)
	if len(points) == 0 {
		c.text("The first checks will appear here.", (pl+pr)/2, (top+bot)/2, body, 15, t.muted, center)
		return
	}

	var seg []pt
	var head *pt
	var prev time.Time
	flush := func() {
		if len(seg) >= 2 {
			if !t.hc {
				area := append(append([]pt{}, seg...), pt{seg[len(seg)-1].x, bot}, pt{seg[0].x, bot})
				c.polyFade(area, top, bot, argb(t.accent, .42), argb(t.accent, .03))
			}
			c.line(argb(t.accent, 1), 2.4, seg)
		}
		seg = seg[:0]
	}
	for i := 0; i < len(points); i++ {
		p := points[i]
		px := xOf(p.T)
		if !p.OK { // everything until the next answer is one gap
			j := i
			for j+1 < len(points) && !points[j+1].OK {
				j++
			}
			end := now
			if j+1 < len(points) {
				end = points[j+1].T
			}
			flush()
			if x0, x1 := max(px, pl), min(xOf(end), pr); x1 > x0 {
				c.drawGap(t, x0, top, max(x1-x0, 2), bot-top)
			}
			prev, i = points[j].T, j
			continue
		}
		if px < pl {
			prev = p.T
			continue
		}
		if p.Ms < 0 {
			continue
		}
		if !prev.IsZero() && p.T.Sub(prev) > 12*time.Second {
			flush()
		}
		q := pt{px, yOf(p.Ms)}
		seg = append(seg, q)
		head, prev = &q, p.T
	}
	flush()
	if head != nil && ok {
		c.circle(head.x-1, head.y, 8, argb(t.accent, .28))
		c.circle(head.x-1, head.y, 4.5, argb(t.accent, 1))
	}

	// Hovering shows the exact value at that moment.
	if hover == nil || hover.x < pl || hover.x > pr || hover.y < top || hover.y > bot {
		return
	}
	near, best := 24.0, -1
	for i, p := range points {
		if d := math.Abs(xOf(p.T) - hover.x); d < near {
			near, best = d, i
		}
	}
	if best < 0 {
		return
	}
	p := points[best]
	val := "No response"
	if p.OK {
		val = "Reachable"
		if p.Ms >= 0 {
			val = msText(p.Ms)
		}
	}
	hx := xOf(p.T)
	c.rect(hx, top, 1, bot-top, t.muted)
	c.tip(t, p.T.Local().Format("3:04:05 PM")+": "+val, hx, top+6, x, x+w)
}

// drawGap is a stretch with no replies: hatched, and labeled when there's room.
func (c *canvas) drawGap(t *palette, x, y, w, h float64) {
	if t.hc {
		c.box(x, y, w, h, 0, argb(t.bg, 1), argb(t.ink, 1), 1)
	} else {
		c.box(x, y, w, h, 0, argb(t.bad, .2), 0, 0)
	}
	c.rect(x, y, w, 3, t.bad)
	if w < 24 {
		return
	}
	c.clip(x, y+3, w, h-3, func() {
		for d := -h; d < w; d += 12 {
			c.line(argb(t.bad, .24), 1.5, []pt{{x + d, y + h}, {x + d + h, y}})
		}
	})
	if w > 90 && h > 40 {
		tw := c.width("No reply", mid, 17) + 16
		if t.hc {
			c.rect(x+(w-tw)/2, y+h/2-13, tw, 26, t.bg)
		}
		c.text("No reply", x+w/2, y+h/2+6, mid, 17, t.bad, center)
	}
}

// tip is a small label that stays between l and r.
func (c *canvas) tip(t *palette, s string, x, y, l, r float64) {
	lines := c.lines(s, min(440, r-l-16), body, 13)
	w := 0.0
	for _, ln := range lines {
		w = max(w, c.width(ln, body, 13))
	}
	w += 20
	x += 8
	if x+w > r {
		x -= w + 16
	}
	x = max(l, x)
	c.box(x, y, w, float64(len(lines))*18+10, 7, argb(t.ink, 1), argb(t.bg, 1), 1)
	for i, ln := range lines {
		c.text(ln, x+10, y+18+float64(i)*18, body, 13, t.bg)
	}
}

// drawDay is one day as a strip, with its outages where they happened. on is the color
// for time that was watched, off the outline for the rest.
func (c *canvas) drawDay(spans []daySpan, passed float64, watched bool, x, y, w, h float64, under, on, off, mark uint32, solidOff bool) []markBox {
	if solidOff {
		c.box(x, y, w, h, h/2, argb(off, 1), 0, 0)
	} else {
		c.box(x, y, w, h, h/2, 0, argb(off, 1), 1.25)
	}
	if watched && passed > 0 {
		c.box(x, y, max(h, w*passed), h, h/2, argb(on, 1), 0, 0)
	}
	var out []markBox
	for _, s := range spans {
		mw := max(5, w*(s.to-s.from))
		mx := min(x+w*s.from, x+w-mw)
		c.box(mx-2, y-4.5, mw+4, h+9, 3, argb(under, 1), 0, 0)
		c.box(mx, y-3, mw, h+6, 2.5, argb(mark, 1), 0, 0)
		out = append(out, markBox{mx - 4, y - 5, mw + 8, h + 10, s.o})
	}
	return out
}

// markBox is an outage's place on a strip, for the mouse.
type markBox struct {
	x, y, w, h float64
	o          Outage
}

func (c *canvas) hours(x, y, w float64, k uint32) {
	for i, s := range []string{"12 AM", "6 AM", "12 PM", "6 PM", "12 AM"} {
		c.text(s, x+w*float64(i)/4, y, body, 12.5, k, []int{left, center, center, center, right}[i])
	}
}

// causeMark says where on the line it broke, as a small line with four stops.
func (c *canvas) causeMark(t *palette, cause Cause, x, y float64, under uint32) {
	quiet := mix(t.line, t.muted, .7)
	if t.hc {
		quiet = t.ink
	}
	c.line(argb(quiet, 1), 1.6, []pt{{x, y}, {x + 21, y}})
	for i, hit := range causeStops(cause) {
		px := x + float64(i)*7
		if hit {
			c.circle(px, y, 5.5, argb(under, 1))
			c.circle(px, y, 4, argb(t.bad, 1))
		} else {
			c.circle(px, y, 2.2, argb(quiet, 1))
		}
	}
}

// plain turns a button's own text into the words shown: Windows doubles an "&".
func plain(s string) string { return strings.ReplaceAll(s, "&&", "&") }
