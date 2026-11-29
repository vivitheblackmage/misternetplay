package main

import (
	"bytes"
	"fmt"
	"path/filepath"
	"testing"
	"time"
)

// townIDs: a broadcast's directory id (town status byte 2 and the
// directory's first byte), its town status id (byte 1) and the directory.
func townIDs(t *testing.T, files []bsxFile) (dir, status byte, d []byte) {
	t.Helper()
	var ts []byte
	for _, f := range files {
		switch f.LCI {
		case bsxLCITown:
			ts = f.Data
		case bsxLCIDirectory:
			d = f.Data
		}
	}
	if len(ts) < 13 || len(d) < 11 || ts[12] != d[10] {
		t.Fatalf("town status % x, directory % x", ts, d)
	}
	return d[10], ts[11], d
}

// The town's two ids (bsxIDs): the people or the music alone change only the
// town status's id (the BIOS takes that quietly); a text in the directory
// changes both (a reload); the same town gives the same ids; and another
// directory id always comes with another town status id (the BIOS looks at
// byte 2 only when byte 1 changed).
func TestTownIDs(t *testing.T) {
	town := defaultTownDoc("hello").expand(townFill{})
	build := func(x bsxTown) (byte, byte, string) {
		files, digest, err := bsxIDs(x)
		if err != nil {
			t.Fatal(err)
		}
		d, s, _ := townIDs(t, files)
		return d, s, digest
	}
	d0, s0, g0 := build(town)
	if d, s, g := build(town); d != d0 || s != s0 || g != g0 {
		t.Errorf("the same town twice: %d/%d %d/%d", d, d0, s, s0)
	}
	people := town
	people.NPC[5] = true
	if d, s, g := build(people); d != d0 || g != g0 || s == s0 {
		t.Errorf("a person more: directory %d (was %d), town status %d (was %d)", d, d0, s, s0)
	}
	music := town
	music.APU = 1
	if d, s, _ := build(music); d != d0 || s == s0 {
		t.Errorf("other music: directory %d, town status %d", d, s)
	}
	for i := 0; i < 300; i++ {
		text := town
		text.Folders = append([]bsxFolder(nil), town.Folders...)
		text.Folders[0].Message = fmt.Sprintf("Rooms now: %d", i)
		d, s, g := build(text)
		if g == g0 || (d != d0 && s == s0) {
			t.Fatalf("text %d: directory %d (was %d), town status %d (was %d)", i, d, d0, s, s0)
		}
	}
}

// The hold (bsx_hold.go): a new text waits for a player who has the town
// (bsx_hold= minutes); another player gets it at once; the rooms, the
// server's games, town.json, the admin page and a new day let it out at
// once; the people in town are never held; bsx_hold=0 holds nothing.
func TestTownHold(t *testing.T) {
	dir := t.TempDir()
	d := defaultTownDoc("hello")
	d.Buildings[0].Message = "{ticker} / {rooms}"
	d.People, d.PeopleOnline = []int{3, 4}, true
	if err := saveTown(dir, d); err != nil {
		t.Fatal(err)
	}
	clock := time.Date(2026, 11, 24, 20, 0, 0, 0, time.Local)
	var rooms []roomInfo
	games := map[string][]string{"NES": {"Contra.nes"}}
	tk := newTicker(dir)
	visits := newTownVisits()
	visits.now = func() time.Time { return clock }
	c := bsxConfig{On: true, Dir: dir, Ticker: tk, Rooms: func() []roomInfo { return rooms }, Public: true,
		Games: func() map[string][]string { return games }, Town: visits, Hold: newTownHold(15 * time.Minute)}
	c.Hold.now = func() time.Time { return clock }
	bo, cy := playerID{Name: "Bo"}, playerID{Name: "Cy"}
	get := func(me playerID) (uint32, byte, byte, []byte) {
		v, files, err := bsxCurrentFor(c, me)
		if err != nil {
			t.Fatal(err)
		}
		dd, s, dirData := townIDs(t, files)
		return v, dd, s, dirData
	}
	v0, d0, _, dir0 := get(bo)
	at := func(m int) { clock = clock.Add(time.Duration(m) * time.Minute) }

	tk.add("Alex beat the boss")
	at(1)
	if v, dd, _, dd0 := get(bo); v != v0 || dd != d0 || !bytes.Equal(dd0, dir0) {
		t.Errorf("a new text a minute on: version %d (was %d), directory %d (was %d)", v, v0, dd, d0)
	}
	if _, dd, _, data := get(cy); dd == d0 || !bytes.Contains(data, []byte("Alex beat the boss")) {
		t.Errorf("another player's first: directory %d", dd)
	}
	at(15)
	_, d1, _, dir1 := get(bo)
	if d1 == d0 || !bytes.Contains(dir1, []byte("Alex beat the boss")) {
		t.Errorf("16 minutes on: directory %d (was %d)", d1, d0)
	}

	// the rooms: at once
	tk.add("Cy wins a match")
	at(1)
	if _, dd, _, _ := get(bo); dd != d1 {
		t.Error("a text held 1 minute went out")
	}
	rooms = []roomInfo{{id: "a1b2c3d4", state: "waiting", core: "NES", host: "Alex", game: "Contra.nes"}}
	_, d2, _, dir2 := get(bo)
	if d2 == d1 || !bytes.Contains(dir2, []byte("Cy wins a match")) || !bytes.Contains(dir2, []byte("Alex hosts")) {
		t.Errorf("a room opened: directory %d (was %d)", d2, d1)
	}
	// the server's games, town.json, the admin page: at once
	for i, change := range []func(){
		func() { games = map[string][]string{"NES": {"Contra.nes", "Kung Fu.nes"}} },
		func() { d.Buildings[0].Name = "Netplay Hall"; saveTown(dir, d) },
		func() { c.Hold.changed() },
	} {
		tk.add(fmt.Sprintf("news %d", i))
		at(1)
		_, before, _, _ := get(bo)
		change()
		if _, after, _, data := get(bo); after == before || !bytes.Contains(data, []byte(fmt.Sprintf("news %d", i))) {
			t.Errorf("change %d: directory %d (was %d)", i, after, before)
		}
	}
	// the people in town: never held (only the town status's id)
	at(1)
	_, dp, sp, _ := get(bo)
	visits.seen("Bo", "")
	if _, dd, s, _ := get(bo); dd != dp || s == sp {
		t.Errorf("a player came to town: directory %d (was %d), town status %d (was %d)", dd, dp, s, sp)
	}
	// a new day: at once
	clock = time.Date(2026, 11, 24, 23, 55, 0, 0, time.Local)
	tk.add("evening news")
	_, dn, _, data := get(bo) // (more than 15 minutes on: out)
	if !bytes.Contains(data, []byte("evening news")) {
		t.Error("15 minutes on, the text held")
	}
	tk.add("late news")
	clock = clock.Add(2 * time.Minute)
	if _, dd, _, _ := get(bo); dd != dn {
		t.Error("a text out 2 minutes on")
	}
	clock = clock.Add(5 * time.Minute) // 00:02
	if _, dd, _, data := get(bo); dd == dn || !bytes.Contains(data, []byte("late news")) {
		t.Errorf("a new day: directory %d (was %d)", dd, dn)
	}
	// bsx_hold=0: nothing held
	c.Hold = newTownHold(0)
	_, dz, _, _ := get(bo)
	tk.add("at once")
	if _, dd, _, _ := get(bo); dd == dz {
		t.Error("bsx_hold=0 held a text")
	}
	// at most townHoldMax players
	h := newTownHold(time.Minute)
	for i := 0; i <= townHoldMax; i++ {
		h.pick(fmt.Sprint(i), bsxTown{}, fmt.Sprint(i), "")
	}
	if len(h.held) != townHoldMax {
		t.Errorf("%d players held", len(h.held))
	}
}

// A program or a radio station going on the air goes out at once, not after
// bsx_hold= (2026-11-26: Dr. Mario set for 22:00 was still "on today 22:00"
// in the town at 22:02).
func TestTownHoldOnAir(t *testing.T) {
	dir := t.TempDir()
	d := defaultTownDoc("hello")
	d.Buildings[0].List = "programs"
	d.Buildings[0].Message = "{radio}" // (the station's state shows in the town only through it)
	if err := saveTown(dir, d); err != nil {
		t.Fatal(err)
	}
	clock := time.Date(2026, 11, 26, 21, 59, 0, 0, time.Local) // a Thursday
	ps := newPrograms(dir)
	ps.now = func() time.Time { return clock }
	putFile(t, filepath.Join(ps.dir, "Dr Mario", "Dr Mario.bs"), []byte("a .bs game"))
	if err := ps.setMeta("Dr Mario", programMeta{Title: "Dr. Mario BS", Hours: []radioBlock{{1 << 3, 22 * 60, 23 * 60}}}); err != nil {
		t.Fatal(err)
	}
	r := newRadio(filepath.Join(dir, "radio"))
	r.now = func() time.Time { return clock }
	r.addStation("Night FM")
	r.upload(1, readMP3(t, "radio_a.mp3"), "a.mp3")
	r.Stations[0].Hours = []radioBlock{{1 << 3, 22*60 + 5, 23 * 60}}
	c := bsxConfig{On: true, Dir: dir, Programs: ps, Radio: r, Rooms: func() []roomInfo { return nil }, Public: true,
		Games: func() map[string][]string { return nil }, Town: newTownVisits(), Hold: newTownHold(15 * time.Minute)}
	c.Hold.now = func() time.Time { return clock }
	me := playerID{Name: "Bo"}
	get := func() (byte, []byte) {
		_, files, err := bsxCurrentFor(c, me)
		if err != nil {
			t.Fatal(err)
		}
		dd, _, _ := townIDs(t, files)
		var all []byte
		for _, f := range files {
			all = append(all, f.Data...)
		}
		return dd, all
	}
	d0, data := get()
	if !bytes.Contains(data, []byte("on today 22:00")) {
		t.Fatal("at 21:59: Dr. Mario not listed for 22:00")
	}
	clock = clock.Add(2 * time.Minute) // 22:01, well inside the hold
	d1, data := get()
	if d1 == d0 || !bytes.Contains(data, []byte("On until 23:00")) {
		t.Errorf("22:01: the program on the air did not go out at once (directory %d, was %d)", d1, d0)
	}
	clock = clock.Add(2 * time.Minute) // 22:03: nothing new on the air
	if d2, _ := get(); d2 != d1 {
		t.Errorf("22:03: a new directory without a change (%d, was %d)", d2, d1)
	}
	clock = clock.Add(3 * time.Minute) // 22:06: the station on the air
	if d3, data := get(); d3 == d1 || !bytes.Contains(data, []byte("On the radio")) {
		t.Error("22:06: the station on the air did not go out at once")
	}
}
