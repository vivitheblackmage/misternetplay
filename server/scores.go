package main

// High scores (ROADMAP 6F, SPEC 16.6): MiSTers with a game the server has a
// description for watch the game's score in RAM (the core's score watch) and
// post it here; the server keeps each player's best per game and shows the
// lists in the BS-X town ({scores}, {record}).
//
//   GET  /scoredef?key=&md5=      the description of the game with that md5 (text), or 404
//   POST /score?key=              md5, name, score (form): the player's score for that game
//
// Descriptions: built in (scoredefs below) and files *.ini in <bsx_dir>/scores/,
// one game each, the same format:
//
//   game=Kung Fu
//   core=NES
//   md5=<md5 of the game file>       (several md5= lines for several versions)
//   addr=0x0531,0x0532                RAM addresses, most significant first (le: least significant first)
//   format=digits                     digits (one 0-9 per byte), bcd, le, be
//   multiply=10                       the score shown is the value times this
//   max=9999990                       anything above is refused
//   maxrate=200                       (optional) points a second at most: a score
//                                     more than this above the player's last one
//                                     of the game, for the time between, is refused

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type scoreDef struct {
	Game     string
	Core     string
	MD5      []string
	Addr     []uint32
	Format   string
	Multiply int64
	Max      int64
	MaxRate  int64  // points a second at most (0: no limit)
	text     string // as sent to the MiSTer
}

// Built in: our own descriptions (found with the cores' simulations, sim/core
// and snes_sim; not RetroAchievements data).
var builtinScoreDefs = []string{
	// Kung Fu (NES): the game adds points digit by digit (its routine at $CBA5:
	// $0530-$0536 += $0520-$0526, one decimal digit per byte, most significant
	// first; the screen shows $0531-$0536); $0537 is $0F in the attract mode
	// (the routine at $84BF mutes the APU with it) and 0 in a game.
	"game=Kung Fu\ncore=NES\nmd5=e53da2a78a9eccf4b6262fe9a9aa9029\n" +
		"addr=0x0530,0x0531,0x0532,0x0533,0x0534,0x0535,0x0536\nformat=digits\nmultiply=1\nmax=9999999\n" +
		"active=0x0537==0x00\n",
	// Super Mario World (SNES): Mario's score / 10 in $7E0F34-$0F36, low byte
	// first (writing 12345 there in snes_sim made the status bar show 123450);
	// $7E0100 is the game mode, $14 in a level (not on the title's demo).
	"game=Super Mario World\ncore=SNES\nmd5=cdd3c8c37322978ca8669b34bc89c804\n" +
		"addr=0x0F34,0x0F35,0x0F36\nformat=le\nmultiply=10\nmax=9999990\n" +
		"active=0x0100==0x14\n",
}

func parseScoreDef(text string) (scoreDef, error) {
	d := scoreDef{Multiply: 1, text: text}
	sc := bufio.NewScanner(strings.NewReader(text))
	for sc.Scan() {
		line := sc.Text()
		if i := strings.IndexAny(line, ";#"); i >= 0 {
			line = line[:i]
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k, v = strings.TrimSpace(strings.ToLower(k)), strings.TrimSpace(v)
		switch k {
		case "game":
			d.Game = v
		case "core":
			d.Core = strings.ToUpper(v)
		case "md5":
			d.MD5 = append(d.MD5, strings.ToLower(v))
		case "addr":
			for _, a := range strings.Split(v, ",") {
				n, err := strconv.ParseUint(strings.TrimSpace(a), 0, 32)
				if err != nil {
					return d, fmt.Errorf("addr %q", a)
				}
				d.Addr = append(d.Addr, uint32(n))
			}
		case "format":
			d.Format = strings.ToLower(v)
		case "multiply":
			d.Multiply, _ = strconv.ParseInt(v, 10, 64)
		case "max":
			d.Max, _ = strconv.ParseInt(v, 10, 64)
		case "maxrate":
			d.MaxRate, _ = strconv.ParseInt(v, 10, 64)
		}
	}
	switch {
	case d.Game == "" || len(d.MD5) == 0:
		return d, errors.New("needs game= and md5=")
	case d.Core != "NES" && d.Core != "SNES":
		return d, errors.New("core= NES or SNES")
	case len(d.Addr) == 0 || len(d.Addr) > 8:
		return d, errors.New("addr= 1 to 8 addresses")
	case d.Format != "digits" && d.Format != "bcd" && d.Format != "le" && d.Format != "be":
		return d, errors.New("format= digits, bcd, le or be")
	case d.Multiply < 1 || d.Max < 1:
		return d, errors.New("multiply= and max= must be at least 1")
	}
	return d, nil
}

// scoreDefs: the built in ones, then the folder's (a file wins for its md5s).
func scoreDefs(dir string) map[string]scoreDef {
	out := map[string]scoreDef{}
	add := func(text, where string) {
		d, err := parseScoreDef(text)
		if err != nil {
			log.Printf("score description %s: %v", where, err)
			return
		}
		for _, m := range d.MD5 {
			out[m] = d
		}
	}
	for i, t := range builtinScoreDefs {
		add(t, fmt.Sprintf("built in %d", i+1))
	}
	files, _ := filepath.Glob(filepath.Join(dir, "scores", "*.ini"))
	sort.Strings(files)
	for _, f := range files {
		if b, err := os.ReadFile(f); err == nil && len(b) < 8192 {
			add(string(b), filepath.Base(f))
		}
	}
	return out
}

type scoreEntry struct {
	Name  string    `json:"name"`
	Score int64     `json:"score"`
	When  time.Time `json:"when"`
	Card  string    `json:"card,omitempty"` // a member's card (public key): the place follows it, whatever the name
}

// mine: an entry is the player's: a member's by their card (or, from before
// cards, by the name they have now), a guest's by name and no card.
func (e scoreEntry) mine(name, card string) bool {
	if card != "" {
		return e.Card == card || (e.Card == "" && strings.EqualFold(e.Name, name))
	}
	return e.Card == "" && strings.EqualFold(e.Name, name)
}

type scoreRecord struct {
	Game  string    `json:"game"`
	Name  string    `json:"name"`
	Score int64     `json:"score"`
	When  time.Time `json:"when"`
}

type scoreBoard struct {
	Games  map[string][]scoreEntry `json:"games"` // game -> best per player, best first, at most 10
	Record *scoreRecord            `json:"record,omitempty"`
	Week   *scoreWeek              `json:"week,omitempty"`  // the game of the week (scores_week.go)
	Weeks  []weekResult            `json:"weeks,omitempty"` // the weeks that ended, newest first
}

const scoresKept = 10

type scores struct {
	dir      string
	ticker   *ticker           // the town's news line: new records, the week won; nil: none
	onRecord func(name string) // a new record (the boss takes a hit); nil: none
	hist     *history          // the history (SPEC.md 7, History): every score posted; nil: none
	members  *members          // member cards: whose score it is; nil: the name as it comes
	mu       sync.Mutex
	last     map[string]time.Time // card or address -> last post (1 per second)
	perHour  *rateLimiter         // card or address: scoresPerHour (limits.go)
	prev     map[string]lastScore // card or address and game -> their last score (maxrate)
	now      func() time.Time
}

// lastScore: a player's last accepted score of a game, for maxrate=.
type lastScore struct {
	score int64
	at    time.Time
}

func newScores(dir string) *scores {
	return &scores{dir: dir, last: map[string]time.Time{}, perHour: newRateLimiter(scoresPerHour, time.Hour),
		prev: map[string]lastScore{}, now: time.Now}
}

func (s *scores) path() string { return filepath.Join(s.dir, "scores.json") }

func (s *scores) load() scoreBoard {
	b := scoreBoard{Games: map[string][]scoreEntry{}}
	readDoc(s.path(), func(data []byte) error {
		var n scoreBoard
		if err := json.Unmarshal(data, &n); err != nil {
			return err
		}
		b = n
		return nil
	})
	if b.Games == nil {
		b.Games = map[string][]scoreEntry{}
	}
	return b
}

// keepBest: list with the player's score if it is their best (best first, at
// most scoresKept); changed: it was.
func keepBest(list []scoreEntry, name, card string, score int64, now time.Time) ([]scoreEntry, bool) {
	// the player's place (a member can have two, one by card and one under
	// their name from before cards: the better counts, a new best takes both)
	var kept []scoreEntry
	had, top := false, int64(0)
	for _, e := range list {
		if e.mine(name, card) {
			if !had || e.Score > top {
				top = e.Score
			}
			had = true
			continue
		}
		kept = append(kept, e)
	}
	if had && score <= top {
		return list, false
	}
	list = append(kept, scoreEntry{name, score, now, card})
	sort.SliceStable(list, func(i, j int) bool { return list[i].Score > list[j].Score })
	if len(list) > scoresKept {
		list = list[:scoresKept]
	}
	for _, e := range list {
		if e.mine(name, card) && e.Score == score {
			return list, true
		}
	}
	return list, false // not in the top 10
}

func (s *scores) save(b scoreBoard) error {
	data, _ := json.MarshalIndent(b, "", "  ")
	return writeDoc(s.path(), append(data, '\n'))
}

// add keeps the player's best; a new first place is the record. A score for
// the game of the week while it runs counts in the week too.
func (s *scores) add(game, name, card string, score int64) (best bool, record bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.load()
	now := s.now()
	closed := s.closeWeek(&b, now)
	// a member's places show the name they go by now (the place is the card's)
	renamed := false
	if card != "" {
		rename := func(list []scoreEntry) {
			for i := range list {
				if list[i].Card == card && list[i].Name != name {
					list[i].Name, renamed = name, true
				}
			}
		}
		for _, list := range b.Games {
			rename(list)
		}
		if b.Week != nil {
			rename(b.Week.Top)
		}
	}
	week := false
	if w := b.Week; w != nil && w.Game == game && !now.Before(w.Start) && now.Before(w.End) {
		w.Top, week = keepBest(w.Top, name, card, score, now)
	}
	list := b.Games[game]
	top := int64(0)
	if len(list) > 0 {
		top = list[0].Score
	}
	list, best = keepBest(list, name, card, score, now)
	b.Games[game] = list
	if best && score > top && list[0].Name == name && list[0].Score == score {
		record = true
		b.Record = &scoreRecord{game, name, score, now}
		s.ticker.add(fmt.Sprintf("%s set a new %s record: %d!", name, game, score))
		if s.onRecord != nil {
			defer s.onRecord(name) // after the lock
		}
	}
	if !best && !week && !closed && !renamed {
		return false, false, nil
	}
	if err := s.save(b); err != nil {
		return false, false, err
	}
	return best, record, nil
}

// scoresText: {scores}, the top 3 of each game.
func (s *scores) scoresText() string {
	b := s.load()
	var games []string
	for g := range b.Games {
		games = append(games, g)
	}
	sort.Strings(games)
	var parts []string
	for _, g := range games {
		var top []string
		for i, e := range b.Games[g] {
			if i == 3 {
				break
			}
			top = append(top, fmt.Sprintf("%s %d", e.Name, e.Score))
		}
		if len(top) > 0 {
			parts = append(parts, g+": "+strings.Join(top, ", ")+".")
		}
	}
	if len(parts) == 0 {
		return "No high scores yet."
	}
	return strings.Join(parts, " ")
}

// list: a building's list of high scores: the game in the list, its top 10
// when picked.
func (s *scores) list() []listEntry {
	b := s.load()
	var games []string
	for g := range b.Games {
		games = append(games, g)
	}
	sort.Strings(games)
	var out []listEntry
	for _, g := range games {
		var top []string
		for i, e := range b.Games[g] {
			top = append(top, fmt.Sprintf("%d. %s %d", i+1, e.Name, e.Score))
		}
		if len(top) > 0 {
			// the top in the line's summary, and as a page in the text viewer
			// (a line with no file behind it is the BIOS's Error 22 when downloaded)
			out = append(out, listEntry{Name: g, Text: g + ": " + strings.Join(top, "  "), Room: nil, View: &viewDoc{Title: g, Head: "High scores", Body: strings.Join(top, "\n")}})
		}
	}
	return out
}

// forget: a player out of the lists (a member by card), the record, the week
// and the weeks that ended (the admin's Forget and Remove and forget).
func (s *scores) forget(card, name string) error {
	if s == nil || strings.TrimSpace(name) == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.load()
	changed := false
	drop := func(list []scoreEntry) []scoreEntry {
		var kept []scoreEntry
		for _, e := range list {
			if e.mine(name, card) {
				changed = true
				continue
			}
			kept = append(kept, e)
		}
		return kept
	}
	for g, list := range b.Games {
		b.Games[g] = drop(list)
	}
	if b.Record != nil && strings.EqualFold(b.Record.Name, name) {
		b.Record, changed = nil, true
	}
	if b.Week != nil {
		b.Week.Top = drop(b.Week.Top)
	}
	for i := range b.Weeks {
		if strings.EqualFold(b.Weeks[i].Name, name) {
			b.Weeks[i].Name, b.Weeks[i].Score, changed = "", 0, true
		}
	}
	if !changed {
		return nil
	}
	return s.save(b)
}

// bestOf: a player's places in the lists ("Kung Fu: 20590 (1st)"), best
// first: a member's by card (and their name's from before cards).
func (s *scores) bestOf(card, name string) []string {
	if s == nil || name == "" {
		return nil
	}
	b := s.load()
	type got struct {
		game  string
		score int64
		place int
	}
	var all []got
	for g, list := range b.Games {
		for i, e := range list {
			if e.mine(name, card) {
				all = append(all, got{g, e.Score, i + 1})
				break
			}
		}
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].place != all[j].place {
			return all[i].place < all[j].place
		}
		return all[i].game < all[j].game
	})
	var out []string
	for _, x := range all {
		out = append(out, fmt.Sprintf("%s: %d (%s)", x.game, x.score, ordinal(x.place)))
	}
	return out
}

func ordinal(n int) string {
	suf := "th"
	switch {
	case n%100 >= 11 && n%100 <= 13:
	case n%10 == 1:
		suf = "st"
	case n%10 == 2:
		suf = "nd"
	case n%10 == 3:
		suf = "rd"
	}
	return strconv.Itoa(n) + suf
}

// recordText: {record}, the newest first place of the last 24 hours.
func (s *scores) recordText() string {
	b := s.load()
	if b.Record == nil || s.now().Sub(b.Record.When) > 24*time.Hour {
		return "No new records today."
	}
	return fmt.Sprintf("%s beat the %s high score: %d!", b.Record.Name, b.Record.Game, b.Record.Score)
}

// handlers: /scoredef and /score, with the players' key.
func (s *scores) handlers(mux *http.ServeMux, ok func(http.ResponseWriter, *http.Request) bool, public bool) {
	mux.HandleFunc("/scoredef", func(w http.ResponseWriter, q *http.Request) {
		if !ok(w, q) {
			return
		}
		d, found := scoreDefs(s.dir)[strings.ToLower(q.URL.Query().Get("md5"))]
		if !found {
			http.NotFound(w, q)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		fmt.Fprint(w, d.text)
	})
	mux.HandleFunc("/score", func(w http.ResponseWriter, q *http.Request) {
		if q.Method != http.MethodPost {
			http.Error(w, "POST only", http.StatusMethodNotAllowed)
			return
		}
		if !ok(w, q) {
			return
		}
		q.Body = http.MaxBytesReader(w, q.Body, 4096)
		ip := clientIP(q.RemoteAddr)
		card := playerCard(s.members, q)
		who := whoKey(card, ip) // per card, or per address without one (limits.go)
		s.mu.Lock()
		if t, seen := s.last[who]; seen && s.now().Sub(t) < time.Second {
			s.mu.Unlock()
			http.Error(w, "too fast", http.StatusTooManyRequests)
			return
		}
		s.last[who] = s.now()
		pruneTimes(s.last, s.now(), 2*time.Second) // (a full table: the old ones go, never all at once)
		s.mu.Unlock()
		if !s.perHour.allow(who) {
			http.Error(w, "too many scores this hour", http.StatusTooManyRequests)
			return
		}
		d, found := scoreDefs(s.dir)[strings.ToLower(q.FormValue("md5"))]
		if !found {
			http.Error(w, "no description for this game", http.StatusNotFound)
			return
		}
		score, err := strconv.ParseInt(q.FormValue("score"), 10, 64)
		if err != nil || score <= 0 || score > d.Max {
			http.Error(w, "score out of range", http.StatusBadRequest)
			return
		}
		// maxrate=: no faster than the game can give points since their last one
		if d.MaxRate > 0 {
			k := who + "\t" + d.Game
			s.mu.Lock()
			p, had := s.prev[k]
			s.mu.Unlock()
			if had && score > p.score {
				secs := int64(s.now().Sub(p.at)/time.Second) + 5 // (a little slack)
				if score-p.score > d.MaxRate*secs {
					log.Printf("score %s: %d refused (more than %d a second since %d)", d.Game, score, d.MaxRate, p.score)
					http.Error(w, "score too fast for this game", http.StatusBadRequest)
					return
				}
			}
			s.mu.Lock()
			if len(s.prev) > limitTable { // the oldest go
				var cut time.Time
				for _, p := range s.prev {
					if cut.IsZero() || p.at.Before(cut) {
						cut = p.at
					}
				}
				for kk, p := range s.prev {
					if !p.at.After(cut.Add(time.Hour)) {
						delete(s.prev, kk)
					}
				}
			}
			s.prev[k] = lastScore{score, s.now()}
			s.mu.Unlock()
		}
		name, allowed := playerName(s.members, q)
		if !allowed {
			http.Error(w, "members only: this server needs a member card", http.StatusForbidden)
			return
		}
		if name == "" {
			name = "Someone"
		}
		best, record, err := s.add(d.Game, name, card, score)
		if err != nil {
			log.Printf("scores: %v", err)
			http.Error(w, "could not save", http.StatusInternalServerError)
			return
		}
		ev := histEvent{T: s.now(), Ev: "score", MD5: strings.ToLower(q.FormValue("md5")), Game: d.Game, P: []string{name}, Score: score}
		if card != "" {
			ev.M = []string{card}
		}
		s.hist.add(ev)
		if best {
			log.Printf("score %s: %s %d%s", d.Game, name, score, map[bool]string{true: " (new record)", false: ""}[record])
		}
		fmt.Fprintf(w, "ok best=%v record=%v\n", best, record)
	})
}
