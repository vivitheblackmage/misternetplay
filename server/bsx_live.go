package main

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// The live quiz (ROADMAP 6K I6, like St.GIGA's Satella-Q): the admin page
// starts a quiz live, now or in some minutes; everyone in the viewer gets the
// same question at the same time and answers with A, B, X and Y (the answer
// channel, as a quiz's: Main sends it to /bsx/vote). A right answer gives 500
// to 1000 points, more the faster; after each question the right answer, the
// points and the ranking show for a while; at the end the final ranking.
// The viewer reads the state on the live channel (liveChannel): Main fetches
// it from /bsx/ch four times a second with the player's name, so the state
// carries that player's points, place and answer.
const (
	liveChannel  = 0x3F40 // in Main's fast range, fetched again and again (Main: $3F40-$3F4F)
	liveReveal   = 8 * time.Second
	liveSeen     = 6 * time.Second // a player counts while Main fetches the state
	liveTopLines = 8
)

const (
	liveLobby    = 0
	liveQuestion = 1
	liveAnswer   = 2 // the right answer and the ranking
	liveEnd      = 3
	liveNone     = 4 // no live quiz
)

type liveAnswerAt struct {
	Answer int       `json:"answer"`
	At     time.Time `json:"at"`
	Points int       `json:"points"`
}

type livePlayer struct {
	Name    string                `json:"name"`
	Points  int                   `json:"points"`
	Seen    time.Time             `json:"seen"`
	Answers map[int]*liveAnswerAt `json:"answers,omitempty"` // question -> answer
}

type liveRun struct {
	QuizID  string                 `json:"quiz"`
	Start   time.Time              `json:"start"`
	Seconds int                    `json:"seconds"`        // a question
	Players map[string]*livePlayer `json:"players"`        // voter (name@address)
	Told    bool                   `json:"told,omitempty"` // the winner is on the news line
}

// tellWinner: the winner of a run that ended on the news line, once (locked).
func (p *polls) tellWinner(r *liveRun, e *pollEntry, st int) {
	if st != liveEnd || r.Told {
		return
	}
	r.Told = true
	if top := r.ranking(); len(top) > 0 && top[0].Points > 0 {
		p.ticker.add(fmt.Sprintf("%s won the live quiz %s with %d points!", top[0].Name, e.Title, top[0].Points))
	}
	p.saveLive()
}

// liveState: where a run is at t: the state, the question, the time left
// in it and its length.
func (r *liveRun) state(t time.Time, n int) (state, q int, left, length time.Duration) {
	if t.Before(r.Start) {
		return liveLobby, 0, r.Start.Sub(t), 0
	}
	per := time.Duration(r.Seconds)*time.Second + liveReveal
	d := t.Sub(r.Start)
	q = int(d / per)
	if q >= n {
		return liveEnd, n - 1, 0, 0
	}
	in := d - time.Duration(q)*per
	ask := time.Duration(r.Seconds) * time.Second
	if in < ask {
		return liveQuestion, q, ask - in, ask
	}
	return liveAnswer, q, per - in, liveReveal
}

// liveRanking: the players by points (the earlier seen first on a tie).
func (r *liveRun) ranking() []*livePlayer {
	var out []*livePlayer
	for _, p := range r.Players {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Points != out[j].Points {
			return out[i].Points > out[j].Points
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// goLive starts a quiz live after delay with seconds a question.
func (p *polls) goLive(id string, delay time.Duration, seconds int) error {
	if seconds < 5 || seconds > 60 {
		return errors.New("5 to 60 seconds a question.")
	}
	if delay < 0 || delay > 24*time.Hour {
		return errors.New("Start within a day.")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, e := range p.list {
		if e.ID == id {
			if e.Kind != "quiz" {
				return errors.New("Only a quiz can go live.")
			}
			p.live = &liveRun{QuizID: id, Start: p.now().Add(delay).Truncate(time.Second), Seconds: seconds, Players: map[string]*livePlayer{}}
			return p.saveLive()
		}
	}
	return errors.New("That quiz is gone.")
}

func (p *polls) stopLive() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	had := p.live != nil
	p.live = nil
	p.saveLive()
	return had
}

// saveLive keeps the run in bsx/live.json (a server started again goes on;
// locked).
func (p *polls) saveLive() error {
	path := filepath.Join(p.dir, "live.json")
	if p.live == nil {
		removeDoc(path)
		return nil
	}
	b, _ := json.Marshal(p.live)
	return writeDoc(path, b)
}

// liveQuiz: the run and its quiz (nil when none; locked).
func (p *polls) liveQuiz() (*liveRun, *pollEntry) {
	if p.live == nil {
		return nil, nil
	}
	for _, e := range p.list {
		if e.ID == p.live.QuizID {
			return p.live, e
		}
	}
	return nil, nil
}

// liveVote: an answer on the live quiz's channels (locked); false: not live.
func (p *polls) liveVote(slot, v int, name, voter string) (bool, error) {
	r, e := p.liveQuiz()
	if r == nil || e.Slot != slot {
		return false, nil
	}
	now := p.now()
	st, q, left, length := r.state(now, len(e.Questions))
	if st != liveQuestion {
		return true, errors.New("not asking now")
	}
	if v >= len(e.Questions[q].Answers) {
		return true, errors.New("no such answer")
	}
	pl := r.player(voter, name, now)
	if pl.Answers[q] != nil {
		return true, nil // the first answer counts
	}
	a := &liveAnswerAt{Answer: v, At: now}
	if v == e.Questions[q].Correct {
		a.Points = 500 + int(500*left/length)
		pl.Points += a.Points
	}
	pl.Answers[q] = a
	return true, p.saveLive()
}

func (r *liveRun) player(voter, name string, now time.Time) *livePlayer {
	pl := r.Players[voter]
	if pl == nil {
		pl = &livePlayer{Name: name, Answers: map[int]*liveAnswerAt{}}
		r.Players[voter] = pl
	}
	pl.Seen = now
	return pl
}

// livePacket: the state for one player (name and address; "" for nobody):
//
//	0   "NPLQ"
//	4   the state (0 waiting, 1 a question, 2 its answer, 3 the end, 4 none)
//	5   the question (0..), 6 the questions, 7 seconds left, 8 the state's
//	    seconds (the timer bar; waiting: 7 the seconds and 8 the minutes
//	    left), 9 the right answer ($FF while asking), 10 the answers, 11 the
//	    players
//	12  the player's points (16 bits), 14 place (0: none), 15 the answer to
//	    this question ($FF: none), 16 its points (16 bits), 18 a counter that
//	    changes with the state (16 bits)
//	20  15 lines of 28 characters: the question (3), the answers (4), the
//	    ranking (8: "1. Name ... 4200")
func (p *polls) livePacket(name, addr string) []byte {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]byte, 20+15*28)
	copy(out, "NPLQ")
	for i := 20; i < len(out); i++ {
		out[i] = ' '
	}
	line := func(i int, s string) {
		s = viewChars(s)
		if len(s) > 28 {
			s = s[:28]
		}
		copy(out[20+i*28:], s)
	}
	r, e := p.liveQuiz()
	if r == nil {
		out[4] = liveNone
		return out
	}
	now := p.now()
	st, q, left, length := r.state(now, len(e.Questions))
	p.tellWinner(r, e, st)
	voter := name + "@" + addr
	var me *livePlayer
	if name != "" {
		me = r.player(voter, name, now)
	}
	out[4], out[5], out[6] = byte(st), byte(q), byte(len(e.Questions))
	secs := int((left + time.Second - 1) / time.Second)
	out[7] = byte(min(secs, 255))
	out[8] = byte(min(int(length/time.Second), 255))
	if st == liveLobby {
		out[7], out[8] = byte(secs%60), byte(min(secs/60, 255)) // waiting: seconds and minutes
	}
	out[9] = 0xFF
	players := 0
	for _, pl := range r.Players {
		if now.Sub(pl.Seen) < liveSeen || pl.Points > 0 || len(pl.Answers) > 0 {
			players++
		}
	}
	out[11] = byte(min(players, 255))
	qq := e.Questions[q]
	if st == liveQuestion || st == liveAnswer {
		ql := viewWrap(viewChars(qq.Text), viewCols)
		for i := 0; i < 3 && i < len(ql); i++ {
			copy(out[20+i*28:], ql[i])
		}
		out[10] = byte(len(qq.Answers))
		for j, a := range qq.Answers {
			line(3+j, a)
		}
		if st == liveAnswer {
			out[9] = byte(qq.Correct)
		}
	}
	out[15] = 0xFF
	rank := r.ranking()
	if me != nil {
		binary.LittleEndian.PutUint16(out[12:], uint16(min(me.Points, 65535)))
		for i, pl := range rank {
			if pl == me {
				out[14] = byte(min(i+1, 255))
			}
		}
		if a := me.Answers[q]; a != nil && (st == liveQuestion || st == liveAnswer) {
			out[15] = byte(a.Answer)
			binary.LittleEndian.PutUint16(out[16:], uint16(a.Points))
		}
	}
	shown := 0
	for i, pl := range rank {
		if shown == liveTopLines {
			break
		}
		if pl.Points == 0 && st != liveEnd && st != liveAnswer {
			continue
		}
		l := fmt.Sprintf("%d. %s", i+1, viewChars(pl.Name))
		pts := fmt.Sprint(pl.Points)
		for len(l)+len(pts) < 26 {
			l += " "
		}
		copy(out[20+(7+shown)*28:], l+pts)
		shown++
	}
	binary.LittleEndian.PutUint16(out[18:], uint16(st*64+q))
	return out
}

// liveEntry: the live quiz's line in the town's polls list (nil: none, or
// over for a while).
func (p *polls) liveEntry() *listEntry {
	p.mu.Lock()
	defer p.mu.Unlock()
	r, e := p.liveQuiz()
	if r == nil {
		return nil
	}
	now := p.now()
	st, _, _, _ := r.state(now, len(e.Questions))
	p.tellWinner(r, e, st)
	per := time.Duration(r.Seconds)*time.Second + liveReveal
	if st == liveEnd && now.Sub(r.Start.Add(time.Duration(len(e.Questions))*per)) > 30*time.Minute {
		return nil
	}
	desc := "Running now: join in! Answer with A, B, X and Y."
	switch st {
	case liveLobby:
		desc = fmt.Sprintf("Starts at %s: be there! %d questions, answer with A, B, X and Y.", r.Start.Format("15:04"), len(e.Questions))
	case liveEnd:
		desc = "It is over: see who won."
	}
	return &listEntry{Name: "LIVE: " + e.Title, Text: desc, Room: nil, View: &viewDoc{Title: e.Title, Live: &liveDoc{Title: e.Title, Slot: e.Slot}}}
}

// liveDoc: the viewer in live mode (its questions come on the live channel).
type liveDoc struct {
	Title string
	Slot  int
}

// liveFile: the viewer for the live quiz. The document: "NPD3", 0, the mode
// 4, 2 bytes, the live channel (16 bits), the first answer channel (16
// bits); the text: the cover (its title).
func liveFile(d *liveDoc, now time.Time) ([]bsxPart, int) {
	img := make([]byte, len(bsxViewer))
	copy(img, bsxViewer)
	doc := make([]byte, viewText-viewDocOff)
	copy(doc, "NPD3")
	doc[5] = 4
	binary.LittleEndian.PutUint16(doc[8:], liveChannel)
	binary.LittleEndian.PutUint16(doc[10:], uint16(pollFirst+d.Slot*16))
	text := []byte("NPTV")
	text = append(text, 2, 0)
	for _, l := range []string{firstLine(d.Title), ""} {
		text = append(text, 1)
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
	bsxProgramHeader(img, "Live: "+d.Title, now)
	return viewParts(img, len(text)), len(img)
}

// liveStatus: the run for the admin page.
type liveStatus struct {
	On       bool
	Title    string
	State    string
	Question int
	Of       int
	Left     int
	Start    string
	Players  int
	Ranking  []livePlayer
}

func (p *polls) liveStatus() liveStatus {
	p.mu.Lock()
	defer p.mu.Unlock()
	r, e := p.liveQuiz()
	if r == nil {
		return liveStatus{}
	}
	now := p.now()
	st, q, left, _ := r.state(now, len(e.Questions))
	s := liveStatus{On: true, Title: e.Title, Question: q + 1, Of: len(e.Questions), Left: int(left / time.Second), Start: r.Start.Format("15:04:05")}
	s.State = []string{"Waiting to start", "Asking", "Showing the answer", "Over"}[st]
	for _, pl := range r.ranking() {
		s.Ranking = append(s.Ranking, *pl)
	}
	s.Players = len(s.Ranking)
	return s
}

// liveLines: a status in words (the log, tests).
func (s liveStatus) String() string {
	if !s.On {
		return "no live quiz"
	}
	var names []string
	for _, pl := range s.Ranking {
		names = append(names, fmt.Sprintf("%s %d", pl.Name, pl.Points))
	}
	return fmt.Sprintf("%s: %s, question %d/%d, %d s; %s", s.Title, s.State, s.Question, s.Of, s.Left, strings.Join(names, ", "))
}
