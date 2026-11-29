package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// The history (SPEC.md 7, History; ROADMAP 6M P1): who played what with whom, and
// the scores, kept in a log the server only appends to: <data_dir>/log/
// YYYY-MM.jsonl, one event a line, the months history_months= keeps. At start
// the log is read back into the players' numbers (matches, time, games,
// rivals); beside it only players.json, the players by name (first and last
// seen), which the member cards (P2) will extend.
//
// The matches come from the relay without anything new from the clients: a
// room's host is player 1 and its join player 2 (as in the cores), the match
// starts when the server pairs them and ends with a BYE, 15 s of silence or
// another join; the packets the server relayed tell whether it went direct.
// A MiSTer, a Mesen or anything else that speaks the lobby counts the same.
//
// Safety: the relay only queues an event (no disk work under its lock); a
// match under histMinSec is not one (a failed connection); a host address
// starts at most histPerHour matches an hour; at most histPerDay events a day
// and histMonthMax bytes a month are written, the rest dropped with one line
// in the server's log. Names are the lobby's (16 characters, cleanName).

const (
	histMinSec   = 5        // shorter: not a match
	histPerHour  = 60       // matches a host address starts in an hour
	histPerDay   = 5000     // events written in a day
	histMonthMax = 64 << 20 // bytes in a month's file
	histRecent   = 100      // matches kept in memory for the pages
	histQueue    = 1024     // events waiting for the writer
	histSaveGap  = time.Minute
)

// histEvent: one line of the log.
type histEvent struct {
	T     time.Time `json:"t"`
	Ev    string    `json:"ev"` // match, score
	Core  string    `json:"core,omitempty"`
	MD5   string    `json:"md5,omitempty"`
	Game  string    `json:"game,omitempty"`
	P     []string  `json:"p,omitempty"` // the players; a match's [0] is player 1 (the host), [1] player 2
	M     []string  `json:"m,omitempty"` // their member numbers ("" a guest), as P: the numbers follow the card
	Start time.Time `json:"start,omitempty"`
	Sec   int       `json:"sec,omitempty"`   // a match's length
	Relay int       `json:"relay,omitempty"` // packets the server relayed in it
	End   string    `json:"end,omitempty"`   // bye, gone (silent 15 s), new (another join), closed (the host left)
	Score int64     `json:"score,omitempty"`
	from  string    // a match: the host's address (the hourly limit); not written
}

// histPlayer: a player in players.json: a member by their number ("#NP-..."),
// a guest by name (lower case). A member's Name is the latest they went by.
type histPlayer struct {
	Name   string    `json:"name"`
	Member string    `json:"member,omitempty"`
	First  time.Time `json:"first"`
	Last   time.Time `json:"last"`
}

// histStats: a player's numbers from the log (not saved: read back at start).
type histStats struct {
	Matches int
	Sec     int
	Games   map[string]int // game -> matches
	Rivals  map[string]int // the other player's name -> matches
	Scores  int
	LastAt  time.Time // their last match's end
}

type history struct {
	dir    string
	months int
	now    func() time.Time
	owns   func(name string) string   // the card of the member with a name (members.owns), or nil
	cardOf func(number string) string // the card with a member number (a day of history kept numbers)

	q       chan histItem
	mu      sync.Mutex // guards what follows
	pl      map[string]*histPlayer
	st      map[string]*histStats
	rec     []histEvent        // the newest matches, newest last
	total   int                // matches in the months kept
	days    map[string]*[2]int // a UTC day's matches and seconds (the last 8 days)
	dirt    bool               // players.json to save
	dropped int64              // events the full queue dropped (atomic)
	day     string             // the day the counts below are for
	nDay    int
	warn    map[string]bool        // a limit's line already in the server's log (today)
	hour    map[string][]time.Time // a host address's matches in the last hour
	f       *os.File               // the month's file, open for appending
	fMon    string
	fLen    int64
	sync    bool // written since the last flush
}

type histItem struct {
	ev   histEvent
	seen string        // a player around (no event of its own)
	card string        // and their member number
	done chan struct{} // flush: closed when the queue before it is done
}

func newHistory(dir string, months int) *history {
	h := &history{dir: dir, months: months, now: time.Now, q: make(chan histItem, histQueue),
		pl: map[string]*histPlayer{}, st: map[string]*histStats{}, warn: map[string]bool{}, hour: map[string][]time.Time{},
		days: map[string]*[2]int{}}
	readDoc(filepath.Join(dir, "players.json"), func(b []byte) error {
		pl := map[string]*histPlayer{}
		if err := json.Unmarshal(b, &pl); err != nil {
			return err
		}
		h.pl = pl
		return nil
	})
	if h.pl == nil {
		h.pl = map[string]*histPlayer{}
	}
	for k := range h.pl { // (an older server kept "Bo~" as a player of its own)
		if claimed(k) {
			delete(h.pl, k)
			h.dirt = true
		}
	}
	h.prune()
	h.load()
	return h
}

func (h *history) logDir() string { return filepath.Join(h.dir, "log") }

// month: a time's file name part, in UTC (the same file whatever the zone).
func histMonth(t time.Time) string { return t.UTC().Format("2006-01") }

// oldest: the first month kept.
func (h *history) oldest() string {
	return histMonth(h.now().UTC().AddDate(0, -(h.months - 1), 0))
}

// prune deletes the months older than history_months.
func (h *history) prune() {
	files, _ := filepath.Glob(filepath.Join(h.logDir(), "*.jsonl"))
	keep := h.oldest()
	for _, f := range files {
		if m := strings.TrimSuffix(filepath.Base(f), ".jsonl"); len(m) == 7 && m < keep {
			os.Remove(f)
			log.Printf("history: %s is older than %d months, deleted", filepath.Base(f), h.months)
		}
	}
}

// load reads the months kept back into the numbers (a broken line, as a
// power cut can leave at the end of a file, is skipped).
func (h *history) load() {
	files, _ := filepath.Glob(filepath.Join(h.logDir(), "*.jsonl"))
	sort.Strings(files)
	n := 0
	for _, f := range files {
		fh, err := os.Open(f)
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(fh)
		sc.Buffer(make([]byte, 64<<10), 64<<10)
		for sc.Scan() {
			var e histEvent
			if json.Unmarshal(sc.Bytes(), &e) == nil && e.Ev != "" {
				h.apply(e)
				n++
			}
		}
		fh.Close()
	}
	if n > 0 {
		log.Printf("history: %d events, %d players", n, len(h.pl))
	}
}

func histKey(name string) string { return strings.ToLower(strings.TrimSpace(name)) }

// claimed: a name with "~": someone without the card of the member who has
// it (members.go claim). Not a player of its own: kept out of the players
// and their numbers (the match itself keeps the name as it was).
func claimed(name string) bool { return strings.HasSuffix(strings.TrimSpace(name), "~") }

// pkey: the player a name and member number are (locked): a member by their
// number, whatever name they went by; a name with no number by the member
// who has it now (the matches from before member cards), else by the name;
// "" for a name with "~".
func (h *history) pkey(name, card string) (key, member string) {
	if claimed(name) {
		return "", ""
	}
	if strings.HasPrefix(card, "NP-") { // (2026-11-23 kept member numbers: their cards now)
		if h.cardOf != nil {
			card = h.cardOf(card)
		} else {
			card = ""
		}
	}
	if card == "" && h.owns != nil {
		card = h.owns(name)
	}
	if card != "" {
		return "#" + card, card
	}
	return histKey(name), ""
}

// cardOf: the member number of a player in an event ("" none).
func cardOf(e histEvent, i int) string {
	if i < len(e.M) {
		return e.M[i]
	}
	return ""
}

// attach: the members (their names and cards), the numbers read again.
// At the start, before run (nothing queued yet).
func (h *history) attach(owns func(name string) string, cardOf func(number string) string) {
	if h == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.owns, h.cardOf = owns, cardOf
	for k, p := range h.pl { // (2026-11-23: rows by member number, "#NP-...")
		if strings.HasPrefix(k, "#NP-") && cardOf != nil {
			delete(h.pl, k)
			if c := cardOf(k[1:]); c != "" {
				p.Member = c
				h.pl["#"+c] = p
			}
		}
	}
	h.st, h.rec, h.total, h.days = map[string]*histStats{}, nil, 0, map[string]*[2]int{}
	pl := h.pl
	h.pl = map[string]*histPlayer{}
	h.load()
	for key, p := range pl { // first seen and last seen as they were
		if q := h.pl[key]; q != nil {
			if p.First.Before(q.First) {
				q.First = p.First
			}
			if p.Last.After(q.Last) {
				q.Last = p.Last
			}
		} else if _, member := h.pkey(p.Name, p.Member); member != "" && !strings.HasPrefix(key, "#") {
			// a guest's name a member has now: theirs (their row, made if it is not there)
			if q := h.pl["#"+member]; q != nil {
				if p.First.Before(q.First) {
					q.First = p.First
				}
				if p.Last.After(q.Last) {
					q.Last = p.Last
				}
			} else {
				h.pl["#"+member] = &histPlayer{Name: p.Name, Member: member, First: p.First, Last: p.Last}
			}
		} else {
			h.pl[key] = p
		}
	}
	h.dirt = true
}

// stats: a player's numbers, made when needed (locked).
func (h *history) stats(name, card string) *histStats {
	k, _ := h.pkey(name, card)
	if k == "" {
		return &histStats{Games: map[string]int{}, Rivals: map[string]int{}} // (counted nowhere)
	}
	s := h.st[k]
	if s == nil {
		s = &histStats{Games: map[string]int{}, Rivals: map[string]int{}}
		h.st[k] = s
	}
	return s
}

// player: a player in players.json, added when new (locked).
func (h *history) player(name, card string, t time.Time) *histPlayer {
	k, member := h.pkey(name, card)
	if k == "" {
		return &histPlayer{Name: name, First: t, Last: t} // (kept nowhere)
	}
	p := h.pl[k]
	if p == nil {
		p = &histPlayer{Name: name, Member: member, First: t, Last: t}
		h.pl[k] = p
		h.dirt = true
	} else if member != "" && !t.Before(p.Last) && p.Name != name && card != "" {
		p.Name = name // a member's latest name (with their card: a name of theirs)
		h.dirt = true
	}
	return p
}

// apply: an event into the numbers (locked, or at start).
func (h *history) apply(e histEvent) {
	switch e.Ev {
	case "match":
		for i, n := range e.P {
			if n == "" {
				continue
			}
			s := h.stats(n, cardOf(e, i))
			s.Matches++
			s.Sec += e.Sec
			s.Games[e.Game]++
			if e.T.After(s.LastAt) {
				s.LastAt = e.T
			}
			if len(e.P) == 2 && e.P[1-i] != "" {
				s.Rivals[e.P[1-i]]++
			}
			p := h.player(n, cardOf(e, i), e.Start)
			if e.T.After(p.Last) {
				p.Last = e.T
			}
		}
		h.rec = append(h.rec, e)
		if len(h.rec) > histRecent {
			h.rec = h.rec[len(h.rec)-histRecent:]
		}
		h.total++
		day := e.T.UTC().Format("2006-01-02")
		d := h.days[day]
		if d == nil {
			d = &[2]int{}
			h.days[day] = d
			cut := e.T.UTC().AddDate(0, 0, -8).Format("2006-01-02")
			for k := range h.days {
				if k < cut {
					delete(h.days, k)
				}
			}
		}
		d[0]++
		d[1] += e.Sec
	case "score":
		if len(e.P) == 1 && e.P[0] != "" {
			h.stats(e.P[0], cardOf(e, 0)).Scores++
			p := h.player(e.P[0], cardOf(e, 0), e.T)
			if e.T.After(p.Last) {
				p.Last = e.T
			}
		}
	}
}

// add queues an event; never blocks (a full queue drops it, and says so once
// a day).
func (h *history) add(e histEvent) {
	if h == nil {
		return
	}
	select {
	case h.q <- histItem{ev: e}:
	default:
		// (never the history's lock here: the relay calls this under its own,
		// and the history's is held over the disk; run says it)
		atomic.AddInt64(&h.dropped, 1)
	}
}

// flush waits until everything queued before it is written (the tests).
func (h *history) flush() {
	done := make(chan struct{})
	h.q <- histItem{done: done}
	<-done
}

// seen: a player around (in a room, in the town): queued like an event, so
// the relay never waits for the history's lock (a flush to a slow card).
func (h *history) seen(name, card string) {
	if h == nil || name == "" {
		return
	}
	select {
	case h.q <- histItem{seen: name, card: card}:
	default:
	}
}

// seenNow: their last time (locked).
func (h *history) seenNow(name, card string) {
	t := h.now()
	// a visit makes no guest of its own (anyone with the key could add names
	// without end): a guest's row comes with a match or a score; a member's
	// (the cards have their limits) with a visit too
	if k, member := h.pkey(name, card); k == "" || (member == "" && h.pl[k] == nil) {
		return
	}
	p := h.player(name, card, t)
	if t.Sub(p.Last) >= time.Minute {
		p.Last = t
		h.dirt = true
	}
}

// limit: one line in the server's log for a limit reached today (locked).
func (h *history) limit(what, text string) {
	if !h.warn[what] {
		h.warn[what] = true
		log.Printf("history: %s", text)
	}
}

// run writes the queue to the log, flushes it to the disk once a second,
// saves players.json now and then and drops old months each day.
func (h *history) run() {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	lastSave, lastPrune := h.now(), h.now()
	for {
		select {
		case it := <-h.q:
			if it.done != nil {
				h.mu.Lock()
				h.flushFile()
				h.savePlayers()
				h.mu.Unlock()
				close(it.done)
				continue
			}
			if it.seen != "" {
				h.mu.Lock()
				h.seenNow(it.seen, it.card)
				h.mu.Unlock()
				continue
			}
			h.write(it.ev)
		case <-tick.C:
			now := h.now()
			h.mu.Lock()
			if n := atomic.SwapInt64(&h.dropped, 0); n > 0 {
				h.limit("queue", fmt.Sprintf("the queue is full, %d events dropped (more today are not said)", n))
			}
			h.flushFile()
			if h.dirt && now.Sub(lastSave) >= histSaveGap {
				h.savePlayers()
				lastSave = now
			}
			h.mu.Unlock()
			if now.Sub(lastPrune) >= 24*time.Hour {
				h.prune()
				lastPrune = now
			}
		}
	}
}

// write: one event checked against the limits, into the numbers and the log.
func (h *history) write(e histEvent) {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := h.now()
	if day := now.UTC().Format("2006-01-02"); day != h.day {
		h.day, h.nDay, h.warn = day, 0, map[string]bool{}
	}
	if e.Ev == "match" {
		if e.Sec < histMinSec {
			return
		}
		if e.from != "" {
			var kept []time.Time
			for _, t := range h.hour[e.from] {
				if now.Sub(t) < time.Hour {
					kept = append(kept, t)
				}
			}
			if len(kept) >= histPerHour {
				h.hour[e.from] = kept
				h.limit("hour "+e.from, fmt.Sprintf("%s started %d matches in an hour, the rest are not kept", e.from, histPerHour))
				return
			}
			h.hour[e.from] = append(kept, now)
			pruneHits(h.hour, now, time.Hour) // (a full table: the old ones go)
		}
	}
	if h.nDay >= histPerDay {
		h.limit("day", fmt.Sprintf("%d events today, the rest are not kept", histPerDay))
		return
	}
	line, err := json.Marshal(e)
	if err != nil || len(line) > 2048 {
		return
	}
	line = append(line, '\n')
	if err := h.open(histMonth(e.T)); err != nil {
		h.limit("open", fmt.Sprintf("cannot write the log: %v", err))
		return
	}
	if h.fLen+int64(len(line)) > histMonthMax {
		h.limit("month", fmt.Sprintf("this month's log reached %d MB, the rest are not kept", histMonthMax>>20))
		return
	}
	if _, err := h.f.Write(line); err != nil {
		h.limit("write", fmt.Sprintf("cannot write the log: %v", err))
		return
	}
	h.fLen += int64(len(line))
	h.nDay++
	h.sync = true
	h.apply(e)
}

// open: the month's file, open for appending (locked).
func (h *history) open(mon string) error {
	if h.f != nil && h.fMon == mon {
		return nil
	}
	if h.f != nil {
		h.flushFile()
		h.f.Close()
		h.f = nil
	}
	if err := os.MkdirAll(h.logDir(), dirPerm); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(h.logDir(), mon+".jsonl"), os.O_WRONLY|os.O_APPEND|os.O_CREATE, filePerm)
	if err != nil {
		return err
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return err
	}
	h.f, h.fMon, h.fLen = f, mon, st.Size()
	return nil
}

// flushFile: what was written, to the disk (locked).
func (h *history) flushFile() {
	if h.f != nil && h.sync {
		if syncWrites {
			h.f.Sync()
		}
		h.sync = false
	}
}

// savePlayers writes players.json (locked).
func (h *history) savePlayers() {
	if !h.dirt {
		return
	}
	raw, _ := json.MarshalIndent(h.pl, "", "  ")
	if err := writeDoc(filepath.Join(h.dir, "players.json"), append(raw, '\n')); err != nil {
		h.limit("players", fmt.Sprintf("cannot save players.json: %v", err))
		return
	}
	h.dirt = false
}

// forget takes a player out: out of players.json, their scores out of the
// log, their name out of their matches (the other player keeps the match).
// The months' files are written anew; the numbers are read back from them.
// forget: a player out of the history: their scores go, their name leaves
// the matches. key is a row's key: "#NP-..." a member (their matches under
// any name, and a name's older ones that are theirs), else a guest's name.
func (h *history) forget(key string) error {
	key = strings.TrimSpace(key)
	member := ""
	if strings.HasPrefix(key, "#") {
		member = key[1:]
	} else {
		key = histKey(key)
	}
	if key == "" || key == "#" {
		return fmt.Errorf("no name")
	}
	h.flush()
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.f != nil {
		h.flushFile()
		h.f.Close()
		h.f = nil
	}
	theirs := func(e histEvent, i int) bool {
		k, _ := h.pkey(e.P[i], cardOf(e, i))
		if member != "" {
			return k == "#"+member
		}
		return k == key
	}
	files, _ := filepath.Glob(filepath.Join(h.logDir(), "*.jsonl"))
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		var out []byte
		changed := false
		for _, line := range strings.Split(string(raw), "\n") {
			if line == "" {
				continue
			}
			var e histEvent
			if json.Unmarshal([]byte(line), &e) != nil {
				changed = true // a broken line goes too
				continue
			}
			mine := false
			for i := range e.P {
				if e.P[i] != "" && theirs(e, i) {
					e.P[i], mine = "", true
					if i < len(e.M) {
						e.M[i] = ""
					}
				}
			}
			if mine {
				changed = true
				if e.Ev != "match" {
					continue
				}
				b, _ := json.Marshal(e)
				line = string(b)
			}
			out = append(out, line...)
			out = append(out, '\n')
		}
		if changed {
			if err := writeAtomic(f, out, filePerm); err != nil {
				return err
			}
		}
	}
	delete(h.pl, key)
	h.dirt = true
	h.st, h.rec, h.total, h.days = map[string]*histStats{}, nil, 0, map[string]*[2]int{}
	pl := h.pl
	h.pl = map[string]*histPlayer{}
	h.load()
	for k, p := range pl { // first seen and last seen as they were
		if q := h.pl[k]; q != nil {
			*q = *p
		} else {
			h.pl[k] = p
		}
	}
	h.savePlayers()
	return nil
}

// card: a member's numbers for the Member Office (by card).
func (h *history) card(card string) (histPlayerRow, bool) {
	if h == nil || card == "" {
		return histPlayerRow{}, false
	}
	for _, r := range h.players() {
		if r.Member == card {
			return r, true
		}
	}
	return histPlayerRow{}, false
}

// ---------------------------------------------------------------- views

// histPlayerRow: a player for the admin page.
type histPlayerRow struct {
	Key           string // players.json's key ("#<card>" a member, else the name)
	Member        string // their card, the whole public key ("" a guest)
	Number        string // its member number, for people to read
	Name          string
	First, Last   time.Time
	Matches       int
	Minutes       int
	Game, Rival   string // the most played, the most played with
	GameN, RivalN int
	Scores        int
}

// histMatchRow: a match for the pages.
type histMatchRow struct {
	When       time.Time
	P1, P2     string
	Core, Game string
	Minutes    int
	Direct     bool // not through the server (most of it)
	End        string
}

// histSummary: the server's numbers.
type histSummary struct {
	Players                          int
	MatchesToday, MatchesWeek, Total int
	HoursWeek                        int
	Months                           int
}

// most: the key with the highest count (the first by name on a tie).
func most(m map[string]int) (string, int) {
	best, n := "", 0
	for k, v := range m {
		if v > n || v == n && k < best {
			best, n = k, v
		}
	}
	return best, n
}

// players: everyone in players.json with their numbers, the latest seen first.
func (h *history) players() []histPlayerRow {
	if h == nil {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []histPlayerRow
	for k, p := range h.pl {
		r := histPlayerRow{Key: k, Member: p.Member, Name: p.Name, First: p.First, Last: p.Last}
		if p.Member != "" {
			r.Number = memberNumber(p.Member)
		}
		if s := h.st[k]; s != nil {
			r.Matches, r.Minutes, r.Scores = s.Matches, (s.Sec+30)/60, s.Scores
			r.Game, r.GameN = most(s.Games)
			r.Game = histGame(r.Game)
			r.Rival, r.RivalN = most(s.Rivals)
		}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].Last.Equal(out[j].Last) {
			return out[i].Last.After(out[j].Last)
		}
		return histKey(out[i].Name) < histKey(out[j].Name)
	})
	return out
}

// matches: the newest matches (at most n), newest first.
func (h *history) matches(n int) []histMatchRow {
	if h == nil {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	rec := append([]histEvent(nil), h.rec...)
	sort.SliceStable(rec, func(i, j int) bool { return rec[i].T.Before(rec[j].T) })
	var out []histMatchRow
	for i := len(rec) - 1; i >= 0 && len(out) < n; i-- {
		e := rec[i]
		r := histMatchRow{When: e.T, Core: e.Core, Game: histGame(e.Game), Minutes: (e.Sec + 30) / 60,
			Direct: e.Relay < histRelayed(e.Sec), End: e.End}
		if len(e.P) > 0 {
			r.P1 = e.P[0]
		}
		if len(e.P) > 1 {
			r.P2 = e.P[1]
		}
		out = append(out, r)
	}
	return out
}

// recentOf: a member's newest matches (at most n), newest first, from their
// side: P1 is them, P2 the other player.
func (h *history) recentOf(card string, n int) []histMatchRow {
	if h == nil || card == "" {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []histMatchRow
	for i := len(h.rec) - 1; i >= 0 && len(out) < n; i-- {
		e := h.rec[i]
		for j := range e.P {
			if k, _ := h.pkey(e.P[j], cardOf(e, j)); e.P[j] != "" && k == "#"+card {
				r := histMatchRow{When: e.T, P1: e.P[j], Core: e.Core, Game: histGame(e.Game), Minutes: (e.Sec + 30) / 60, End: e.End}
				if len(e.P) == 2 {
					r.P2 = e.P[1-j]
				}
				out = append(out, r)
				break
			}
		}
	}
	return out
}

// matchesText: {matches}, the latest three matches of the last 24 hours
// ("Alex and Bo: Contra, 34 min."); the names only when the server's page is
// public, as with {rooms}.
func (h *history) matchesText(public bool) string {
	if h == nil {
		return ""
	}
	now := h.now()
	var parts []string
	for _, m := range h.matches(histRecent) {
		if now.Sub(m.When) > 24*time.Hour || len(parts) == 3 {
			break
		}
		s := fmt.Sprintf("%s, %d min.", m.Game, max(1, m.Minutes))
		if public && m.P1 != "" && m.P2 != "" {
			s = m.P1 + " and " + m.P2 + ": " + s
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, " ")
}

// histGame: a game's name as people say it: without the file's extension
// (plain text: the pages escape it themselves).
func histGame(name string) string {
	ext := filepath.Ext(name)
	if ext == "" || len(ext) > 5 || strings.ContainsAny(ext, " )]") {
		return name
	}
	return strings.TrimSuffix(name, ext)
}

// histRelayed: the packets that make a match "through the server": half of
// what 30 packets a second for its length would be (the first seconds always
// go through the server, while the two try to reach each other).
func histRelayed(sec int) int { return max(600, sec*15) }

// summary: the server's numbers now.
func (h *history) summary() histSummary {
	if h == nil {
		return histSummary{}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	now := h.now().UTC()
	s := histSummary{Players: len(h.pl), Months: h.months, Total: h.total}
	sec := 0
	for i := 0; i < 7; i++ {
		if d := h.days[now.AddDate(0, 0, -i).Format("2006-01-02")]; d != nil {
			if i == 0 {
				s.MatchesToday = d[0]
			}
			s.MatchesWeek += d[0]
			sec += d[1]
		}
	}
	s.HoursWeek = (sec + 1800) / 3600
	return s
}
