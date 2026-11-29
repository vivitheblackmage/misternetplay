package main

// The Satellaview broadcast the server hands out (SPEC 16.4): GET /bsx on the
// same port as the game list. A MiSTer with a BS-X game asks every 30 s with
// the version it has; the answer is the whole broadcast (a few kB) or 304.
// The broadcast is the town in <bsx_dir>/town.json (the admin page edits it;
// bsx_town.go), or the files in <bsx_dir>/SatData (BSXhhhh-N.bin, as
// SatellaWave exports them for Snes9x) when the town says so. Without a
// town.json: SatData if it has a channel map (BSX0124-0.bin), otherwise a town
// with the welcome text from netplay-server.ini (bsx_welcome=).
//
// Body: "BSX1", version (u32), number of files (u16), then per file the
// logical channel (u16), the packet number (u16), the length (u32) and the
// bytes. Little-endian.

import (
	"bytes"
	"crypto/md5"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	bsxFileMax  = 64 << 10 // one packet file from the folder
	bsxTotalMax = 4 << 20  // the whole broadcast
)

type bsxConfig struct {
	On       bool
	Hist     *history // the history (SPEC.md 7, History): who is in town, {matches}; nil: none
	Members  *members // member cards (SPEC.md 7, Members): the names; nil: as they come
	Welcome  string
	Dir      string                     // town.json, SatData/, history/
	Rooms    func() []roomInfo          // the open rooms, for {rooms} and {players}; nil: none
	Games    func() map[string][]string // the server's games per core (NES, SNES, GB2P), for {games}; nil: none
	GameMD5  func() map[string]string   // "NES/Contra.nes" -> md5: the town can start them (nil: only listed)
	Town     *townVisits                // the MiSTers that fetched the broadcast lately ({online}); nil: none
	Scores   *scores                    // high scores (scores.go), for {scores} and {record}; nil: none
	Feeds    *feeds                     // news feeds (bsx_feed.go), for {news} and {latest}; nil: none
	Articles *articles                  // articles from the admin page (bsx_articles.go); nil: none
	Fast     *fastStore                 // pictures on the fast channels (bsx_fast.go); nil: none
	Polls    *polls                     // polls and quizzes (bsx_polls.go); nil: none
	Board    *board                     // the challenge board (bsx_board.go); nil: none
	Ticker   *ticker                    // the town's news line (bsx_ticker.go), {ticker}; nil: none
	Boss     *boss                      // the boss event (bsx_boss.go), {boss} and the list "boss"; nil: none
	Radio    *radio                     // the radio (bsx_radio.go), {radio} and the list "radio"; nil: none
	Programs *programStore              // the broadcast list (bsx_programs.go), the list "programs"; nil: none
	Mags     *magStore                  // the magazine shelf (bsx_mags.go), the list "magazines"; nil: none
	Battle   *battle                    // the boss fight (bsx_battle.go); nil: none
	Armory   *armory                    // its gear and the players' own (bsx_armory.go); nil: none
	Duel     *duelHall                  // the arena's duels (bsx_duel.go), the list "arena"; nil: none
	Public   bool                       // public_page=yes: player names may show in the town
	Hold     *townHold                  // how long a player's directory waits (bsx_hold.go); nil: never
}

// playerID: who asks for the broadcast: the Member Office and {me} are theirs.
type playerID struct{ Name, Card string }

// fill: what the town's placeholders become now (for nobody in particular).
func (c bsxConfig) fill() townFill { return c.fillFor(playerID{}) }

// fillFor: what the town's placeholders become now, for a player.
func (c bsxConfig) fillFor(me playerID) townFill {
	f := townFill{Rooms: c.rooms(), Public: c.Public, Games: c.games(), Fast: c.Fast}
	f.Me = c.meLine(me)
	if c.GameMD5 != nil {
		f.GameMD5 = c.GameMD5()
	}
	f.Online = c.Town.names()
	if c.Board != nil {
		f.Challenges, f.Messages = c.Board.texts()
	}
	if c.Scores != nil {
		f.Scores, f.Record, f.Week = c.Scores.scoresText(), c.Scores.recordText(), c.Scores.weekText()
	}
	f.Ticker = c.Ticker.text()
	f.Matches = c.Hist.matchesText(c.Public)
	if c.Boss != nil {
		f.Boss = c.Boss.text()
	}
	if c.Radio != nil {
		f.Radio = c.Radio.text()
		f.OnAir += c.Radio.onAirKey()
	}
	if c.Programs != nil {
		f.Programs = c.Programs.text()
		f.OnAir += c.Programs.onAirKey()
	}
	if c.Mags != nil {
		f.Magazines = c.Mags.text()
	}
	if c.Feeds != nil {
		f.News = c.Feeds.fillNews
	}
	f.List = func(kind string) []listEntry {
		switch {
		case kind == "games":
			return gamesList(f.Games, f.GameMD5, f.Rooms, f.Public)
		case kind == "rooms":
			return roomsList(f.Rooms, f.Public)
		case kind == "scores" && c.Scores != nil:
			if w := c.Scores.weekEntry(); w != nil {
				return append([]listEntry{*w}, c.Scores.list()...)
			}
			return c.Scores.list()
		case kind == "radio" && c.Radio != nil:
			return c.Radio.entry()
		case kind == "programs" && c.Programs != nil:
			return append([]listEntry{c.scheduleEntry(f.now())}, c.Programs.entries()...)
		case kind == "magazines" && c.Mags != nil:
			return c.Mags.entries()
		case kind == "schedule":
			return []listEntry{c.scheduleEntry(f.now())}
		case strings.HasPrefix(kind, "tv:"):
			return c.tvList(kind[3:], f.now())
		case kind == "member":
			return c.memberOffice(me)
		case kind == "fight" && c.Boss != nil: // the arena: only the fight (its page and the armory when the boss is not in town)
			if _, ph, _ := c.Boss.snapshot(); ph == "here" {
				return []listEntry{c.Boss.program()}
			}
			return c.Boss.entry()
		case kind == "rush" && c.Boss != nil:
			return c.Boss.rushList()
		case kind == "arena" && c.Duel != nil && c.Boss != nil:
			return c.Duel.list(c.Boss)
		case kind == "boss" && c.Boss != nil:
			l := c.Boss.entry()
			if len(l) > 1 && l[0].View != nil && c.Armory != nil && me.Name != "" { // the player's own level and shards on its page
				e, _, _ := c.Boss.snapshot()
				r, _ := c.Armory.peek(me.Name)
				head := fmt.Sprintf("You are level %d; it is level %d.", r.level(), e.level())
				if r.Shards > 0 {
					head += fmt.Sprintf(" You have %d shards: spend them in the armory before its fight (FIGHT).", r.Shards)
				}
				l[0].View.Body = head + "\n\n" + l[0].View.Body
			}
			return l
		case kind == "board" && c.Board != nil:
			return []listEntry{{Name: "Challenge board", Text: "Challenges and messages: join one, make one (a game and a time) or say hello.",
				View: &viewDoc{Title: "Challenge board", Board: &boardDoc{Title: "Challenge board", Games: boardGames(f.Games), B: c.Board}}}}
		case kind == "polls" && c.Polls != nil:
			return c.Polls.listing()
		case kind == "daily":
			return c.dailyPaper(f, f.now())
		case strings.HasPrefix(kind, "magazine:") && c.Articles != nil:
			return c.Articles.magazine(kind[len("magazine:"):], f.now())
		case (kind == "articles" || strings.HasPrefix(kind, "articles:")) && c.Articles != nil:
			return c.Articles.listing(strings.TrimPrefix(strings.TrimPrefix(kind, "articles"), ":"))
		case strings.HasPrefix(kind, "news") && c.Feeds != nil:
			return c.Feeds.listing(strings.TrimPrefix(strings.TrimPrefix(kind, "news"), ":"))
		}
		return nil
	}
	return f
}

func (c bsxConfig) games() map[string][]string {
	if c.Games == nil {
		return nil
	}
	return c.Games()
}

func (c bsxConfig) rooms() []roomInfo {
	if c.Rooms == nil {
		return nil
	}
	return c.Rooms()
}

var bsxFileName = regexp.MustCompile(`^BSX([0-9A-Fa-f]{4})-([0-9]+)\.bin$`)

// bsxFromFolder reads <dir>/SatData. ok is false when there is no channel map.
func bsxFromFolder(dir string) (files []bsxFile, ok bool, err error) {
	sat := filepath.Join(dir, "SatData")
	if _, e := os.Stat(filepath.Join(sat, "BSX0124-0.bin")); e != nil {
		return nil, false, nil
	}
	entries, err := os.ReadDir(sat)
	if err != nil {
		return nil, true, err
	}
	total := 0
	for _, e := range entries {
		m := bsxFileName.FindStringSubmatch(e.Name())
		if m == nil || !e.Type().IsRegular() {
			continue
		}
		lci, _ := strconv.ParseUint(m[1], 16, 16)
		n, err := strconv.Atoi(m[2])
		if err != nil || n > 0xFFFF {
			continue
		}
		data, err := os.ReadFile(filepath.Join(sat, e.Name()))
		if err != nil {
			return nil, true, err
		}
		if len(data) == 0 || len(data) > bsxFileMax {
			return nil, true, fmt.Errorf("%s: %d bytes (1 to %d)", e.Name(), len(data), bsxFileMax)
		}
		total += len(data)
		if total > bsxTotalMax {
			return nil, true, fmt.Errorf("SatData: more than %d bytes", bsxTotalMax)
		}
		files = append(files, bsxFile{LCI: uint16(lci), N: n, Data: data})
	}
	bsxSort(files)
	return files, true, nil
}

// bsxEncode is the /bsx body.
func bsxEncode(version uint32, files []bsxFile) []byte {
	var b bytes.Buffer
	b.WriteString("BSX1")
	binary.Write(&b, binary.LittleEndian, version)
	binary.Write(&b, binary.LittleEndian, uint16(len(files)))
	for _, f := range files {
		binary.Write(&b, binary.LittleEndian, f.LCI)
		binary.Write(&b, binary.LittleEndian, uint16(f.N))
		binary.Write(&b, binary.LittleEndian, uint32(len(f.Data)))
		b.Write(f.Data)
	}
	return b.Bytes()
}

func bsxVersion(files []bsxFile) uint32 {
	h := md5.Sum(bsxEncode(0, files))
	v := binary.LittleEndian.Uint32(h[:4])
	if v == 0 {
		v = 1 // 0 is "nothing yet" for the MiSTer
	}
	return v
}

// bsxCurrent is the broadcast now: the folder's files, or the made town.
// The made town's ids follow its contents (bsxIDs), so the BIOS fetches it
// again after a change (another text, a room opening); the directory a
// player gets is held back a while (townHold).
func bsxCurrent(c bsxConfig) (uint32, []bsxFile, error) { return bsxCurrentFor(c, playerID{}) }

// bsxCurrentFor: the broadcast as a player gets it (the Member Office is
// theirs, so is its version: Main keeps each one's own).
func bsxCurrentFor(c bsxConfig, me playerID) (uint32, []bsxFile, error) {
	if !c.On {
		return 0, nil, errors.New("off")
	}
	doc, have, err := loadTown(c.Dir)
	if err != nil {
		return 0, nil, err
	}
	var files []bsxFile
	ok := false
	if !have || doc.Source == "satdata" {
		if files, ok, err = bsxFromFolder(c.Dir); err != nil {
			return 0, nil, err
		}
		if have && !ok {
			return 0, nil, errors.New("town.json says satdata, but bsx/SatData has no BSX0124-0.bin")
		}
	}
	if !ok {
		if !have {
			doc = defaultTownDoc(c.Welcome)
		}
		fill := c.fillFor(me)
		t := doc.expand(fill)
		var dir string
		if files, dir, err = bsxIDs(t); err != nil {
			return 0, nil, err
		}
		if held := c.Hold.pick(me.key(), t, dir, townUrgent(doc, fill)); held != nil {
			t.Folders, t.Welcome, t.Extra = held.folders, held.welcome, held.extra
			if files, _, err = bsxIDs(t); err != nil {
				return 0, nil, err
			}
		}
	}
	return bsxVersion(files), files, nil
}

// bsxIDs builds the town with its two ids. The directory's follows all but
// the town status (the directory, the files, the welcome, the channel map);
// the town status's follows the town status, whose byte 2 names the
// directory's id. The BIOS reads the town status every 2 s: a new one with
// the same directory id (the people, the music) it takes as it is, but a new
// directory id makes it reload the whole town: St.GIGA's "The program is
// about to begin", then the player back in front of Home (tried in Mesen
// 2026-11-24). It never looks at byte 2 while byte 1 stays, so the town
// status's id always changes with the directory's: with the rest of the
// town status the same, another directory id gives another town status id.
// dir: the digest of what the directory's id follows.
func bsxIDs(t bsxTown) ([]bsxFile, string, error) {
	t.ID, t.StatusID = 1, 1
	first, err := bsxBuild(t)
	if err != nil {
		return nil, "", err
	}
	var rest []bsxFile
	for _, f := range first {
		if f.LCI != bsxLCITown {
			rest = append(rest, f)
		}
	}
	sum := md5.Sum(bsxEncode(0, rest))
	t.ID = byte(binary.LittleEndian.Uint32(sum[:4])%255) + 1
	t.StatusID = 0
	st := bsxTownStatus(t)
	st[1], st[2] = 0, 0
	ss := md5.Sum(st)
	t.StatusID = byte((binary.LittleEndian.Uint32(ss[:4])%255+uint32(t.ID))%255) + 1
	files, err := bsxBuild(t)
	return files, hex.EncodeToString(sum[:]), err
}

// townUrgent: what lets a player's new directory out at once (townHold,
// which also lets it out on a new day): the rooms (the matchmaker), the
// server's games and the town itself.
func townUrgent(doc townDoc, f townFill) string {
	var b strings.Builder
	for _, r := range f.Rooms {
		fmt.Fprintf(&b, "\x00%s %s %s %s %s %s", r.id, r.state, r.core, r.host, r.game, r.join)
	}
	cores := make([]string, 0, len(f.Games))
	for k := range f.Games {
		cores = append(cores, k)
	}
	sort.Strings(cores)
	for _, k := range cores {
		fmt.Fprintf(&b, "\x00%s:%s", k, strings.Join(f.Games[k], "\x01"))
	}
	// a program or a station going on or off the air (its hours: bsx_clock.go)
	b.WriteString("\x00" + f.OnAir)
	j, _ := json.Marshal(doc)
	h := md5.Sum(j)
	b.WriteString("\x00" + hex.EncodeToString(h[:]))
	return b.String()
}

// key: whose held town this is (townHold).
func (p playerID) key() string { return p.Card + "\x00" + p.Name }

// townVisits: the MiSTers that fetched the broadcast within townOnline (Main
// asks every 30 s, with the player's name).
type townVisits struct {
	mu   sync.Mutex
	last map[string]townVisit // name@address
	now  func() time.Time
}

type townVisit struct {
	name string
	at   time.Time
}

const townOnline = 75 * time.Second

func newTownVisits() *townVisits {
	return &townVisits{last: map[string]townVisit{}, now: time.Now}
}

func (v *townVisits) seen(name, addr string) {
	if v == nil {
		return
	}
	if name == "" {
		name = "Someone"
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	v.last[name+"@"+addr] = townVisit{name, v.now()}
}

// names: the players in town, sorted (each name once).
func (v *townVisits) names() []string {
	if v == nil {
		return nil
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	now := v.now()
	set := map[string]bool{}
	at := map[string][]string{} // the names seen from an address
	for k, x := range v.last {
		if now.Sub(x.at) > townOnline {
			delete(v.last, k)
			continue
		}
		addr := k[len(x.name)+1:]
		at[addr] = append(at[addr], x.name)
	}
	for _, names := range at {
		for _, n := range names {
			// a name with "~" (members.go claim: a request without the card's
			// ticket) from the address its card's name came from is the same
			// MiSTer before its login, not a second player
			if base := strings.TrimSuffix(n, "~"); base != n {
				same := false
				for _, o := range names {
					if o != n && !strings.HasSuffix(o, "~") && strings.HasPrefix(o, base) {
						same = true
					}
				}
				if same {
					continue
				}
			}
			set[n] = true
		}
	}
	var out []string
	for n := range set {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// bsxHandler serves GET /bsx?key=<key>&v=<version the MiSTer has>&name=<player>.
func bsxHandler(c bsxConfig, ok func(http.ResponseWriter, *http.Request) bool) http.HandlerFunc {
	return func(w http.ResponseWriter, q *http.Request) {
		if !ok(w, q) {
			return
		}
		if !c.On {
			http.Error(w, "no Satellaview broadcast on this server (bsx=off)", http.StatusNotFound)
			return
		}
		n, allowed := playerName(c.Members, q)
		if !allowed {
			http.Error(w, "members only: this server needs a member card", http.StatusForbidden)
			return
		}
		me := playerID{Name: n, Card: playerCard(c.Members, q)}
		if n != "" {
			c.Town.seen(n, clientIP(q.RemoteAddr))
			c.Hist.seen(n, me.Card)
		}
		version, files, err := bsxCurrentFor(c, me)
		if err != nil {
			log.Printf("http %s: bsx: %v", q.RemoteAddr, err)
			http.Error(w, "the Satellaview broadcast has an error (see the server's log)", http.StatusInternalServerError)
			return
		}
		w.Header().Set("X-BSX-Version", strconv.FormatUint(uint64(version), 10))
		if have, err := strconv.ParseUint(q.URL.Query().Get("v"), 10, 32); err == nil && uint32(have) == version {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		body := bsxEncode(version, files)
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		w.Write(body)
		log.Printf("http %s: bsx version %d (%d files, %d bytes)", q.RemoteAddr, version, len(files), len(body))
	}
}

// bsxExport writes the broadcast as SatData files (-export-bsx).
func bsxExport(c bsxConfig, dir string) error {
	c.On = true
	version, files, err := bsxCurrent(c)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if c.Fast != nil {
		files = append(files, c.Fast.files()...) // the pictures, for an emulator
	}
	if c.Polls != nil {
		// the live quiz's state now, as an emulator sees it (it does not change)
		files = append(files, bsxFile{LCI: liveChannel, N: 0, Data: c.Polls.livePacket("Mesen", "export")})
	}
	if c.Radio != nil {
		files = append(files, bsxFile{LCI: radioChannel, N: 0, Data: c.Radio.packet()}) // what plays now
		for i := 0; i < radioStations; i++ {
			if pl := c.Radio.playlist(i); pl != nil {
				files = append(files, bsxFile{LCI: uint16(radioListFirst + i), N: 0, Data: pl}) // its songs
			}
		}
	}
	if c.Battle != nil {
		files = append(files, bsxFile{LCI: battleChannel, N: 0, Data: c.Battle.packet("Mesen", "export")}) // the fight now
	}
	for _, f := range files {
		name := filepath.Join(dir, fmt.Sprintf("BSX%04X-%d.bin", f.LCI, f.N))
		if err := os.WriteFile(name, f.Data, 0o644); err != nil {
			return err
		}
	}
	fmt.Printf("bsx version %d: %d files in %s\n", version, len(files), dir)
	return nil
}

// ---------------------------------------------------------------- the Member Office

// memberOffice: the list "member": the player's own card, their matches,
// scores and boss fights (SPEC 16.5), each a line with a summary and a page
// in the text viewer (picked and downloaded: a file with nothing in it is the
// BIOS's Error 22). A guest gets how to have a card.
func (c bsxConfig) memberOffice(me playerID) []listEntry {
	page := func(name, desc, title, head, body string) listEntry {
		return listEntry{Name: name, Text: desc, Room: nil, View: &viewDoc{Title: title, Head: head, Body: body}}
	}
	if c.Members == nil {
		return []listEntry{page("Member cards", "This server has no member cards.", "Member cards", "", "This server has no member cards: names are as each MiSTer says them.")}
	}
	if me.Card == "" {
		who := "You have"
		if me.Name != "" {
			who = me.Name + ", you have"
		}
		how := who + " no member card here yet.\n\nA MiSTer makes its own card: keep member=on (the default) in netplay.ini, and it logs in by itself when the core starts. Nothing to type, and nothing secret is sent.\n\nOn a closed server the admin lets new cards in, or makes one for you (a file, member.key, for your SD card's netplay folder)."
		return []listEntry{page("Your member card", who+" no member card here yet: see how to get one.", "Member card", "No card yet", how)}
	}
	info := c.Members.info(me.Card)
	name := info.Name
	if name == "" {
		name = me.Name
	}
	number := memberNumber(me.Card) // (the card is the whole key; people read its number)
	head := name + "  " + number
	card := fmt.Sprintf("Name: %s\nMember number: %s\n", name, number)
	if !info.Created.IsZero() {
		card += "Member since: " + info.Created.Format("2 Jan 2006") + "\n"
	}
	if !info.Last.IsZero() {
		card += "Last login: " + info.Last.Format("2 Jan 2006 15:04") + "\n"
	}
	if info.Blocked {
		card += "\nThis card is blocked on this server.\n"
	}
	card += "\nThe name is yours alone here: anyone else with it shows as " + name + "~. Your matches follow your card, whatever name you play under."
	desc := fmt.Sprintf("%s, member %s.", name, number)
	if !info.Created.IsZero() {
		desc += " Since " + info.Created.Format("2 Jan 2006") + "."
	}

	// the matches
	matches, matchDesc := "", "No matches yet: host a room or join one in the Netplay Center."
	if row, ok := c.Hist.card(me.Card); ok && row.Matches > 0 {
		matchDesc = fmt.Sprintf("%d %s, %s of play.", row.Matches, plural(row.Matches, "match", "matches"), playTime(row.Minutes))
		matches = matchDesc + "\n"
		if row.Game != "" {
			matches += fmt.Sprintf("Most played: %s (%d)\n", row.Game, row.GameN)
		}
		if row.Rival != "" {
			matches += fmt.Sprintf("Most played with: %s (%d)\n", row.Rival, row.RivalN)
		}
		if recent := c.Hist.recentOf(me.Card, 10); len(recent) > 0 {
			matches += "\nThe latest:\n"
			for _, m := range recent {
				with := "someone"
				if m.P2 != "" {
					with = m.P2
				}
				matches += fmt.Sprintf("%s %s with %s, %d min\n", m.When.Format("2 Jan"), m.Game, with, max(1, m.Minutes))
			}
		}
	} else {
		matches = matchDesc
	}

	// the high scores
	best := c.Scores.bestOf(me.Card, name)
	scoreDesc, scores := "No high scores yet: play a game the server knows (High scores).", ""
	if len(best) > 0 {
		short := best
		if len(short) > 3 {
			short = short[:3]
		}
		scoreDesc = strings.Join(short, ". ") + "."
		scores = strings.Join(best, "\n")
	} else {
		scores = scoreDesc
	}

	// the boss fights
	bossDesc, boss := "No boss fights yet.", "No boss fights yet: when a boss comes to town, fight it from its building."
	if r, ok := c.Armory.peek(name); ok && (r.Wins > 0 || r.Shards > 0 || r.Found > 0 || r.XP > 0 || r.Level > 1) {
		bossDesc = fmt.Sprintf("Level %d, %d %s won, %d shards.", r.level(), r.Wins, plural(r.Wins, "fight", "fights"), r.Shards)
		boss = fmt.Sprintf("Level: %s\nFights won: %d\nShards: %d\nSecrets found: %d\n", r.levelLine()[6:], r.Wins, r.Shards, r.Found)
		if len(r.Drops) > 0 {
			boss += "Bosses' own items: " + strings.Join(r.Drops, ", ") + "\n"
		}
	}

	all := card + "\n\nMatches\n" + matches + "\n\nHigh scores\n" + scores
	l := []listEntry{
		page("Your member card", desc, "Member card", head, all),
		page("Your matches", matchDesc, "Your matches", head, matches),
		page("Your high scores", scoreDesc, "Your high scores", head, scores),
	}
	if c.Armory != nil { // (the boss and its events on: events=)
		l[0] = page("Your member card", desc, "Member card", head, all+"\n\nBoss fights\n"+boss)
		l = append(l, page("Your boss fights", bossDesc, "Your boss fights", head, boss))
	}
	return l
}

// meLine: {me}, the player's card in a line ("" for nobody in particular).
func (c bsxConfig) meLine(me playerID) string {
	if me.Name == "" {
		return ""
	}
	if me.Card == "" || c.Members == nil {
		s := me.Name + " (no member card)"
		if r, ok := c.Armory.peek(me.Name); ok && (r.Shards > 0 || r.XP > 0 || r.Level > 1) {
			s += fmt.Sprintf(": level %d, %d shards", r.level(), r.Shards)
		}
		return s
	}
	s := me.Name + " (" + memberNumber(me.Card) + ")"
	var parts []string
	if row, ok := c.Hist.card(me.Card); ok && row.Matches > 0 {
		parts = append(parts, fmt.Sprintf("%d %s", row.Matches, plural(row.Matches, "match", "matches")))
	}
	if r, ok := c.Armory.peek(me.Name); ok && (r.Shards > 0 || r.XP > 0 || r.Level > 1) {
		parts = append(parts, fmt.Sprintf("level %d", r.level()), fmt.Sprintf("%d shards", r.Shards))
	}
	if len(parts) > 0 {
		s += ": " + strings.Join(parts, ", ")
	}
	return s
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func playTime(min int) string {
	if min < 60 {
		return fmt.Sprintf("%d min", max(1, min))
	}
	return fmt.Sprintf("%d h %d min", min/60, min%60)
}
