package main

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

// The arena's duel (ROADMAP E6, research/pvp-duell.md; the user 2026-11-28:
// "kolla om vi kan bygga pvp matchen som i boss fighten men ... 1 vs 1 till
// att börja med", "kör 1 mot 1 först, 1,5 s, visa mätaren, egen
// utrustning"): two players, each with their own hero, level and gear, in
// the boss fight's way.
//
//   - Active time: the bar fills all the time (as in the boss fight: 4 s at
//     speed 10); waiting in a menu costs ("är man långsam i menyerna kan man
//     bestrafas").
//   - A spell is cast in 1.5 s; the other sees only "casts" and its bar
//     until it lands ("denne ska inte se vad man castar innan själva casten
//     kommer"): the server never sends which before. A blow takes 0.5 s and
//     shows as "attacks". The rest is at once.
//   - Defences against what is hidden, each for a full bar: Reflect (the
//     next spell that lands on its wearer goes back on its caster, 8 s),
//     Protect (blows halved, 10 s), Shell (spells halved, 10 s), Guard (the
//     next blow halved; Cael a third less again).
//   - Damage: the boss fight's formulas (gear, refining, the heroes' knacks)
//     times duelScale: about a ninth of the HP a blow on the level.
//   - Elo ranks by name (a member's card), shards for a win (a day's first
//     ten), the time limit 5 minutes (then the larger part of its HP left
//     wins).
//
// The program is the fight's (battle.s in its duel mode, the document's
// mode byte); it reads duelChannel four times a second and sends its
// commands on $2F80-$2FBF.

const (
	duelChannel    = 0x3F4C // in Main's live range (the radio's lists: $3F44-$3F4B)
	duelCmd        = 0x2F80 // + a command (duelAttack ..)
	duelAccept     = 0x2F98 // the challenge to me: yes
	duelDecline    = 0x2F99 // no, or my own taken back
	duelDone       = 0x2F9A // the results seen: the lobby again
	duelChallenge  = 0x2FA0 // + the one's id (0-31): a challenge
	duelPacket     = 344
	arenaMusic     = 254 // the radio station that is the duels' music (MSU-1 track $F0FE; bsx_radio.go)
	duelCastTime   = 1500 * time.Millisecond
	duelSwing      = 500 * time.Millisecond
	duelSeenFor    = 6 * time.Second  // in the arena while its program asks within it
	duelEnterFor   = 20 * time.Second // in it from the first of its parts fetched, while the program loads
	duelPartsKey   = "duel:"          // the arena's parts' group in the fast store (battleFile)
	duelAskFor     = 30 * time.Second // a challenge waits this long
	duelCountFor   = 3 * time.Second  // the count before a duel
	duelLimit      = 5 * time.Minute  // then the larger part of the HP left wins
	duelShieldFor  = 10 * time.Second // Protect, Shell
	duelReflectFor = 8 * time.Second
	duelShown      = 6  // the lobby's players in the packet
	duelIDs        = 32 // the ids a challenge goes to
	duelDayWins    = 10 // the wins a day that give shards
	duelEloK       = 32
	duelEloStart   = 1000
)

// the duel's commands ($2F80 + this)
const (
	duelAttack = iota
	duelFire
	duelIce
	duelBolt
	duelCure
	duelPotion
	duelTonic
	duelGuard
	duelReflect
	duelProtect
	duelShell
	duelCmds
)

// duelSlot + k: the spell worn in place k (bsx_spells.go; $2F8B-$2F8E);
// duelSpell + a spell's id: one of the new spells on its way (the cast's
// command, never a channel)
const (
	duelSlot  = duelCmds
	duelSpell = 32
)

// duelSpellCmd: the duel's own command for spell k (Fire, Ice, Bolt, Cure),
// else duelSpell + k.
func duelSpellCmd(k int) int {
	switch k {
	case spFire:
		return duelFire
	case spIce:
		return duelIce
	case spBolt:
		return duelBolt
	case spCure:
		return duelCure
	}
	return duelSpell + k
}

// duelCmdSpell: the spell a command is (-1 none).
func duelCmdSpell(cmd int) int {
	if cmd >= duelSpell && cmd < duelSpell+spCount {
		return cmd - duelSpell
	}
	for k := 0; k < spCount; k++ {
		if duelSpellCmd(k) == cmd {
			return k
		}
	}
	return -1
}

// duelCmdName: a command's name.
func duelCmdName(cmd int) string {
	if cmd >= 0 && cmd < duelCmds {
		return duelNames[cmd]
	}
	if k := duelCmdSpell(cmd); k >= 0 {
		return spells[k].Name
	}
	return "?"
}

// duelCmdCost: a command's MP on a level (a spell's from its table).
func duelCmdCost(cmd, level int) int {
	if cmd >= 0 && cmd < duelCmds {
		return duelCost(cmd, level)
	}
	k := duelCmdSpell(cmd)
	if k < 0 || spells[k].DuelMP == 0 {
		return 0
	}
	return int(math.Ceil(float64(spells[k].DuelMP) * tableAt(levelMP, max(level, 1)) / 64))
}

var duelNames = [duelCmds]string{"Attack", "Fire", "Ice", "Bolt", "Cure", "Potion", "Tonic", "Guard", "Reflect", "Protect", "Shell"}
var duelMP = [duelCmds]int{0, 8, 8, 8, 8, 0, 0, 0, 6, 5, 5} // in 64ths of the level's MP (duelCost)

// duelCost: a command's MP on a level: duelMP 64ths of the MP table there
// (a spell an eighth): so many spells on every level (a Mage about 13, a
// Hybrid 7), as a duel is about as long on every level.
func duelCost(cmd, level int) int {
	if duelMP[cmd] == 0 {
		return 0
	}
	return int(math.Ceil(float64(duelMP[cmd]) * tableAt(levelMP, max(level, 1)) / 64))
}

// the deeds' kinds in the packet (the program's animations)
const (
	dkNone = iota
	dkAttack
	dkFire
	dkIce
	dkBolt
	dkCure
	dkPotion
	dkTonic
	dkGuard
	dkReflect
	dkProtect
	dkShell
	dkKO
	dkHoly // the spells after the first ones (bsx_spells.go)
	dkDrain
	dkPoison
	dkSlow
	dkSilence
	dkHaste
	dkRegen
	dkDispel
)

// the spells on a duelist (the packet's byte 29 of its block)
const (
	dxPoison  = 1
	dxSlow    = 2
	dxSilence = 4
	dxHaste   = 8
	dxRegen   = 16
)

// the deeds' flags
const (
	dfCrit      = 1
	dfReflected = 2 // a spell sent back by Reflect: it hit its caster
	dfHalved    = 4 // Guard, Protect or Shell took half
	dfHeal      = 8
	dfNone      = 16 // no effect (a Ribbon, a Haste Pin against Slow)
)

// the duelists' flags in the packet
const (
	dsCasting = 1 // a spell on its way (which: only to its caster)
	dsSwing   = 2 // a blow on its way
	dsGuard   = 4
	dsReflect = 8
	dsProtect = 16
	dsShell   = 32
	dsKO      = 64
)

// duelist: one side of a duel.
type duelist struct {
	voter, Name             string
	Hero, Look              int
	st                      stats
	HP, MP                  int
	Ready                   time.Time // the bar full
	from                    time.Time // the bar empty (its start)
	cast                    int       // the command on its way (-1 none)
	castFrom                time.Time
	lands                   time.Time
	guard                   bool
	reflect, protect, shell time.Time // until
	potions, tonics         int
	spells                  []int     // the spells worn (bsx_spells.go)
	poison, slow, silence   time.Time // the other's spells on it, until
	haste, regen            time.Time // its own
	poisonAt, regenAt       time.Time // the last bite, the last mend
}

// hexes: the spells on d now (the packet's byte 29 of its block).
func (d *duelist) hexes(now time.Time) byte {
	var b byte
	for _, s := range []struct {
		until time.Time
		bit   byte
	}{{d.poison, dxPoison}, {d.slow, dxSlow}, {d.silence, dxSilence}, {d.haste, dxHaste}, {d.regen, dxRegen}} {
		if now.Before(s.until) {
			b |= s.bit
		}
	}
	return b
}

func (d *duelist) flags(now time.Time) byte {
	var f byte
	switch {
	case d.cast == duelAttack:
		f |= dsSwing
	case d.cast >= 0:
		f |= dsCasting
	}
	if d.guard {
		f |= dsGuard
	}
	if now.Before(d.reflect) {
		f |= dsReflect
	}
	if now.Before(d.protect) {
		f |= dsProtect
	}
	if now.Before(d.shell) {
		f |= dsShell
	}
	if d.HP <= 0 {
		f |= dsKO
	}
	return f
}

// bar: 0-255 from its start to full
func (d *duelist) bar(now time.Time) byte {
	if d.cast >= 0 {
		return 0
	}
	if !now.Before(d.Ready) {
		return 255
	}
	total := d.Ready.Sub(d.from)
	if total <= 0 {
		return 255
	}
	return byte(255 * now.Sub(d.from) / total)
}

type duelDeed struct {
	Seq         int
	Who, Target int // the side (0, 1)
	Kind        int
	Flags       int
	Amount      int
	Name        string
}

type duelMatch struct {
	id      int // 1-65535 (from a random one at the server's start): the program knows a new duel by it
	side    [2]*duelist
	start   time.Time // the count's end
	ended   time.Time
	winner  int // -1 a draw
	over    bool
	seq     int
	deeds   []duelDeed
	results [2]duelResult
}

type duelResult struct {
	Delta, Rating, Shards int
}

// duelRank: a player's record in the arena (bsx/duel.json).
type duelRank struct {
	Name    string `json:"name"`
	Rating  int    `json:"rating"`
	Wins    int    `json:"wins"`
	Losses  int    `json:"losses"`
	Draws   int    `json:"draws,omitempty"`
	Day     string `json:"day,omitempty"`      // the day of the wins counted for shards
	DayWins int    `json:"day_wins,omitempty"` //   how many
}

// visitor: a player in the arena now.
type visitor struct {
	voter, Name string
	id          int
	seen        time.Time
	asks        string // the voter they challenge
	askedAt     time.Time
	match       *duelMatch
	seenOver    bool // the results seen
}

type duelHall struct {
	mu      sync.Mutex
	arm     *armory
	dir     string
	now     func() time.Time
	rng     *rand.Rand
	vis     map[string]*visitor
	Ranks   map[string]*duelRank `json:"ranks"` // by the armory's key
	nextID  int
	Matches int `json:"matches"` // the duels so far (their ids; kept, from a random one on a new server)
}

// The arena's battle music (an MP3, as a boss's): every duel plays it
// through the MSU-1, round and round.
func (h *duelHall) musicPath() string { return filepath.Join(h.dir, "arena_music.mp3") }
func (h *duelHall) hasMusic() bool    { return fileThere(h.musicPath()) }

// setMusic: the arena's music (nil: none, the duels silent).
func (h *duelHall) setMusic(data []byte) error { return putMusic(h.dir, h.musicPath(), data) }

func newDuelHall(dir string, arm *armory) *duelHall {
	h := &duelHall{arm: arm, dir: dir, now: time.Now, rng: rand.New(rand.NewSource(time.Now().UnixNano())),
		vis: map[string]*visitor{}, Ranks: map[string]*duelRank{}}
	readDoc(filepath.Join(dir, "duel.json"), func(raw []byte) error {
		return json.Unmarshal(raw, h)
	})
	if h.Ranks == nil {
		h.Ranks = map[string]*duelRank{}
	}
	if h.Matches == 0 {
		h.Matches = h.rng.Intn(65535) + 1 // (a new server's ids are not another's)
	}
	return h
}

func (h *duelHall) save() error {
	raw, err := json.MarshalIndent(h, "", " ")
	if err != nil {
		return err
	}
	os.MkdirAll(h.dir, dirPerm)
	return writeAtomic(filepath.Join(h.dir, "duel.json"), raw, 0o644)
}

// rank: a player's record (locked); made at first.
func (h *duelHall) rank(name string) *duelRank {
	k := h.arm.hkey(name)
	r := h.Ranks[k]
	if r == nil {
		r = &duelRank{Name: name, Rating: duelEloStart}
		h.Ranks[k] = r
	}
	r.Name = name
	return r
}

// visit: the player in the arena now (locked).
func (h *duelHall) visit(voter, name string, now time.Time) *visitor {
	v := h.vis[voter]
	if v == nil {
		v = &visitor{voter: voter, Name: name, id: h.freeID()}
		h.vis[voter] = v
	}
	v.seen = now
	return v
}

// arrive: a player whose MiSTer fetched one of the arena's parts (with their
// name; bsxChannelHandler) is in the lobby at once, so the others see them
// while their program loads (the user 2026-11-29: "det kan ta en stund innan
// man ser varandra i den lobbyn"), for duelEnterFor without asking for the
// arena's packet; once their program asks, visit keeps them.
func (h *duelHall) arrive(name, addr string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := h.now()
	h.tidy(now)
	v := h.visit(name+"@"+addr, name, now)
	v.seen = now.Add(duelEnterFor - duelSeenFor) // (tidy keeps a visitor duelSeenFor after it)
}

// freeID: an id no one in the arena has (locked).
func (h *duelHall) freeID() int {
	used := map[int]bool{}
	for _, v := range h.vis {
		used[v.id] = true
	}
	for i := 0; i < duelIDs; i++ {
		k := (h.nextID + i) % duelIDs
		if !used[k] {
			h.nextID = k + 1
			return k
		}
	}
	return h.nextID % duelIDs
}

// tidy: those gone leave (their duel lost when it was on), old challenges go
// (locked).
func (h *duelHall) tidy(now time.Time) {
	for k, v := range h.vis {
		if v.asks != "" && (now.Sub(v.askedAt) > duelAskFor || h.vis[v.asks] == nil) {
			v.asks = ""
		}
		if now.Sub(v.seen) < duelSeenFor {
			continue
		}
		if m := v.match; m != nil && !m.over {
			h.step(m, now)
			if !m.over {
				for i, d := range m.side {
					if d.voter == v.voter {
						d.HP = 0
						h.deed(m, duelDeed{Who: i, Target: i, Kind: dkKO, Name: "Left"})
					}
				}
				h.end(m, now)
			}
		}
		delete(h.vis, k)
	}
}

// newMatch: a duel between two visitors (locked): their stats as the
// armory has them, its count started.
func (h *duelHall) newMatch(a, b *visitor, now time.Time) *duelMatch {
	h.Matches++
	m := &duelMatch{id: h.Matches%65535 + 1, start: now.Add(duelCountFor), winner: -1}
	for i, v := range []*visitor{a, b} {
		h.arm.mu.Lock()
		r := h.arm.record(v.Name)
		st := h.arm.statsOf(r, r.level())
		st.HP = duelHP(st)
		d := &duelist{voter: v.voter, Name: v.Name, Hero: r.Hero, Look: r.Look & 3, st: st, HP: st.HP, MP: st.MP, cast: -1,
			potions: h.arm.Base.Potions, tonics: h.arm.Base.Tonics, spells: wornSpells(r)}
		h.arm.mu.Unlock()
		d.from, d.Ready = m.start, m.start.Add(duelATB(d, m.start))
		m.side[i] = d
		v.match, v.seenOver, v.asks = m, false, ""
	}
	h.save() // (the count of duels kept: a restart goes on from it)
	return m
}

// duelHP: a player's HP in a duel: the class's spread halved (a Mage 0.9
// of the level's, a Knight 1.2; the boss fight's party shields a Mage, a
// duel does not).
func duelHP(st stats) int {
	c := classHybrid
	for _, k := range []heroClass{classKnight, classHealer, classMage} {
		if k.Name == st.Class {
			c = k
		}
	}
	return max(1, int(float64(st.HP)*(1+c.HP)/2/c.HP+0.5))
}

func duelATB(d *duelist, t time.Time) time.Duration {
	b := battleATB * 20 / time.Duration(10+max(1, d.st.Spd))
	if t.Before(d.slow) { // the other's Slow, one's own Haste (bsx_spells.go)
		b *= 2
	} else if t.Before(d.haste) {
		b /= 2
	}
	return b
}

// duelScale, spellScale: the duel's blows and spells on a level, each
// against its own: a usual blow (the iron sword, a Hybrid's strength there)
// and a usual spell (a Mage's magic there) a sixth of the HP there after
// the usual defence. So the level tips neither (the boss fight's blows grow
// with its square, its spells with it), and what a player is better at
// (gear, class, hero, refining) is what counts.
func duelScale(level int) float64 {
	str := 10 + 2*(level/5)
	blow := physDamage(level, str, weaponPower) * defFactor(10)
	return tableAt(levelHP, level) / 6 / blow
}

func spellScale(level int) float64 {
	mag := 10 + 2*(level/5)
	spell := magicDamage(level, mag, spellPower(level)) * defFactor(10)
	return tableAt(levelHP, level) / 6 / spell * duelSpellEdge
}

// duelSpellEdge: a spell a fifth harder than a blow: its cast is a second
// longer (the other acts more often meanwhile) and Reflect may send it back.
const duelSpellEdge = 1.2

func (h *duelHall) deed(m *duelMatch, d duelDeed) {
	m.seq++
	d.Seq = m.seq
	m.deeds = append(m.deeds, d)
	if len(m.deeds) > 6 {
		m.deeds = m.deeds[len(m.deeds)-6:]
	}
}

// act: a command from side i (locked): its bar full, the MP, an item left.
func (h *duelHall) act(m *duelMatch, i, cmd int, now time.Time) (string, error) {
	d := m.side[i]
	switch {
	case m.over:
		return "", errors.New("the duel is over")
	case now.Before(m.start):
		return "", errors.New("not yet")
	case d.cast >= 0 || now.Before(d.Ready):
		return "", errors.New("the bar is not full")
	case cmd < 0 || cmd >= duelSlot+spellSlots:
		return "", errors.New("no such command")
	}
	// a spell: one worn, by its place (duelSlot + k) or Fire .. Cure by
	// their own commands (bsx_spells.go)
	if k := duelCmdSpell(cmd); cmd >= duelSlot || k >= 0 {
		if cmd >= duelSlot {
			if cmd-duelSlot >= len(d.spells) {
				return "", errors.New("no spell worn there")
			}
			k = d.spells[cmd-duelSlot]
			cmd = duelSpellCmd(k)
		} else if !slices.Contains(d.spells, k) {
			return "", errors.New("that spell is not worn")
		}
		switch {
		case spells[k].DuelMP == 0:
			return "", errors.New(spells[k].Name + " is not for a duel")
		case now.Before(d.silence):
			return "", errors.New("silenced")
		}
	}
	switch {
	case d.MP < duelCmdCost(cmd, d.st.Level):
		return "", errors.New("not enough MP")
	case cmd == duelPotion && d.potions <= 0, cmd == duelTonic && d.tonics <= 0:
		return "", errors.New("none left")
	}
	d.MP -= duelCmdCost(cmd, d.st.Level)
	d.guard = false
	switch {
	case cmd == duelAttack:
		d.cast, d.castFrom, d.lands = cmd, now, now.Add(duelSwing)
	case duelCmdSpell(cmd) >= 0:
		d.cast, d.castFrom, d.lands = cmd, now, now.Add(duelCastTime)
	default:
		h.resolve(m, i, cmd, now)
		d.from, d.Ready = now, now.Add(duelATB(d, now))
	}
	return fmt.Sprintf("%s: %s", d.Name, duelCmdName(cmd)), nil
}

// step: what lands by now (locked): blows and spells in their order; a KO
// or the time limit ends it.
func (h *duelHall) step(m *duelMatch, now time.Time) {
	h.ticks(m, now)
	for !m.over {
		first := -1
		for i, d := range m.side {
			if d.cast >= 0 && !now.Before(d.lands) && (first < 0 || d.lands.Before(m.side[first].lands)) {
				first = i
			}
		}
		if first < 0 {
			break
		}
		d := m.side[first]
		cmd, at := d.cast, d.lands
		d.cast = -1
		h.resolve(m, first, cmd, at)
		d.from, d.Ready = at, at.Add(duelATB(d, at))
		if m.side[0].HP <= 0 || m.side[1].HP <= 0 {
			h.end(m, at)
		}
	}
	if !m.over && now.Sub(m.start) >= duelLimit {
		h.end(m, now)
	}
}

// resolve: command cmd of side i lands at t (locked).
func (h *duelHall) resolve(m *duelMatch, i, cmd int, t time.Time) {
	d, o := m.side[i], m.side[1-i]
	roll := func() float64 { return float64(875+h.rng.Intn(126)) / 1000 }
	scale := duelScale(max(d.st.Level, 1))
	switch cmd {
	case duelAttack:
		n := physDamage(d.st.Level, d.st.Str, d.st.WP) * roll() * defFactor(o.st.Def) * scale
		flags := 0
		keen := 0
		if d.st.spec["keen"] {
			keen = 50
		}
		if h.rng.Intn(1000) < min(300, 75+10*d.st.Lck)+keen {
			n *= 1.5
			flags |= dfCrit
		}
		if o.guard {
			n /= 2
			if o.st.spec["bulwark"] {
				n = n * 2 / 3
			}
			o.guard = false
			flags |= dfHalved
		}
		if t.Before(o.protect) {
			n /= 2
			flags |= dfHalved
		}
		amt := max(1, int(n+0.5))
		o.HP = max(0, o.HP-amt)
		h.deed(m, duelDeed{Who: i, Target: 1 - i, Kind: dkAttack, Flags: flags, Amount: amt, Name: "Attack"})
	case duelFire, duelIce, duelBolt:
		n := magicDamage(d.st.Level, d.st.Mag, spellPower(d.st.Level)) * roll() * spellScale(max(d.st.Level, 1))
		if d.st.spec["focus"] {
			n *= 1.10
		}
		target, flags := o, 0
		if t.Before(o.reflect) { // back on its caster
			o.reflect = time.Time{}
			target, flags = d, dfReflected
		}
		n *= defFactor(target.st.MDef)
		if t.Before(target.shell) {
			n /= 2
			flags |= dfHalved
		}
		amt := max(1, int(n+0.5))
		target.HP = max(0, target.HP-amt)
		ti := 1 - i
		if target == d {
			ti = i
		}
		h.deed(m, duelDeed{Who: i, Target: ti, Kind: dkFire + cmd - duelFire, Flags: flags, Amount: amt, Name: duelNames[cmd]})
	case duelSpell + spHoly, duelSpell + spDrain, duelSpell + spPoison, duelSpell + spSlow, duelSpell + spSilence, duelSpell + spHaste, duelSpell + spRegen, duelSpell + spDispel:
		h.cast(m, i, cmd-duelSpell, t, roll)
	case duelCure:
		n := int(magicDamage(d.st.Level, d.st.Mag, spellPower(d.st.Level))*roll()*spellScale(max(d.st.Level, 1))*0.9 + 0.5)
		if d.st.spec["heal"] {
			n = n * 13 / 10
		}
		if d.st.spec["mend"] {
			n = n * 115 / 100
		}
		n = min(n, d.st.HP-d.HP)
		d.HP += n
		h.deed(m, duelDeed{Who: i, Target: i, Kind: dkCure, Flags: dfHeal, Amount: n, Name: "Cure"})
	case duelPotion:
		d.potions--
		n := min(d.st.HP/5, d.st.HP-d.HP)
		d.HP += n
		h.deed(m, duelDeed{Who: i, Target: i, Kind: dkPotion, Flags: dfHeal, Amount: n, Name: "Potion"})
	case duelTonic:
		d.tonics--
		n := min(max(15, d.st.MP/2), d.st.MP-d.MP)
		d.MP += n
		h.deed(m, duelDeed{Who: i, Target: i, Kind: dkTonic, Flags: dfHeal, Amount: n, Name: "Tonic"})
	case duelGuard:
		d.guard = true
		d.MP = min(d.st.MP, d.MP+4)
		h.deed(m, duelDeed{Who: i, Target: i, Kind: dkGuard, Name: "Guard"})
	case duelReflect:
		d.reflect = t.Add(duelReflectFor)
		h.deed(m, duelDeed{Who: i, Target: i, Kind: dkReflect, Name: "Reflect"})
	case duelProtect:
		d.protect = t.Add(duelShieldFor)
		h.deed(m, duelDeed{Who: i, Target: i, Kind: dkProtect, Name: "Protect"})
	case duelShell:
		d.shell = t.Add(duelShieldFor)
		h.deed(m, duelDeed{Who: i, Target: i, Kind: dkShell, Name: "Shell"})
	}
}

// knockedOut: side i's KO already a deed (one who left)
func (m *duelMatch) knockedOut(i int) bool {
	for _, d := range m.deeds {
		if d.Kind == dkKO && d.Target == i {
			return true
		}
	}
	return false
}

// end: the duel over at t (locked): the winner (a KO, else the larger part
// of the HP left, else a draw), Elo, shards for a win (a day's first ten).
func (h *duelHall) end(m *duelMatch, t time.Time) {
	if m.over {
		return
	}
	m.over, m.ended = true, t
	a, b := m.side[0], m.side[1]
	switch {
	case a.HP <= 0 && b.HP > 0:
		m.winner = 1
	case b.HP <= 0 && a.HP > 0:
		m.winner = 0
	default:
		pa, pb := float64(a.HP)/float64(max(1, a.st.HP)), float64(b.HP)/float64(max(1, b.st.HP))
		switch {
		case pa > pb:
			m.winner = 0
		case pb > pa:
			m.winner = 1
		}
	}
	for i := range m.side {
		if m.side[i].HP <= 0 && m.winner != i && !m.knockedOut(i) {
			h.deed(m, duelDeed{Who: i, Target: i, Kind: dkKO, Name: "KO"})
		}
	}
	ra, rb := h.rank(a.Name), h.rank(b.Name)
	ea := 1 / (1 + math.Pow(10, float64(rb.Rating-ra.Rating)/400))
	sa := 0.5
	switch m.winner {
	case 0:
		sa = 1
	case 1:
		sa = 0
	}
	da := int(math.Round(duelEloK * (sa - ea)))
	ra.Rating += da
	rb.Rating -= da
	m.results[0].Delta, m.results[1].Delta = da, -da
	m.results[0].Rating, m.results[1].Rating = ra.Rating, rb.Rating
	day := t.Format("2006-01-02")
	for i, r := range []*duelRank{ra, rb} {
		switch {
		case m.winner == i:
			r.Wins++
			if r.Day != day {
				r.Day, r.DayWins = day, 0
			}
			if r.DayWins < duelDayWins {
				r.DayWins++
				n := int(10*shardScale(m.side[i].st.Level) + 0.5)
				m.results[i].Shards = n
				h.arm.give(m.side[i].Name, n)
			}
		case m.winner < 0:
			r.Draws++
		default:
			r.Losses++
		}
	}
	h.save()
}

// command: a player's channel (Main's vote post): a challenge, an answer,
// a command in the duel, the results seen.
func (h *duelHall) command(voter, name string, ch int) (string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := h.now()
	h.tidy(now)
	v := h.visit(voter, name, now)
	if m := v.match; m != nil {
		h.step(m, now)
	}
	switch {
	case ch >= duelChallenge && ch < duelChallenge+duelIDs:
		if v.match != nil && !v.match.over {
			return "", errors.New("in a duel")
		}
		var to *visitor
		for _, o := range h.vis {
			if o.id == ch-duelChallenge && o != v {
				to = o
			}
		}
		if to == nil || to.match != nil && !to.match.over {
			return "", errors.New("not here, or in a duel")
		}
		v.match = nil
		if to.asks == v.voter && now.Sub(to.askedAt) <= duelAskFor { // both asked: on
			h.newMatch(to, v, now)
			return fmt.Sprintf("%s and %s duel", to.Name, v.Name), nil
		}
		v.asks, v.askedAt = to.voter, now
		return fmt.Sprintf("%s challenges %s", v.Name, to.Name), nil
	case ch == duelAccept:
		for _, o := range h.vis {
			if o.asks == v.voter && now.Sub(o.askedAt) <= duelAskFor && (o.match == nil || o.match.over) {
				v.match = nil
				h.newMatch(o, v, now)
				return fmt.Sprintf("%s and %s duel", o.Name, v.Name), nil
			}
		}
		return "", errors.New("no challenge")
	case ch == duelDecline:
		v.asks = ""
		for _, o := range h.vis {
			if o.asks == v.voter {
				o.asks = ""
			}
		}
		return v.Name + " declines", nil
	case ch == duelDone:
		if v.match != nil && v.match.over {
			v.match, v.seenOver = nil, true
		}
		return v.Name + " back in the lobby", nil
	case ch >= duelCmd && ch < duelCmd+duelSlot+spellSlots:
		m := v.match
		if m == nil {
			return "", errors.New("not in a duel")
		}
		for i, d := range m.side {
			if d.voter == voter {
				return h.act(m, i, ch-duelCmd, now)
			}
		}
	}
	return "", errors.New("no such command")
}

func isDuelChannel(ch int) bool {
	return ch >= duelCmd && ch < duelCmd+duelSlot+spellSlots || ch >= duelAccept && ch <= duelDone || ch >= duelChallenge && ch < duelChallenge+duelIDs
}

// packet: the arena as this player sees it ("NPD1", 344 bytes):
//
//	0   "NPD1"
//	4   state: 0 the lobby, 1 my challenge out, 2 challenged, 3 the count, 4 the duel, 5 over
//	5   seconds left (the count; a challenge's)
//	6   the deeds' last sequence number (16 bits)
//	8   over: 1 won, 2 lost, 3 a draw; 9 the rating's change (signed),
//	    10 the rating now, 12 the shards won, 14 the duel's time (s) (16 bits)
//	16  me, 48 the other: there, hero | look << 2, HP, its most, MP, its most
//	    (16 bits), the bar (0-255), flags (dsCasting ..), the cast's part
//	    (0-255), its command (mine; the other's: 255), potions, tonics,
//	    level, rating (16 bits), name (10)
//	80  6 deeds of 16: sequence (16 bits), who (0 me, 1 the other), the
//	    kind (dk*), its target, flags (df*), amount (16 bits), name (8)
//	176 the lobby, 6 of 16: flags (1 there, 2 challenges me, 4 in a duel,
//	    8 I challenge them), id, level, -, rating, power (16 bits), name (10)
//	272 the top line (48)
//	320 each command's MP (the duel's level); 331 the duel's id (16 bits, 0 none)
//	336 the spells worn (bsx_spells.go): each place's MP (255 not for a
//	    duel), 340 their spells (255 none); 29 of each duelist's block: the
//	    spells on it (1 poison, 2 slow, 4 silence, 8 haste, 16 regen)
func (h *duelHall) packet(name, addr string) []byte {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := h.now()
	h.tidy(now)
	voter := name + "@" + addr
	v := h.visit(voter, name, now)
	out := make([]byte, duelPacket)
	copy(out, "NPD1")
	text := func(at, n int, s string) {
		b := viewChars(s)
		for k := 0; k < n; k++ {
			out[at+k] = ' '
			if k < len(b) {
				out[at+k] = b[k]
			}
		}
	}
	line := ""
	m := v.match
	if m != nil {
		h.step(m, now)
		me := 0
		if m.side[1].voter == voter {
			me = 1
		}
		switch {
		case m.over:
			out[4] = 5
			out[8] = map[int]byte{me: 1, 1 - me: 2, -1: 3}[m.winner]
			res := m.results[me]
			out[9] = byte(int8(max(-128, min(127, res.Delta))))
			binary.LittleEndian.PutUint16(out[10:], uint16(max(0, res.Rating)))
			binary.LittleEndian.PutUint16(out[12:], uint16(res.Shards))
			binary.LittleEndian.PutUint16(out[14:], uint16(m.ended.Sub(m.start).Seconds()+0.5))
			line = map[byte]string{1: "You win. A: the lobby", 2: "You lose. A: the lobby", 3: "A draw. A: the lobby"}[out[8]]
		case now.Before(m.start):
			out[4] = 3
			out[5] = byte(m.start.Sub(now).Seconds() + 0.99)
			line = fmt.Sprintf("%s against %s", m.side[me].Name, m.side[1-me].Name)
		default:
			out[4] = 4
			left := duelLimit - now.Sub(m.start)
			line = fmt.Sprintf("%d:%02d left", int(left.Minutes()), int(left.Seconds())%60)
		}
		binary.LittleEndian.PutUint16(out[6:], uint16(m.seq))
		binary.LittleEndian.PutUint16(out[331:], uint16(m.id))
		for k, d := range []*duelist{m.side[me], m.side[1-me]} {
			p := 16 + 32*k
			out[p] = 1
			out[p+1] = byte(d.Hero | d.Look<<2)
			binary.LittleEndian.PutUint16(out[p+2:], uint16(d.HP))
			binary.LittleEndian.PutUint16(out[p+4:], uint16(d.st.HP))
			binary.LittleEndian.PutUint16(out[p+6:], uint16(d.MP))
			binary.LittleEndian.PutUint16(out[p+8:], uint16(d.st.MP))
			out[p+10] = d.bar(now)
			out[p+11] = d.flags(now)
			out[p+13] = 255
			if d.cast >= 0 {
				span := d.lands.Sub(d.castFrom)
				if span > 0 {
					out[p+12] = byte(min(255, int(255*now.Sub(d.castFrom)/span)))
				}
				if k == 0 { // which: only to its caster
					out[p+13] = byte(d.cast)
				}
			}
			out[p+14], out[p+15], out[p+16] = byte(d.potions), byte(d.tonics), byte(d.st.Level)
			out[p+29] = d.hexes(now) // the spells on it (dx*)
			binary.LittleEndian.PutUint16(out[p+17:], uint16(h.rank(d.Name).Rating))
			text(p+19, 10, d.Name)
		}
		for k, d := range m.deeds {
			p := 80 + 16*k
			binary.LittleEndian.PutUint16(out[p:], uint16(d.Seq))
			side := func(s int) byte {
				if m.side[s].voter == voter {
					return 0
				}
				return 1
			}
			out[p+2], out[p+3], out[p+4], out[p+5] = side(d.Who), byte(d.Kind), side(d.Target), byte(d.Flags)
			binary.LittleEndian.PutUint16(out[p+6:], uint16(d.Amount))
			text(p+8, 8, d.Name)
		}
	} else {
		out[4] = 0
		for _, o := range h.vis {
			if o.asks == voter && now.Sub(o.askedAt) <= duelAskFor && (o.match == nil || o.match.over) {
				out[4] = 2
				out[5] = byte((duelAskFor - now.Sub(o.askedAt)).Seconds())
				line = o.Name + " challenges you"
			}
		}
		if out[4] == 0 && v.asks != "" {
			out[4] = 1
			out[5] = byte((duelAskFor - now.Sub(v.askedAt)).Seconds())
			if o := h.vis[v.asks]; o != nil {
				line = "Waiting for " + o.Name
			}
		}
		if line == "" {
			line = "Pick a player to challenge"
		}
	}
	// the lobby: the others here, the best first
	var others []*visitor
	for _, o := range h.vis {
		if o != v {
			others = append(others, o)
		}
	}
	h.arm.mu.Lock()
	type row struct {
		v             *visitor
		rating, power int
		level         int
	}
	var rows []row
	for _, o := range others {
		r := h.arm.record(o.Name)
		st := h.arm.statsOf(r, r.level())
		rows = append(rows, row{o, h.rank(o.Name).Rating, st.power(), r.level()})
	}
	h.arm.mu.Unlock()
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].rating != rows[j].rating {
			return rows[i].rating > rows[j].rating
		}
		return rows[i].v.Name < rows[j].v.Name
	})
	for k, r := range rows {
		if k == duelShown {
			break
		}
		p := 176 + 16*k
		f := byte(1)
		if r.v.asks == voter {
			f |= 2
		}
		if r.v.match != nil && !r.v.match.over {
			f |= 4
		}
		if v.asks == r.v.voter {
			f |= 8
		}
		out[p], out[p+1], out[p+2] = f, byte(r.v.id), byte(r.level)
		binary.LittleEndian.PutUint16(out[p+4:], uint16(r.rating))
		binary.LittleEndian.PutUint16(out[p+6:], uint16(min(65535, r.power)))
		text(p+8, 8, r.v.Name)
	}
	text(272, 48, line)
	level := 0 // the commands' MP for me (320-330)
	if m != nil {
		for _, d := range m.side {
			if d.voter == voter {
				level = d.st.Level
			}
		}
	}
	for k := 0; k < duelCmds; k++ {
		out[320+k] = byte(min(255, duelCost(k, level)))
	}
	if h.hasMusic() { // the duel's music on the MSU-1 (track $F0FE)
		out[333] = 1
	}
	// the spells worn: each place's MP (255: not for a duel, or none) and
	// spell (255 none) (bsx_spells.go)
	var worn []int
	if m != nil {
		for _, d := range m.side {
			if d.voter == voter {
				worn = d.spells
			}
		}
	} else if h.arm != nil {
		h.arm.mu.Lock()
		worn = wornSpells(h.arm.record(name))
		h.arm.mu.Unlock()
	}
	for s := 0; s < spellSlots; s++ {
		out[336+s], out[340+s] = 255, 255
		if s < len(worn) {
			k := worn[s]
			out[340+s] = byte(k)
			if spells[k].DuelMP > 0 {
				out[336+s] = byte(min(254, duelCmdCost(duelSpellCmd(k), level)))
			}
		}
	}
	return out
}

// ranking: the arena's best (the admin and the town).
func (h *duelHall) ranking() []duelRank {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []duelRank
	for _, r := range h.Ranks {
		if r.Wins+r.Losses+r.Draws > 0 {
			out = append(out, *r)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Rating != out[j].Rating {
			return out[i].Rating > out[j].Rating
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// list: the building's list "arena": the duel's program and the ranking as
// a page.
func (h *duelHall) list(b *boss) []listEntry {
	var gear []byte
	if h.arm != nil {
		gear = h.arm.catalog()
	}
	rank := h.ranking()
	body := []string{"Two players, each with their own hero, level and gear. The bar fills all the time: who waits in the menus loses turns. A spell takes 1.5 s to cast and the other sees only that one is cast; Reflect sends the next spell back, Protect halves blows, Shell halves spells, Guard the next blow (until your next command).", "", "Ranking:"}
	if len(rank) == 0 {
		body = append(body, "No duels yet.")
	}
	for i, r := range rank {
		if i == 20 {
			break
		}
		body = append(body, fmt.Sprintf("%d. %s %d (%d won, %d lost)", i+1, r.Name, r.Rating, r.Wins, r.Losses))
	}
	text := "Duels between players: the ranking."
	if len(rank) > 0 {
		text = fmt.Sprintf("Best: %s %d.", rank[0].Name, rank[0].Rating)
	}
	return []listEntry{
		{Name: "DUEL: the arena", Text: "Challenge a player in the arena.", View: &viewDoc{Title: "Arena", Battle: &battleDoc{Name: "Arena", Title: "Arena", Gear: gear, Scene: arenaScene(), Duel: true}}},
		{Name: "ARENA: ranking", Text: text, View: &viewDoc{Title: "Arena ranking", Head: "Arena", Body: strings.Join(body, "\n"), Key: fmt.Sprintf("arena:%d", len(rank))}},
	}
}

// arenaScene: the arena's battlefield, its own: a cave with torches and a
// waterfall (the user 2026-11-28: "den vill jag ha i pvp";
// bsxview/arena_scene.py), whatever the boss's is.
func arenaScene() []byte {
	if s := artFile("scene_cave.bin"); sceneValid(s) {
		return s
	}
	return artFile("scene.bin")
}
