package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// The armory (ROADMAP 6 E3, research/bossfight-mekanik.md): before the boss
// fight a player picks a hero, a weapon, an armour and a charm. The admin
// keeps the catalog and the players' base stats (bsx/gear.json); each player
// (by name) keeps shards from victories, the items they bought or found, and
// what they wore last (bsx/heroes.json).

const (
	elPhys = iota
	elFire
	elIce
	elBolt
	elHoly
	elCount
)

var elNames = [elCount]string{"physical", "fire", "ice", "bolt", "holy"}
var elShow = [elCount]string{"PHYS", "FIRE", "ICE", "BOLT", "HOLY"}

// elOf: an element by its name, -1 none.
func elOf(s string) int {
	for i, n := range elNames {
		if n == s {
			return i
		}
	}
	return -1
}

const (
	affNormal = iota
	affWeak
	affResist
	affImmune
	affAbsorb
)

var affNames = []string{"normal", "weak", "resist", "immune", "absorb"}
var affShow = []string{"", "WEAK", "RESIST", "IMMUNE", "ABSORB"}

func affOf(s string) int {
	for i, n := range affNames {
		if n == s {
			return i
		}
	}
	return -1
}

const (
	slotWeapon = iota
	slotArmor
	slotCharm
	slotCount
)

var slotNames = [slotCount]string{"weapon", "armor", "charm"}

// gearItem: a piece of gear (the program shows its name, 10 characters, and
// its tag, 8).
type gearItem struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Slot    string `json:"slot"`
	Price   int    `json:"price"`           // shards; 0 everyone's from the start, -1 not sold (a boss's own)
	Power   int    `json:"power,omitempty"` // a weapon's power (0: 10), +2 a refine
	Str     int    `json:"str,omitempty"`
	Mag     int    `json:"mag,omitempty"`
	Def     int    `json:"def,omitempty"`
	MDef    int    `json:"mdef,omitempty"`
	Spd     int    `json:"spd,omitempty"`
	Lck     int    `json:"lck,omitempty"`
	HP      int    `json:"hp,omitempty"`
	MP      int    `json:"mp,omitempty"`
	Elem    string `json:"elem,omitempty"`    // a weapon's blows: fire, ice, bolt, holy
	Special string `json:"special,omitempty"` // gearSpecials
	Tag     string `json:"tag,omitempty"`     // the armory's word for what it does
}

// gearSpecials: what a piece of gear does besides its stats.
var gearSpecials = map[string]string{
	"twin":     "blows strike twice at 60 %",
	"heal":     "Cure and Life heal 30 % more",
	"sunder":   "blows leave the boss exposed for 10 s (its defence halved)",
	"taunt":    "the boss's blows seek its wearer",
	"life":     "back once a fight with a quarter of the HP when knocked out",
	"mana":     "MP comes back twice as fast",
	"lucky":    "half as many shards again after a victory",
	"scope":    "two scopes a fight, each telling two secrets",
	"ribbon":   "no poison, silence or slow",
	"haste":    "no slow",
	"firewall": "half damage from fire",
	"mirror":   "a quarter of the magic that hits its wearer back at the boss",
	"feather":  "the bar starts full",
	"pearl":    "Tonic gives twice the MP",
	"crest":    "the first blow in a fight halved",
}

// defaultGear: the free ones keep the fight as it was (none, or a trade);
// the rest are bought with shards; the last three only bosses drop.
var defaultGear = []gearItem{
	{ID: "sword", Name: "Iron Sword", Slot: "weapon", Power: 10, Tag: "BASIC"},
	{ID: "staff", Name: "Oak Staff", Slot: "weapon", Power: 6, Mag: 3, Str: -3, Tag: "MAGIC"},
	{ID: "flamebrand", Name: "Flamebrand", Slot: "weapon", Price: 30, Power: 12, Str: 1, Elem: "fire", Tag: "FIRE HIT"},
	{ID: "frostlance", Name: "Frostlance", Slot: "weapon", Price: 30, Power: 12, Str: 1, Elem: "ice", Tag: "ICE HIT"},
	{ID: "stormbow", Name: "Storm Bow", Slot: "weapon", Price: 35, Power: 11, Spd: 2, Elem: "bolt", Tag: "BOLT HIT"},
	{ID: "holyrod", Name: "Holy Rod", Slot: "weapon", Price: 40, Power: 7, Mag: 3, Elem: "holy", Special: "heal", Tag: "HEAL+30%"},
	{ID: "twinfangs", Name: "Twin Fangs", Slot: "weapon", Price: 45, Power: 9, Lck: 5, Special: "twin", Tag: "2 HITS"},
	{ID: "greataxe", Name: "Great Axe", Slot: "weapon", Price: 60, Power: 16, Str: 6, Spd: -3, Special: "sunder", Tag: "SUNDER"},
	{ID: "leather", Name: "Leather", Slot: "armor", Tag: "BASIC"},
	{ID: "tunic", Name: "Tunic", Slot: "armor", MDef: 3, Def: -3, MP: 5, Tag: "MP+5"},
	{ID: "plate", Name: "Plate Mail", Slot: "armor", Price: 35, Def: 7, Spd: -2, Tag: "HEAVY"},
	{ID: "magerobe", Name: "Mage Robe", Slot: "armor", Price: 35, MDef: 5, MP: 15, Tag: "MP+15"},
	{ID: "drakemail", Name: "Drake Mail", Slot: "armor", Price: 50, Def: 3, Special: "firewall", Tag: "FIRE/2"},
	{ID: "mirrormail", Name: "Mirrormail", Slot: "armor", Price: 60, MDef: 3, Special: "mirror", Tag: "REFLECT"},
	{ID: "trinket", Name: "Trinket", Slot: "charm", Tag: "BASIC"},
	{ID: "herbcharm", Name: "Herb Charm", Slot: "charm", HP: 15, Spd: -1, Tag: "HP+15"},
	{ID: "powerring", Name: "Power Ring", Slot: "charm", Price: 25, Str: 3, Tag: "STR+3"},
	{ID: "hastepin", Name: "Haste Pin", Slot: "charm", Price: 30, Spd: 3, Special: "haste", Tag: "FAST"},
	{ID: "guardgem", Name: "Guard Gem", Slot: "charm", Price: 30, Def: 3, Special: "taunt", Tag: "TAUNT"},
	{ID: "lifecharm", Name: "Life Charm", Slot: "charm", Price: 50, Special: "life", Tag: "AUTOLIFE"},
	{ID: "manapearl", Name: "Mana Pearl", Slot: "charm", Price: 40, MP: 10, Special: "mana", Tag: "MP REGEN"},
	{ID: "luckycoin", Name: "Lucky Coin", Slot: "charm", Price: 40, Lck: 10, Special: "lucky", Tag: "SHARDS+"},
	{ID: "seerlens", Name: "Seer Lens", Slot: "charm", Price: 30, Special: "scope", Tag: "SCOPE x2"},
	{ID: "ribbon", Name: "Ribbon", Slot: "charm", Price: 70, Special: "ribbon", Tag: "NO ILLS"},
	{ID: "seraphwing", Name: "Seraphwing", Slot: "charm", Price: -1, Spd: 2, Special: "feather", Tag: "QUICK"},
	{ID: "deeppearl", Name: "Deep Pearl", Slot: "charm", Price: -1, MP: 15, Special: "pearl", Tag: "TONIC x2"},
	{ID: "wardcrest", Name: "Ward Crest", Slot: "charm", Price: -1, Def: 5, Special: "crest", Tag: "BLOCK"},
}

// heroBase: every player's stats before gear, what they carry into a fight
// and the shards a victory gives.
type heroBase struct {
	HP          int `json:"hp"`
	MP          int `json:"mp"`
	Str         int `json:"str"`
	Mag         int `json:"mag"`
	Def         int `json:"def"`
	MDef        int `json:"mdef"`
	Spd         int `json:"spd"`
	Lck         int `json:"lck"`
	KO          int `json:"ko,omitempty"` // (seconds knocked out, before one life: no longer used)
	Phoenix     int `json:"phoenix"`      // Phoenix Downs: a friend knocked out back on their feet
	Potions     int `json:"potions"`
	Tonics      int `json:"tonics"`
	Scopes      int `json:"scopes"`
	ShardsWin   int `json:"shards_win"`   // for being in it
	ShardsShare int `json:"shards_share"` // shared by what each did
}

var defaultBase = heroBase{HP: 0, MP: 0, Str: 10, Mag: 10, Def: 10, MDef: 10, Spd: 10, Lck: 5, Phoenix: 2,
	Potions: 3, Tonics: 2, Scopes: 1, ShardsWin: 10, ShardsShare: 30}

// heroRecord: what a player keeps between fights: their own hero, gear and
// shards. A member's follows their card, whatever name they go by.
type heroRecord struct {
	Name   string            `json:"name,omitempty"` // the name they went by last (a member's)
	Shards int               `json:"shards"`
	Owned  []string          `json:"owned,omitempty"`
	Hero   int               `json:"hero"`
	HeroOn bool              `json:"hero_on,omitempty"` // a hero given (else the next by arrival)
	Gear   [slotCount]string `json:"gear"`
	Wins   int               `json:"wins,omitempty"`
	Found  int               `json:"found,omitempty"`  // secrets they found
	Drops  []string          `json:"drops,omitempty"`  // bosses' own items they found
	Level  int               `json:"level,omitempty"`  // 1-99 (0: 1; bsx_levels.go)
	Look   int               `json:"look,omitempty"`   // the hero's colours, 0-3 (heroLooks)
	XP     int               `json:"xp,omitempty"`     // towards the next level
	Refine map[string]int    `json:"refine,omitempty"` // an item's refining, +1 to +9 (bsx_refine.go)
	Spells []string          `json:"spells,omitempty"` // the spells worn, in order (bsx_spells.go; nil: defaultSpells)
}

// stats: a player's stats in the fight.
type stats struct {
	HP, MP, Str, Mag, Def, MDef, Spd, Lck int
	Elem                                  int // the weapon's (elPhys)
	spec                                  map[string]bool
	Level                                 int    // the level they fight on
	Class                                 string // the material's class (bsx_levels.go classOf)
	WP                                    int    // the weapon's power with its refining
}

type armory struct {
	dir     string
	mu      sync.Mutex
	Base    heroBase                 `json:"base"`
	Gear    []gearItem               `json:"gear"`
	heroes  map[string]*heroRecord   // a member's by their number ("#NP-..."), a guest's by name (lower case)
	ownerOf func(name string) string // members.owns: the member number of the member with a name; nil: by name
}

func newArmory(dir string) *armory {
	a := &armory{dir: dir, Base: defaultBase, Gear: append([]gearItem(nil), defaultGear...), heroes: map[string]*heroRecord{}}
	readDoc(filepath.Join(dir, "gear.json"), func(raw []byte) error {
		var g armory
		if err := json.Unmarshal(raw, &g); err != nil {
			return err
		}
		if len(g.Gear) > 0 {
			a.Gear, a.Base = g.Gear, g.Base
			if a.Base.KO != 0 && a.Base.Phoenix == 0 { // (saved before one life: seconds knocked out, no Phoenix Downs)
				a.Base.KO, a.Base.Phoenix = 0, defaultBase.Phoenix
			}
			if a.Base.HP == 150 && a.Base.MP == 40 { // (the defaults before levels: now from the level's table)
				a.Base.HP, a.Base.MP = 0, 0
			}
		}
		return nil
	})
	readDoc(filepath.Join(dir, "heroes.json"), func(raw []byte) error {
		h := map[string]*heroRecord{}
		if err := json.Unmarshal(raw, &h); err != nil {
			return err
		}
		a.heroes = h
		return nil
	})
	if a.heroes == nil {
		a.heroes = map[string]*heroRecord{}
	}
	return a
}

// hkey: the key a player's record is kept under (locked): a member's number,
// else the name (lower case).
func (a *armory) hkey(name string) string {
	if a.ownerOf != nil {
		if n := a.ownerOf(name); n != "" {
			return "#" + n
		}
	}
	return strings.ToLower(name)
}

// keyOf: the key a player's record is kept under, and whether it is a
// member's card.
func (a *armory) keyOf(name string) (string, bool) {
	k := a.hkey(name)
	return k, strings.HasPrefix(k, "#")
}

// peekKey: the record kept under a key, as it is.
func (a *armory) peekKey(k string) (heroRecord, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if r := a.heroes[k]; r != nil {
		return *r, true
	}
	return heroRecord{}, false
}

// attach: the members; the records of names a member has move to the member's
// card (once; merged with one already there).
func (a *armory) attach(owns func(name string) string) {
	if a == nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.ownerOf = owns
	moved := false
	for k, r := range a.heroes {
		if strings.HasPrefix(k, "#") {
			continue
		}
		n := owns(k)
		if n == "" {
			continue
		}
		if r.Name == "" {
			r.Name = k
		}
		if q := a.heroes["#"+n]; q != nil {
			q.Shards += r.Shards
			q.Wins += r.Wins
			q.Found += r.Found
			for _, id := range r.Owned {
				if !containsString(q.Owned, id) {
					q.Owned = append(q.Owned, id)
				}
			}
			for _, d := range r.Drops {
				if !containsString(q.Drops, d) {
					q.Drops = append(q.Drops, d)
				}
			}
		} else {
			a.heroes["#"+n] = r
		}
		delete(a.heroes, k)
		moved = true
	}
	if moved {
		if err := a.saveHeroes(); err != nil {
			log.Printf("armory: %v", err)
		}
	}
}

func containsString(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func (a *armory) saveGear() error {
	raw, _ := json.MarshalIndent(struct {
		Base heroBase   `json:"base"`
		Gear []gearItem `json:"gear"`
	}{a.Base, a.Gear}, "", "  ")
	return writeDoc(filepath.Join(a.dir, "gear.json"), append(raw, '\n'))
}

func (a *armory) saveHeroes() error {
	raw, _ := json.MarshalIndent(a.heroes, "", "  ")
	return writeDoc(filepath.Join(a.dir, "heroes.json"), append(raw, '\n'))
}

// item: the catalog's index of an id, -1 none (locked).
func (a *armory) item(id string) int {
	for i, g := range a.Gear {
		if g.ID == id {
			return i
		}
	}
	return -1
}

// peek: a player's own as it is, without making one (the Member Office).
func (a *armory) peek(name string) (heroRecord, bool) {
	if a == nil {
		return heroRecord{}, false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	r := a.heroes[a.hkey(name)]
	if r == nil {
		return heroRecord{}, false
	}
	return *r, true
}

// record: a player's own (made on first sight; locked).
func (a *armory) record(name string) *heroRecord {
	k := a.hkey(name)
	r := a.heroes[k]
	if r != nil && strings.HasPrefix(k, "#") && r.Name != name && name != "" {
		r.Name = name // a member's latest name
	}
	if r == nil {
		r = &heroRecord{}
		for _, g := range a.Gear {
			if g.Price == 0 {
				switch g.Slot {
				case "weapon":
					if r.Gear[slotWeapon] == "" {
						r.Gear[slotWeapon] = g.ID
					}
				case "armor":
					if r.Gear[slotArmor] == "" {
						r.Gear[slotArmor] = g.ID
					}
				case "charm":
					if r.Gear[slotCharm] == "" {
						r.Gear[slotCharm] = g.ID
					}
				}
			}
		}
		if strings.HasPrefix(k, "#") {
			r.Name = name
		}
		a.heroes[k] = r
	}
	return r
}

// owns: the player may wear item i (it is free, bought or found; locked).
func (a *armory) owns(r *heroRecord, i int) bool {
	if i < 0 || i >= len(a.Gear) {
		return false
	}
	if a.Gear[i].Price == 0 {
		return true
	}
	for _, id := range r.Owned {
		if id == a.Gear[i].ID {
			return true
		}
	}
	return false
}

// statsOf: base and worn gear (locked).
// statsOf: a player's stats on level l (bsx_levels.go): HP and MP from the
// level's table by their class (the base's HP and MP on top), strength,
// magic and speed growing a little with it, the gear on all.
func (a *armory) statsOf(r *heroRecord, l int) stats {
	b := a.Base
	s := stats{HP: b.HP, MP: b.MP, Str: b.Str, Mag: b.Mag, Def: b.Def, MDef: b.MDef, Spd: b.Spd, Lck: b.Lck, spec: map[string]bool{}, Level: l}
	gearStr, gearMag := 0, 0
	s.WP = weaponPower
	for slot, id := range r.Gear {
		i := a.item(id)
		if i < 0 || !a.owns(r, i) || a.Gear[i].Slot != slotNames[slot] {
			continue
		}
		g := refined(a.Gear[i], r.Refine[id])
		if slot == slotWeapon {
			s.WP = g.Power
		}
		gearStr += g.Str
		gearMag += g.Mag
		s.HP += g.HP
		s.MP += g.MP
		s.Str += g.Str
		s.Mag += g.Mag
		s.Def += g.Def
		s.MDef += g.MDef
		s.Spd += g.Spd
		s.Lck += g.Lck
		if g.Special != "" {
			s.spec[g.Special] = true
		}
		if slot == slotWeapon {
			if el := elOf(g.Elem); el > 0 {
				s.Elem = el
			}
		}
	}
	c := classOf(s, gearStr, gearMag)
	s.Class = c.Name
	s.HP += int(tableAt(levelHP, l)*c.HP + 0.5)
	s.MP += int(tableAt(levelMP, l)*c.MP + 0.5)
	h := trait(r.Hero) // the hero's lean and knack (bsx_refine.go)
	s.HP, s.MP = int(float64(s.HP)*h.HP+0.5), int(float64(s.MP)*h.MP+0.5)
	s.Str, s.Mag, s.Def, s.MDef, s.Spd, s.Lck = s.Str+h.Str, s.Mag+h.Mag, s.Def+h.Def, s.MDef+h.MDef, s.Spd+h.Spd, s.Lck+h.Lck
	if h.Knack != "" {
		s.spec[h.Knack] = true
	}
	s.Str += strAt(l, c, 0)
	s.Mag += magAt(l, c, 0)
	s.Spd += l / 10
	s.HP = min(9999, max(20, s.HP))
	s.MP = min(999, max(0, s.MP))
	for _, p := range []*int{&s.Str, &s.Mag, &s.Def, &s.MDef, &s.Lck} {
		*p = max(0, *p)
	}
	s.Spd = max(1, s.Spd)
	return s
}

// role: what the gear makes its wearer (the armory and the party show it):
// 1 tank, 2 healer, 3 damage, 4 support.
func (s stats) role() int {
	switch {
	case s.spec["taunt"]:
		return 1
	case s.spec["heal"]:
		return 2
	case s.spec["scope"], s.spec["sunder"], s.spec["haste"]:
		return 4
	}
	return 3
}

// gearValid: a catalog the program can show (names, slots, prices, ids).
func gearValid(g []gearItem) error {
	if len(g) == 0 || len(g) > maxGear {
		return fmt.Errorf("1 to %d items (the catalog holds the %d spells too).", maxGear, spCount)
	}
	ids := map[string]bool{}
	free := map[string]bool{}
	for i, it := range g {
		if it.ID == "" || ids[it.ID] {
			return fmt.Errorf("item %d: an id of its own.", i+1)
		}
		ids[it.ID] = true
		if it.Name == "" || len(viewChars(it.Name)) > 10 {
			return fmt.Errorf("%s: a name of 1-10 characters.", it.ID)
		}
		if len(viewChars(it.Tag)) > 8 {
			return fmt.Errorf("%s: a tag of 8 characters at most.", it.ID)
		}
		ok := false
		for _, s := range slotNames {
			ok = ok || it.Slot == s
		}
		if !ok {
			return fmt.Errorf("%s: slot weapon, armor or charm.", it.ID)
		}
		if it.Price < -1 || it.Price > 9999 {
			return fmt.Errorf("%s: a price of -1 to 9999.", it.ID)
		}
		if it.Elem != "" && elOf(it.Elem) <= 0 {
			return fmt.Errorf("%s: element fire, ice, bolt or holy.", it.ID)
		}
		if it.Special != "" && gearSpecials[it.Special] == "" {
			return fmt.Errorf("%s: no special %q.", it.ID, it.Special)
		}
		for _, v := range []int{it.Str, it.Mag, it.Def, it.MDef, it.Spd, it.Lck} {
			if v < -50 || v > 50 {
				return fmt.Errorf("%s: stats from -50 to 50.", it.ID)
			}
		}
		if it.HP < -100 || it.HP > 500 || it.MP < -50 || it.MP > 200 {
			return fmt.Errorf("%s: HP -100 to 500, MP -50 to 200.", it.ID)
		}
		if it.Power < 0 || it.Power > 60 || it.Power > 0 && it.Slot != "weapon" {
			return fmt.Errorf("%s: a power of 0 to 60, for a weapon only.", it.ID)
		}
		if it.Price == 0 {
			free[it.Slot] = true
		}
	}
	for _, s := range slotNames {
		if !free[s] {
			return fmt.Errorf("every slot needs a free item (price 0): none for %s.", s)
		}
	}
	return nil
}

func baseValid(b heroBase) error {
	switch {
	case b.HP < 0 || b.HP > 9999, b.MP < 0 || b.MP > 999:
		return errors.New("HP 20-9999, MP 0-999.")
	case b.Str < 0 || b.Str > 99, b.Mag < 0 || b.Mag > 99, b.Def < 0 || b.Def > 99, b.MDef < 0 || b.MDef > 99,
		b.Spd < 1 || b.Spd > 99, b.Lck < 0 || b.Lck > 99:
		return errors.New("stats 0-99 (speed 1-99).")
	case b.Potions < 0 || b.Potions > 9, b.Tonics < 0 || b.Tonics > 9, b.Scopes < 0 || b.Scopes > 9, b.Phoenix < 0 || b.Phoenix > 9:
		return errors.New("0-9 potions, tonics, scopes and Phoenix Downs.")
	case b.ShardsWin < 0 || b.ShardsWin > 9999, b.ShardsShare < 0 || b.ShardsShare > 9999:
		return errors.New("shards 0-9999.")
	}
	return nil
}

// setGear: the admin's catalog and base stats (JSON), checked.
func (a *armory) setGear(raw []byte) error {
	var g struct {
		Base heroBase   `json:"base"`
		Gear []gearItem `json:"gear"`
	}
	if err := json.Unmarshal(raw, &g); err != nil {
		return fmt.Errorf("Not JSON: %v", err)
	}
	if err := gearValid(g.Gear); err != nil {
		return err
	}
	if err := baseValid(g.Base); err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.Gear, a.Base = g.Gear, g.Base
	return a.saveGear()
}

// gearJSON: the catalog and base stats as the admin edits them.
func (a *armory) gearJSON() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	raw, _ := json.MarshalIndent(struct {
		Base heroBase   `json:"base"`
		Gear []gearItem `json:"gear"`
	}{a.Base, a.Gear}, "", "  ")
	return string(raw)
}

func (a *armory) resetGear() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.Gear, a.Base = append([]gearItem(nil), defaultGear...), defaultBase
	return a.saveGear()
}

// heroRow: a player for the admin page.
type heroRow struct {
	Name         string
	Shards, Wins int
	Owned, Found int
	Gear         string
	Spells       string // the spells worn (bsx_spells.go)
	Drops        string
	Level        int
	XP, Need     int // XP towards the next level, and what it takes (0 at the top)
	Power        int // their power on their level (bsx_refine.go)
}

func (a *armory) list() []heroRow {
	a.mu.Lock()
	defer a.mu.Unlock()
	var out []heroRow
	for name, r := range a.heroes {
		if r.Name != "" {
			name = r.Name
		}
		var worn []string
		for _, id := range r.Gear {
			if i := a.item(id); i >= 0 {
				n := a.Gear[i].Name
				if k := r.Refine[id]; k > 0 {
					n += fmt.Sprintf(" +%d", k)
				}
				worn = append(worn, n)
			}
		}
		var sp []string
		for _, k := range wornSpells(r) {
			sp = append(sp, spells[k].Name)
		}
		need := 0
		if r.level() < levelMax {
			need = levelNeed(r.level())
		}
		out = append(out, heroRow{Name: name, Shards: r.Shards, Wins: r.Wins, Owned: len(r.Owned), Found: r.Found,
			Gear: strings.Join(worn, ", "), Spells: strings.Join(sp, ", "), Drops: strings.Join(r.Drops, ", "), Level: r.level(), XP: r.XP, Need: need,
			Power: a.statsOf(r, r.level()).power()})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Level != out[j].Level {
			return out[i].Level > out[j].Level
		}
		return out[i].Shards > out[j].Shards || out[i].Shards == out[j].Shards && out[i].Name < out[j].Name
	})
	return out
}

// give: shards to a player (the admin; negative takes).
func (a *armory) give(name string, n int) error {
	if strings.TrimSpace(name) == "" {
		return errors.New("Who?")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	r := a.record(name)
	r.Shards = max(0, r.Shards+n)
	return a.saveHeroes()
}

// setLevel: a player's level from the admin page (their XP to the next
// from 0).
func (a *armory) setLevel(name string, l int) error {
	if strings.TrimSpace(name) == "" {
		return errors.New("Who?")
	}
	if l < levelStart || l > levelMax {
		return fmt.Errorf("A level of %d to %d.", levelStart, levelMax)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	r := a.record(name)
	r.Level, r.XP = l, 0
	return a.saveHeroes()
}

// forget: a player starts over.
func (a *armory) forget(name string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.heroes, a.hkey(name))
	return a.saveHeroes()
}

// catalog: the program's part "NPE1": a 16-byte head ("NPE1", the number of
// items), then 32 bytes an item: name (10), tag (8), slot (0-2), price (16
// bits, $FFFF not sold), str, mag, def, mdef, spd, lck (signed), HP / 5, MP /
// 5 (signed), element (0 none, 1 fire, 2 ice, 3 bolt, 4 holy), 2 spare.
func (a *armory) catalog() []byte {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]byte, 16+32*(len(a.Gear)+spCount))
	copy(out, "NPE1")
	out[4] = byte(len(a.Gear) + spCount) // the items, the spells after the gear (bsx_spells.go)
	out[5] = byte(len(a.Gear))
	spellCatalog(out[16+32*len(a.Gear):])
	for i, g := range a.Gear {
		p := out[16+32*i:]
		for k := 0; k < 18; k++ {
			p[k] = ' '
		}
		copy(p[0:10], viewChars(g.Name))
		copy(p[10:18], viewChars(g.Tag))
		for s, n := range slotNames {
			if n == g.Slot {
				p[18] = byte(s)
			}
		}
		price := g.Price
		if price < 0 {
			price = 0xFFFF
		}
		p[19], p[20] = byte(price), byte(price>>8)
		for k, v := range []int{g.Str, g.Mag, g.Def, g.MDef, g.Spd, g.Lck, g.HP / 5, g.MP / 5} {
			p[21+k] = byte(int8(max(-128, min(127, v))))
		}
		if el := elOf(g.Elem); el > 0 {
			p[29] = byte(el)
		}
		if g.Slot == "weapon" {
			p[30] = byte(refined(g, 0).Power)
		}
		p[31] = byte(refineBase(g) / 5) // the refining's cost: refineCost (bsx_refine.go)
	}
	return out
}
