package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
)

// Own bosses (the user 2026-11-28: "man borde kunna skapa helt nya bossar
// med egna namn i listan och olika mechanics, men baseras på de vi har så det
// inte blir helt åt helvete med stats"; the scope "Lagom"): a library of
// bosses the owner makes, each from a preset (bossPresetOrder: its stats,
// phases and moves) with its own name, look (a drawn one or its own two
// frames), weakness and strength (the elements swapped all through it, its
// moves too), temper (its pace and power within 15 %) and names for its
// phases and moves. They are picked like the drawn ones: for a new boss and
// for a rush's next bosses ("own:<key>"). Its HP follows its level as any
// boss's.

const ownBossMax = 24

type ownBoss struct {
	Key    string            `json:"key"`              // "own1", "own2", ...
	Name   string            `json:"name"`             // 24 at most
	Base   string            `json:"base"`             // a preset: classic, seraph, abyssal, warden
	Look   string            `json:"look,omitempty"`   // a drawn look (bossArts), "" its own frames
	Weak   string            `json:"weak,omitempty"`   // the element it is weak to; "" as its base
	Strong string            `json:"strong,omitempty"` // the element it drinks or resists; "" as its base
	Temper string            `json:"temper,omitempty"` // "calm", "fierce"; "" as its base
	Hint   string            `json:"hint,omitempty"`   // the armory's riddle (48); "" made from its elements
	Phases map[string]string `json:"phases,omitempty"` // a phase's name in its base -> its own
	Names  map[string]string `json:"names,omitempty"`  // a move's name in its base -> its own
	Lines  map[string]string `json:"lines,omitempty"`  // a phase's name in its base -> the line it begins with
}

// The tempers: seconds between its moves and the power on them.
var ownTempers = []struct{ Key, Label string }{
	{"calm", "Calm: slower, a little weaker"},
	{"", "As its base"},
	{"fierce", "Fierce: quicker, a little stronger"},
}

func temperOf(k string) (speed, power float64) {
	switch k {
	case "calm":
		return 1.15, 0.9
	case "fierce":
		return 0.87, 1.1
	}
	return 1, 1
}

// The elements a boss can be weak to or strong in (not blows).
var ownElems = []string{"fire", "ice", "bolt", "holy"}

var ownElemLabels = []struct{ Key, Label string }{{"fire", "Fire"}, {"ice", "Ice"}, {"bolt", "Bolt"}, {"holy", "Holy"}}

func (b *boss) ownPath() string               { return filepath.Join(b.dir, "own_bosses.json") }
func (b *boss) ownFramesPath(k string) string { return filepath.Join(b.dir, "own_"+k+".f.bin") }
func (b *boss) ownMusicPath(k string) string  { return filepath.Join(b.dir, "own_"+k+".mp3") }

// ownMusicSet: a boss of the library's battle music (an MP3; nil: none).
func (b *boss) ownMusicSet(key string, data []byte) error {
	if _, ok := b.own(key); !ok {
		return errors.New("No such boss of your own.")
	}
	return putMusic(b.dir, b.ownMusicPath(key), data)
}

// ownList: the library (in its order).
func (b *boss) ownList() []ownBoss {
	raw, err := os.ReadFile(b.ownPath())
	if err != nil {
		return nil
	}
	var l []ownBoss
	if json.Unmarshal(raw, &l) != nil {
		return nil
	}
	return l
}

func (b *boss) ownSave(l []ownBoss) error {
	raw, err := json.MarshalIndent(l, "", "  ")
	if err != nil {
		return err
	}
	os.MkdirAll(b.dir, dirPerm)
	return writeAtomic(b.ownPath(), raw, 0o644)
}

// own: one of the library by its key.
func (b *boss) own(key string) (ownBoss, bool) {
	for _, o := range b.ownList() {
		if o.Key == key {
			return o, true
		}
	}
	return ownBoss{}, false
}

// libFrames: an own boss's look in the fight ("NPF1"): a drawn one, or its own frames
// (the seraph's when they are missing).
func (b *boss) libFrames(o ownBoss) []byte {
	if o.Look != "" {
		if f := bossArt(o.Look); f != nil {
			return f
		}
	}
	if raw, err := os.ReadFile(b.ownFramesPath(o.Key)); err == nil && bossFramesValid(raw) {
		return raw
	}
	return bossArt("seraph")
}

// lookFrames: a look by its key: a drawn one, or an own boss's ("own:<key>");
// nil when there is none.
func (b *boss) lookFrames(art string) []byte {
	if f := bossArt(art); f != nil {
		return f
	}
	if k, ok := strings.CutPrefix(art, "own:"); ok {
		if o, ok := b.own(k); ok {
			return b.libFrames(o)
		}
	}
	return nil
}

// baseDef: its base's mechanics (a fresh copy).
func ownBaseDef(base string) *bossDef {
	if base == "classic" {
		return classicDef(0)
	}
	return bossPreset(base)
}

// elemsOf: the base's weakness and strength in its first phase (the strength:
// what it absorbs, else is immune to, else resists); "" none.
func elemsOf(d *bossDef) (weak, strong string) {
	aff := d.Phases[0].Aff
	for _, e := range ownElems {
		if aff[e] == "weak" && weak == "" {
			weak = e
		}
	}
	for _, kind := range []string{"absorb", "immune", "resist"} {
		for _, e := range ownElems {
			if aff[e] == kind && strong == "" {
				strong = e
			}
		}
	}
	return
}

// def: its mechanics: its base's, the elements swapped so that its weakness
// and strength are its own (all its phases, parts and moves alike), its
// temper, its names; checked as the admin's JSON is.
func (o ownBoss) def() (*bossDef, error) {
	d := ownBaseDef(o.Base)
	if d == nil {
		return nil, errors.New("No such base.")
	}
	bw, bs := elemsOf(d)
	perm := map[string]string{}
	for _, e := range ownElems {
		perm[e] = e
	}
	swap := func(from, to string) { // the element that becomes `to` and the one that was it change places
		for k, v := range perm {
			if v == to {
				perm[k] = perm[from]
			}
		}
		perm[from] = to
	}
	if o.Weak != "" && o.Strong != "" && o.Weak == o.Strong {
		return nil, errors.New("Its weakness and its strength: two elements.")
	}
	addWeak, addStrong := "", ""
	if o.Weak != "" {
		if bw != "" {
			swap(bw, o.Weak)
		} else {
			addWeak = o.Weak
		}
	}
	if o.Strong != "" {
		if bs != "" {
			src := bs // (where its strength's element went)
			for k, v := range perm {
				if k == bs {
					src = v
				}
			}
			if src != o.Strong {
				var from string
				for k, v := range perm {
					if v == src {
						from = k
					}
				}
				swap(from, o.Strong)
			}
		} else {
			addStrong = o.Strong
		}
	}
	el := func(s string) string {
		if p, ok := perm[s]; ok {
			return p
		}
		return s
	}
	affs := func(m map[string]string) map[string]string {
		if m == nil {
			return nil
		}
		out := map[string]string{}
		for k, v := range m {
			out[el(k)] = v
		}
		return out
	}
	rename := func(m map[string]string, s string) string {
		if n, ok := m[s]; ok && strings.TrimSpace(n) != "" {
			return strings.TrimSpace(n)
		}
		return s
	}
	name := func(s string) string { return rename(o.Names, s) } // (a move's)
	moves := func(ms []bossMove) {
		for i := range ms {
			ms[i].Elem = el(ms[i].Elem)
			ms[i].Name, ms[i].Then = name(ms[i].Name), name(ms[i].Then)
		}
	}
	sp, pw := temperOf(o.Temper)
	for i := range d.Phases {
		p := &d.Phases[i]
		p.Aff = affs(p.Aff)
		if addWeak != "" {
			if p.Aff == nil {
				p.Aff = map[string]string{}
			}
			if _, ok := p.Aff[addWeak]; !ok {
				p.Aff[addWeak] = "weak"
			}
		}
		if addStrong != "" {
			if p.Aff == nil {
				p.Aff = map[string]string{}
			}
			if _, ok := p.Aff[addStrong]; !ok {
				p.Aff[addStrong] = "resist"
			}
		}
		if p.Sear != "" {
			p.Sear = el(p.Sear)
		}
		if elOf(p.Counter) > 0 {
			p.Counter = el(p.Counter)
		}
		p.Speed = math.Round(max(1.5, min(60, p.Speed*sp))*100) / 100
		p.Power = max(10, min(500, int(math.Round(float64(p.Power)*pw))))
		if l, ok := o.Lines[p.Name]; ok {
			p.Line = strings.TrimSpace(l)
		}
		moves(p.Moves)
		for t := range p.Triggers {
			p.Triggers[t].Move = name(p.Triggers[t].Move)
		}
		for k := range p.Parts {
			p.Parts[k].Aff = affs(p.Parts[k].Aff)
			moves(p.Parts[k].Moves)
		}
		p.Name = rename(o.Phases, p.Name)
	}
	d.Key = o.Key
	d.Hint = o.Hint
	if d.Hint == "" {
		w, s := elemsOf(d)
		switch {
		case w != "" && s != "":
			d.Hint = fmt.Sprintf("%s feeds it; %s breaks it.", strings.ToUpper(s[:1])+s[1:], w)
			if d.Phases[0].Aff[s] != "absorb" {
				d.Hint = fmt.Sprintf("It shrugs off %s; %s breaks it.", s, w)
			}
		case w != "":
			d.Hint = fmt.Sprintf("Whispers say %s breaks it.", w)
		}
	}
	raw, err := json.Marshal(d) // (checked as the admin's own JSON)
	if err != nil {
		return nil, err
	}
	return parseBossDef(string(raw))
}

// ownNames: the names in its base a boss can rename (its phases, then its
// moves, each once), and the phases (for their lines).
func ownNames(base string) (phases, moves []string) {
	d := ownBaseDef(base)
	if d == nil {
		return nil, nil
	}
	seen := map[string]bool{}
	add := func(m bossMove) {
		if !seen[m.Name] {
			seen[m.Name] = true
			moves = append(moves, m.Name)
		}
	}
	for _, p := range d.Phases {
		phases = append(phases, p.Name)
		for _, m := range p.Moves {
			add(m)
		}
		for _, pt := range p.Parts {
			for _, m := range pt.Moves {
				add(m)
			}
		}
	}
	return
}

// ownCheck: a boss's fields within bounds, its mechanics made.
func ownCheck(o ownBoss) error {
	if n := strings.TrimSpace(o.Name); n == "" || len(n) > 24 {
		return errors.New("A name of 1 to 24 characters.")
	}
	if ownBaseDef(o.Base) == nil {
		return errors.New("Pick its base.")
	}
	if o.Look != "" && bossArt(o.Look) == nil {
		return errors.New("No such look.")
	}
	for _, e := range []string{o.Weak, o.Strong} {
		if e != "" && elOf(e) <= 0 {
			return errors.New("Its weakness and strength: fire, ice, bolt or holy.")
		}
	}
	if o.Temper != "" && o.Temper != "calm" && o.Temper != "fierce" {
		return errors.New("Its temper: calm, as its base or fierce.")
	}
	if len(viewChars(o.Hint)) > 48 {
		return errors.New("Its riddle: 48 characters at most.")
	}
	_, err := o.def()
	return err
}

// ownPut: a boss added (Key "") or changed; its key.
func (b *boss) ownPut(o ownBoss) (string, error) {
	o.Name, o.Hint = strings.TrimSpace(o.Name), strings.TrimSpace(o.Hint)
	if err := ownCheck(o); err != nil {
		return "", err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	l := b.ownList()
	if o.Key == "" {
		if len(l) >= ownBossMax {
			return "", fmt.Errorf("%d bosses of your own at most.", ownBossMax)
		}
		n := 1
		for taken := true; taken; n++ {
			taken = false
			for _, x := range l {
				if x.Key == fmt.Sprintf("own%d", n) {
					taken = true
				}
			}
			if !taken {
				o.Key = fmt.Sprintf("own%d", n)
			}
		}
		l = append(l, o)
	} else {
		found := false
		for i := range l {
			if l[i].Key == o.Key {
				l[i], found = o, true
			}
		}
		if !found {
			return "", errors.New("No such boss of your own.")
		}
	}
	return o.Key, b.ownSave(l)
}

// ownFramesSet: its own two frames from pictures (attack nil: one frame); its
// look its own from now on.
func (b *boss) ownFramesSet(key string, idle, attack []byte) error {
	f, err := bossFramesFrom(idle, attack)
	if err != nil {
		return err
	}
	o, ok := b.own(key)
	if !ok {
		return errors.New("No such boss of your own.")
	}
	os.MkdirAll(b.dir, dirPerm)
	if err := writeAtomic(b.ownFramesPath(key), f, 0o644); err != nil {
		return err
	}
	o.Look = ""
	_, err = b.ownPut(o)
	return err
}

// ownRemove: a boss of the library gone (a fight with it goes on as it is).
func (b *boss) ownRemove(key string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	l := b.ownList()
	for i := range l {
		if l[i].Key == key {
			os.Remove(b.ownFramesPath(key))
			os.Remove(b.ownMusicPath(key))
			return b.ownSave(append(l[:i], l[i+1:]...))
		}
	}
	return errors.New("No such boss of your own.")
}

// useOwn: the boss now becomes one of the library: its look and mechanics
// (its name is set with it, by set).
func (b *boss) useOwn(key string) error {
	o, ok := b.own(key)
	if !ok {
		return errors.New("No such boss of your own.")
	}
	d, err := o.def()
	if err != nil {
		return err
	}
	f := b.libFrames(o)
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.Ev == nil {
		return errors.New("There is no boss.")
	}
	if o.Look != "" {
		b.Ev.Art = o.Look
	} else {
		os.MkdirAll(b.dir, dirPerm)
		if err := writeAtomic(b.fightPath(), f, 0o644); err != nil {
			return err
		}
		b.Ev.Art = ""
	}
	b.Ev.Mech, b.Ev.Def, b.Ev.Own = "custom", d, key
	b.keepStage()
	return b.save()
}
