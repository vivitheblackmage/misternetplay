package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTownValidate(t *testing.T) {
	ok := defaultTownDoc("Hi")
	if err := ok.validate(); err != nil {
		t.Fatal(err)
	}
	bad := []func(d *townDoc){
		func(d *townDoc) { d.Source = "web" },
		func(d *townDoc) { d.Buildings[0].Building = len(bsxBuildings) },
		func(d *townDoc) { d.Buildings[0].Face = -1 },
		func(d *townDoc) { d.People = []int{len(bsxPeople)} },
		func(d *townDoc) { d.Season = 5 },
		func(d *townDoc) { d.Month = 13 },
		func(d *townDoc) { d.Buildings = make([]townBuilding, bsxBuildingsMax+1) },
		func(d *townDoc) { d.Welcome = strings.Repeat("x", 2001) },
	}
	for i, f := range bad {
		d := defaultTownDoc("Hi")
		f(&d)
		if d.validate() == nil {
			t.Errorf("bad town %d accepted", i)
		}
	}
}

func TestTownSaveUndo(t *testing.T) {
	dir := t.TempDir()
	if _, ok, _ := loadTown(dir); ok {
		t.Fatal("a town without town.json")
	}
	for i := 1; i <= 13; i++ {
		d := defaultTownDoc("v" + strings.Repeat("!", i))
		if err := saveTown(dir, d); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(historyFiles(filepath.Join(dir, "history"))); n != townHistory {
		t.Errorf("%d towns kept", n)
	}
	if err := undoTown(dir); err != nil {
		t.Fatal(err)
	}
	d, _, err := loadTown(dir)
	if err != nil || d.Welcome != "v"+strings.Repeat("!", 12) {
		t.Errorf("after undo: %q %v", d.Welcome, err)
	}
	for i := 0; i < townHistory-1; i++ {
		undoTown(dir)
	}
	if err := undoTown(dir); err == nil {
		t.Error("undo past the history")
	}
	bad := defaultTownDoc("x")
	bad.Season = 9
	if saveTown(dir, bad) == nil {
		t.Error("a bad town saved")
	}
	// a broken town.json (a power cut on a card that does not order its
	// writes): the version before it, from town.json.bak
	var before townDoc
	if b, err := os.ReadFile(townPath(dir) + ".bak"); err != nil || json.Unmarshal(b, &before) != nil {
		t.Fatalf("no town.json.bak: %v", err)
	}
	os.WriteFile(townPath(dir), []byte("{broken"), 0o644)
	if d, ok, err := loadTown(dir); err != nil || !ok || d.Welcome != before.Welcome {
		t.Errorf("broken town.json: %q (.bak %q) %v %v", d.Welcome, before.Welcome, ok, err)
	}
	os.WriteFile(townPath(dir)+".bak", []byte("{broken too"), 0o644)
	if _, _, err := loadTown(dir); err == nil {
		t.Error("broken town.json and .bak read")
	}
}

func TestTownRooms(t *testing.T) {
	rooms := []roomInfo{
		{id: "1", core: "SNES", host: "Alex", game: "Super Mario Kart (USA).sfc"},
		{id: "2", core: "NES", host: "Bo", join: "Cy", game: "Contra.nes"},
	}
	if got := roomsText(rooms, true); got != "Alex hosts Super Mario Kart (USA). Bo and Cy play Contra." {
		t.Errorf("public: %q", got)
	}
	if got := roomsText(rooms, false); strings.Contains(got, "Alex") || !strings.Contains(got, "Someone hosts") {
		t.Errorf("not public: %q", got)
	}
	if got := roomsText(nil, true); got != "No rooms open." {
		t.Errorf("none: %q", got)
	}
	d := defaultTownDoc("{players} playing. {rooms}")
	d.People = []int{0, 39}
	d.Season, d.Month = 3, 2
	if got := gamesText(map[string][]string{"SNES": {"F-Zero.sfc", "BS Zelda.bs"}, "NES": {"Contra.nes"}}); got != "NES: Contra. SNES: BS Zelda, F-Zero." {
		t.Errorf("games: %q", got)
	}
	if got := gamesText(nil); got != "No games on this server." {
		t.Errorf("no games: %q", got)
	}
	d.Buildings[0].Message = "Play: {games}"
	town := d.expand(townFill{Rooms: rooms, Public: true, Games: map[string][]string{"NES": {"Contra.nes"}}})
	if town.Folders[0].Message != "Play: NES: Contra." {
		t.Errorf("{games} in a building: %q", town.Folders[0].Message)
	}
	d.Buildings[0].Message = "Rooms now: {rooms}"
	town = d.expand(townFill{Rooms: rooms, Public: true})
	if !strings.HasPrefix(town.Welcome, "3 playing. Alex hosts") || town.Folders[0].Message != "Rooms now: "+roomsText(rooms, true) {
		t.Errorf("expand: %q / %q", town.Welcome, town.Folders[0].Message)
	}
	if !town.NPC[0] || !town.NPC[39] || town.NPC[1] || town.Season != 3 || town.Fountain != 2 || town.Folders[0].Purpose != 1 || town.Folders[0].ID != 8 {
		t.Errorf("town %+v", town)
	}
}

// The broadcast follows town.json, the rooms, and source=satdata.
func TestTownBroadcast(t *testing.T) {
	dir := t.TempDir()
	var rooms []roomInfo
	c := bsxConfig{On: true, Welcome: "ini text", Dir: dir, Rooms: func() []roomInfo { return rooms }, Public: true}
	v0, f0, err := bsxCurrent(c)
	if err != nil || !strings.Contains(string(f0[0].Data), "ini text") {
		t.Fatalf("no town.json: %v", err)
	}
	if err := saveTown(dir, defaultTownDoc("Open: {rooms}")); err != nil {
		t.Fatal(err)
	}
	v1, f1, _ := bsxCurrent(c)
	if v1 == v0 || !strings.Contains(string(f1[0].Data), "Open: No rooms open.") {
		t.Errorf("town.json: % q", f1[0].Data)
	}
	rooms = []roomInfo{{core: "SNES", host: "Alex", game: "F-Zero.sfc"}}
	v2, f2, _ := bsxCurrent(c)
	if v2 == v1 || !strings.Contains(string(f2[0].Data), "Alex hosts F-Zero.") || f2[2].Data[11] == f1[2].Data[11] {
		t.Errorf("a room opened: version %d -> %d, % q", v1, v2, f2[0].Data)
	}
	d := defaultTownDoc("x")
	d.Source = "satdata"
	saveTown(dir, d)
	if _, _, err := bsxCurrent(c); err == nil {
		t.Error("satdata without SatData")
	}
	os.MkdirAll(filepath.Join(dir, "SatData"), 0o755)
	os.WriteFile(filepath.Join(dir, "SatData", "BSX0124-0.bin"), []byte{9}, 0o644)
	_, f3, err := bsxCurrent(c)
	if err != nil || len(f3) != 1 || f3[0].Data[0] != 9 {
		t.Errorf("satdata: %v %d files", err, len(f3))
	}
}

// A building's list becomes files in it, offered today.
func TestTownLists(t *testing.T) {
	d := defaultTownDoc("x")
	d.Buildings[0].List = "games"
	d.Buildings = append(d.Buildings, townBuilding{Building: 1, Name: "News Wall", List: "news:Site"})
	now := time.Date(2026, 11, 21, 18, 0, 0, 0, time.UTC)
	lists := map[string][]listEntry{
		"games":     {{Name: "Contra", Text: "NES: Contra."}, {Name: "F-Zero", Text: "SNES: F-Zero."}},
		"news:Site": {{Name: "Site 11-20", Text: "Site: A long headline about a new core"}},
	}
	town := d.expand(townFill{Now: now, List: func(k string) []listEntry { return lists[k] }})
	if len(town.Folders) != 2 || len(town.Folders[0].Files) != 2 || len(town.Folders[1].Files) != 1 {
		t.Fatalf("folders %+v", town.Folders)
	}
	f := town.Folders[0].Files[1]
	g := town.Folders[1].Files[0]
	if f.Name != "F-Zero" || f.Desc != "SNES: F-Zero." || f.ID != 2 || g.ID != 3 || f.LCI == g.LCI || f.Program == g.Program {
		t.Errorf("files %+v %+v", f, g)
	}
	if f.Month != 11 || f.Day != 21 || f.HourEnd != 23 || f.MinEnd != 59 || f.Item {
		t.Errorf("day %+v", f)
	}
	files, err := bsxBuild(town)
	if err != nil {
		t.Fatal(err)
	}
	var ts bsxFile // the town status (0x0123)
	for _, x := range files {
		if x.LCI == bsxLCITown {
			ts = x
		}
	}
	if ts.LCI != bsxLCITown || ts.Data[len(ts.Data)-4] != 3 {
		t.Errorf("town status % x", ts.Data)
	}
	bad := defaultTownDoc("x")
	bad.Buildings[0].List = "rooms{"
	if bad.validate() == nil {
		t.Error("unknown list accepted")
	}
	// no list function: no files
	if n := len(d.expand(townFill{}).Folders[0].Files); n != 0 {
		t.Errorf("%d files without lists", n)
	}
}

// The matchmaker's list and the room index in the broadcast.
func TestTownRoomsList(t *testing.T) {
	rooms := []roomInfo{
		{id: "a1b2c3d4", state: "waiting", core: "SNES", md5: "00112233445566778899aabbccddeeff", host: "Alex", game: "F-Zero (USA).sfc"},
		{id: "e5f6a7b8", state: "playing", core: "SNES", host: "Bo", join: "Cy", game: "Contra.sfc"},
		{id: "c9d0e1f2", state: "waiting", core: "NES", md5: "ffeeddccbbaa99887766554433221100", host: "Dee", game: "Kung Fu.nes"},
	}
	l := roomsList(rooms, true)
	if len(l) != 2 || l[0].Name != "Alex: F-Zero (USA)" || !strings.Contains(l[0].Text, "Pick Download to join") ||
		!strings.Contains(l[1].Text, "NES netplay core") || l[0].Room.ID != "a1b2c3d4" || l[0].Room.Game != "F-Zero_(USA).sfc" {
		t.Fatalf("list %+v %+v", l, l[0].Room)
	}
	if hidden := roomsList(rooms, false); !strings.HasPrefix(hidden[0].Name, "Someone:") {
		t.Errorf("names without public_page: %q", hidden[0].Name)
	}
	d := defaultTownDoc("x")
	d.Buildings[0].List = "rooms"
	town := d.expand(townFill{Rooms: rooms, Public: true, List: func(k string) []listEntry { return roomsList(rooms, true) }})
	files, err := bsxBuild(town)
	if err != nil {
		t.Fatal(err)
	}
	var index string
	for _, f := range files {
		if f.LCI == bsxLCIRooms {
			index = string(f.Data)
		}
	}
	f0 := town.Folders[0].Files[0]
	want := fmt.Sprintf("%04X a1b2c3d4 SNES 00112233445566778899aabbccddeeff F-Zero_(USA).sfc\n", f0.LCI)
	if !strings.HasPrefix(index, want) || strings.Count(index, "\n") != 2 {
		t.Errorf("index %q, want first line %q", index, want)
	}
	// no rooms list: no index
	plain, _ := bsxBuild(defaultTownDoc("x").expand(townFill{}))
	for _, f := range plain {
		if f.LCI == bsxLCIRooms {
			t.Error("an index without a rooms list")
		}
	}
}

// The server's games in the town: NES and SNES games with an md5 go in the
// matchmaker's index as "game" (Main starts the core and the game); Game Boy
// games and ones without an md5 are only listed.
func TestTownGamesStart(t *testing.T) {
	d := townDoc{Source: "town", Buildings: []townBuilding{{Building: 3, Name: "Games", List: "games"}}}
	c := bsxConfig{
		Games: func() map[string][]string {
			return map[string][]string{"NES": {"Kung Fu (Japan).nes"}, "SNES": {"F-Zero.sfc"}, "GB2P": {"Tetris.gb"}}
		},
		GameMD5: func() map[string]string {
			return map[string]string{"NES/Kung Fu (Japan).nes": "00112233445566778899aabbccddeeff", "SNES/F-Zero.sfc": "ffeeddccbbaa99887766554433221100"}
		}}
	town := d.expand(c.fill())
	files, err := bsxBuild(town)
	if err != nil {
		t.Fatal(err)
	}
	var index string
	for _, x := range files {
		if x.LCI == bsxLCIRooms {
			index = string(x.Data)
		}
	}
	fs := town.Folders[0].Files
	if len(fs) != 3 || !strings.Contains(fs[0].Desc, "NES netplay core starts") || fs[2].Room != nil {
		t.Fatalf("%+v", fs)
	}
	if !strings.Contains(index, " game NES 00112233445566778899aabbccddeeff Kung_Fu_(Japan).nes\n") || !strings.Contains(index, " game SNES ffeedd") || strings.Contains(index, "Tetris") {
		t.Errorf("index %q", index)
	}
}

// G3: {online} names the MiSTers that fetched the broadcast lately (a count
// when the page is not public); the people follow their number when asked.
func TestTownOnline(t *testing.T) {
	v := newTownVisits()
	clock := time.Date(2026, 11, 22, 20, 0, 0, 0, time.UTC)
	v.now = func() time.Time { return clock }
	v.seen("Bo", "10.0.0.2")
	v.seen("Alex", "10.0.0.1")
	v.seen("Alex", "10.0.0.1")
	clock = clock.Add(time.Minute)
	v.seen("Cy", "10.0.0.3")
	if n := v.names(); len(n) != 3 || n[0] != "Alex" {
		t.Fatalf("%v", n)
	}
	clock = clock.Add(30 * time.Second) // Alex and Bo: 90 s ago
	if n := v.names(); len(n) != 1 || n[0] != "Cy" {
		t.Errorf("after a while %v", n)
	}
	// a member before the login (the server's "~" name) from the same address
	// is the same MiSTer; from another address it is someone else
	v.seen("Platski", "10.0.0.9")
	v.seen("Platski~", "10.0.0.9")
	v.seen("Platskiwith~", "10.0.0.8")
	if n := v.names(); len(n) != 3 || n[0] != "Cy" || n[1] != "Platski" || n[2] != "Platskiwith~" {
		t.Errorf("a ~ name: %v", n)
	}
	v.seen("Bo~", "10.0.0.7")
	if n := v.names(); len(n) != 4 || n[0] != "Bo~" {
		t.Errorf("a ~ name alone: %v", n)
	}
	if onlineText([]string{"Alex", "Bo", "Cy"}, true) != "Alex, Bo and Cy are in town." || onlineText([]string{"Alex", "Bo"}, false) != "2 MiSTers are in town." || onlineText(nil, true) != "Nobody else is in town." {
		t.Error("onlineText")
	}
	d := townDoc{Source: "town", Welcome: "Here: {online}", People: []int{1, 5, 9}, PeopleOnline: true}
	town := d.expand(townFill{Online: []string{"Alex", "Bo"}, Public: true})
	if town.Welcome != "Here: Alex and Bo are in town." || !town.NPC[1] || !town.NPC[5] || town.NPC[9] {
		t.Errorf("%q %v", town.Welcome, town.NPC)
	}
}

// A game someone already hosts: the line names the host and joins the room.
func TestTownGamesHosted(t *testing.T) {
	games := map[string][]string{"NES": {"Kung Fu.nes", "Contra.nes"}}
	md5s := map[string]string{"NES/Kung Fu.nes": "00112233445566778899aabbccddeeff", "NES/Contra.nes": "ffeeddccbbaa99887766554433221100"}
	rooms := []roomInfo{{id: "8e319fc3", state: "waiting", core: "NES", md5: "00112233445566778899aabbccddeeff", host: "Alex", game: "Kung Fu.nes"}}
	l := gamesList(games, md5s, rooms, true)
	if len(l) != 2 || l[0].Name != "Contra" || l[0].Room.ID != "game" {
		t.Fatalf("%+v", l[0])
	}
	if l[1].Name != "Kung Fu - Alex hosts" || l[1].Room.ID != "8e319fc3" || !strings.Contains(l[1].Text, "Alex hosts Kung Fu (NES). Pick Download to join") {
		t.Errorf("%+v %+v", l[1], l[1].Room)
	}
	if l := gamesList(games, md5s, rooms, false); l[1].Name != "Kung Fu - Someone hosts" {
		t.Errorf("not public: %q", l[1].Name)
	}
}

// A building's message goes into the directory cut at bsxFolderMessageMax
// (60) and a file's description at bsxDescMax (150), at a space when there is
// one near the end: with longer ones the BIOS halts after a download from the
// building (tried in Mesen). Shorter ones stay as they are.
func TestDirectoryTextMax(t *testing.T) {
	word := strings.Repeat("a", 200)
	words := strings.Repeat("abcdefgh ", 30)
	dir, err := bsxDirectory(1, []bsxFolder{
		{Name: "Radio", ID: 2, Message: words, Files: []bsxFolderFile{
			{ID: 1, Name: "Word", Desc: word, Program: 0x101, LCI: 0x141, Data: []byte{1}},
			{ID: 2, Name: "Words", Desc: words, Program: 0x102, LCI: 0x142, Data: []byte{1}},
			{ID: 3, Name: "Short", Desc: "short", Program: 0x103, LCI: 0x143, Data: []byte{1}},
		}},
		{Name: "Shop", ID: 3, Message: "Hello\nthere", Files: []bsxFolderFile{
			{ID: 4, Name: "Item", Desc: "x", Program: 0x104, LCI: 0x144, Data: []byte{1}}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	field := func(s string) []byte { return append(append([]byte{byte(len(s) + 1)}, s...), 0) }
	for _, c := range []struct{ what, want string }{
		{"the message, at a space", strings.TrimRight(words[:54], " ")},
		{"a description in one word, at 150", word[:bsxDescMax]},
		{"a description of words, at a space", strings.TrimRight(words[:144], " ")},
		{"a short description", "short"},
		{"a short message with a line break", "Hello\rthere"},
	} {
		if !bytes.Contains(dir, field(c.want)) {
			t.Errorf("%s: %q (%d bytes) is not in the directory", c.what, c.want, len(c.want))
		}
	}
	if b := bsxClip([]byte("ab cd"), 3); string(b) != "ab" {
		t.Errorf("bsxClip at a space: %q", b)
	}
}
