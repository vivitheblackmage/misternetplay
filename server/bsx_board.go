package main

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// The challenge board (ROADMAP 6G G4): a building's list "board" downloads
// the viewer with the open challenges ("Alex: Kung Fu at 20:00, 2 in") and
// the latest quick messages. A player joins a challenge ("I'm in"), makes
// one (a server game and a time) or posts one of four fixed phrases; never
// free text. It goes back as the answers to polls do (stream 2 tuned to a
// channel, Main posts it to /bsx/vote with the player's name):
//
//	$2800 + game * 8 + time   a new challenge (the doc's games, boardTimes)
//	$2C00 + n                 "I'm in" on challenge n (its number on the board)
//	$2D00 + n                 quick message n (boardPhrases)
//
// Challenges go 30 minutes after their time; messages after a day (the
// newest 20 kept). Kept in bsx/board.json.
const (
	boardNew      = 0x2800
	boardJoin     = 0x2C00
	boardSay      = 0x2D00
	boardMaxGames = 64
	boardShown    = 6
	boardMessages = 20
	boardMsgShown = 10     // the messages the board's viewer shows
	boardChannel  = 0x3F4D // the live board (Main's live range $3F40-$3F4F, fetched again while read)
	boardLiveLen  = 8 + boardShown*29 + boardMsgShown*28
)

var boardPhrases = []string{"Anyone up for a game?", "GG, well played!", "Who is on tonight?", "Join my room!"}

// boardTimes: the times a challenge can be for (relative or the next 20:00,
// 21:00, 22:00).
// boardKeep: a challenge stays this long after its time.
const boardKeep = 30 * time.Minute

var boardTimes = []string{"now", "in 15 min", "in 30 min", "in 1 hour", "at 20:00", "at 21:00", "at 22:00"}

type boardChallenge struct {
	N    int       `json:"n"`
	Who  string    `json:"who"`
	Game string    `json:"game"`
	Core string    `json:"core"`
	At   time.Time `json:"at"`
	In   []string  `json:"in"` // the names in (the maker first)
}

type boardMessage struct {
	Who  string    `json:"who"`
	Text string    `json:"text"`
	When time.Time `json:"when"`
}

type board struct {
	dir        string
	mu         sync.Mutex
	Challenges []*boardChallenge `json:"challenges"`
	Messages   []boardMessage    `json:"messages"`
	Next       int               `json:"next"`
	now        func() time.Time
	ticker     *ticker // the news line: new challenges; nil: none
}

func newBoard(dir string) *board {
	b := &board{dir: dir, now: time.Now}
	readDoc(filepath.Join(dir, "board.json"), func(raw []byte) error {
		var n board
		if err := json.Unmarshal(raw, &n); err != nil {
			return err
		}
		return json.Unmarshal(raw, b)
	})
	return b
}

func (b *board) save() error {
	raw, _ := json.MarshalIndent(b, "", "  ")
	return writeDoc(filepath.Join(b.dir, "board.json"), append(raw, '\n'))
}

// tidy drops old challenges and messages (locked).
func (b *board) tidy() {
	now := b.now()
	var keep []*boardChallenge
	for _, c := range b.Challenges {
		if now.Sub(c.At) < boardKeep {
			keep = append(keep, c)
		}
	}
	b.Challenges = keep
	var msgs []boardMessage
	for _, m := range b.Messages {
		if now.Sub(m.When) < 24*time.Hour {
			msgs = append(msgs, m)
		}
	}
	if len(msgs) > boardMessages {
		msgs = msgs[len(msgs)-boardMessages:]
	}
	b.Messages = msgs
}

// boardTime: when time index t is, from now.
func boardTime(now time.Time, t int) time.Time {
	switch t {
	case 0:
		return now
	case 1:
		return now.Add(15 * time.Minute)
	case 2:
		return now.Add(30 * time.Minute)
	case 3:
		return now.Add(time.Hour)
	}
	h := 20 + t - 4
	at := time.Date(now.Year(), now.Month(), now.Day(), h, 0, 0, 0, now.Location())
	if !at.After(now) {
		at = at.Add(24 * time.Hour)
	}
	return at
}

// act: a board channel from a player; games: the server's games as the
// board shows them (core/name). Returns what happened, for the log.
func (b *board) act(ch int, name string, games []boardGame) (string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.tidy()
	now := b.now()
	switch {
	case ch >= boardNew && ch < boardJoin:
		g, t := (ch-boardNew)/8, (ch-boardNew)%8
		if g >= len(games) || t >= len(boardTimes) {
			return "", errors.New("no such game or time")
		}
		for _, c := range b.Challenges {
			if c.Who == name && c.Game == games[g].Name {
				return "", errors.New("already made")
			}
		}
		if len(b.Challenges) >= 2*boardShown {
			return "", errors.New("the board is full")
		}
		b.Next++
		c := &boardChallenge{N: b.Next % 256, Who: name, Game: games[g].Name, Core: games[g].Core, At: boardTime(now, t).Truncate(time.Minute), In: []string{name}}
		b.Challenges = append(b.Challenges, c)
		when := "now"
		if t > 0 {
			when = "at " + c.At.Format("15:04")
		}
		b.ticker.add(fmt.Sprintf("%s challenges all to %s %s.", name, strings.TrimSuffix(c.Game, filepath.Ext(c.Game)), when))
		return fmt.Sprintf("challenges all to %s %s", c.Game, boardTimes[t]), b.save()
	case ch >= boardJoin && ch < boardSay:
		n := ch - boardJoin
		for _, c := range b.Challenges {
			if c.N == n {
				for _, x := range c.In {
					if x == name {
						return "is in on " + c.Who + "'s " + c.Game + " (already)", nil
					}
				}
				c.In = append(c.In, name)
				return "is in on " + c.Who + "'s " + c.Game, b.save()
			}
		}
		return "", errors.New("that challenge is gone")
	case ch >= boardSay && ch < boardSay+len(boardPhrases):
		b.Messages = append(b.Messages, boardMessage{name, boardPhrases[ch-boardSay], now})
		b.tidy()
		return "says: " + boardPhrases[ch-boardSay], b.save()
	}
	return "", errors.New("not a board channel")
}

func (b *board) remove(n int) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	for i, c := range b.Challenges {
		if c.N == n {
			b.Challenges = append(b.Challenges[:i], b.Challenges[i+1:]...)
			b.save()
			return true
		}
	}
	return false
}

func (b *board) clearMessages() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.Messages = nil
	b.save()
}

// snapshot: the challenges (soonest first) and the messages (newest first).
func (b *board) snapshot() ([]boardChallenge, []boardMessage) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.tidy()
	var cs []boardChallenge
	for _, c := range b.Challenges {
		x := *c
		x.In = append([]string(nil), c.In...)
		cs = append(cs, x)
	}
	sort.SliceStable(cs, func(i, j int) bool { return cs[i].At.Before(cs[j].At) })
	var ms []boardMessage
	for i := len(b.Messages) - 1; i >= 0; i-- {
		ms = append(ms, b.Messages[i])
	}
	return cs, ms
}

// challengeLine: "Alex: Kung Fu 20:00, 2 in".
func challengeLine(c boardChallenge, now time.Time) string {
	g := strings.TrimSuffix(c.Game, filepath.Ext(c.Game))
	when := c.At.Format("15:04")
	if !c.At.After(now) {
		when = "now"
	}
	return fmt.Sprintf("%s: %s %s, %d in", c.Who, g, when, len(c.In))
}

// shown: the challenges the viewer shows (their numbers and lines) and its
// messages' lines, as its text has them (28 of the viewer's characters).
func (b *board) shown() (nums []int, cs, ms []string) {
	chal, msgs := b.snapshot()
	now := b.now()
	line := func(s string) string {
		s = viewChars(s)
		if len(s) > viewCols {
			s = s[:viewCols]
		}
		return s
	}
	for i, c := range chal {
		if i == boardShown {
			break
		}
		nums, cs = append(nums, c.N), append(cs, line(challengeLine(c, now)))
	}
	for j, m := range msgs {
		if j == boardMsgShown {
			break
		}
		ms = append(ms, line(m.Who+": "+m.Text))
	}
	return nums, cs, ms
}

// livePacket: the live board on boardChannel: "NPBL", a mark of what follows
// (16 bits; another when anything changed), the challenges shown and the
// messages shown (counts), then boardShown places (its number, its line)
// and boardMsgShown lines, padded with spaces. The open board's viewer shows
// them as they come: a message or a challenge without going out and in.
func (b *board) livePacket() []byte {
	nums, cs, ms := b.shown()
	out := make([]byte, boardLiveLen)
	for i := 8; i < len(out); i++ {
		out[i] = ' '
	}
	copy(out, "NPBL")
	out[6], out[7] = byte(len(cs)), byte(len(ms))
	for i, c := range cs {
		out[8+i*29] = byte(nums[i])
		copy(out[8+i*29+1:8+(i+1)*29], c)
	}
	for j, m := range ms {
		o := 8 + boardShown*29 + j*28
		copy(out[o:o+28], m)
	}
	binary.LittleEndian.PutUint16(out[4:], uint16(crc32.ChecksumIEEE(out[6:])))
	return out
}

// texts: {challenges} and {messages} for the town.
func (b *board) texts() (string, string) {
	cs, ms := b.snapshot()
	now := b.now()
	var c, m []string
	for i, x := range cs {
		if i == 3 {
			break
		}
		c = append(c, challengeLine(x, now)+".")
	}
	for i, x := range ms {
		if i == 3 {
			break
		}
		m = append(m, x.Who+": "+x.Text)
	}
	cs1, ms1 := "No challenges yet.", "No messages yet."
	if len(c) > 0 {
		cs1 = strings.Join(c, " ")
	}
	if len(m) > 0 {
		ms1 = strings.Join(m, " ")
	}
	return cs1, ms1
}

type boardGame struct{ Core, Name string }

// boardGames: the server's NES and SNES games, as the board lists them.
func boardGames(games map[string][]string) []boardGame {
	var out []boardGame
	for _, core := range []string{"NES", "SNES"} {
		names := append([]string(nil), games[core]...)
		sort.Slice(names, func(i, j int) bool { return strings.ToLower(names[i]) < strings.ToLower(names[j]) })
		for _, n := range names {
			if len(out) < boardMaxGames {
				out = append(out, boardGame{core, n})
			}
		}
	}
	return out
}

// boardDoc: the viewer with the board.
type boardDoc struct {
	Title string
	Games []boardGame
	B     *board
}

// boardFile: the viewer as the board. The document: "NPD3", the challenges
// shown, the mode 5, the games, the times, the phrases, 2 bytes 0; then at
// +16 per challenge its number and its line; the text: the cover, the
// challenges' lines, the games (one a line, "NES  Kung Fu"), the times, the
// phrases, the messages (newest first). +8 the first line of each part
// (challenges, games, times, phrases, messages: 5 bytes), +13 the messages.
func boardFile(d *boardDoc, now time.Time) ([]bsxPart, int) {
	img := make([]byte, len(bsxViewer))
	copy(img, bsxViewer)
	doc := make([]byte, viewText-viewDocOff)
	copy(doc, "NPD3")
	doc[5] = 5
	nums, cs, ms := d.B.shown()
	binary.LittleEndian.PutUint16(doc[14:], boardChannel) // its live channel (an older viewer reads none)
	attrs := []byte{1, 0}
	lines := []string{firstLine(d.Title), ""}
	add := func(attr byte, s string) {
		s = viewChars(s)
		if len(s) > viewCols {
			s = s[:viewCols]
		}
		attrs, lines = append(attrs, attr), append(lines, s)
	}
	doc[4] = byte(len(cs))
	doc[8] = byte(len(lines))
	for i := 0; i < boardShown; i++ { // the places the live board fills
		if i < len(cs) {
			doc[16+i] = byte(nums[i])
			add(0, cs[i])
		} else {
			add(0, "")
		}
	}
	doc[9] = byte(len(lines))
	doc[6] = byte(len(d.Games))
	for _, g := range d.Games {
		label := "NES   "
		if g.Core == "SNES" {
			label = "SNES  "
		}
		add(0, label+strings.TrimSuffix(g.Name, filepath.Ext(g.Name)))
	}
	doc[10] = byte(len(lines))
	doc[7] = byte(len(boardTimes))
	for _, t := range boardTimes {
		add(0, t)
	}
	doc[11] = byte(len(lines))
	for _, p := range boardPhrases {
		add(0, p)
	}
	doc[12] = byte(len(lines))
	doc[13] = byte(len(ms))
	for j := 0; j < boardMsgShown; j++ {
		if j < len(ms) {
			add(2, ms[j])
		} else {
			add(2, "")
		}
	}
	text := []byte("NPTV")
	text = append(text, byte(len(lines)), byte(len(lines)>>8))
	for i, l := range lines {
		text = append(text, attrs[i])
		t := padText([]byte(l), viewCols)
		for j := range t {
			if t[j] == 0 {
				t[j] = ' '
			}
		}
		text = append(text, t...)
	}
	copy(img[viewDocOff:], doc)
	copy(img[viewText:], text)
	bsxProgramHeader(img, d.Title, now)
	return viewParts(img, len(text)), len(img)
}
