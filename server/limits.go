package main

import (
	"crypto/sha256"
	"encoding/hex"
	"log"
	"net"
	"sort"
	"sync"
	"time"
)

// Limits per address and per member card (SPEC.md 7, Limits; ROADMAP 6H):
//
//   - An address is an IPv4 address, or an IPv6 address's /64 (one home's
//     network: a /64 has more addresses than anyone can count).
//   - Wrong keys: 10 different wrong players' keys within 10 minutes from an
//     address lock it out of HTTP for 10 minutes (a locked address is not even
//     asked for its key, so guessing goes no faster than 10 tries in 10
//     minutes). The same wrong key again (a MiSTer with an old key in its
//     netplay.ini) counts once. Only HTTP counts: it runs on TCP, so its
//     address is real; a UDP packet's source can be forged, and a lockout
//     from it could be aimed at someone else. This computer and the home
//     network are never locked out. The log says it once per address.
//   - Rooms: an address hosts at most roomsPerAddr rooms at once.
//   - Votes (/bsx/vote: answers, the board, the boss fight's commands): one a
//     second per member card, or per address without one.
//   - Scores (/score): one a second and 120 an hour per card or address, and a
//     game's maxrate= (points a second) against the player's last score of it.
//
// Every table here has a size: when it is full, the entries that no longer
// count go first, then the oldest; never all of them at once (that would give
// every address its tries back).

const (
	wrongKeyMax    = 10
	wrongKeyWindow = 10 * time.Minute
	wrongKeyLock   = 10 * time.Minute
	roomsPerAddr   = 8
	scoresPerHour  = 120
	limitTable     = 8192 // addresses or cards a table keeps at most
)

// addrKey: the address a limit counts: an IPv4 address as it is, an IPv6
// address by its /64.
func addrKey(ip string) string {
	p := net.ParseIP(ip)
	if p == nil {
		return ip
	}
	if v4 := p.To4(); v4 != nil {
		return v4.String()
	}
	return p.Mask(net.CIDRMask(64, 128)).String() + "/64"
}

// keyGuard: the different wrong keys per address and the addresses locked out.
type keyGuard struct {
	mu    sync.Mutex
	bad   map[string]map[string]time.Time // address -> a wrong key's hash -> when
	until map[string]time.Time            // address -> locked out until
	said  map[string]time.Time            // address -> its wrong key last written to the log
	now   func() time.Time
}

func newKeyGuard() *keyGuard {
	return &keyGuard{bad: map[string]map[string]time.Time{}, until: map[string]time.Time{}, said: map[string]time.Time{}, now: time.Now}
}

// locked: the address is locked out now.
func (g *keyGuard) locked(ip string) bool {
	if g == nil {
		return false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	a := addrKey(ip)
	u, ok := g.until[a]
	if !ok {
		return false
	}
	if g.now().After(u) {
		delete(g.until, a)
		return false
	}
	return true
}

// wrong: a wrong key from the address (HTTP); true when it locks it out.
func (g *keyGuard) wrong(ip, key, where string) bool {
	if g == nil {
		return false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	now := g.now()
	a := addrKey(ip)
	if t, ok := g.said[a]; !ok || now.Sub(t) >= wrongKeyWindow {
		g.said[a] = now
		pruneTimes(g.said, now, wrongKeyWindow)
		log.Printf("%s %s: wrong key", where, ip)
	}
	if adminLocal(ip) { // this computer and the home network: never locked out
		return false
	}
	h := sha256.Sum256([]byte("NPK1" + key))
	seen := g.bad[a]
	if seen == nil {
		seen = map[string]time.Time{}
		g.bad[a] = seen
	}
	for k, t := range seen {
		if now.Sub(t) >= wrongKeyWindow {
			delete(seen, k)
		}
	}
	seen[hex.EncodeToString(h[:8])] = now
	if len(seen) >= wrongKeyMax {
		delete(g.bad, a)
		g.until[a] = now.Add(wrongKeyLock)
		log.Printf("%s %s: %d different wrong keys, locked out for %d minutes", where, ip, wrongKeyMax, int(wrongKeyLock/time.Minute))
		if len(g.until) > limitTable {
			for k, u := range g.until {
				if now.After(u) {
					delete(g.until, k)
				}
			}
			for len(g.until) > limitTable { // (still full: the one ending soonest goes)
				first := ""
				for k, u := range g.until {
					if first == "" || u.Before(g.until[first]) {
						first = k
					}
				}
				delete(g.until, first)
			}
		}
		return true
	}
	if len(g.bad) > limitTable {
		for k, m := range g.bad {
			if newest(m).Before(now.Add(-wrongKeyWindow)) {
				delete(g.bad, k)
			}
		}
		for len(g.bad) > limitTable {
			oldest := ""
			for k, m := range g.bad {
				if oldest == "" || newest(m).Before(newest(g.bad[oldest])) {
					oldest = k
				}
			}
			delete(g.bad, oldest)
		}
	}
	return false
}

func newest(m map[string]time.Time) time.Time {
	var t time.Time
	for _, x := range m {
		if x.After(t) {
			t = x
		}
	}
	return t
}

// pruneTimes: the entries older than the window go, and while the table is
// still over its size the oldest ones.
func pruneTimes(m map[string]time.Time, now time.Time, window time.Duration) {
	if len(m) <= limitTable {
		return
	}
	for k, t := range m {
		if now.Sub(t) >= window {
			delete(m, k)
		}
	}
	if len(m) <= limitTable {
		return
	}
	type kt struct {
		k string
		t time.Time
	}
	all := make([]kt, 0, len(m))
	for k, t := range m {
		all = append(all, kt{k, t})
	}
	sort.Slice(all, func(i, j int) bool { return all[i].t.Before(all[j].t) })
	for _, x := range all[:len(all)-limitTable] {
		delete(m, x.k)
	}
}

// pruneHits: as pruneTimes, for tables of times per key (the newest counts).
func pruneHits(m map[string][]time.Time, now time.Time, window time.Duration) {
	if len(m) <= limitTable {
		return
	}
	last := map[string]time.Time{}
	for k, ts := range m {
		if len(ts) == 0 || now.Sub(ts[len(ts)-1]) >= window {
			delete(m, k)
			continue
		}
		last[k] = ts[len(ts)-1]
	}
	if len(m) > limitTable {
		pruneTimes(last, now, window)
		for k := range m {
			if _, ok := last[k]; !ok {
				delete(m, k)
			}
		}
	}
}

// rateLimiter: at most n events per window per key (a member card or an
// address).
type rateLimiter struct {
	mu     sync.Mutex
	n      int
	window time.Duration
	hits   map[string][]time.Time
	now    func() time.Time
}

func newRateLimiter(n int, window time.Duration) *rateLimiter {
	return &rateLimiter{n: n, window: window, hits: map[string][]time.Time{}, now: time.Now}
}

func (l *rateLimiter) allow(key string) bool {
	if l == nil {
		return true
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	var kept []time.Time
	for _, t := range l.hits[key] {
		if now.Sub(t) < l.window {
			kept = append(kept, t)
		}
	}
	if len(kept) >= l.n {
		l.hits[key] = kept
		return false
	}
	l.hits[key] = append(kept, now)
	pruneHits(l.hits, now, l.window)
	return true
}

// whoKey: the key a player's request counts under: their member card, or
// their address without a card.
func whoKey(card, ip string) string {
	if card != "" {
		return "#" + card
	}
	return "@" + addrKey(ip)
}
