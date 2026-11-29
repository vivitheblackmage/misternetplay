package main

import (
	"sync"
	"time"
)

// A player's town directory waits a while (ROADMAP 6K; SPEC.md 16). A new
// directory makes the BS-X BIOS reload the town: St.GIGA's "The program is
// about to begin", then the player back in front of Home, out of whatever
// building they were in (tried in Mesen 2026-11-24; to the players it looked
// like the server starting anew). Much of the town is text that changes on
// its own: the radio's song, who is in town, the scores, the board, the
// boss, the news. So a player's directory and files change at most every
// bsx_hold= minutes (15; 0: at once, as before), and at once when what they
// need now changes: the rooms (the matchmaker), the server's games, the day
// (a file shows only on its day), the town itself (town.json), or something
// changed on the admin page. The town status (the people, the music) is never
// held: a new one alone the BIOS takes without reloading (bsxIDs). Per player,
// as the Member Office is theirs; held in memory only (a restart lets all out).

const (
	townHoldMax  = 256       // players held at once (the least lately asked for go first)
	townHoldIdle = time.Hour // a player not asking for this long is forgotten
)

type townHold struct {
	mu    sync.Mutex
	every time.Duration
	now   func() time.Time
	gen   int // the admin page's changes: each lets every player's next directory out
	held  map[string]*heldTown
	swept time.Time
}

// heldTown: the directory a player has, and what it was made of.
type heldTown struct {
	folders []bsxFolder
	welcome string
	extra   []bsxFile
	dir     string // its digest (bsxIDs)
	urgent  string // townUrgent's when it went out
	gen     int
	since   time.Time // when it went out
	used    time.Time // last asked for
}

func newTownHold(every time.Duration) *townHold {
	if every <= 0 {
		return nil
	}
	return &townHold{every: every, now: time.Now, held: map[string]*heldTown{}}
}

// changed: the admin page changed something: every player's next directory
// goes out as it is.
func (h *townHold) changed() {
	if h == nil {
		return
	}
	h.mu.Lock()
	h.gen++
	h.mu.Unlock()
}

// pick: the town a player (key) gets instead of t, the one just made (dir:
// its digest; urgent: townUrgent's): nil for t itself, or the one held.
func (h *townHold) pick(key string, t bsxTown, dir, urgent string) *heldTown {
	if h == nil {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	now := h.now()
	if now.Sub(h.swept) > townHoldIdle/4 {
		h.swept = now
		for k, p := range h.held {
			if now.Sub(p.used) > townHoldIdle {
				delete(h.held, k)
			}
		}
	}
	p := h.held[key]
	if p != nil && p.dir == dir { // the same directory: nothing held (and it stands for now's)
		p.urgent, p.gen, p.used = urgent, h.gen, now
		return nil
	}
	if p == nil || p.urgent != urgent || p.gen != h.gen || now.Sub(p.since) >= h.every ||
		p.since.Format("2006-01-02") != now.Format("2006-01-02") { // (a file shows only on its day)
		if p == nil && len(h.held) >= townHoldMax {
			oldest := ""
			for k, o := range h.held {
				if oldest == "" || o.used.Before(h.held[oldest].used) {
					oldest = k
				}
			}
			delete(h.held, oldest)
		}
		h.held[key] = &heldTown{folders: t.Folders, welcome: t.Welcome, extra: t.Extra, dir: dir,
			urgent: urgent, gen: h.gen, since: now, used: now}
		return nil
	}
	p.used = now
	return p
}
