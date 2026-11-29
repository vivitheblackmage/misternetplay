package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// The boss rush (ROADMAP E5c, research/bossfight-nivaer.md; the user
// 2026-11-28: "kör resten"): a boss event of several bosses in a row, all
// on its level and HP. When one falls the next comes at once (the fight
// keeps its players, who get a quarter of their HP and MP back); the last
// one's fall is the rush's victory. A run starts with the first blow and
// scores 1000 a boss felled, less 2 a second from its start to the last
// boss that fell; its players keep their best score in the ranking (with
// member cards only the members': no one takes another's place with a
// name).

// rushStage: one boss of a rush: its name, look and mechanics (a preset; Def
// its own, the first's from the admin's JSON).
type rushStage struct {
	Name string   `json:"name"`
	Art  string   `json:"art,omitempty"`
	Mech string   `json:"mech,omitempty"`
	Def  *bossDef `json:"def,omitempty"`
	Own  string   `json:"own,omitempty"` // one of the library (its music)
}

const (
	rushMax       = 5                // bosses in a rush at most
	rushPause     = 12 * time.Second // the next boss's first move after the last one fell
	rushBoss      = 1000             // the score of a boss felled
	rushPerSecond = 2                // less a second
	rushRunsMax   = 200              // runs kept
)

// rushKinds: the bosses a rush can go on with (the drawn ones, their own
// mechanics).
var rushKinds = []struct{ Key, Name string }{
	{"seraph", "Seraph Vorn"},
	{"abyssal", "Abyssal Throne"},
}

func rushKind(key string) (rushStage, bool) {
	for _, k := range rushKinds {
		if k.Key == key {
			return rushStage{Name: k.Name, Art: k.Key, Mech: k.Key}, true
		}
	}
	return rushStage{}, false
}

// rushKind: a drawn boss, or one of the library ("own:<key>": its name,
// look and mechanics as they are now).
func (b *boss) rushKind(key string) (rushStage, bool) {
	if k, ok := strings.CutPrefix(key, "own:"); ok {
		o, ok := b.own(k)
		if !ok {
			return rushStage{}, false
		}
		d, err := o.def()
		if err != nil {
			return rushStage{}, false
		}
		return rushStage{Name: o.Name, Art: key, Mech: "custom", Def: d, Own: k}, true
	}
	return rushKind(key)
}

// rushChoices: the bosses a rush can go on with, the library's after the
// drawn ones.
func (b *boss) rushChoices() []struct{ Key, Name string } {
	l := append([]struct{ Key, Name string }(nil), rushKinds...)
	for _, o := range b.ownList() {
		l = append(l, struct{ Key, Name string }{"own:" + o.Key, o.Name})
	}
	return l
}

// rush: the event is a boss rush.
func (e *bossEvent) rush() bool { return e != nil && len(e.Rush) > 1 }

// stageDef: stage k's mechanics.
func (e *bossEvent) stageDef(k int) *bossDef {
	st := e.Rush[k]
	switch {
	case st.Def != nil:
		return st.Def
	case st.Mech == "" || st.Mech == "classic":
		return classicDef(e.Weak)
	}
	return bossPreset(st.Mech)
}

// setRush: the event goes on with these bosses after the one it is
// (rushKinds' keys; none: a boss alone again). The first is as it is now.
func (b *boss) setRush(keys []string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	e := b.Ev
	if e == nil {
		return fmt.Errorf("There is no boss.")
	}
	var then []rushStage
	for _, k := range keys {
		if k = strings.TrimSpace(k); k == "" {
			continue
		}
		st, ok := b.rushKind(k)
		if !ok {
			return fmt.Errorf("No such boss for a rush: %s.", k)
		}
		then = append(then, st)
	}
	if len(then) == 0 {
		e.Rush, e.Stage = nil, 0
		return b.save()
	}
	if len(then)+1 > rushMax {
		return fmt.Errorf("A rush of %d bosses at most.", rushMax)
	}
	first := rushStage{Name: e.Name, Art: e.Art, Mech: e.Mech, Own: e.Own}
	if e.Mech == "custom" {
		first.Def = e.Def
	}
	e.Rush, e.Stage, e.RunAt = append([]rushStage{first}, then...), 0, time.Time{}
	return b.save()
}

// keepStage: the admin changed the boss now (its look or mechanics): so is
// its stage in the rush, for when it comes back (locked).
func (b *boss) keepStage() {
	e := b.Ev
	if !e.rush() || e.Stage >= len(e.Rush) {
		return
	}
	st := rushStage{Name: e.Name, Art: e.Art, Mech: e.Mech, Own: e.Own}
	if e.Mech == "custom" {
		st.Def = e.Def
	}
	e.Rush[e.Stage] = st
}

// applyStage: stage k of the rush is the boss now, all its HP (locked).
func (b *boss) applyStage(k int) {
	e := b.Ev
	st := e.Rush[k]
	e.Stage, e.Name, e.Art, e.Mech, e.Own = k, st.Name, st.Art, st.Mech, st.Own
	e.Def = nil
	if st.Def != nil || st.Mech != "" && st.Mech != "classic" {
		e.Def = e.stageDef(k)
	}
	e.Left, e.Found, e.Fired = e.HP, nil, nil
}

// rushFell: the rush's boss fell (locked): the next one, or the rush won.
// true: there is a next one.
func (b *boss) rushFell(name string, now time.Time) bool {
	e := b.Ev
	if !e.rush() || e.Stage+1 >= len(e.Rush) {
		return false
	}
	was := e.Name
	b.applyStage(e.Stage + 1)
	e.Fell = now
	b.ticker.add(fmt.Sprintf("%s fell to %s! Next in the boss rush: %s (%d of %d).", was, name, e.Name, e.Stage+1, len(e.Rush)))
	return true
}

// rushRun: a run of a rush: when, which, how far, how long, its score and
// its players (as their records name them; key: the record's key).
type rushRun struct {
	At     time.Time `json:"at"`
	Rush   string    `json:"rush"` // its first boss's name
	Level  int       `json:"level"`
	Bosses int       `json:"bosses"` // felled
	Of     int       `json:"of"`
	Secs   int       `json:"secs"`
	Score  int       `json:"score"`
	Who    []string  `json:"who"`
	Keys   []string  `json:"keys"`
}

func rushScore(bosses, secs int) int {
	return max(0, bosses*rushBoss-secs*rushPerSecond)
}

// rushEnd: the rush is over (locked; won: its last boss fell): its run in
// the ranking, when it was fought.
func (b *boss) rushEnd(now time.Time, won bool) {
	e := b.Ev
	if !e.rush() || e.RunAt.IsZero() {
		return
	}
	run := rushRun{At: e.RunAt, Rush: e.Rush[0].Name, Level: e.level(), Bosses: e.Stage, Of: len(e.Rush)}
	last := e.Fell
	if won {
		run.Bosses, last = len(e.Rush), now
	}
	if run.Bosses > 0 {
		run.Secs = int(last.Sub(e.RunAt) / time.Second)
	}
	run.Score = rushScore(run.Bosses, run.Secs)
	names := make([]string, 0, len(e.RunBy))
	for n := range e.RunBy {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		key, member := n, false
		if b.arm != nil {
			key, member = b.arm.keyOf(n)
		}
		if b.arm != nil && b.arm.ownerOf != nil && !member {
			continue // (members only)
		}
		run.Who, run.Keys = append(run.Who, n), append(run.Keys, key)
	}
	e.RunAt = time.Time{}
	if len(run.Who) == 0 {
		return
	}
	runs := b.runs()
	runs = append(runs, run)
	if len(runs) > rushRunsMax {
		runs = runs[len(runs)-rushRunsMax:]
	}
	raw, _ := json.MarshalIndent(runs, "", "  ")
	os.MkdirAll(b.dir, dirPerm)
	writeDoc(filepath.Join(b.dir, "rush.json"), append(raw, '\n'))
	if b.ticker != nil {
		b.ticker.add(fmt.Sprintf("Boss rush: %s felled %d of %d, score %d.", strings.Join(run.Who, ", "), run.Bosses, run.Of, run.Score))
	}
}

// runs: the rush runs kept, oldest first.
func (b *boss) runs() []rushRun {
	var runs []rushRun
	readDoc(filepath.Join(b.dir, "rush.json"), func(raw []byte) error { return json.Unmarshal(raw, &runs) })
	return runs
}

// rushRank: a player's best run.
type rushRank struct {
	Name   string
	Score  int
	Bosses int
	Of     int
	Secs   int
	At     time.Time
	Rush   string
}

// ranking: each player's best run, the best first (then the earliest).
func (b *boss) ranking() []rushRank {
	best := map[string]rushRank{}
	for _, r := range b.runs() {
		for i, k := range r.Keys {
			if o, ok := best[k]; !ok || r.Score > o.Score {
				best[k] = rushRank{Name: r.Who[i], Score: r.Score, Bosses: r.Bosses, Of: r.Of, Secs: r.Secs, At: r.At, Rush: r.Rush}
			}
		}
	}
	out := make([]rushRank, 0, len(best))
	for k, v := range best {
		if b.arm != nil { // a member's name as they go by now
			if r, ok := b.arm.peekKey(k); ok && r.Name != "" {
				v.Name = r.Name
			}
		}
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		if !out[i].At.Equal(out[j].At) {
			return out[i].At.Before(out[j].At)
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// clearRanking: the runs forgotten.
func (b *boss) clearRanking() error {
	removeDoc(filepath.Join(b.dir, "rush.json"))
	return nil
}

func mmss(secs int) string { return fmt.Sprintf("%d:%02d", secs/60, secs%60) }

// rushList: the building's list "rush": the rush now (if any) and the
// ranking as a page.
func (b *boss) rushList() []listEntry {
	rank := b.ranking()
	body := []string{fmt.Sprintf("A boss rush is several bosses in a row. Each one felled scores %d, less %d a second from the first blow to the last boss that fell.", rushBoss, rushPerSecond)}
	if e, ph, _ := b.snapshot(); e.rush() && (ph == "coming" || ph == "here") {
		names := make([]string, len(e.Rush))
		for i, st := range e.Rush {
			names[i] = st.Name
		}
		when := "Now: boss " + fmt.Sprint(e.Stage+1) + " of " + fmt.Sprint(len(e.Rush)) + "."
		if ph == "coming" {
			when = "It comes " + bossWhen(e.Start) + "."
		}
		body = append(body, "", fmt.Sprintf("The rush: %s, on level %d. %s", strings.Join(names, ", "), e.level(), when))
	}
	body = append(body, "", "Best runs:")
	if len(rank) == 0 {
		body = append(body, "None yet.")
	}
	for i, r := range rank {
		if i == 20 {
			break
		}
		body = append(body, fmt.Sprintf("%d. %s %d (%d of %d, %s)", i+1, r.Name, r.Score, r.Bosses, r.Of, mmss(r.Secs)))
	}
	text := "Several bosses in a row: the best runs."
	if len(rank) > 0 {
		text = fmt.Sprintf("Best: %s %d.", rank[0].Name, rank[0].Score)
	}
	return []listEntry{{Name: "BOSS RUSH: best runs", Text: text, View: &viewDoc{Title: "Boss rush", Head: "Boss rush", Body: strings.Join(body, "\n"), Key: fmt.Sprintf("rush:%d", len(b.runs()))}}}
}
