package main

import (
	"math"
	"net/url"
	"sort"
	"strings"
	"testing"
)

// TestOwnBossDef: an own boss's mechanics are its base's: every base with
// every weakness, strength and temper passes the admin JSON's checks, its
// ATK, MAG, DEF and MDEF stay, its speed and power within 15 %; the
// weakness and strength land where picked and its affinities stay the same
// kinds (the elements only swapped); renamed moves keep the charges' and
// triggers' references.
func TestOwnBossDef(t *testing.T) {
	for _, base := range []string{"classic", "seraph", "abyssal", "warden"} {
		bd := ownBaseDef(base)
		for _, weak := range append([]string{""}, ownElems...) {
			for _, strong := range append([]string{""}, ownElems...) {
				if weak != "" && weak == strong {
					continue
				}
				for _, temper := range []string{"", "calm", "fierce"} {
					o := ownBoss{Key: "own1", Name: "Test", Base: base, Weak: weak, Strong: strong, Temper: temper}
					d, err := o.def()
					if err != nil {
						t.Fatalf("%s %s/%s %s: %v", base, weak, strong, temper, err)
					}
					if d.Atk != bd.Atk || d.Mag != bd.Mag || len(d.Phases) != len(bd.Phases) {
						t.Fatalf("%s: its stats %d %d", base, d.Atk, d.Mag)
					}
					for i, p := range d.Phases {
						q := bd.Phases[i]
						if p.Def != q.Def || p.MDef != q.MDef || math.Abs(p.Speed-q.Speed*float64(map[string]float64{"": 1, "calm": 1.15, "fierce": 0.87}[temper])) > 0.006 || math.Abs(p.Speed/q.Speed-1) > 0.155 || math.Abs(float64(p.Power)/float64(q.Power)-1) > 0.151 {
							t.Fatalf("%s %s phase %d: speed %.2f (%.2f), power %d (%d)", base, temper, i, p.Speed, q.Speed, p.Power, q.Power)
						}
						if len(p.Moves) != len(q.Moves) {
							t.Fatalf("%s: moves", base)
						}
					}
					w, s := elemsOf(d)
					if weak != "" && w != weak || strong != "" && s != strong {
						t.Errorf("%s weak %q strong %q: got %q %q (%v)", base, weak, strong, w, s, d.Phases[0].Aff)
					}
					if bw, bs := elemsOf(bd); bw != "" && bs != "" { // the same kinds, the elements only swapped
						kinds := func(m map[string]string) []string {
							var k []string
							for _, v := range m {
								k = append(k, v)
							}
							sort.Strings(k)
							return k
						}
						for i := range d.Phases {
							if a, b := kinds(d.Phases[i].Aff), kinds(bd.Phases[i].Aff); len(a) != len(b) {
								t.Errorf("%s phase %d: %v from %v", base, i, d.Phases[i].Aff, bd.Phases[i].Aff)
							}
						}
					}
				}
			}
		}
	}
	// renamed: the seraph's charge and the ray it unleashes, a phase and its line
	o := ownBoss{Key: "own2", Name: "Ink Queen", Base: "seraph", Weak: "fire", Strong: "ice",
		Phases: map[string]string{"Judgement": "Deep Call"}, // (also a move's name: that one stays)
		Names:  map[string]string{"Gather Light": "Ink Tide", "Seraphic Ray": "Abyss Jet"},
		Lines:  map[string]string{"Ascended": "The Ink Queen rises!"}}
	d, err := o.def()
	if err != nil {
		t.Fatal(err)
	}
	p := d.Phases[0]
	if p.Name != "Deep Call" || p.move("Judgement") == nil || p.move("Ink Tide") == nil || p.move("Ink Tide").Then != "Abyss Jet" || p.move("Abyss Jet") == nil || p.move("Gather Light") != nil {
		t.Errorf("the names: %q %+v", p.Name, p.Moves)
	}
	if d.Phases[1].Line != "The Ink Queen rises!" || p.Aff["fire"] != "weak" || p.Aff["ice"] != "absorb" {
		t.Errorf("line %q, affinities %v", d.Phases[1].Line, p.Aff)
	}
	if d.Hint != "Ice feeds it; fire breaks it." {
		t.Errorf("its riddle %q", d.Hint)
	}
	for _, bad := range []ownBoss{
		{Name: "", Base: "seraph"},
		{Name: "X", Base: "dragon"},
		{Name: "X", Base: "seraph", Weak: "ice", Strong: "ice"},
		{Name: "X", Base: "seraph", Weak: "physical"},
		{Name: "X", Base: "seraph", Names: map[string]string{"Rend": "A name far too long"}},
		{Name: "X", Base: "seraph", Look: "dragon"},
	} {
		if ownCheck(bad) == nil {
			t.Errorf("taken: %+v", bad)
		}
	}
}

// The admin page: a boss of your own made, named, given frames, sent as the
// boss (its name, look and mechanics; the fight's program shows its look),
// put in a rush (its stage its own), and removed.
func TestAdminOwnBoss(t *testing.T) {
	f := newAdminFixture(t)
	f.a.bsx.Boss = newBoss(f.a.bsx.Dir)
	b := f.a.bsx.Boss
	f.login()
	post := func(path string, v url.Values) (string, string) {
		v.Set("csrf", f.csrf)
		return redirectMsg(f.form(path, v, ""))
	}
	if ok, msg := post("/admin/boss/own/add", url.Values{"name": {"Ink Queen"}, "base": {"abyssal"}, "look": {"own"}, "weak": {"fire"}, "strong": {"ice"}, "temper": {"fierce"}}); ok == "" {
		t.Fatalf("make: %s", msg)
	}
	l := b.ownList()
	if len(l) != 1 || l[0].Key != "own1" || l[0].Look != "" || l[0].Temper != "fierce" {
		t.Fatalf("the library: %+v", l)
	}
	phases, moves := ownNames("abyssal")
	page := f.do("GET", "/admin", "127.0.0.1:5000", nil, "", "").Body.String()
	for _, s := range []string{`href="#events/own"`, `id="own-own1"`, `name="phase.` + phases[0] + `"`, `name="name.` + moves[0] + `"`, `<option value="own1">Ink Queen</option>`, `<option value="own:own1">Ink Queen</option>`, `href="#events/own">Events: Own bosses`} {
		if !strings.Contains(page, s) {
			t.Errorf("the page: no %s", s)
		}
	}
	v := url.Values{"key": {"own1"}, "name": {"Ink Queen"}, "base": {"abyssal"}, "look": {"own"}, "weak": {"fire"}, "strong": {"ice"}, "temper": {"fierce"},
		"phase." + phases[0]: {"Ink Tide"}, "line." + phases[len(phases)-1]: {"The queen rises from the ink!"}, "name." + moves[0]: {"Ink Lash"}}
	if ok, msg := post("/admin/boss/own/save", v); ok == "" {
		t.Fatalf("save: %s", msg)
	}
	o, _ := b.own("own1")
	d, err := o.def()
	if err != nil || d.Phases[0].Name != "Ink Tide" || d.Phases[0].Moves[0].Name != "Ink Lash" || d.Phases[len(d.Phases)-1].Line != "The queen rises from the ink!" {
		t.Fatalf("its names: %v %+v", err, d)
	}
	// its frames: the seraph's two swapped, as a picture
	idle, att := mustPNG(t, bossFrame(bossArt("seraph"), 1)), mustPNG(t, bossFrame(bossArt("seraph"), 0))
	if err := b.ownFramesSet("own1", idle, att); err != nil {
		t.Fatal(err)
	}
	if w := f.do("GET", "/admin/boss/own/art?k=own1", "127.0.0.1:5000", nil, "", ""); w.Code != 200 || !samePNG(t, w.Body.Bytes(), idle) {
		t.Errorf("its picture: %d", w.Code)
	}
	// sent as the boss: no name typed, its own
	if ok, msg := post("/admin/boss/set", url.Values{"own": {"own1"}, "hp": {"1000"}, "hours": {"2"}, "art": {"seraph"}, "mech": {"seraph"}, "then": {"own:own1", "seraph"}}); ok == "" {
		t.Fatalf("send: %s", msg)
	}
	e, _, _ := b.snapshot()
	if e.Name != "Ink Queen" || e.Mech != "custom" || e.Def == nil || e.Def.Phases[0].Name != "Ink Tide" || e.Def.Phases[0].Aff["fire"] != "weak" {
		t.Fatalf("the boss: %q %q %+v", e.Name, e.Mech, e.Def)
	}
	if !samePNG(t, mustPNG(t, bossFrame(b.frames(e), 0)), idle) {
		t.Error("its look in the fight is not its own")
	}
	if len(e.Rush) != 3 || e.Rush[1].Art != "own:own1" || e.Rush[1].Def == nil || e.Rush[1].Name != "Ink Queen" || !samePNG(t, mustPNG(t, bossFrame(b.lookFrames(e.Rush[1].Art), 0)), idle) {
		t.Errorf("the rush: %+v", e.Rush)
	}
	if ok, _ := post("/admin/boss/own/add", url.Values{"name": {"Bad"}, "base": {"seraph"}, "weak": {"ice"}, "strong": {"ice"}}); ok != "" {
		t.Error("the same weakness and strength taken")
	}
	if ok, msg := post("/admin/boss/own/remove", url.Values{"key": {"own1"}}); ok == "" || len(b.ownList()) != 0 {
		t.Errorf("remove: %s", msg)
	}
}

// TestBossArena: each boss on its own arena by default (the seraph's ruined
// temple, the abyssal's sunken temple; an own boss by its look, else its
// base; others and no boss: the Heavenly Core); the armory the coming
// boss's; the Heavenly Core or the starfield for all when picked.
func TestBossArena(t *testing.T) {
	dir := t.TempDir()
	b := newBoss(dir)
	core, ser, aby := artFile("scene.bin"), artFile("scene_seraph.bin"), artFile("scene_abyssal.bin")
	for _, s := range [][]byte{ser, aby} {
		if !sceneValid(s) {
			t.Fatal("an arena's part is not valid")
		}
	}
	if string(b.scene()) != string(core) {
		t.Error("no boss: not the Heavenly Core")
	}
	b.ownPut(ownBoss{Name: "Ink Queen", Base: "abyssal", Look: ""})
	b.ownPut(ownBoss{Name: "Gilded", Base: "warden", Look: "seraph"})
	for _, c := range []struct {
		e    *bossEvent
		want []byte
	}{
		{&bossEvent{Art: "seraph"}, ser},
		{&bossEvent{Art: "abyssal"}, aby},
		{&bossEvent{Art: "", Mech: "abyssal"}, aby},
		{&bossEvent{Art: "own:own1"}, aby},
		{&bossEvent{Art: "own:own2"}, ser},
		{&bossEvent{Art: "", Mech: "custom", Def: &bossDef{Key: "own1"}}, aby},
		{&bossEvent{Art: "", Mech: "warden"}, core},
		{nil, core},
	} {
		if string(b.sceneFor(c.e)) != string(c.want) {
			t.Errorf("%+v: not its arena", c.e)
		}
	}
	e := &bossEvent{Art: "abyssal"}
	if string(b.armoryScene(e, "coming")) != string(aby) || string(b.armoryScene(e, "defeated")) != string(core) {
		t.Error("the armory: the coming boss's arena, else the Heavenly Core")
	}
	b.setSceneKind("core")
	if string(b.sceneFor(e)) != string(core) {
		t.Error("the Heavenly Core picked for all")
	}
	b.setSceneKind("space")
	if string(b.sceneFor(e)) != string(artFile("scene_space.bin")) {
		t.Error("the starfield picked for all")
	}
}
