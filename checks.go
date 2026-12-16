package main

import (
	"context"
	"sync"
	"time"
)

// NetOps are the operating system's network tools.
type NetOps interface {
	Route() (gateway string, ok bool)
	Ping(ip string, timeout time.Duration) (bool, int)
	LinkDown() bool
	GatewayTCP(ctx context.Context, gateway string) bool
	PublicTLS(ctx context.Context) (bool, int)
	DNS(ctx context.Context) bool
}

var publicIPs = []string{"1.1.1.1", "8.8.8.8", "9.9.9.9"}

const icmpTimedOut = 11010 // IP_REQ_TIMED_OUT

// pingAnswerInvalid spots a "timed out" answer that came back far too soon. Windows
// sometimes reports this within milliseconds, which can't be a real timeout, so it says
// nothing about whether a packet was lost.
func pingAnswerInvalid(code uintptr, took, wait time.Duration) bool {
	limit := 100 * time.Millisecond
	if wait/4 < limit {
		limit = wait / 4
	}
	return code == icmpTimedOut && took < limit
}

const (
	// dnsWait is how long one check waits for a lookup. A busy connection can delay
	// answers by seconds, so this is far longer than a ping wait.
	dnsWait = 5 * time.Second
	// dnsMissesToFail is how many full checks in a row must get no lookup answer
	// before lookups count as down. One slow or lost answer on a busy connection
	// isn't an outage.
	dnsMissesToFail = 3
)

// dnsLookup is one lookup that may still be running.
type dnsLookup struct {
	done chan struct{}
	ok   bool
}

// dnsRunner runs lookups that can't be cancelled. A name whose last lookup is still
// running joins that lookup instead of starting another. It never counts a lookup as
// failed only because it is still waiting for an answer.
type dnsRunner struct {
	query   func(name string) bool
	mu      sync.Mutex
	running map[string]*dnsLookup
}

// Lookup reports whether any name got an answer within dnsWait.
func (r *dnsRunner) Lookup(ctx context.Context, names []string) bool {
	ctx, cancel := context.WithTimeout(ctx, dnsWait)
	defer cancel()
	runs := make([]*dnsLookup, len(names))
	r.mu.Lock()
	if r.running == nil {
		r.running = map[string]*dnsLookup{}
	}
	for i, name := range names {
		l := r.running[name]
		if l == nil {
			l = &dnsLookup{done: make(chan struct{})}
			r.running[name] = l
			go func(name string, l *dnsLookup) {
				l.ok = r.query(name)
				r.mu.Lock()
				delete(r.running, name)
				r.mu.Unlock()
				close(l.done)
			}(name, l)
		}
		runs[i] = l
	}
	r.mu.Unlock()

	results := make(chan bool, len(runs))
	for _, l := range runs {
		go func(l *dnsLookup) {
			select {
			case <-l.done:
				results <- l.ok
			case <-ctx.Done():
			}
		}(l)
	}
	for range runs {
		select {
		case ok := <-results:
			if ok {
				return true
			}
		case <-ctx.Done():
			return false
		}
	}
	return false
}

const (
	fullCheckEvery = 30 * time.Second
	noPingEvery    = 5 * time.Second
	fastPingWait   = 900 * time.Millisecond
	fullPingWait   = 1500 * time.Millisecond
)

// Checker keeps healthy checks light. Normally it sends two pings. It runs
// lookups and fallback tests only when something fails, or every so often.
type Checker struct {
	net       NetOps
	next      int
	lastFull  time.Time
	gateway   string
	gatewayUp bool
	gwPings   bool // the router answered a ping in the last full check
	dnsUp     bool
	dnsMisses int // full checks in a row whose lookups got no answer
	last      Sample
	failing   bool
	noPing    bool
}

// NewChecker creates a checker that uses the given network tools.
func NewChecker(n NetOps) *Checker { return &Checker{net: n, dnsUp: true} }

// Check runs one round. now is passed in so tests can control time.
func (c *Checker) Check(ctx context.Context, now time.Time) Sample {
	gw, ok := c.net.Route()
	if !ok {
		c.lastFull, c.failing = time.Time{}, true
		return Sample{GatewayMs: -1, LatencyMs: -1, LinkDown: c.net.LinkDown()}
	}
	since := now.Sub(c.lastFull)
	full := c.lastFull.IsZero() || c.failing || gw != c.gateway || since >= fullCheckEvery || since < 0

	if !full && c.noPing {
		if since < noPingEvery {
			s := c.last
			s.GatewayMs, s.LatencyMs = -1, -1
			return s
		}
		full = true
	}
	if !full {
		if s, ok := c.fast(gw); ok {
			return s
		}
	}
	return c.fullCheck(ctx, gw, now)
}

func (c *Checker) fast(gw string) (Sample, bool) {
	s := Sample{HasRoute: true, Gateway: gw, DNSUp: c.dnsUp, GatewayMs: -1, LatencyMs: -1}
	s.DNSSlow = c.dnsUp && c.dnsMisses > 0
	target := publicIPs[c.next%len(publicIPs)]
	c.next++
	var gwOK bool
	var gwMs int
	var wg sync.WaitGroup
	if gw != "" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			gwOK, gwMs = c.net.Ping(gw, fastPingWait)
		}()
	}
	pubOK, pubMs := c.net.Ping(target, fastPingWait)
	wg.Wait()
	if !pubOK {
		return s, false
	}
	s.InternetUp, s.LatencyMs = true, pubMs
	switch {
	case gwOK:
		s.GatewayUp, s.GatewayMs = true, gwMs
		c.gatewayUp = true
	case c.gwPings:
		// The router answered pings before and stopped, so let a full check decide
		// instead of showing the old "up" from the cache.
		return s, false
	default:
		// Some routers never answer pings. Keep the last full check's answer for them.
		s.GatewayUp = c.gatewayUp
	}
	c.last = s
	return s, true
}

func (c *Checker) fullCheck(ctx context.Context, gw string, now time.Time) Sample {
	s := Sample{HasRoute: true, Gateway: gw, GatewayMs: -1, LatencyMs: -1}
	gwPinged := false
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		if gw == "" {
			return
		}
		if ok, ms := c.net.Ping(gw, fullPingWait); ok {
			s.GatewayUp, s.GatewayMs = true, ms
			gwPinged = true
		} else {
			s.GatewayUp = c.net.GatewayTCP(ctx, gw)
		}
	}()
	dnsOK := false
	go func() {
		defer wg.Done()
		dnsOK = c.net.DNS(ctx)
	}()

	// Any public server answering a ping is enough. TLS is only the fallback.
	type reply struct {
		ok bool
		ms int
	}
	replies := make(chan reply, len(publicIPs))
	for _, ip := range publicIPs {
		go func(ip string) {
			ok, ms := c.net.Ping(ip, fullPingWait)
			replies <- reply{ok, ms}
		}(ip)
	}
	pinged := false
	for range publicIPs {
		if r := <-replies; r.ok {
			pinged = true
			s.InternetUp, s.LatencyMs = true, r.ms
			break
		}
	}
	if !pinged {
		// A handshake takes far longer than a ping, so it isn't graphed as response time.
		s.InternetUp, _ = c.net.PublicTLS(ctx)
	}
	wg.Wait()
	c.noteDNS(dnsOK, s.InternetUp)
	s.DNSUp = c.dnsUp
	s.DNSSlow = c.dnsUp && c.dnsMisses > 0

	c.noPing = s.InternetUp && !pinged
	c.lastFull, c.gateway, c.gatewayUp, c.gwPings, c.dnsUp = now, gw, s.GatewayUp, gwPinged, s.DNSUp
	// Keep checking fully while lookups are unanswered, so a real problem is confirmed
	// or cleared within seconds.
	c.failing = !s.InternetUp || !s.DNSUp || c.dnsMisses > 0
	c.last = s
	return s
}

// noteDNS updates the lookup state from one full check. Lookups count as down only
// after several checks in a row got no answer while the internet itself answered.
func (c *Checker) noteDNS(ok, internetUp bool) {
	switch {
	case ok:
		c.dnsUp, c.dnsMisses = true, 0
	case !internetUp:
		// Lookups can't work without the internet, so a miss here says nothing about
		// them. Start counting again once the internet is back.
		c.dnsUp, c.dnsMisses = true, 0
	default:
		c.dnsMisses++
		if c.dnsMisses >= dnsMissesToFail {
			c.dnsUp = false
		}
	}
}
