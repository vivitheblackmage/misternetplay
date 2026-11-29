package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The boss event (ROADMAP 6 E): the admin sets a boss (a name, its HP, when
// it comes and for how many hours, a picture if wanted). While it is in town
// every netplay session hits it: each player in a running session takes one
// HP a minute (bossTick), and a new high-score record takes bossRecordHit.
// Defeated before its time is up, or it escapes. The town shows it with
// {boss} and a building's list "boss" (the viewer: its picture, HP bar and
// who hit it most); the news line tells when it comes, falls or escapes.
// Kept in bsx/boss.json (its picture bsx/boss.a.bin).
const (
	bossTick      = time.Minute
	bossRecordHit = 25
	bossBarCells  = 26
)

type bossEvent struct {
	Name     string          `json:"name"`
	HP       int             `json:"hp"`
	Left     int             `json:"left"`
	Start    time.Time       `json:"start"`
	End      time.Time       `json:"end"`
	Hits     map[string]int  `json:"hits"` // player -> HP taken off
	Told     bool            `json:"told,omitempty"`
	Done     string          `json:"done,omitempty"` // "defeated" or "escaped"
	Finisher string          `json:"finisher,omitempty"`
	DoneAt   time.Time       `json:"done_at,omitempty"`
	FirstAt  time.Time       `json:"first_at,omitempty"` // its fight's first blow (the victory's time)
	Rev      int             `json:"rev"`                // the picture's version
	Power    int             `json:"power,omitempty"`    // in its fight: 1 weak, 2 (0) normal, 3 strong
	Pace     int             `json:"pace,omitempty"`     // its moves' pace: 1 calm, 2 (0) normal, 3 hectic
	Weak     int             `json:"weak,omitempty"`     // its weakness: cmdFire, cmdIce, cmdBolt (bsx_battle.go), 0 none
	Art      string          `json:"art,omitempty"`      // its look in the fight: bossArts, "" its picture (or the seraph)
	Mech     string          `json:"mech,omitempty"`     // its mechanics: a preset (bossPresetOrder) or "custom"; "" classic
	Def      *bossDef        `json:"def,omitempty"`      // its mechanics (bsx_bossdef.go); nil: the classic ones
	Found    []bossFound     `json:"found,omitempty"`    // its secrets the players found
	Fired    []string        `json:"fired,omitempty"`    // its triggers that went off
	Repeat   string          `json:"repeat,omitempty"`   // it comes back: "daily", "weekly" ("" once)
	Level    int             `json:"level,omitempty"`    // its level, 1-99 (0: bossLevelFirst; bsx_levels.go)
	Even     int             `json:"even,omitempty"`     // everyone fights it on this level (0: their own)
	Hide     bool            `json:"hide,omitempty"`     // its secrets hidden again each time it comes
	Rush     []rushStage     `json:"rush,omitempty"`     // a boss rush: its bosses in order, the first as it came (bsx_rush.go)
	Stage    int             `json:"stage,omitempty"`    //   the one now (0 the first)
	RunAt    time.Time       `json:"run_at,omitempty"`   //   its run's first blow (zero: not yet)
	Fell     time.Time       `json:"fell,omitempty"`     //   when the last boss fell
	RunBy    map[string]bool `json:"run_by,omitempty"`   //   who is in the run (a blow or into the fight)
	Own      string          `json:"own,omitempty"`      // one of the library it is (bsx_ownboss.go): its music
}

// bossRepeats: how a boss may come back, for the admin page.
var bossRepeats = []struct{ Key, Label string }{{"", "Once"}, {"daily", "Every day"}, {"weekly", "Every week"}}

// bossBack: after a defeat or an escape a repeating boss waits this long
// (the victory shown a while), and the end of its time, before its next
// coming is set.
const bossBack = 10 * time.Minute

// next: when a repeating boss comes next after now: its start a day or a
// week on at a time (the broadcast's clock: the same hour), zero when it
// does not come back.
func (e *bossEvent) next(now time.Time) time.Time {
	days := map[string]int{"daily": 1, "weekly": 7}[e.Repeat]
	if days == 0 {
		return time.Time{}
	}
	t := e.Start.In(broadcastZone())
	for k := 1; k < 10000; k++ {
		if n := t.AddDate(0, 0, days*k); n.After(now) && !n.Before(e.End) {
			return n
		}
	}
	return time.Time{}
}

// comeBack (locked): the event again from start (the same boss, all its HP,
// its fight and hitters new; found secrets kept unless hide), as long as it
// was.
func (b *boss) comeBack(start time.Time, length time.Duration, hide bool) {
	e := b.Ev
	start = start.Truncate(time.Minute)
	e.Start, e.End, e.Left = start, start.Add(length), e.HP
	e.Hits, e.Told, e.Done, e.Finisher, e.DoneAt, e.Fired, e.FirstAt = map[string]int{}, false, "", "", time.Time{}, nil, time.Time{}
	if hide {
		e.Found = nil
	}
	if e.rush() { // a rush: from its first boss (its secrets hidden: they were the last one's), a new run
		b.applyStage(0)
		e.RunAt, e.Fell, e.RunBy = time.Time{}, time.Time{}, nil
	}
	e.Rev++
}

// again: the admin's Again: the boss back in minutes, for hours (0: as long
// as before), its secrets hidden again or not.
func (b *boss) again(minutes, hours int, hide bool) error {
	if minutes < 0 || minutes > 7*24*60 || hours < 0 || hours > 168 {
		return errors.New("Start in 0 to 10080 minutes, for 1 to 168 hours.")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.Ev == nil {
		return errors.New("There is no boss.")
	}
	length := b.Ev.End.Sub(b.Ev.Start)
	if hours > 0 {
		length = time.Duration(hours) * time.Hour
	}
	b.comeBack(b.now().Add(time.Duration(minutes)*time.Minute), length, hide)
	return b.save()
}

// setLevels: the boss's level (1-99) and the level everyone fights it on (0:
// their own).
func (b *boss) setLevels(level, even int) error {
	if level < 1 || level > levelMax || even < 0 || even > levelMax {
		return fmt.Errorf("Its level 1 to %d; everyone's level empty or 1 to %d.", levelMax, levelMax)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.Ev == nil {
		return errors.New("There is no boss.")
	}
	b.Ev.Level, b.Ev.Even = level, even
	return b.save()
}

// setRepeat: how the boss comes back, and whether its secrets hide again.
func (b *boss) setRepeat(repeat string, hide bool) error {
	if repeat != "" && repeat != "daily" && repeat != "weekly" {
		return errors.New("Once, every day or every week.")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.Ev == nil {
		return errors.New("There is no boss.")
	}
	b.Ev.Repeat, b.Ev.Hide = repeat, hide
	return b.save()
}

// bossFound: a secret (battle.go secret: "phase:what:element") and who found it.
type bossFound struct {
	What string `json:"what"`
	By   string `json:"by"`
}

type boss struct {
	arm    *armory // the fight's catalog (its program's part); nil: the default one
	dir    string
	mu     sync.Mutex
	Ev     *bossEvent `json:"event"`
	now    func() time.Time
	ticker *ticker           // the news line; nil: none
	rooms  func() []roomInfo // the rooms now (relay); nil: none
}

func newBoss(dir string) *boss {
	b := &boss{dir: dir, now: time.Now}
	readDoc(filepath.Join(dir, "boss.json"), func(raw []byte) error {
		var n boss
		if err := json.Unmarshal(raw, &n); err != nil {
			return err
		}
		return json.Unmarshal(raw, b)
	})
	if b.Ev != nil && b.Ev.Def != nil && b.Ev.Def.prepare() != nil {
		b.Ev.Def, b.Ev.Mech = nil, ""
	}
	if b.Ev != nil { // the warden's look is gone (the user 2026-11-28): the seraph's
		for i := range b.Ev.Rush {
			if b.Ev.Rush[i].Art != "" && bossArt(b.Ev.Rush[i].Art) == nil {
				b.Ev.Rush[i].Art = "seraph"
			}
		}
		if b.Ev.Art != "" && bossArt(b.Ev.Art) == nil {
			b.Ev.Art = "seraph"
		}
	}
	return b
}

// classicDef: the classic mechanics with the admin's weakness (cmdFire,
// cmdIce, cmdBolt: the elements of the same numbers).
func classicDef(weak int) *bossDef {
	d := bossPreset("classic")
	if weak >= elFire && weak <= elBolt {
		for i := range d.Phases {
			d.Phases[i].Aff = map[string]string{elNames[weak]: "weak"}
		}
		d.prepare()
	}
	return d
}

// defOf: the event's mechanics (the classic ones when it has none).
func (b *boss) defOf(e *bossEvent) *bossDef {
	if e != nil && e.Def != nil {
		return e.Def
	}
	w := 0
	if e != nil {
		w = e.Weak
	}
	return classicDef(w)
}

// setMech: the boss's mechanics from a preset, its fight going on.
func (b *boss) setMech(key string) error {
	d := bossPreset(key)
	if d == nil {
		return errors.New("No such mechanics.")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.Ev == nil {
		return errors.New("There is no boss.")
	}
	if key == "classic" {
		d = classicDef(b.Ev.Weak)
	}
	b.Ev.Mech, b.Ev.Def = key, d
	b.keepStage()
	return b.save()
}

// setDef: the admin's own mechanics (JSON), checked.
func (b *boss) setDef(raw string) error {
	d, err := parseBossDef(raw)
	if err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.Ev == nil {
		return errors.New("There is no boss.")
	}
	b.Ev.Mech, b.Ev.Def = "custom", d
	b.keepStage()
	return b.save()
}

// heal: the boss gets n HP back (not over its start); how many.
func (b *boss) heal(n int) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.Ev == nil || b.Ev.Done != "" || n <= 0 {
		return 0
	}
	n = min(n, b.Ev.HP-b.Ev.Left)
	b.Ev.Left += n
	b.save()
	return n
}

// discover: a secret found by who; true when it is new.
func (b *boss) discover(what, who string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.Ev == nil {
		return false
	}
	for _, f := range b.Ev.Found {
		if f.What == what {
			return false
		}
	}
	b.Ev.Found = append(b.Ev.Found, bossFound{What: what, By: who})
	b.save()
	return true
}

// fire: a trigger goes off once in the event (true the first time).
func (b *boss) fire(key string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.Ev == nil {
		return false
	}
	for _, k := range b.Ev.Fired {
		if k == key {
			return false
		}
	}
	b.Ev.Fired = append(b.Ev.Fired, key)
	b.save()
	return true
}

// found: the secret is known.
func (b *boss) found(what string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.Ev == nil {
		return false
	}
	for _, f := range b.Ev.Found {
		if f.What == what {
			return true
		}
	}
	return false
}

// forgetFound: the admin starts the secrets over.
func (b *boss) forgetFound() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.Ev == nil {
		return errors.New("There is no boss.")
	}
	b.Ev.Found = nil
	return b.save()
}

func (b *boss) save() error {
	if b.Ev == nil {
		removeDoc(filepath.Join(b.dir, "boss.json"))
		return nil
	}
	raw, _ := json.MarshalIndent(b, "", "  ")
	return writeDoc(filepath.Join(b.dir, "boss.json"), append(raw, '\n'))
}

func (b *boss) picPath() string   { return filepath.Join(b.dir, "boss.a.bin") }
func (b *boss) fightPath() string { return filepath.Join(b.dir, "boss.f.bin") } // its frames in its fight ("NPF1")
func (b *boss) musicPath() string { return filepath.Join(b.dir, "boss_music.mp3") }

// hasMusic: the fight has music (the radio's station battleMusic).
func (b *boss) hasMusic() bool {
	_, err := os.Stat(b.musicPath())
	return err == nil
}

// setFight: the boss's strength and weakness in its fight.
func (b *boss) setFight(power, weak int, pace ...int) error {
	if power < 0 || power > 3 || (weak != 0 && weak != cmdFire && weak != cmdIce && weak != cmdBolt) || len(pace) > 0 && (pace[0] < 0 || pace[0] > 3) {
		return errors.New("No such strength, weakness or pace.")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.Ev == nil {
		return errors.New("There is no boss.")
	}
	b.Ev.Power, b.Ev.Weak = power, weak
	if len(pace) > 0 {
		b.Ev.Pace = pace[0]
	}
	if b.Ev.Mech == "" || b.Ev.Mech == "classic" {
		b.Ev.Def = classicDef(weak)
	}
	return b.save()
}

// setLook: the boss's look in its fight now (a key of bossArts; "": its own
// picture, else the seraph), the fight going on.
func (b *boss) setLook(key string) error {
	if key != "" && bossArt(key) == nil {
		return errors.New("No such look.")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.Ev == nil {
		return errors.New("There is no boss.")
	}
	b.Ev.Art = key
	b.keepStage()
	return b.save()
}

// ownFrames: the boss has frames from a picture of its own.
func (b *boss) ownFrames() bool {
	raw, err := os.ReadFile(b.fightPath())
	return err == nil && bossFramesValid(raw)
}

// setMusic: the fight's music (an MP3; nil: none).
func (b *boss) setMusic(data []byte) error {
	return putMusic(b.dir, b.musicPath(), data)
}

// putMusic: a fight's music at path in dir: an MP3 checked, or gone (nil).
func putMusic(dir, path string, data []byte) error {
	if len(data) == 0 {
		os.Remove(path)
		return nil
	}
	if len(data) > radioFileMax {
		return fmt.Errorf("The music is larger than %d MB.", radioFileMax>>20)
	}
	if _, err := mp3Scan(data); err != nil {
		return fmt.Errorf("The music: %v.", err)
	}
	os.MkdirAll(dir, dirPerm)
	return writeAtomic(path, data, 0o644)
}

func fileThere(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// fightMusic: the song the fight plays now (locked): the boss's own (one of
// the library with music; in a rush the one now), else the event's (sent
// with it), else the rush's first boss's own; "" none. And its mark in the
// fight's packet, another for another song (the program asks for it
// again): the event's 1, one of the library's 2 + its number, none 0.
func (b *boss) fightMusic() (string, byte) {
	e := b.Ev
	if e == nil {
		return "", 0
	}
	own := func(k string) (string, byte) {
		n, _ := strconv.Atoi(strings.TrimPrefix(k, "own"))
		return b.ownMusicPath(k), byte(2 + n%250)
	}
	if e.Own != "" && fileThere(b.ownMusicPath(e.Own)) {
		return own(e.Own)
	}
	if fileThere(b.musicPath()) {
		return b.musicPath(), 1
	}
	if e.rush() && e.Rush[0].Own != "" && fileThere(b.ownMusicPath(e.Rush[0].Own)) {
		return own(e.Rush[0].Own)
	}
	return "", 0
}

// music: the song now and its mark, locking.
func (b *boss) music() (string, byte) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.fightMusic()
}

// musicFile: the song now (the radio's station battleMusic).
func (b *boss) musicFile() string {
	f, _ := b.music()
	return f
}

// set: a new boss (the one before goes). pic: an image file or nil (keeps
// none).
func (b *boss) set(name string, hp int, start time.Time, hours int, pic []byte, art ...string) error {
	name = strings.TrimSpace(name)
	switch {
	case name == "" || len(name) > 24:
		return errors.New("A name of 1 to 24 characters.")
	case hp < 10 || hp > 100000:
		return errors.New("10 to 100000 HP.")
	case hours < 1 || hours > 168:
		return errors.New("1 to 168 hours.")
	}
	var enc []byte
	if len(pic) > 0 {
		var err error
		if enc, err = snesPicture(pic, picArticleW, picArticleH); err != nil {
			return fmt.Errorf("The picture: %v", err)
		}
	}
	look := ""
	if len(art) > 0 && bossArt(art[0]) != nil {
		look = art[0]
	}
	var fight []byte
	if len(pic) > 0 && look == "" {
		var err error
		if fight, err = bossFrames(pic); err != nil {
			return fmt.Errorf("The picture: %v", err)
		}
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	rev := 1
	if b.Ev != nil {
		rev = b.Ev.Rev + 1
	}
	os.MkdirAll(b.dir, dirPerm)
	if enc != nil {
		if err := writeAtomic(b.picPath(), enc, 0o644); err != nil {
			return err
		}
	} else {
		os.Remove(b.picPath())
	}
	if fight != nil {
		writeAtomic(b.fightPath(), fight, 0o644)
	} else {
		os.Remove(b.fightPath())
	}
	start = start.Truncate(time.Minute)
	b.Ev = &bossEvent{Name: name, HP: hp, Left: hp, Start: start, End: start.Add(time.Duration(hours) * time.Hour), Hits: map[string]int{}, Rev: rev, Art: look,
		Mech: "classic", Def: classicDef(0)}
	return b.save()
}

func (b *boss) remove() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	had := b.Ev != nil
	b.Ev = nil
	os.Remove(b.picPath())
	b.save()
	return had
}

// phase (locked): "" none, "coming", "here", "defeated", "escaped".
func (b *boss) phase(now time.Time) string {
	e := b.Ev
	switch {
	case e == nil:
		return ""
	case e.Done != "":
		return e.Done
	case now.Before(e.Start):
		return "coming"
	case !now.Before(e.End):
		return "escaped"
	}
	return "here"
}

// hit takes n HP off for name (locked); the last hit that ends it is the
// final blow.
// hit: n HP off the boss by name (locked): what it took, and whether it fell
// (in a rush: the next one comes, or the rush is won).
func (b *boss) hit(name string, n int, now time.Time) (int, bool) {
	e := b.Ev
	if b.phase(now) != "here" || n <= 0 || e.Left <= 0 {
		return 0, false
	}
	if n > e.Left {
		n = e.Left
	}
	if e.rush() {
		b.inRun(name, now)
	}
	e.Left -= n
	e.Hits[name] += n
	if e.FirstAt.IsZero() {
		e.FirstAt = now
	}
	if e.Left > 0 || b.rushFell(name, now) {
		return n, e.Left == e.HP // (a rush's next boss: the last one fell)
	}
	e.Done, e.Finisher, e.DoneAt = "defeated", name, now
	b.ticker.add(fmt.Sprintf("%s is defeated! %s dealt the final blow.", e.Name, name))
	b.rushEnd(now, true)
	return n, true
}

// step: the news when it comes or escapes (locked); true: changed.
func (b *boss) step(now time.Time) bool {
	e := b.Ev
	if e == nil {
		return false
	}
	ph := b.phase(now)
	changed := false
	if (ph == "here" || ph == "defeated" || ph == "escaped") && !e.Told {
		e.Told = true
		b.ticker.add(fmt.Sprintf("%s attacks the town! Play netplay to fight it.", e.Name))
		changed = true
	}
	if ph == "escaped" && e.Done == "" {
		e.Done, e.DoneAt = "escaped", e.End
		b.ticker.add(fmt.Sprintf("%s escaped with %d HP left.", e.Name, e.Left))
		b.rushEnd(now, false)
		changed = true
	}
	// a repeating boss, done: its next coming, once the victory was shown a
	// while and its time is over
	if e.Done != "" && e.Repeat != "" && !now.Before(e.DoneAt.Add(bossBack)) && !now.Before(e.End) {
		if n := e.next(now); !n.IsZero() {
			b.comeBack(n, e.End.Sub(e.Start), e.Hide)
			b.ticker.add(fmt.Sprintf("%s comes back %s!", e.Name, bossWhen(n)))
			changed = true
		}
	}
	return changed
}

// tick: once a minute, each player in a running session hits the boss.
func (b *boss) tick() {
	var rooms []roomInfo
	if b.rooms != nil {
		rooms = b.rooms()
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.now()
	changed := b.step(now)
	if b.phase(now) == "here" {
		for _, ri := range rooms {
			if ri.state != "playing" {
				continue
			}
			for _, n := range append([]string{ri.host}, strings.Split(ri.join, ", ")...) {
				if n = cleanName(n); n != "" {
					b.hit(n, 1, now)
					changed = true
				}
			}
		}
	}
	if changed {
		b.save()
	}
}

// run: tick every minute (main).
func (b *boss) run() {
	for range time.Tick(bossTick) {
		b.tick()
	}
}

// record: a new high-score record hits the boss (scores.go).
func (b *boss) record(name string) {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.now()
	b.step(now)
	b.hit(name, bossRecordHit, now)
	b.save()
}

// damage: n HP off for name (the fight, bsx_battle.go): what it took, and
// whether that felled it.
func (b *boss) damage(name string, n int) (int, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.now()
	b.step(now)
	if b.phase(now) != "here" {
		return 0, false
	}
	took, fell := b.hit(name, n, now)
	b.save()
	return took, fell
}

// runJoin: a player into the fight: one of the rush's run (its clock starts
// with them).
func (b *boss) runJoin(name string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.now()
	if e := b.Ev; e.rush() && b.phase(now) == "here" {
		b.inRun(name, now)
		b.save()
	}
}

// inRun: name in the rush's run, its clock started (locked).
func (b *boss) inRun(name string, now time.Time) {
	e := b.Ev
	if e.RunAt.IsZero() {
		e.RunAt, e.Fell, e.RunBy = now, time.Time{}, map[string]bool{}
	}
	if name != "Server" && name != "" {
		if e.RunBy == nil {
			e.RunBy = map[string]bool{}
		}
		e.RunBy[name] = true
	}
}

// testHit: the admin's test hit (as "Server").
func (b *boss) testHit(n int) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.now()
	b.step(now)
	if b.phase(now) != "here" {
		return errors.New("The boss is not in town now.")
	}
	b.hit("Server", n, now)
	return b.save()
}

type bossHitter struct {
	Name string
	HP   int
}

// snapshot: a copy of the event (nil: none), its phase and the hitters, most
// first.
func (b *boss) snapshot() (*bossEvent, string, []bossHitter) {
	if b == nil {
		return nil, "", nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.now()
	if b.step(now) {
		b.save()
	}
	if b.Ev == nil {
		return nil, "", nil
	}
	e := *b.Ev
	var hs []bossHitter
	for n, hp := range b.Ev.Hits {
		hs = append(hs, bossHitter{n, hp})
	}
	sort.Slice(hs, func(i, j int) bool {
		if hs[i].HP != hs[j].HP {
			return hs[i].HP > hs[j].HP
		}
		return hs[i].Name < hs[j].Name
	})
	return &e, b.phase(now), hs
}

func bossWhen(t time.Time) string { return t.Format("Mon 15:04") }

// text: {boss}.
func (b *boss) text() string {
	e, ph, hs := b.snapshot()
	if e != nil && (ph == "defeated" || ph == "escaped") && b.now().Sub(e.DoneAt) > 24*time.Hour {
		ph = ""
	}
	switch ph {
	case "coming":
		if e.rush() {
			return fmt.Sprintf("A boss rush of %d comes %s, %s first! Get ready to fight them on netplay.", len(e.Rush), bossWhen(e.Start), e.Name)
		}
		return fmt.Sprintf("%s comes %s! Get ready to fight it on netplay.", e.Name, bossWhen(e.Start))
	case "here":
		s := fmt.Sprintf("%s attacks! HP %d/%d until %s. Play netplay to hit it!", e.Name, e.Left, e.HP, bossWhen(e.End))
		if e.rush() {
			s = fmt.Sprintf("Boss rush, %d of %d: %s attacks! HP %d/%d until %s. Play netplay to hit it!", e.Stage+1, len(e.Rush), e.Name, e.Left, e.HP, bossWhen(e.End))
		}
		if len(hs) > 0 {
			s += fmt.Sprintf(" Top: %s %d.", hs[0].Name, hs[0].HP)
		}
		if n := len(e.Found); n > 0 {
			s += fmt.Sprintf(" Found: %s (%s).", strings.ToLower(secret(e.Found[n-1].What)), e.Found[n-1].By)
		}
		return s
	case "defeated", "escaped":
		s := fmt.Sprintf("%s is defeated! %s dealt the final blow.", e.Name, e.Finisher)
		if e.rush() && ph == "defeated" {
			s = fmt.Sprintf("The boss rush is won! %s dealt the final blow on %s.", e.Finisher, e.Name)
		}
		if ph == "escaped" {
			s = fmt.Sprintf("%s escaped with %d HP left.", e.Name, e.Left)
		}
		if n := e.next(b.now()); !n.IsZero() {
			s += fmt.Sprintf(" It comes back %s.", bossWhen(n))
		}
		return s
	}
	return "No boss in town."
}

// bossBar: "[##########----------]" for left of hp.
func bossBar(left, hp int) string {
	full := 0
	if hp > 0 {
		full = (left*bossBarCells + hp - 1) / hp
	}
	return "[" + strings.Repeat("#", full) + strings.Repeat("-", bossBarCells-full) + "]"
}

// entry: a building's list "boss": the boss as a page with its picture,
// then its program (program); no boss: the program alone.
func (b *boss) entry() []listEntry {
	e, ph, hs := b.snapshot()
	if e == nil {
		return []listEntry{b.program()}
	}
	var body []string
	desc := b.text()
	if e.rush() { // a rush: its bosses, the one now
		names := make([]string, len(e.Rush))
		for i, st := range e.Rush {
			names[i] = st.Name
			if i == e.Stage && ph == "here" {
				names[i] += " (now)"
			}
		}
		body = append(body, fmt.Sprintf("A boss rush: %s, in that order, all on level %d.", strings.Join(names, ", "), e.level()), "")
	}
	switch ph {
	case "coming":
		body = append(body, fmt.Sprintf("It comes %s and stays until %s.", bossWhen(e.Start), bossWhen(e.End)),
			"", fmt.Sprintf("HP %d. Every minute you play netplay while it is here takes 1 HP off, for each player; a new high-score record takes %d.", e.HP, bossRecordHit))
	default:
		body = append(body, fmt.Sprintf("HP %d of %d", e.Left, e.HP), bossBar(e.Left, e.HP))
		switch ph {
		case "here":
			body = append(body, fmt.Sprintf("Here until %s. Every minute you play netplay takes 1 HP off, for each player; a new high-score record takes %d.", bossWhen(e.End), bossRecordHit))
		case "defeated":
			body = append(body, "Defeated! "+e.Finisher+" dealt the final blow.")
		case "escaped":
			body = append(body, "It escaped.")
		}
		if len(e.Found) > 0 {
			d := b.defOf(e)
			body = append(body, "", "What the players found:")
			for _, f := range e.Found {
				ph := ""
				if p := strings.SplitN(f.What, ":", 2); len(p) == 2 {
					var k int
					fmt.Sscan(p[0], &k)
					if k >= 0 && k < len(d.Phases) && len(d.Phases) > 1 {
						ph = d.Phases[k].Name + ": "
					}
				}
				body = append(body, fmt.Sprintf("%s%s (%s)", ph, strings.ToLower(secret(f.What)), f.By))
			}
		}
		if len(hs) > 0 {
			body = append(body, "", "Who hit it most:")
			for i, h := range hs {
				if i == 10 {
					break
				}
				body = append(body, fmt.Sprintf("%d. %s %d", i+1, h.Name, h.HP))
			}
		}
	}
	v := &viewDoc{Title: "BOSS: " + e.Name, Head: "Boss event", Body: strings.Join(body, "\n"),
		Key: fmt.Sprintf("boss:%d", e.Rev)}
	frames := b.frames(e)
	if raw, err := os.ReadFile(b.picPath()); err == nil && picValid(raw) {
		v.Lead = raw
	} else if f := bossFrame(frames, 0); picValid(f) {
		v.Lead = f // its first frame above its page
	}
	return []listEntry{{Name: "BOSS: " + e.Name, Text: desc, View: v}, b.program()}
}

// program: the fight's program as a list entry: FIGHT while the boss is in
// town; else ARMORY, the wardrobe (ROADMAP E5a): the player's hero, its
// colours and gear for the next fight, the boss shown only when it is
// coming.
func (b *boss) program() listEntry {
	e, ph, _ := b.snapshot()
	var gear []byte
	if b.arm != nil {
		gear = b.arm.catalog()
	}
	if ph == "here" { // its own program: fight it with the others (a rush: all its bosses)
		d := &battleDoc{Name: e.Name, Boss: b.frames(e), Gear: gear, Stage: e.Stage, Scene: b.sceneFor(e)}
		text := "Pick your gear, then fight it with the others in town."
		if e.rush() {
			for k, st := range e.Rush {
				f := b.lookFrames(st.Art)
				if f == nil && k == 0 {
					f = b.frames(&bossEvent{Art: st.Art})
				}
				d.Stages = append(d.Stages, f)
			}
			text = fmt.Sprintf("A boss rush: %d bosses in a row, now number %d. Fight them with the others in town.", len(e.Rush), e.Stage+1)
		}
		return listEntry{Name: "FIGHT: " + e.Name, Text: text, View: &viewDoc{Title: "Fight " + e.Name, Battle: d}}
	}
	var frames []byte
	if ph == "coming" {
		frames = b.frames(e)
	}
	return listEntry{Name: "ARMORY: your hero", Text: "Your hero, its colours and gear for the next boss fight.", View: &viewDoc{Title: "Armory", Battle: &battleDoc{Name: "Armory", Title: "Armory", Boss: frames, Gear: gear, Scene: b.armoryScene(e, ph)}}}
}

// frames: the boss's look in its fight ("NPF1"): its art, its picture, or the
// seraph.
func (b *boss) frames(e *bossEvent) []byte {
	if f := b.lookFrames(e.Art); f != nil { // a drawn look, or an own boss's
		return f
	}
	if raw, err := os.ReadFile(b.fightPath()); err == nil && bossFramesValid(raw) {
		return raw
	}
	return bossArt("seraph")
}

// armoryScene: the armory's battlefield: the coming boss's, else as with no
// boss in town.
func (b *boss) armoryScene(e *bossEvent, ph string) []byte {
	if ph != "coming" {
		e = nil
	}
	return b.sceneFor(e)
}
