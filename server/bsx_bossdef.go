package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// A boss's mechanics (ROADMAP 6 E3, research/bossfight-mekanik.md): its
// hidden stats and elements, its phases (each from a share of its HP: new
// moves, elements, speed, a barrier, regeneration, a counter, two moves a
// turn) and its moves. The admin picks a preset (bossPresets) or edits the
// JSON; the boss event keeps a copy (bossEvent.Def).

// bossMove: one of a phase's moves.
type bossMove struct {
	Name   string `json:"name"`             // 12 characters at most (the program's top window)
	Kind   string `json:"kind"`             // strike, sweep, charge, barrier, status, mark, execute, heal, brink, dispel
	Power  int    `json:"power,omitempty"`  // % of its ATK (MAG when magic)
	Magic  bool   `json:"magic,omitempty"`  // against MDEF
	Elem   string `json:"elem,omitempty"`   // physical, fire, ice, bolt, holy
	Status string `json:"status,omitempty"` // status (or with a strike or sweep): poison, silence, slow, blind
	All    bool   `json:"all,omitempty"`    // status: on everyone
	Weight int    `json:"weight"`           // how often (against the phase's others)
	Break  int    `json:"break,omitempty"`  // charge: the damage that staggers it (0: it cannot be broken)
	Then   string `json:"then,omitempty"`   // charge: the sweep or brink it unleashes next (a move of the phase, by name)
	Shield string `json:"shield,omitempty"` // barrier: "physical" or "magic" (what it is immune to)
	Hits   int    `json:"hits,omitempty"`   // barrier: hits of the other kind that break it
	Heal   int    `json:"heal,omitempty"`   // heal: % of its HP
}

// bossTrigger: once in the boss event, when its HP falls to At %: its next
// move is Move (a charge to warn, or anything of the phase).
type bossTrigger struct {
	At   int    `json:"at"`
	Move string `json:"move"`
}

// bossPart: a part of the boss in a phase, a target of its own (the program:
// targets 4-6; the hand and the effects at Pos on its picture): its HP, its
// elements, and what it does while it stands: heal (the core Power % back
// each turn), shield (the core immune to blows), ward (to magic), cast (one
// of Moves each turn as well). Broken, it is gone until the next phase.
type bossPart struct {
	Name  string            `json:"name"` // 6 characters at most (the program's boss window)
	HP    int               `json:"hp"`
	Pos   string            `json:"pos"`  // left, right, top, bottom
	Role  string            `json:"role"` // heal, shield, ward, cast
	Power int               `json:"power,omitempty"`
	Aff   map[string]string `json:"aff,omitempty"`
	Moves []bossMove        `json:"moves,omitempty"` // cast: its moves
	aff   [elCount]int
}

// bossPhase: the boss from At % of its HP down.
type bossPhase struct {
	At       int               `json:"at"`             // the first 100
	Name     string            `json:"name"`           // 14 characters at most
	Line     string            `json:"line,omitempty"` // shown when it begins (48 at most)
	Aff      map[string]string `json:"aff,omitempty"`  // element -> weak, resist, immune, absorb
	Speed    float64           `json:"speed"`          // seconds between its moves
	Power    int               `json:"power"`          // % on its moves
	Def      int               `json:"def"`            // % physical damage it takes off (0-90)
	MDef     int               `json:"mdef"`           // % magic damage it takes off (0-90)
	Moves    []bossMove        `json:"moves"`
	Regen    int               `json:"regen,omitempty"`    // % of its HP back each move
	Sear     string            `json:"sear,omitempty"`     // the element that stops its regen for 10 s
	Counter  string            `json:"counter,omitempty"`  // what it answers with a blow: an element, physical (blows), magic (spells), any
	Double   bool              `json:"double,omitempty"`   // two moves a turn
	Triggers []bossTrigger     `json:"triggers,omitempty"` // once, at shares of its HP
	Parts    []bossPart        `json:"parts,omitempty"`    // its parts (3 at most)
	aff      [elCount]int
}

// bossDef: a boss's mechanics.
type bossDef struct {
	Key    string      `json:"key"`
	Hint   string      `json:"hint"`           // the riddle the armory shows (48 at most)
	Atk    int         `json:"atk"`            // its blows' strength
	Mag    int         `json:"mag"`            // its spells'
	Drop   string      `json:"drop,omitempty"` // its own item (the catalog's id)
	Phases []bossPhase `json:"phases"`
}

var moveKinds = map[string]bool{"strike": true, "sweep": true, "charge": true, "barrier": true, "status": true,
	"mark": true, "execute": true, "heal": true, "brink": true, "dispel": true}

var statusNames = map[string]bool{"poison": true, "silence": true, "slow": true, "blind": true}

var partRoles = map[string]bool{"heal": true, "shield": true, "ward": true, "cast": true}
var partPos = map[string]bool{"left": true, "right": true, "top": true, "bottom": true}

// counters: what a counter answers (elements and these).
func counterOK(s string) bool {
	return s == "" || elOf(s) >= 0 || s == "magic" || s == "any"
}

// moveOK: one move checked (a phase's or a part's).
func moveOK(p *bossPhase, m bossMove, where string) error {
	w := where + m.Name + ": "
	if m.Name == "" || len(viewChars(m.Name)) > 12 {
		return errors.New(where + "move names of 1-12 characters.")
	}
	if !moveKinds[m.Kind] {
		return errors.New(w + "kind strike, sweep, charge, barrier, status, mark, execute, heal, brink or dispel.")
	}
	if m.Weight < 0 || m.Weight > 100 || m.Power < 0 || m.Power > 1000 {
		return errors.New(w + "weight 0-100, power 0-1000 %.")
	}
	if m.Elem != "" && elOf(m.Elem) < 0 || m.Status != "" && !statusNames[m.Status] {
		return errors.New(w + "element or status unknown.")
	}
	switch m.Kind {
	case "charge":
		t := p.move(m.Then)
		if m.Break < 0 || m.Break > 100000 || t == nil || t.Kind != "sweep" && t.Kind != "brink" {
			return errors.New(w + "a break of 0-100000 (0: none) and then a sweep or brink of the phase.")
		}
	case "barrier":
		if m.Shield != "physical" && m.Shield != "magic" || m.Hits < 1 || m.Hits > 99 {
			return errors.New(w + "shield physical or magic, broken by 1-99 hits.")
		}
	case "status":
		if m.Status == "" {
			return errors.New(w + "which status?")
		}
	case "heal":
		if m.Heal < 1 || m.Heal > 50 {
			return errors.New(w + "heals 1-50 %.")
		}
	}
	return nil
}

// prepare: the phases sorted by At (high first), their elements as numbers;
// an error says what is wrong.
func (d *bossDef) prepare() error {
	if d == nil || len(d.Phases) == 0 || len(d.Phases) > 4 {
		return errors.New("1 to 4 phases.")
	}
	if len(viewChars(d.Hint)) > 48 {
		return errors.New("A hint of 48 characters at most.")
	}
	if d.Atk < 1 || d.Atk > 999 || d.Mag < 1 || d.Mag > 999 {
		return errors.New("ATK and MAG 1-999.")
	}
	for i := 1; i < len(d.Phases); i++ {
		if d.Phases[i].At >= d.Phases[i-1].At {
			return errors.New("The phases from high to low HP.")
		}
	}
	if d.Phases[0].At != 100 {
		return errors.New("The first phase at 100 %.")
	}
	for i := range d.Phases {
		p := &d.Phases[i]
		where := fmt.Sprintf("Phase %d: ", i+1)
		if p.At < 1 || p.At > 100 {
			return errors.New(where + "at 1-100 %.")
		}
		if p.Name == "" || len(viewChars(p.Name)) > 14 || len(viewChars(p.Line)) > 48 {
			return errors.New(where + "a name of 1-14 characters, a line of 48 at most.")
		}
		if p.Speed < 1.5 || p.Speed > 60 {
			return errors.New(where + "1.5-60 s between moves.")
		}
		if p.Power < 10 || p.Power > 500 || p.Def < 0 || p.Def > 90 || p.MDef < 0 || p.MDef > 90 {
			return errors.New(where + "power 10-500 %, DEF and MDEF 0-90 %.")
		}
		if p.Regen < 0 || p.Regen > 20 {
			return errors.New(where + "regen 0-20 %.")
		}
		p.aff = [elCount]int{}
		for k, v := range p.Aff {
			el, a := elOf(k), affOf(v)
			if el < 0 || a < 0 {
				return fmt.Errorf("%s%q: %q (elements physical, fire, ice, bolt, holy: weak, resist, immune, absorb).", where, k, v)
			}
			p.aff[el] = a
		}
		if p.Sear != "" && elOf(p.Sear) < 0 {
			return errors.New(where + "sear: an element.")
		}
		if len(p.Moves) == 0 || len(p.Moves) > 12 {
			return errors.New(where + "1 to 12 moves.")
		}
		weight := 0
		for _, m := range p.Moves {
			if err := moveOK(p, m, where); err != nil {
				return err
			}
			weight += m.Weight
		}
		if !counterOK(p.Counter) {
			return errors.New(where + "counter: an element, magic or any.")
		}
		for _, tr := range p.Triggers {
			if tr.At < 1 || tr.At > 99 || p.move(tr.Move) == nil {
				return errors.New(where + "triggers at 1-99 % with a move of the phase.")
			}
		}
		if len(p.Parts) > 3 {
			return errors.New(where + "3 parts at most.")
		}
		for j := range p.Parts {
			pt := &p.Parts[j]
			pw := fmt.Sprintf("%spart %d: ", where, j+1)
			if pt.Name == "" || len(viewChars(pt.Name)) > 6 || pt.HP < 1 || pt.HP > 100000 || !partRoles[pt.Role] || !partPos[pt.Pos] {
				return errors.New(pw + "a name of 1-6 characters, 1-100000 HP, role heal, shield, ward or cast, pos left, right, top or bottom.")
			}
			if pt.Role == "heal" && (pt.Power < 1 || pt.Power > 20) {
				return errors.New(pw + "heal 1-20 % (power).")
			}
			pt.aff = [elCount]int{}
			for k, v := range pt.Aff {
				el, a := elOf(k), affOf(v)
				if el < 0 || a < 0 {
					return fmt.Errorf("%s%q: %q.", pw, k, v)
				}
				pt.aff[el] = a
			}
			for _, m := range pt.Moves {
				if err := moveOK(p, m, pw); err != nil {
					return err
				}
				if m.Kind == "charge" {
					return errors.New(pw + "no charges.")
				}
			}
			if pt.Role == "cast" && len(pt.Moves) == 0 {
				return errors.New(pw + "cast: its moves.")
			}
		}
		if weight == 0 {
			return errors.New(where + "a move with weight.")
		}
	}
	return nil
}

func (p *bossPhase) move(name string) *bossMove {
	for i := range p.Moves {
		if p.Moves[i].Name == name {
			return &p.Moves[i]
		}
	}
	return nil
}

// phaseAt: the phase for Left of HP.
func (d *bossDef) phaseAt(left, hp int) int {
	pct := 100
	if hp > 0 {
		pct = (left*100 + hp - 1) / hp
	}
	k := 0
	for i, p := range d.Phases {
		if pct <= p.At {
			k = i
		}
	}
	return k
}

func (d *bossDef) clone() *bossDef {
	raw, _ := json.Marshal(d)
	var c bossDef
	json.Unmarshal(raw, &c)
	c.prepare()
	return &c
}

// bossDefJSON: a definition as the admin edits it.
func bossDefJSON(d *bossDef) string {
	raw, _ := json.MarshalIndent(d, "", "  ")
	return string(raw)
}

// parseBossDef: the admin's JSON, checked.
func parseBossDef(raw string) (*bossDef, error) {
	var d bossDef
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&d); err != nil {
		return nil, fmt.Errorf("Not the boss's JSON: %v", err)
	}
	if err := d.prepare(); err != nil {
		return nil, err
	}
	return &d, nil
}

// The presets: the classic boss (the fight as it was first: blows, a wave,
// power gathered for a cataclysm, enraged below half; the admin's weakness
// and strength) is the default; three bosses with their own ways; or the
// admin's own JSON.
var bossPresetOrder = []struct{ Key, Label string }{
	{"classic", "Classic (as it was)"},
	{"seraph", "Seraph Vorn: phases, barrier, silence"},
	{"abyssal", "Abyssal Throne: poison, regeneration, shell"},
	{"warden", "The Warden: counters, iron will"},
}

func bossPreset(key string) *bossDef {
	var d *bossDef
	switch key {
	case "seraph":
		d = &bossDef{Key: "seraph", Hint: "Fire feeds her wings; the cold breaks them.", Atk: 26, Mag: 24, Drop: "seraphwing",
			Phases: []bossPhase{
				{At: 100, Name: "Judgement", Aff: map[string]string{"ice": "weak", "fire": "absorb", "holy": "resist"},
					Speed: 5, Power: 100, Def: 10, MDef: 10,
					Moves: []bossMove{
						{Name: "Rend", Kind: "strike", Power: 90, Weight: 40},
						{Name: "Wingblade", Kind: "sweep", Power: 55, Weight: 25},
						{Name: "Seraphic Ray", Kind: "sweep", Power: 130, Magic: true, Elem: "holy", Weight: 0},
						{Name: "Gather Light", Kind: "charge", Break: 80, Then: "Seraphic Ray", Weight: 20},
						{Name: "Judgement", Kind: "mark", Weight: 15},
					}},
				{At: 60, Name: "Ascended", Line: "Seraph Vorn ascends! Her wings blaze.",
					Aff:   map[string]string{"bolt": "weak", "fire": "absorb", "holy": "absorb"},
					Speed: 4.5, Power: 110, Def: 15, MDef: 20,
					Moves: []bossMove{
						{Name: "Rend", Kind: "strike", Power: 95, Weight: 30},
						{Name: "Radiance", Kind: "barrier", Shield: "magic", Hits: 4, Weight: 15},
						{Name: "Hush", Kind: "status", Status: "silence", All: true, Weight: 15},
						{Name: "Seraphic Ray", Kind: "sweep", Power: 140, Magic: true, Elem: "holy", Weight: 0},
						{Name: "Gather Light", Kind: "charge", Break: 100, Then: "Seraphic Ray", Weight: 20},
						{Name: "Wingblade", Kind: "sweep", Power: 60, Weight: 20},
					}},
				{At: 25, Name: "Fallen", Line: "Seraph Vorn falls into fury!",
					Aff:   map[string]string{"bolt": "weak", "ice": "weak", "fire": "absorb"},
					Speed: 4, Power: 120, Def: 10, MDef: 10, Double: true,
					Moves: []bossMove{
						{Name: "Rend", Kind: "strike", Power: 90, Weight: 35},
						{Name: "Judgement", Kind: "mark", Weight: 20},
						{Name: "Wingblade", Kind: "sweep", Power: 55, Weight: 25},
						{Name: "Execution", Kind: "execute", Power: 120, Weight: 20},
						{Name: "Last Light", Kind: "brink", Weight: 0},
						{Name: "Dusk Falls", Kind: "charge", Break: 120, Then: "Last Light", Weight: 0},
					},
					Triggers: []bossTrigger{{At: 15, Move: "Dusk Falls"}}},
			}}
	case "abyssal":
		d = &bossDef{Key: "abyssal", Hint: "What sleeps in the sea fears the sky's fire.", Atk: 24, Mag: 26, Drop: "deeppearl",
			Phases: []bossPhase{
				{At: 100, Name: "Tide", Aff: map[string]string{"bolt": "weak", "ice": "resist"},
					Speed: 5, Power: 100, Def: 15, MDef: 5,
					Moves: []bossMove{
						{Name: "Tentacle", Kind: "strike", Power: 85, Weight: 35},
						{Name: "Miasma", Kind: "status", Status: "poison", All: true, Weight: 25},
						{Name: "Grasp", Kind: "status", Status: "slow", Weight: 10},
						{Name: "Undertow", Kind: "sweep", Power: 50, Magic: true, Elem: "ice", Weight: 20},
					}},
				{At: 55, Name: "Deep Wakes", Line: "The deep wakes! Two coils rise.",
					Aff:   map[string]string{"bolt": "weak", "fire": "weak", "ice": "absorb"},
					Speed: 4.5, Power: 110, Def: 15, MDef: 10, Regen: 1, Sear: "fire",
					Parts: []bossPart{
						{Name: "L.Coil", HP: 150, Pos: "left", Role: "shield", Aff: map[string]string{"bolt": "weak"}},
						{Name: "R.Coil", HP: 120, Pos: "right", Role: "heal", Power: 2, Aff: map[string]string{"fire": "weak", "ice": "absorb"}},
					},
					Moves: []bossMove{
						{Name: "Ink Cloud", Kind: "status", Status: "blind", All: true, Weight: 15},
						{Name: "Tentacle", Kind: "strike", Power: 90, Weight: 30},
						{Name: "Miasma", Kind: "status", Status: "poison", All: true, Weight: 15},
						{Name: "Abyssal Tide", Kind: "sweep", Power: 140, Magic: true, Elem: "ice", Weight: 0},
						{Name: "Rising Tide", Kind: "charge", Break: 100, Then: "Abyssal Tide", Weight: 25},
						{Name: "Undertow", Kind: "sweep", Power: 55, Magic: true, Elem: "ice", Weight: 20},
						{Name: "Grasp", Kind: "status", Status: "slow", Weight: 5},
					}},
				{At: 20, Name: "Carapace", Line: "Its shell hardens! Blows glance off.",
					Aff:   map[string]string{"bolt": "weak", "ice": "absorb"},
					Speed: 4, Power: 120, Def: 20, MDef: 10, Regen: 1, Sear: "fire",
					Moves: []bossMove{
						{Name: "Carapace", Kind: "barrier", Shield: "physical", Hits: 5, Weight: 20},
						{Name: "Tentacle", Kind: "strike", Power: 95, Weight: 30},
						{Name: "Drown", Kind: "execute", Power: 120, Weight: 25},
						{Name: "Miasma", Kind: "status", Status: "poison", All: true, Weight: 25},
					}},
			}}
	case "warden":
		d = &bossDef{Key: "warden", Hint: "Metal sings when thunder strikes.", Atk: 30, Mag: 18, Drop: "wardcrest",
			Phases: []bossPhase{
				{At: 100, Name: "Sentinel", Aff: map[string]string{"bolt": "weak", "fire": "resist"},
					Speed: 5, Power: 100, Def: 40, MDef: 10, Counter: "physical",
					Moves: []bossMove{
						{Name: "Halberd", Kind: "strike", Power: 95, Weight: 45},
						{Name: "Shield Bash", Kind: "strike", Power: 70, Status: "slow", Weight: 25},
						{Name: "Sweep", Kind: "sweep", Power: 55, Weight: 30},
					}},
				{At: 50, Name: "Iron Will", Line: "The Warden's armour locks tight!",
					Aff:   map[string]string{"bolt": "weak", "fire": "resist", "ice": "resist"},
					Speed: 4.5, Power: 110, Def: 60, MDef: 15,
					Triggers: []bossTrigger{{At: 35, Move: "Lift Halberd"}},
					Moves: []bossMove{
						{Name: "Break Spirit", Kind: "dispel", Weight: 15},
						{Name: "Halberd", Kind: "strike", Power: 100, Weight: 35},
						{Name: "Verdict", Kind: "sweep", Power: 150, Weight: 0},
						{Name: "Lift Halberd", Kind: "charge", Break: 90, Then: "Verdict", Weight: 25},
						{Name: "Sweep", Kind: "sweep", Power: 60, Weight: 25},
						{Name: "Challenge", Kind: "mark", Weight: 15},
					}},
				{At: 20, Name: "Last Stand", Line: "The Warden makes its last stand!",
					Aff:   map[string]string{"bolt": "weak"},
					Speed: 4, Power: 125, Def: 30, MDef: 10, Double: true, Counter: "any",
					Moves: []bossMove{
						{Name: "Halberd", Kind: "strike", Power: 100, Weight: 40},
						{Name: "Execution", Kind: "execute", Power: 130, Weight: 30},
						{Name: "Sweep", Kind: "sweep", Power: 60, Weight: 30},
					}},
			}}
	case "classic": // the first fight's moves and numbers (Rend 18-30, Crush 30-44, Shockwave 12-18,
		// Cataclysm 26-36 on DEF 10; Power up one turn in five, a warning that cannot be broken)
		moves := func(pu int) []bossMove {
			return []bossMove{
				{Name: "Rend", Kind: "strike", Power: 115, Weight: 33},
				{Name: "Crush", Kind: "strike", Power: 178, Weight: 17},
				{Name: "Shockwave", Kind: "sweep", Power: 72, Weight: 25},
				{Name: "Cataclysm", Kind: "sweep", Power: 149, Weight: 0},
				{Name: "Power up", Kind: "charge", Then: "Cataclysm", Weight: pu},
			}
		}
		d = &bossDef{Key: "classic", Hint: "Strike hard; guard when it gathers power.", Atk: 25, Mag: 25,
			Phases: []bossPhase{
				{At: 100, Name: "Awake", Speed: 5, Power: 100, Moves: moves(25)},
				{At: 50, Name: "Enraged", Line: "It is enraged!", Speed: 4, Power: 100, Moves: moves(33)},
			}}
	default:
		return nil
	}
	d.prepare()
	return d
}
