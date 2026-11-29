package main

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Polls and quizzes (ROADMAP 6K I6): written on the admin page; a building's
// list "polls" shows them, and picking one downloads the viewer with the
// question and its answers on the controller's buttons A, B, X and Y
// (viewer.s). The answer comes back the way a room is picked: the viewer
// tunes the receiver's stream 2 to a channel that stands for it (pollFirst +
// slot * 16 + answer, or + the score at a quiz's end), Main sees the channel
// and sends it to POST /bsx/vote with the player's name. One vote per player
// and poll (a new one replaces it); a quiz keeps each player's best score.
// The results go out with the next broadcast. Kept in bsx/polls.json.
const (
	pollFirst      = 0x2000 // the answer channels start here (Main posts $2000-$2FFF)
	pollSlots      = 128    // $2000-$27FF; $2800-$2FFF the challenge board (bsx_board.go)
	pollsMax       = 100
	pollQuestions  = 15
	pollAnswerMax  = 26 // the viewer's columns 4-29
	pollQuestionMx = 140
	pollTitleMax   = 40
	pollTop        = 5
)

type pollQuestion struct {
	Text    string   `json:"text"`
	Answers []string `json:"answers"`
	Correct int      `json:"correct"` // a quiz's right answer; -1 in a poll
}

type pollScore struct {
	Name  string    `json:"name"`
	Score int       `json:"score"`
	When  time.Time `json:"when"`
}

type pollEntry struct {
	ID        string               `json:"id"`
	Kind      string               `json:"kind"` // "poll" or "quiz"
	Title     string               `json:"title"`
	Questions []pollQuestion       `json:"questions"`
	Slot      int                  `json:"slot"`
	When      time.Time            `json:"when"`
	Votes     map[string]int       `json:"votes,omitempty"`  // a poll: voter -> answer
	Scores    map[string]pollScore `json:"scores,omitempty"` // a quiz: voter -> best score
	Draft     bool                 `json:"draft,omitempty"`  // kept, not in the town (it can still go live)
}

type polls struct {
	dir        string
	mu         sync.Mutex
	list       []*pollEntry
	now        func() time.Time
	last       map[string]time.Time // the last vote per address (at most one a second)
	live       *liveRun             // the live quiz (bsx_live.go), nil: none
	board      *board               // the challenge board (bsx_board.go): its channels come here too
	boardGames func() []boardGame   // the games it offers
	battle     *battle              // the boss fight: its commands come here too
	duel       *duelHall            // the arena's duels: theirs too
	members    *members             // member cards: whose answer or command it is; nil: names as they come
	ticker     *ticker              // the news line: the live quiz's winner; nil: none
}

func newPolls(dir string) *polls {
	p := &polls{dir: dir, now: time.Now, last: map[string]time.Time{}}
	readDoc(filepath.Join(dir, "polls.json"), func(b []byte) error {
		var l []*pollEntry
		if err := json.Unmarshal(b, &l); err != nil {
			return err
		}
		p.list = l
		return nil
	})
	readDoc(filepath.Join(dir, "live.json"), func(b []byte) error {
		var r liveRun
		if err := json.Unmarshal(b, &r); err != nil {
			return err
		}
		if r.QuizID != "" {
			if r.Players == nil {
				r.Players = map[string]*livePlayer{}
			}
			p.live = &r
		}
		return nil
	})
	return p
}

func (p *polls) save() error {
	b, _ := json.MarshalIndent(p.list, "", "  ")
	return writeDoc(filepath.Join(p.dir, "polls.json"), append(b, '\n'))
}

// parsePollText reads the admin page's text: questions separated by an empty
// line, each its question's line and then 2-4 answers, a quiz's right one
// marked with a * in front.
func parsePollText(kind, text string) ([]pollQuestion, error) {
	var out []pollQuestion
	for _, block := range strings.Split(strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n"), "\n\n") {
		var lines []string
		for _, l := range strings.Split(block, "\n") {
			if l = strings.Join(strings.Fields(l), " "); l != "" {
				lines = append(lines, l)
			}
		}
		if len(lines) == 0 {
			continue
		}
		q := pollQuestion{Text: lines[0], Correct: -1}
		n := len(out) + 1
		if len([]rune(q.Text)) > pollQuestionMx {
			return nil, fmt.Errorf("Question %d is too long (at most %d characters).", n, pollQuestionMx)
		}
		for _, a := range lines[1:] {
			if strings.HasPrefix(a, "*") {
				if q.Correct >= 0 {
					return nil, fmt.Errorf("Question %d has more than one answer marked with *.", n)
				}
				q.Correct = len(q.Answers)
				a = strings.TrimSpace(a[1:])
			}
			if len([]rune(a)) > pollAnswerMax {
				return nil, fmt.Errorf("An answer to question %d is too long (at most %d characters): %s", n, pollAnswerMax, a)
			}
			q.Answers = append(q.Answers, a)
		}
		if len(q.Answers) < 2 || len(q.Answers) > 4 {
			return nil, fmt.Errorf("Question %d needs 2 to 4 answers, one a line.", n)
		}
		if kind == "quiz" && q.Correct < 0 {
			return nil, fmt.Errorf("Question %d: mark the right answer with a * in front.", n)
		}
		if kind == "poll" {
			q.Correct = -1
		}
		out = append(out, q)
	}
	switch {
	case len(out) == 0:
		return nil, errors.New("Write a question and its answers, one a line.")
	case kind == "poll" && len(out) > 1:
		return nil, errors.New("A poll has one question (a quiz can have more).")
	case len(out) > pollQuestions:
		return nil, fmt.Errorf("At most %d questions.", pollQuestions)
	}
	return out, nil
}

// pollText: the questions as the admin page writes them.
func pollText(qs []pollQuestion) string {
	var b strings.Builder
	for i, q := range qs {
		if i > 0 {
			b.WriteString("\n")
		}
		b.WriteString(q.Text + "\n")
		for j, a := range q.Answers {
			if j == q.Correct {
				b.WriteString("*")
			}
			b.WriteString(a + "\n")
		}
	}
	return b.String()
}

// put adds a poll or quiz (id "") or changes one; changed questions start
// its votes again.
func (p *polls) put(id, kind, title, text string, draft ...bool) (*pollEntry, error) {
	title = strings.Join(strings.Fields(title), " ")
	if kind != "poll" && kind != "quiz" {
		return nil, errors.New("A poll or a quiz.")
	}
	if title == "" || len([]rune(title)) > pollTitleMax {
		return nil, fmt.Errorf("Give it a title (at most %d characters).", pollTitleMax)
	}
	qs, err := parsePollText(kind, text)
	if err != nil {
		return nil, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	var e *pollEntry
	if id != "" {
		for _, x := range p.list {
			if x.ID == id {
				e = x
			}
		}
		if e == nil {
			return nil, errors.New("That poll is gone.")
		}
		if e.Kind != kind || pollText(e.Questions) != pollText(qs) {
			e.Votes, e.Scores = nil, nil
		}
	} else {
		if len(p.list) >= pollsMax {
			return nil, fmt.Errorf("At most %d polls and quizzes.", pollsMax)
		}
		used := map[int]bool{}
		for _, x := range p.list {
			used[x.Slot] = true
		}
		slot := -1
		for i := 0; i < pollSlots; i++ {
			if !used[i] {
				slot = i
				break
			}
		}
		if slot < 0 {
			return nil, errors.New("No room for another poll.")
		}
		e = &pollEntry{ID: randomHex(8), Slot: slot, When: p.now(), Draft: len(draft) > 0 && draft[0]}
		p.list = append(p.list, e)
	}
	e.Kind, e.Title, e.Questions = kind, title, qs
	return e, p.save()
}

// setDraft takes a poll out of the town (kept) or puts it back.
func (p *polls) setDraft(id string, draft bool) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, x := range p.list {
		if x.ID == id {
			x.Draft = draft
			if !draft {
				x.When = p.now()
			}
			p.save()
			return true
		}
	}
	return false
}

func (p *polls) remove(id string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	for i, x := range p.list {
		if x.ID == id {
			p.list = append(p.list[:i], p.list[i+1:]...)
			p.save()
			return true
		}
	}
	return false
}

func (p *polls) reset(id string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, x := range p.list {
		if x.ID == id {
			x.Votes, x.Scores = nil, nil
			p.save()
			return true
		}
	}
	return false
}

// vote: an answer channel from a MiSTer (voter: its player's name and
// address). A poll keeps the latest answer per voter, a quiz the best score.
func (p *polls) vote(ch int, name, addr string) (string, error) {
	if ch < pollFirst || ch >= pollFirst+pollSlots*16 {
		return "", errors.New("not an answer channel")
	}
	slot, v := (ch-pollFirst)/16, (ch-pollFirst)%16
	voter := name + "@" + addr
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, e := range p.list {
		if e.Slot != slot {
			continue
		}
		if live, err := p.liveVote(slot, v, name, voter); live {
			return "the live quiz " + e.Title, err
		}
		switch e.Kind {
		case "poll":
			if v >= len(e.Questions[0].Answers) {
				return "", errors.New("no such answer")
			}
			if e.Votes == nil {
				e.Votes = map[string]int{}
			}
			e.Votes[voter] = v
		default:
			if v > len(e.Questions) {
				return "", errors.New("score out of range")
			}
			if e.Scores == nil {
				e.Scores = map[string]pollScore{}
			}
			if old, seen := e.Scores[voter]; !seen || v > old.Score {
				e.Scores[voter] = pollScore{name, v, p.now()}
			}
		}
		return e.Title, p.save()
	}
	return "", errors.New("no poll on that channel")
}

// pollView: what the admin page and the viewer show of one.
type pollView struct {
	pollEntry
	Counts []int // a poll's votes per answer
	Pct    []int
	Total  int
	Top    []pollScore // a quiz's best, highest first
	Text   string      // the questions as written
	Date   string
}

func (e *pollEntry) view() pollView {
	v := pollView{pollEntry: *e, Text: pollText(e.Questions), Date: e.When.Format("2006-01-02")}
	if e.Kind == "poll" {
		v.Counts = make([]int, len(e.Questions[0].Answers))
		for _, a := range e.Votes {
			if a >= 0 && a < len(v.Counts) {
				v.Counts[a]++
				v.Total++
			}
		}
		v.Pct = make([]int, len(v.Counts))
		for i, c := range v.Counts {
			if v.Total > 0 {
				v.Pct[i] = (c*100 + v.Total/2) / v.Total
			}
		}
	} else {
		for _, s := range e.Scores {
			v.Top = append(v.Top, s)
		}
		sort.Slice(v.Top, func(i, j int) bool {
			if v.Top[i].Score != v.Top[j].Score {
				return v.Top[i].Score > v.Top[j].Score
			}
			return v.Top[i].When.Before(v.Top[j].When)
		})
		v.Total = len(v.Top)
	}
	return v
}

func (p *polls) all() []pollView {
	p.mu.Lock()
	defer p.mu.Unlock()
	var out []pollView
	for _, e := range p.list {
		out = append(out, e.view())
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].When.After(out[j].When) })
	return out
}

// listing: a building's list of polls and quizzes.
func (p *polls) listing() []listEntry {
	var out []listEntry
	if e := p.liveEntry(); e != nil {
		out = append(out, *e)
	}
	for _, v := range p.all() {
		if len(out) == listMax {
			break
		}
		if v.Draft {
			continue
		}
		v := v
		desc := v.Questions[0].Text
		if v.Kind == "quiz" {
			desc = fmt.Sprintf("A quiz: %d questions. Answer with A, B, X and Y.", len(v.Questions))
		} else if v.Total > 0 {
			desc = fmt.Sprintf("%s (%d votes so far)", desc, v.Total)
		}
		out = append(out, listEntry{Name: v.Title, Text: desc, Room: nil, View: &viewDoc{Title: v.Title, Poll: &v}})
	}
	return out
}

// pollFile: the viewer with a poll or quiz. The document ($2A00): "NPD3",
// the number of questions, the mode (2 poll, 3 quiz), 2 bytes 0, the first
// answer channel (16 bits), the first line after the questions (a poll: its
// votes; a quiz: the best scores) and their count, 3 bytes 0; then per
// question 20 bytes: its first line and lines, the number of answers, each
// answer's line (4 x 16 bits), the right answer (a quiz), each answer's share
// in percent (a poll), 3 bytes 0. The text: the cover (its title), then per
// question its lines and one line per answer.
func pollFile(v *pollView, now time.Time) ([]bsxPart, int) {
	img := make([]byte, len(bsxViewer))
	copy(img, bsxViewer)
	doc := make([]byte, viewText-viewDocOff)
	copy(doc, "NPD3")
	doc[4] = byte(len(v.Questions))
	doc[5] = 2
	if v.Kind == "quiz" {
		doc[5] = 3
	}
	binary.LittleEndian.PutUint16(doc[8:], uint16(pollFirst+v.Slot*16))
	attrs := []byte{1, 0}
	lines := []string{firstLine(v.Title), ""}
	for i, q := range v.Questions {
		r := doc[16+i*20:]
		ql := viewWrap(viewChars(q.Text), viewCols)
		if len(ql) > 5 {
			ql = ql[:5]
		}
		binary.LittleEndian.PutUint16(r[0:], uint16(len(lines)))
		r[2] = byte(len(ql))
		for _, l := range ql {
			attrs, lines = append(attrs, 1), append(lines, l)
		}
		r[3] = byte(len(q.Answers))
		for j, a := range q.Answers {
			binary.LittleEndian.PutUint16(r[4+j*2:], uint16(len(lines)))
			al := viewChars(a)
			if len(al) > pollAnswerMax {
				al = al[:pollAnswerMax]
			}
			attrs, lines = append(attrs, 0), append(lines, al)
		}
		if q.Correct >= 0 {
			r[12] = byte(q.Correct)
		}
		for j := range q.Answers {
			if v.Kind == "poll" && j < len(v.Pct) {
				r[13+j] = byte(v.Pct[j])
			}
		}
	}
	binary.LittleEndian.PutUint16(doc[10:], uint16(len(lines)))
	if v.Kind == "poll" {
		s := fmt.Sprintf("%d votes so far.", v.Total)
		if v.Total == 1 {
			s = "1 vote so far."
		}
		attrs, lines = append(attrs, 0), append(lines, s)
	} else {
		if len(v.Top) == 0 {
			attrs, lines = append(attrs, 0), append(lines, "Be the first on the list!")
		}
		for i, s := range v.Top {
			if i == pollTop {
				break
			}
			l := fmt.Sprintf("%d. %s", i+1, viewChars(s.Name))
			score := fmt.Sprintf("%d/%d", s.Score, len(v.Questions))
			for len(l)+len(score) < 24 {
				l += " "
			}
			attrs, lines = append(attrs, 0), append(lines, l+score)
		}
	}
	doc[12] = byte(len(lines) - int(binary.LittleEndian.Uint16(doc[10:])))
	text := []byte("NPTV")
	text = append(text, byte(len(lines)), byte(len(lines)>>8))
	for i, l := range lines {
		text = append(text, attrs[i])
		text = append(text, padText([]byte(l), viewCols)...)
		for j := len(text) - viewCols; j < len(text); j++ {
			if text[j] == 0 {
				text[j] = ' '
			}
		}
	}
	copy(img[viewDocOff:], doc)
	copy(img[viewText:], text)
	bsxProgramHeader(img, v.Title, now)
	return viewParts(img, len(text)), len(img)
}

// voteHandler serves POST /bsx/vote?key=<key>&ch=<channel>&name=<player>.
func (p *polls) voteHandler(ok func(http.ResponseWriter, *http.Request) bool) http.HandlerFunc {
	return func(w http.ResponseWriter, q *http.Request) {
		if q.Method != http.MethodPost {
			http.Error(w, "POST only", http.StatusMethodNotAllowed)
			return
		}
		if !ok(w, q) {
			return
		}
		ip := clientIP(q.RemoteAddr)
		// one a second per member card, or per address without one (limits.go):
		// MiSTers behind one router do not hold each other back
		who := whoKey(playerCard(p.members, q), ip)
		p.mu.Lock()
		if t, seen := p.last[who]; seen && p.now().Sub(t) < time.Second {
			p.mu.Unlock()
			http.Error(w, "too fast", http.StatusTooManyRequests)
			return
		}
		p.last[who] = p.now()
		pruneTimes(p.last, p.now(), 2*time.Second) // (a full table: the old ones go, never all at once)
		p.mu.Unlock()
		ch, err := strconv.Atoi(q.FormValue("ch"))
		if err != nil {
			http.Error(w, "no channel", http.StatusBadRequest)
			return
		}
		name, allowed := playerName(p.members, q)
		if !allowed {
			http.Error(w, "members only: this server needs a member card", http.StatusForbidden)
			return
		}
		if name == "" {
			name = "Someone"
		}
		var title string
		if isDuelChannel(ch) && p.duel != nil {
			what, err := p.duel.command(name+"@"+ip, name, ch)
			if err != nil {
				http.Error(w, err.Error(), http.StatusConflict)
				return
			}
			log.Printf("http %s: duel: %s", q.RemoteAddr, what)
			fmt.Fprintln(w, "ok")
			return
		}
		if isBattleChannel(ch) && p.battle != nil {
			what, err := p.battle.command(name+"@"+ip, name, ch)
			if err != nil {
				http.Error(w, err.Error(), http.StatusConflict)
				return
			}
			log.Printf("http %s: fight: %s", q.RemoteAddr, what)
			fmt.Fprintln(w, "ok")
			return
		}
		if ch >= boardNew && ch < battleAct && p.board != nil {
			what, err := p.board.act(ch, name, p.boardGames())
			if err != nil {
				http.Error(w, err.Error(), http.StatusNotFound)
				return
			}
			log.Printf("http %s: board: %s %s", q.RemoteAddr, name, what)
			fmt.Fprintln(w, "ok")
			return
		}
		title, err = p.vote(ch, name, ip)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		log.Printf("http %s: %s answered %s (channel %04X)", q.RemoteAddr, name, title, ch)
		fmt.Fprintln(w, "ok")
	}
}
