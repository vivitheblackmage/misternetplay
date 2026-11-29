package main

// The BS-X town the admin page edits (SPEC 16.5): bsx/town.json. Its texts
// may use {rooms} and {players}, filled in from the open rooms each time the
// broadcast is asked for, so the town shows who is playing what, and {games},
// the games the server hands out.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// What the town's numbers mean (SatellaWave's lists, MIT, LuigiBlood).
var (
	bsxBuildings = []string{"Robot Tower", "News Wall", "Broadcast Station", "Burger Shop", "Police Box",
		"Calculator Building", "Beach House", "Stadium", "Convenience Center", "Girls School", "Game Factory",
		"Department Store", "Game Museum", "Abacus Building", "Tofu Hall", "Event Plaza", "Bagpotamia Temple",
		"Celebrity House", "Private House", "Telephone Booth", "Sewerage"}
	bsxFaces = []string{"Kimono Girl", "Sleepy Elder", "Grinning Elder", "Bald Elder", "Guardian", "Geisha",
		"Elder Sage", "Elder Wizard", "Radio Guy", "Bald Man", "Ms. Sera", "School Girl", "Green Haired Man",
		"Handsome Man", "Robot", "Blonde Girl", "BS-X Logo"}
	bsxPeople = []string{"Coconut at the Beach", "Dr. Hiroshi", "Dororin", "Hikari Ota", "Yuji Tanaka", "Ghost",
		"Otakuman", "Gorou", "Samson", "Gozen Reiji", "Tamotsu Sekishita", "Mr. Arai", "Rinzo Charikawa",
		"Star Rarawo", "Manbei", "Kenichi", "Youta", "MIO", "MIO (school uniform)", "Reiko", "Marina", "Akane",
		"Mako", "Midori", "Suzu Charikawa", "Ms. Sera", "Secretary Akiko", "Tomoko Shirase", "Yuka Tsutsumi",
		"Ina Sanda", "Fortuneteller Miki", "Asaji Kayo", "Kimono Girl", "Ikebe", "Ms. Ochiyo", "Old Woman", "Tell",
		"Sachiko", "Akiko", "Rocky (dog)", "Jitsu Hyoue (cat)", "Quack (duck)", "TeeVee", "Wide TeeVee",
		"Custom script 1", "Custom script 2", "Fisher Take", "Fountain ride", "Train station ride",
		"Hydrant access", "Name Frog", "Frame Frog", "Color Frog", "Arrow Frog", "Baits at the beach", "Ship",
		"Mr. Money (500G)", "Mr. Money (1000G)", "Mr. Money (5000G)"}
	bsxMonths  = []string{"Default", "January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"}
	bsxSeasons = []string{"Default", "Spring", "Summer", "Autumn", "Winter"}
)

const bsxBuildingsMax = 32

type townBuilding struct {
	Building int    `json:"building"` // index into bsxBuildings
	Name     string `json:"name"`
	Message  string `json:"message"`
	Face     int    `json:"face"` // index into bsxFaces
	Shop     bool   `json:"shop"`
	List     string `json:"list,omitempty"` // a list inside the building: news, news:Name, games, scores
}

// listEntry is one line of a building's list: a 20-byte name in the list and
// a longer text when it is picked.
type listEntry struct {
	Name, Text string
	Room       *bsxRoomRef // the "rooms" list: the room picking this joins
	View       *viewDoc    // a text to read: picking the line downloads the text viewer with it (bsx_view.go)
	Home       bool        // also in the BIOS's Home (the directory's "at home"): the broadcast list's programs
	When       *listWhen   // its day and hours in the directory (nil: all day today)
}

// listWhen: a file's day and hours in the directory (the BIOS's Home lists a
// program to come with them; the broadcast's clock).
type listWhen struct {
	Month, Day, HourStart, MinStart, HourEnd, MinEnd byte
}

// townLists: the lists a building can show (townFill.List).
func validList(l string) bool {
	return l == "" || l == "news" || l == "games" || l == "scores" || l == "rooms" || l == "rxtest" || l == "articles" || l == "member" ||
		(strings.HasPrefix(l, "articles:") && len(l) > 9 && len(l) <= 9+articleCatMax && !strings.ContainsAny(l[9:], "{}:")) ||
		l == "daily" || l == "polls" || l == "board" || l == "boss" || l == "fight" || l == "rush" || l == "arena" || l == "radio" || l == "programs" || l == "schedule" || l == "magazines" || (strings.HasPrefix(l, "magazine:") && len(l) > 9 && len(l) <= 9+articleCatMax && !strings.ContainsAny(l[9:], "{}:")) ||
		(strings.HasPrefix(l, "news:") && len(l) > 5 && len(l) <= 45 && !strings.ContainsAny(l[5:], "{}:")) ||
		(strings.HasPrefix(l, "tv:") && len(l) == 15 && strings.Trim(l[3:], "0123456789abcdef") == "")
}

type townDoc struct {
	Source       string         `json:"source"` // "town": this town; "satdata": bsx/SatData as it is
	Welcome      string         `json:"welcome"`
	Buildings    []townBuilding `json:"buildings"`
	People       []int          `json:"people"`                  // indexes into bsxPeople
	PeopleOnline bool           `json:"people_online,omitempty"` // as many of them as MiSTers are in town
	Season       int            `json:"season"`
	Month        int            `json:"month"`
	Music        int            `json:"music,omitempty"` // the town's music: 0 the usual (3), 1 silent, 2 effects only, 3 the other tune (status byte 7 bits 5-4)
}

// townMusic: the town document's music choice as the status byte's bits 5-4
// (fullsnes: silent, effects, tune A, tune B; SatellaWave sends 3).
var townMusic = [4]byte{3, 0, 1, 2}

func defaultTownDoc(welcome string) townDoc {
	return townDoc{
		Source:  "town",
		Welcome: welcome,
		Buildings: []townBuilding{{Building: 8, Name: "Netplay Center",
			Message: "Rooms now: {rooms}", Face: 16, Shop: true}},
	}
}

func (d *townDoc) validate() error {
	if d.Source != "town" && d.Source != "satdata" {
		return fmt.Errorf("source %q (town or satdata)", d.Source)
	}
	if len(d.Buildings) > bsxBuildingsMax {
		return fmt.Errorf("more than %d buildings", bsxBuildingsMax)
	}
	for i, b := range d.Buildings {
		if b.Building < 0 || b.Building >= len(bsxBuildings) || b.Face < 0 || b.Face >= len(bsxFaces) {
			return fmt.Errorf("building %d: unknown building or face", i+1)
		}
		if len(b.Name) > 200 || len(b.Message) > 2000 {
			return fmt.Errorf("building %d: text too long", i+1)
		}
		if !validList(b.List) {
			return fmt.Errorf("building %d: unknown list %q", i+1, b.List)
		}
	}
	for _, p := range d.People {
		if p < 0 || p >= len(bsxPeople) {
			return fmt.Errorf("unknown person %d", p)
		}
	}
	if d.Season < 0 || d.Season >= len(bsxSeasons) || d.Month < 0 || d.Month >= len(bsxMonths) {
		return errors.New("unknown season or month")
	}
	if len(d.Welcome) > 2000 {
		return errors.New("welcome text too long")
	}
	return nil
}

func townPath(dir string) string { return filepath.Join(dir, "town.json") }

// loadTown: the published town; ok is false when there is none yet.
func loadTown(dir string) (d townDoc, ok bool, err error) {
	err = readDoc(townPath(dir), func(b []byte) error {
		var n townDoc
		if err := json.Unmarshal(b, &n); err != nil {
			return err
		}
		if err := n.validate(); err != nil {
			return err
		}
		d = n
		return nil
	})
	if errors.Is(err, errNoDoc) {
		return townDoc{}, false, nil
	}
	if err != nil {
		return townDoc{}, false, fmt.Errorf("town.json: %v", err)
	}
	return d, true, nil
}

const townHistory = 10

// saveTown publishes d; the town before it goes to bsx/history (the last 10),
// for undoTown.
func saveTown(dir string, d townDoc) error {
	if err := d.validate(); err != nil {
		return err
	}
	b, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return err
	}
	if old, err := os.ReadFile(townPath(dir)); err == nil {
		hist := filepath.Join(dir, "history")
		os.MkdirAll(hist, dirPerm)
		names := historyFiles(hist)
		next := 1
		if len(names) > 0 {
			fmt.Sscanf(names[len(names)-1], "town-%d.json", &next)
			next++
		}
		if err := writeAtomic(filepath.Join(hist, fmt.Sprintf("town-%06d.json", next)), old, filePerm); err != nil {
			return err
		}
		for names = historyFiles(hist); len(names) > townHistory; names = names[1:] {
			os.Remove(filepath.Join(hist, names[0]))
		}
	}
	return writeDoc(townPath(dir), append(b, '\n'))
}

func historyFiles(hist string) []string {
	entries, _ := os.ReadDir(hist)
	var names []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "town-") && strings.HasSuffix(e.Name(), ".json") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	return names
}

// undoTown puts the newest saved town back (and drops it from the history).
func undoTown(dir string) error {
	hist := filepath.Join(dir, "history")
	names := historyFiles(hist)
	if len(names) == 0 {
		return errors.New("nothing to undo")
	}
	last := filepath.Join(hist, names[len(names)-1])
	b, err := os.ReadFile(last)
	if err != nil {
		return err
	}
	var d townDoc
	if err := json.Unmarshal(b, &d); err != nil || d.validate() != nil {
		return errors.New("the saved town is broken")
	}
	if err := writeDoc(townPath(dir), b); err != nil {
		return err
	}
	return os.Remove(last)
}

// roomsText: {rooms} for the town. Names only when the status page is public
// (they are shown there anyway).
func roomsText(rooms []roomInfo, public bool) string {
	if len(rooms) == 0 {
		return "No rooms open."
	}
	name := func(n string) string {
		if !public || n == "" {
			return "Someone"
		}
		return n
	}
	var parts []string
	for _, ri := range rooms {
		g := strings.TrimSuffix(ri.game, filepath.Ext(ri.game))
		if g == "" {
			g = ri.core
		}
		if ri.join != "" {
			parts = append(parts, fmt.Sprintf("%s and %s play %s.", name(ri.host), name(ri.join), g))
		} else {
			parts = append(parts, fmt.Sprintf("%s hosts %s.", name(ri.host), g))
		}
	}
	return strings.Join(parts, " ")
}

func orText(s, none string) string {
	if s == "" {
		return none
	}
	return s
}

// onlineText: {online}, the MiSTers in town: their names when the server's
// page is public, else how many.
func onlineText(names []string, public bool) string {
	switch {
	case len(names) == 0:
		return "Nobody else is in town."
	case !public:
		if len(names) == 1 {
			return "1 MiSTer is in town."
		}
		return fmt.Sprintf("%d MiSTers are in town.", len(names))
	case len(names) == 1:
		return names[0] + " is in town."
	}
	shown := names
	if len(shown) > 5 {
		shown = shown[:5]
	}
	s := strings.Join(shown[:len(shown)-1], ", ") + " and " + shown[len(shown)-1]
	if len(names) > 5 {
		s = strings.Join(shown, ", ") + fmt.Sprintf(" and %d more", len(names)-5)
	}
	return s + " are in town."
}

func playersCount(rooms []roomInfo) int {
	n := 0
	for _, ri := range rooms {
		n++
		if ri.join != "" {
			n += 1 + strings.Count(ri.join, ",")
		}
	}
	return n
}

// roomsList: the matchmaker's list (ROADMAP 6G): the rooms with someone
// waiting, "Host: Game" in the list; picking one ("download") joins it.
// Names only with public_page=yes, as {rooms}.
func roomsList(rooms []roomInfo, public bool) []listEntry {
	var out []listEntry
	for _, ri := range rooms {
		if ri.state != "waiting" || ri.id == "" || strings.ContainsAny(ri.id+ri.core+ri.md5, " \n") {
			continue
		}
		host := ri.host
		if !public || host == "" {
			host = "Someone"
		}
		g := strings.TrimSuffix(ri.game, filepath.Ext(ri.game))
		if g == "" {
			g = ri.core
		}
		how := "Pick Download to join."
		switch {
		case strings.EqualFold(ri.core, "NES"):
			how = "Pick Download: the NES netplay core starts and joins."
		case !strings.EqualFold(ri.core, "SNES"):
			how = "Join it from the " + ri.core + " netplay core (_Netplay/Rooms)."
		}
		game := strings.Map(func(r rune) rune {
			if r == ' ' || r == '\n' || r == '\r' {
				return '_'
			}
			return r
		}, ri.game)
		out = append(out, listEntry{Name: host + ": " + g, Text: host + " waits with " + g + " (" + ri.core + "). " + how, Room: &bsxRoomRef{ri.id, strings.ToUpper(ri.core), ri.md5, game}, View: nil})
	}
	return out
}

// gamesList: a building's list of the server's games.
// A game someone waits with already: its line names the host and Download
// joins that room instead of opening another.
func gamesList(games map[string][]string, md5s map[string]string, rooms []roomInfo, public bool) []listEntry {
	var out []listEntry
	for _, c := range []struct{ key, label string }{{"NES", "NES"}, {"SNES", "SNES"}, {"GB2P", "Game Boy"}} {
		names := append([]string(nil), games[c.key]...)
		sort.Slice(names, func(i, j int) bool { return strings.ToLower(names[i]) < strings.ToLower(names[j]) })
		for _, n := range names {
			g := strings.TrimSuffix(n, filepath.Ext(n))
			e := listEntry{Name: g, Text: c.label + ": " + g + ". On the MiSTer in _Netplay/Server games of the " + c.label + " netplay core.", Room: nil, View: nil}
			// NES and SNES games start from the town: Main loads the core and
			// the game (the matchmaker's index, id "game")
			if m := md5s[c.key+"/"+n]; len(m) == 32 && c.key != "GB2P" && !strings.ContainsAny(n, "/\n\r") {
				e.Text = c.label + ": " + g + ". Pick Download to host it: you open a room, others join from the rooms list"
				if c.key != "SNES" {
					e.Text += " (the " + c.label + " netplay core starts)"
				}
				e.Text += "."
				e.Room = &bsxRoomRef{"game", c.key, m, strings.ReplaceAll(n, " ", "_")}
				for _, ri := range rooms {
					if ri.state != "waiting" || ri.md5 != m || !strings.EqualFold(ri.core, c.key) || ri.id == "" || strings.ContainsAny(ri.id, " \n") {
						continue
					}
					host := ri.host
					if !public || host == "" {
						host = "Someone"
					}
					e.Name = g + " - " + host + " hosts"
					e.Text = host + " hosts " + g + " (" + c.label + "). Pick Download to join"
					if c.key != "SNES" {
						e.Text += " (the " + c.label + " netplay core starts)"
					}
					e.Text += "."
					e.Room = &bsxRoomRef{ri.id, c.key, m, strings.ReplaceAll(n, " ", "_")}
					break
				}
			}
			out = append(out, e)
		}
	}
	return out
}

// gamesText: {games}, the server's games per core, without file extensions.
func gamesText(games map[string][]string) string {
	var parts []string
	for _, c := range []struct{ key, label string }{{"NES", "NES"}, {"SNES", "SNES"}, {"GB2P", "Game Boy"}} {
		var names []string
		for _, n := range games[c.key] {
			names = append(names, strings.TrimSuffix(n, filepath.Ext(n)))
		}
		if len(names) > 0 {
			sort.Slice(names, func(i, j int) bool { return strings.ToLower(names[i]) < strings.ToLower(names[j]) })
			parts = append(parts, c.label+": "+strings.Join(names, ", ")+".")
		}
	}
	if len(parts) == 0 {
		return "No games on this server."
	}
	return strings.Join(parts, " ")
}

// townFill: what the placeholders become.
type townFill struct {
	Rooms                []roomInfo
	Public               bool                     // player names may show
	Games                map[string][]string      // the server's games per core
	Scores               string                   // {scores}
	Record               string                   // {record}
	Week                 string                   // {week}, the game of the week (scores_week.go)
	Ticker               string                   // {ticker}, the news line (bsx_ticker.go)
	Boss                 string                   // {boss}, the boss event (bsx_boss.go)
	Radio                string                   // {radio}, what plays (bsx_radio.go)
	Programs             string                   // {programs}, the programs on now (bsx_programs.go)
	Magazines            string                   // {magazines}, the newest on the shelf (bsx_mags.go)
	OnAir                string                   // the programs and stations on the air now (townUrgent: a change goes out at once)
	News                 func(string) string      // {news}, {news:Name}, {latest} (bsx_feed.go); nil: none
	List                 func(string) []listEntry // a building's list (news, news:Name, games, scores); nil: none
	Now                  time.Time                // for the files' day (zero: now)
	Fast                 *fastStore               // the pictures' channels (bsx_fast.go); nil: no pictures
	GameMD5              map[string]string        // a server game's md5 ("NES/Contra.nes"): picking it starts it
	Online               []string                 // the players whose MiSTer fetched the broadcast lately (G3)
	Challenges, Messages string                   // {challenges}, {messages} (bsx_board.go)
	Matches              string                   // {matches}, the day's latest (history.go)
	Me                   string                   // {me}: the player's own card in a line (the Member Office)
}

// now: the time the files are for.
func (f townFill) now() time.Time {
	if f.Now.IsZero() {
		return time.Now()
	}
	return f.Now
}

// The lists' files: ids from 1, channels and programs of their own (the BS-X
// service's programs 4-8 are the town's channels).
const (
	listLCIBase  = 0x0140
	listProgBase = 0x0100
	listMax      = 50 // lines per building
)

// expand fills in {rooms}, {players}, {games}, {scores} and {record} and makes
// the town the broadcast is built from.
func (d townDoc) expand(f townFill) bsxTown {
	if f.Scores == "" {
		f.Scores = "No high scores yet."
	}
	if f.Record == "" {
		f.Record = "No new records today."
	}
	r := strings.NewReplacer("{rooms}", roomsText(f.Rooms, f.Public), "{players}", fmt.Sprint(playersCount(f.Rooms)), "{online}", onlineText(f.Online, f.Public),
		"{challenges}", orText(f.Challenges, "No challenges yet."), "{messages}", orText(f.Messages, "No messages yet."),
		"{games}", gamesText(f.Games), "{scores}", f.Scores, "{record}", f.Record,
		"{week}", orText(f.Week, "No game of the week."), "{ticker}", orText(f.Ticker, "Nothing new in town today."),
		"{boss}", orText(f.Boss, "No boss in town."), "{radio}", orText(f.Radio, "The radio is off."), "{programs}", orText(f.Programs, "No program on now."), "{magazines}", orText(f.Magazines, "No magazines on the shelf."),
		"{matches}", orText(f.Matches, "No matches today."), "{me}", orText(f.Me, "Visit the Member Office for your card."))
	fill := func(s string) string {
		s = r.Replace(s)
		if f.News != nil {
			s = f.News(s)
		}
		return s
	}
	t := bsxTown{Welcome: fill(d.Welcome), APU: townMusic[d.Music&3], Season: byte(d.Season), Fountain: byte(d.Month)}
	nextID := byte(1)
	for _, b := range d.Buildings {
		var purpose byte
		if b.Shop {
			purpose = 1
		}
		folder := bsxFolder{Name: fill(b.Name), Message: fill(b.Message),
			Purpose: purpose, ID: byte(b.Building), Mugshot: byte(b.Face)}
		if b.List == "rxtest" && nextID < 255 {
			// the receiver test (bsx_rxtest.go): the program, and its channels
			now := f.Now
			if now.IsZero() {
				now = time.Now()
			}
			file := bsxFolderFile{ID: nextID, Name: "Receiver test", Desc: "Measures how fast a program reads the receiver (stream 2), at Main's pace and without it. B: back to town.",
				Program: listProgBase + uint16(nextID), LCI: listLCIBase + uint16(nextID),
				Month: byte(now.Month()), Day: byte(now.Day()), HourEnd: 23, MinEnd: 59, Dest: 1, Autostart: 2}
			file.Parts, file.Size = rxtestFile(now)
			folder.Files = append(folder.Files, file)
			nextID++
			t.Extra = rxtestFiles()
		} else if b.List != "" && f.List != nil {
			now := f.Now
			if now.IsZero() {
				now = time.Now()
			}
			now = now.In(broadcastZone()) // (the files' day: the broadcast's clock, as the BIOS's time channel)
			for _, e := range f.List(b.List) {
				if len(folder.Files) == listMax || nextID == 255 {
					break
				}
				if e.View == nil && e.Room == nil {
					// a line with nothing behind it is the BIOS's Error 22 when it
					// is downloaded: its text as a page in the viewer instead
					e.View = &viewDoc{Title: e.Name, Body: e.Text}
				}
				// a file offered all day today (the BIOS shows a file only on its
				// day; the server's version changes with the date)
				file := bsxFolderFile{ID: nextID, Name: e.Name, Desc: e.Text,
					Program: listProgBase + uint16(nextID), LCI: listLCIBase + uint16(nextID),
					Month: byte(now.Month()), Day: byte(now.Day()), HourStart: 0, MinStart: 0, HourEnd: 23, MinEnd: 59,
					Room: e.Room, AtHome: e.Home}
				if w := e.When; w != nil {
					file.Month, file.Day, file.HourStart, file.MinStart, file.HourEnd, file.MinEnd = w.Month, w.Day, w.HourStart, w.MinStart, w.HourEnd, w.MinEnd
				}
				if e.View != nil {
					// the text viewer into PSRAM, started when it has arrived
					file.Parts, file.Size = viewerFile(*e.View, now, f.Fast)
					file.Dest, file.Autostart = 1, 2
				}
				folder.Files = append(folder.Files, file)
				nextID++
			}
		}
		t.Folders = append(t.Folders, folder)
	}
	for i, p := range d.People {
		if d.PeopleOnline && i >= len(f.Online) {
			break // as many people as players in town
		}
		t.NPC[p] = true
	}
	return t
}
