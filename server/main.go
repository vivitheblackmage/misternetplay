// netplay-server: a private lobby and relay for MiSTer NES, SNES, Game Boy 2P and arcade netplay.
//
// Both MiSTers connect out to this server (UDP), so only the machine running
// it needs a forwarded port. A host opens a room with a game; the others see
// it in the OSD file browser (_Netplay/Rooms) and join by picking it. Paired
// players then try to talk directly (hole punching); the server relays the
// netplay packets when that does not work. See relay.go.
// It also hands out the games in its roms folder over HTTP on the same port
// number (TCP); the MiSTers keep them in RAM only. catalog.txt lists games by
// checksum only ("md5 name" per line, not handed out): everyone uses their own
// copy, and a MiSTer warns when its file is not that version.
// http://<server>:<port>/?key=<key> shows the rooms and both lists in a browser.
//
//	netplay-server -make-catalog <folder>   prints "md5 name" for the files in it
//
// Settings come from netplay-server.ini next to the program (created with a
// random key on first start) and can be overridden with flags.
package main

import (
	"bufio"
	"crypto/md5"
	"crypto/rand"
	"crypto/subtle"
	"crypto/tls"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const maxRomSize = 16 << 20

type config struct {
	Port          int
	Key           string
	Roms          string
	Catalog       string
	PublicPage    bool // the status page without the key; the MiSTers' requests always need it
	BSX           bsxConfig
	Admin         string // lan: the admin page on this computer and the home network; off: none
	AdminKey      string
	Games         bool   // games=: hand out the games in Roms
	Scores        bool   // scores=: high scores from the games' RAM (SPEC.md 17)
	History       bool   // history=: the match log and the players (SPEC.md 7, History)
	Members       string // members=: on (member cards, names theirs alone), required (only members), approve (only members, each new card approved by the admin), off
	HistoryMonths int    // history_months=: how long the log keeps the details
	BSXHold       int    // bsx_hold=: minutes a town's new texts wait (bsx_hold.go; 0: none)
	BSXZone       string // bsx_tz=: the broadcast's time zone (bsx_clock.go; "": the server's own)
	BSXSchedOff   bool   // bsx_schedule_page=off: the town's week only on the admin page and in the town (schedule_page.go)
	DataDir       string // data_dir=: the history and, on a server that did not have them in BSX.Dir, the high scores
	TLS           bool   // tls=: TLS on the players' port besides plain HTTP (tlsport.go)
	bsxSet        bool   // the ini says bsx= (else: on when its town exists)
	Events        bool   // events=: the boss, its fight, the armory, rushes, own bosses, the arena's duels (with Satellaview)
	Updates       bool   // updates=: the admin page asks GitHub for a new release (update.go)
	eventsSet     bool   // the ini says events= (else: on when a boss or the armory has been there)
}

// onOff: an ini value as on or off (off: off, no, false, 0).
func onOff(v string) bool {
	return !(strings.EqualFold(v, "no") || strings.EqualFold(v, "off") || v == "0" || strings.EqualFold(v, "false"))
}

// iniText: a new server's netplay-server.ini. Netplay is always on; the
// rest are features (SPEC.md 7, Features), Satellaview off until someone wants it.
func iniText(c config) string {
	return fmt.Sprintf("; netplay-server settings. The MiSTers put the same key in netplay.ini.\n"+
		"port=%d          ; UDP for netplay and TCP for the game list; forward UDP and TCP in the router\n"+
		"key=%s\n"+
		"roms=%s          ; folder with the games the server hands out (RAM only on the MiSTers)\n"+
		"catalog=%s ; \"md5 name\" per line: versions everyone brings themselves\n"+
		"public_page=yes    ; yes: the status page needs no key (rooms, player names, the game list); no: ?key= as well\n"+
		"tls=on             ; the MiSTers' requests encrypted (TLS) on the same port, plain HTTP still for older ones; the certificate is made in the data folder\n"+
		"; what the server does besides netplay (on or off; the admin page's Features changes them too)\n"+
		"games=on           ; hand out the games in the roms folder\n"+
		"scores=on          ; high scores read from the games' RAM\n"+
		"history=on         ; keep who played what with whom, and the scores, in the data folder\n"+
		"history_months=12  ; how long the matches' details are kept\n"+
		"members=on         ; member cards: each MiSTer logs in with its own key, a member's name is theirs alone (required: only members play; approve: only members, and you approve each new card in the admin page)\n"+
		"bsx=off            ; Satellaview: a BS-X town (news, articles, polls, radio) for MiSTers with a BS-X game\n"+
		"events=off         ; with Satellaview: the boss and its fight, the armory (levels, gear), boss rushes, your own bosses, the arena's duels\n"+
		"updates=on         ; the admin page's Updates: while it is open it asks GitHub once a day whether a new release is out, and installs it when you say (off: never)\n"+
		"bsx_welcome=Welcome to the netplay server!  ; its welcome text (unless bsx/SatData has a broadcast)\n"+
		"bsx_hold=15        ; minutes the town's new texts wait (a new directory reloads the town on the MiSTers in it; rooms, games and the day go at once; 0: at once)\n"+
		"bsx_schedule_page=on  ; the town's week at /schedule for anyone with the server's address, linked from the status page (off: only the admin page and the town)\n",
		c.Port, c.Key, c.Roms, c.Catalog)
}

// ---------------------------------------------------------------- settings

func exeDir() string {
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	return filepath.Dir(exe)
}

func loadConfig(path string) (config, error) {
	c := config{Port: 7845, Roms: "roms", Catalog: "catalog.txt", PublicPage: true, Admin: "lan",
		BSX:   bsxConfig{Welcome: "Welcome to the netplay server!", Dir: "bsx"},
		Games: true, Scores: true, History: true, HistoryMonths: 12, DataDir: "data", Members: "on", TLS: true,
		BSXHold: 15, Updates: true}
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		b := make([]byte, 9)
		rand.Read(b)
		c.Key = hex.EncodeToString(b)
		c.bsxSet, c.eventsSet = true, true
		// (private: it holds the players' key and, later, admin_key)
		if err := os.WriteFile(path, []byte(iniText(c)), filePerm); err != nil {
			return c, err
		}
		log.Printf("created %s with a new key", path)
		return c, nil
	}
	if err != nil {
		return c, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if i := strings.IndexAny(line, ";#"); i >= 0 {
			line = line[:i]
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k, v = strings.TrimSpace(strings.ToLower(k)), strings.TrimSpace(v)
		switch k {
		case "port":
			if p, err := strconv.Atoi(v); err == nil {
				c.Port = p
			}
		case "key":
			c.Key = v
		case "roms":
			c.Roms = v
		case "catalog":
			c.Catalog = v
		case "admin":
			c.Admin = "lan"
			if strings.EqualFold(v, "off") || strings.EqualFold(v, "no") || v == "0" {
				c.Admin = "off"
			}
		case "admin_key":
			c.AdminKey = v
		case "bsx":
			c.BSX.On, c.bsxSet = onOff(v), true
		case "events":
			c.Events, c.eventsSet = onOff(v), true
		case "games":
			c.Games = onOff(v)
		case "scores":
			c.Scores = onOff(v)
		case "history":
			c.History = onOff(v)
		case "updates":
			c.Updates = onOff(v)
		case "members":
			switch {
			case strings.EqualFold(v, "required"):
				c.Members = "required"
			case strings.EqualFold(v, "approve"):
				c.Members = "approve"
			case onOff(v):
				c.Members = "on"
			default:
				c.Members = "off"
			}
		case "history_months":
			if n, err := strconv.Atoi(v); err == nil && n >= 1 && n <= 120 {
				c.HistoryMonths = n
			}
		case "data_dir":
			c.DataDir = v
		case "bsx_welcome":
			c.BSX.Welcome = v
		case "bsx_dir":
			c.BSX.Dir = v
		case "bsx_tz":
			c.BSXZone = v
		case "bsx_schedule_page":
			c.BSXSchedOff = !onOff(v)
		case "bsx_hold":
			if n, err := strconv.Atoi(v); err == nil && n >= 0 && n <= 120 {
				c.BSXHold = n
			}
		case "public_page":
			c.PublicPage = onOff(v)
		case "tls":
			c.TLS = onOff(v)
		}
	}
	return c, sc.Err()
}

// settle: the folders from the ini's own folder; Satellaview on when an ini
// from before the features (no bsx=) has its town; the high scores' folder:
// the data folder, or the Satellaview folder where a server already had them.
func (c *config) settle(iniPath string) (scoreDir string) {
	here := filepath.Dir(iniPath)
	for _, p := range []*string{&c.Roms, &c.Catalog, &c.BSX.Dir, &c.DataDir} {
		if !filepath.IsAbs(*p) {
			*p = filepath.Join(here, *p)
		}
	}
	if !c.bsxSet {
		_, err := os.Stat(townPath(c.BSX.Dir))
		c.BSX.On = err == nil
	}
	if !c.eventsSet { // from before events= (the user 2026-11-28: "en på och av i ini filen"): on where they were
		_, e1 := os.Stat(filepath.Join(c.BSX.Dir, "boss.json"))
		_, e2 := os.Stat(filepath.Join(c.BSX.Dir, "heroes.json"))
		c.Events = e1 == nil || e2 == nil
	}
	scoreDir = c.DataDir
	siteLook = look{dir: filepath.Join(c.DataDir, "look")}
	setSchedulePage(!c.BSXSchedOff)
	if err := setBroadcastZone(c.BSXZone); err != nil {
		log.Printf("bsx_tz=: %v The server's own zone is used.", err)
	}
	for _, old := range []string{"scores.json", "scores"} {
		if _, err := os.Stat(filepath.Join(c.BSX.Dir, old)); err == nil {
			scoreDir = c.BSX.Dir
		}
	}
	return scoreDir
}

// ---------------------------------------------------------------- games

type romInfo struct {
	name, md5 string
	size      int64
	mod       time.Time
	path      string // full path
}

type library struct {
	dir      string
	mu       sync.Mutex
	cache    map[string]romInfo
	noGames  bool // games=off: no game list, no downloads
	noScores bool // scores=off: no descriptions, no posts
}

// coreDirs: where a core's games are. roms/<core>/; for NES (and a client that
// names no core, as before SNES) also the games directly in roms/; Game Boy 2P
// (core GB2P) roms/GB/.
func (l *library) coreDirs(core string) []string {
	clean := strings.Map(func(c rune) rune {
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_' {
			return c
		}
		return -1
	}, core)
	if clean == "" || strings.EqualFold(clean, "NES") {
		return []string{l.dir, filepath.Join(l.dir, "NES")}
	}
	if strings.EqualFold(clean, "GB2P") {
		return []string{filepath.Join(l.dir, "GB")}
	}
	return []string{filepath.Join(l.dir, clean), filepath.Join(l.dir, strings.ToUpper(clean))}
}

func (l *library) list(core string) []romInfo {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []romInfo
	seen := map[string]bool{}
	for _, dir := range l.coreDirs(core) {
		if seen[dir] {
			continue
		}
		seen[dir] = true
		out = append(out, l.listDir(dir)...)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].name) < strings.ToLower(out[j].name) })
	return out
}

// listOne: listDir for one folder, under the lock (the admin page).
func (l *library) listOne(dir string) []romInfo {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.listDir(dir)
}

func (l *library) listDir(dir string) []romInfo {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []romInfo
	for _, e := range entries {
		if !e.Type().IsRegular() || strings.HasPrefix(e.Name(), ".") || strings.ContainsAny(e.Name(), "\r\n") {
			continue
		}
		fi, err := e.Info()
		if err != nil || fi.Size() > maxRomSize {
			continue
		}
		path := filepath.Join(dir, e.Name())
		ri, ok := l.cache[path]
		if !ok || ri.size != fi.Size() || !ri.mod.Equal(fi.ModTime()) {
			data, err := os.ReadFile(path)
			if err != nil {
				continue
			}
			sum := md5.Sum(data)
			ri = romInfo{e.Name(), hex.EncodeToString(sum[:]), fi.Size(), fi.ModTime(), path}
			l.cache[path] = ri
		}
		out = append(out, ri)
	}
	return out
}

// catalog.txt: "md5 name" per line, # comments. Read on every request.
func readCatalog(path string) []romInfo {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var out []romInfo
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' {
			continue
		}
		sum, name, _ := strings.Cut(line, " ")
		sum = strings.ToLower(sum)
		if b, err := hex.DecodeString(sum); err != nil || len(b) != 16 {
			continue
		}
		out = append(out, romInfo{name: strings.TrimSpace(name), md5: sum})
	}
	return out
}

func makeCatalog(dir string) {
	l := &library{dir: dir, cache: map[string]romInfo{}}
	fmt.Printf("# catalog.txt from %s\n", dir)
	for _, r := range append(append(l.list("NES"), l.list("SNES")...), l.list("GB2P")...) {
		fmt.Printf("%s %s\n", r.md5, r.name)
	}
}

func (l *library) serve(key, catalog string, public bool, r *relay, bsx bsxConfig, adm http.Handler) http.Handler {
	// wrong keys per address, the relay's own table (one lockout for UDP and HTTP)
	guard := newKeyGuard()
	if r != nil && r.guard != nil {
		guard = r.guard
	}
	ok := func(w http.ResponseWriter, q *http.Request) bool {
		// (no request of a player is bigger: a form, a name, a ticket)
		q.Body = http.MaxBytesReader(w, q.Body, 64<<10)
		ip := clientIP(q.RemoteAddr)
		if guard.locked(ip) {
			http.Error(w, "too many wrong keys from your address: wait 10 minutes", http.StatusTooManyRequests)
			return false
		}
		if k := q.URL.Query().Get("key"); subtle.ConstantTimeCompare([]byte(k), []byte(key)) != 1 {
			guard.wrong(ip, k, "http")
			http.Error(w, "wrong key", http.StatusForbidden)
			return false
		}
		return true
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/roms", func(w http.ResponseWriter, q *http.Request) {
		if !ok(w, q) {
			return
		}
		if l.noGames {
			http.Error(w, "this server hands out no games (games=off)", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		core := q.URL.Query().Get("core")
		roms := l.list(core)
		for _, r := range roms {
			fmt.Fprintf(w, "%s %d %s\n", r.md5, r.size, r.name)
		}
		log.Printf("http %s: game list %s(%d)", q.RemoteAddr, core, len(roms))
	})
	mux.HandleFunc("/bsx", bsxHandler(bsx, ok))
	mux.HandleFunc("/bsx/ch", bsxChannelHandler(bsx, ok))
	mux.HandleFunc("/bsx/clock", clockHandler(ok))
	if bsx.On {
		schedPage.mu.Lock()
		schedPage.week = func(t time.Time) schedWeek { return bsx.scheduleWeek(t) }
		schedPage.mu.Unlock()
	}
	mux.HandleFunc("/schedule", scheduleHandler)
	if bsx.Polls != nil && bsx.On {
		mux.HandleFunc("/bsx/vote", bsx.Polls.voteHandler(ok))
	}
	if bsx.Radio != nil && bsx.On {
		mux.HandleFunc("/bsx/radio", bsx.Radio.streamHandler(ok))
		mux.HandleFunc("/bsx/radio/at", bsx.Radio.atHandler(ok))
		mux.HandleFunc("/bsx/radio/rows", bsx.Radio.rowsHandler(ok))
	}
	if bsx.Programs != nil && bsx.On {
		bsx.Programs.handlers(mux, ok)
	}
	if bsx.Scores != nil && !l.noScores {
		bsx.Scores.handlers(mux, ok, public)
	}
	if bsx.Members != nil {
		bsx.Members.handlers(mux, ok)
	}
	if bsx.Feeds != nil && bsx.On { // webhooks: their own keys, not the players' (bsx_hook.go)
		mux.HandleFunc("/hook/", bsx.Feeds.hookHandler())
	}
	if adm != nil {
		mux.Handle("/admin", adm)
		mux.Handle("/admin/", adm)
	}
	mux.HandleFunc("/version", versionHandler)
	mux.HandleFunc("/rooms", func(w http.ResponseWriter, q *http.Request) {
		if !ok(w, q) {
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		for _, ri := range r.list(q.URL.Query().Get("core")) {
			fmt.Fprint(w, ri.line())
		}
	})
	mux.HandleFunc("/catalog", func(w http.ResponseWriter, q *http.Request) {
		if !ok(w, q) {
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		for _, r := range readCatalog(catalog) {
			fmt.Fprintf(w, "%s %s\n", r.md5, r.name)
		}
	})
	mux.HandleFunc("/cat-line.png", serveMisterArt("cat-line.png"))
	mux.HandleFunc("/cat-fill.png", serveMisterArt("cat-fill.png"))
	mux.HandleFunc("/cat-acc.png", serveMisterArt("cat-acc.png"))
	mux.HandleFunc("/icon.png", serveMisterArt("cat-icon.png"))
	mux.HandleFunc("/look/", func(w http.ResponseWriter, q *http.Request) { siteLook.serve(w, q) })
	mux.HandleFunc("/", func(w http.ResponseWriter, q *http.Request) {
		if q.URL.Path != "/" {
			http.NotFound(w, q)
			return
		}
		// public_page: anyone may look; joining and downloading still need the key
		if !public && !ok(w, q) {
			return
		}
		writePage(w, l, catalog, r)
	})
	mux.HandleFunc("/rom", func(w http.ResponseWriter, q *http.Request) {
		if !ok(w, q) {
			return
		}
		if l.noGames {
			http.Error(w, "this server hands out no games (games=off)", http.StatusNotFound)
			return
		}
		name := q.URL.Query().Get("name")
		for _, r := range l.list(q.URL.Query().Get("core")) {
			if r.name == name {
				f, err := os.Open(r.path)
				if err != nil {
					break
				}
				defer f.Close()
				w.Header().Set("Content-Type", "application/octet-stream")
				w.Header().Set("Content-Length", strconv.FormatInt(r.size, 10))
				io.Copy(w, f)
				return
			}
		}
		http.NotFound(w, q)
	})
	return mux
}

func htmlEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(s)
}

// ---------------------------------------------------------------- main

func main() {
	log.SetFlags(log.Ldate | log.Ltime)
	cfgPath := flag.String("config", filepath.Join(exeDir(), "netplay-server.ini"), "settings file")
	port := flag.Int("port", 0, "override port")
	key := flag.String("key", "", "override key")
	roms := flag.String("roms", "", "override roms folder")
	mk := flag.String("make-catalog", "", "print catalog lines for the files in this folder and exit")
	exportBSX := flag.String("export-bsx", "", "write the Satellaview broadcast as SatData files into this folder and exit")
	showVersion := flag.Bool("version", false, "print the version (\"netplay-server v0.8 release\", or \"dev modified\") and exit")
	makeMag := flag.Bool("make-magazine", false, "make the magazines given (files after the flags) into .npmag files next to them, with all the cores, and exit (make-magazine.bat)")
	flag.Parse()
	if *showVersion {
		fmt.Println(versionLine())
		return
	}
	if *mk != "" {
		makeCatalog(*mk)
		return
	}
	if *makeMag {
		os.Exit(magazineTool(flag.Args(), os.Stdout))
	}

	c, err := loadConfig(*cfgPath)
	if err != nil {
		log.Fatalf("settings: %v", err)
	}
	if *port != 0 {
		c.Port = *port
	}
	if *key != "" {
		c.Key = *key
	}
	if *roms != "" {
		c.Roms = *roms
	}
	if c.Key == "" {
		log.Fatalf("no key in %s", *cfgPath)
	}
	scoreDir := c.settle(*cfgPath)
	os.MkdirAll(c.Roms, 0o755)
	privateIni(*cfgPath)
	c.BSX.Public = c.PublicPage
	c.BSX.Scores = newScores(scoreDir)
	c.BSX.Ticker = newTicker(c.BSX.Dir)
	c.BSX.Scores.ticker = c.BSX.Ticker
	c.BSX.Radio = newRadio(c.BSX.Dir)
	c.BSX.Radio.warmUp()
	c.BSX.Programs = newPrograms(c.BSX.Dir)
	c.BSX.Programs.tv = newTV(c.BSX.Dir)
	c.BSX.Programs.tv.titleOf = c.BSX.Programs.titleOf
	c.BSX.Mags = newMags(c.BSX.Dir)
	c.BSX.Mags.start()
	if _, err := duelFX(); err != nil { // (embedded: a broken one is a broken build, never the fight's effects in their place)
		log.Fatalf("the duel's effects: %v", err)
	}
	if c.Events { // the boss and its events (off: none of it, nil)
		c.BSX.Boss = newBoss(c.BSX.Dir)
		c.BSX.Boss.ticker = c.BSX.Ticker
		c.BSX.Armory = newArmory(c.BSX.Dir)
		c.BSX.Boss.arm = c.BSX.Armory
		c.BSX.Battle = newBattle(c.BSX.Boss, c.BSX.Armory)
		c.BSX.Duel = newDuelHall(c.BSX.Dir, c.BSX.Armory)
		boss := c.BSX.Boss
		c.BSX.Radio.music = boss.musicFile
		duel := c.BSX.Duel
		c.BSX.Radio.arena = func() string {
			if duel.hasMusic() {
				return duel.musicPath()
			}
			return ""
		}
		c.BSX.Scores.onRecord = c.BSX.Boss.record
	}
	c.BSX.Feeds = newFeeds(c.BSX.Dir, feedClient(false))
	c.BSX.Articles = newArticles(c.BSX.Dir)
	c.BSX.Fast = newFastStore()
	if c.BSX.Battle != nil {
		c.BSX.Battle.fast = c.BSX.Fast // (the boss's look for a program that has another)
	}
	c.BSX.Polls = newPolls(c.BSX.Dir)
	c.BSX.Polls.ticker = c.BSX.Ticker
	c.BSX.Polls.battle = c.BSX.Battle
	c.BSX.Polls.duel = c.BSX.Duel
	c.BSX.Town = newTownVisits()
	lib := &library{dir: c.Roms, cache: map[string]romInfo{}}
	c.BSX.Games = func() map[string][]string {
		out := map[string][]string{}
		for _, core := range []string{"NES", "SNES", "GB2P"} {
			for _, ri := range lib.list(core) {
				out[core] = append(out[core], ri.name)
			}
		}
		return out
	}
	c.BSX.Board = newBoard(c.BSX.Dir)
	c.BSX.Board.ticker = c.BSX.Ticker
	c.BSX.Polls.board = c.BSX.Board
	games := c.BSX.Games // set above
	c.BSX.Polls.boardGames = func() []boardGame { return boardGames(games()) }
	c.BSX.GameMD5 = func() map[string]string {
		out := map[string]string{}
		for _, core := range []string{"NES", "SNES"} {
			for _, ri := range lib.list(core) {
				out[core+"/"+ri.name] = ri.md5
			}
		}
		return out
	}
	// the export: the town as it is now, with the saved feeds and scores and
	// the games, without rooms (nothing listens yet) and without fetching
	if *exportBSX != "" {
		if err := bsxExport(c.BSX, *exportBSX); err != nil {
			log.Fatalf("export-bsx: %v", err)
		}
		return
	}

	if !c.BSX.On { // Satellaview off: nothing of it runs or writes
		c.BSX.Scores.ticker, c.BSX.Scores.onRecord = nil, nil
	}
	var mem *members
	if c.Members != "off" {
		mem = newMembers(c.DataDir, c.Members)
		c.BSX.Members = mem
		if c.BSX.Armory != nil {
			c.BSX.Armory.attach(mem.owns) // the fighters' own follow their cards
		}
		c.BSX.Scores.members = mem
		c.BSX.Polls.members = mem
	}
	var hist *history
	if c.History {
		hist = newHistory(c.DataDir, c.HistoryMonths)
		if mem != nil {
			hist.attach(mem.owns, mem.cardOfNumber) // the numbers follow the cards
		}
		go hist.run()
		c.BSX.Scores.hist = hist
		c.BSX.Hist = hist
	}

	conn, err := retryListen(func() (*net.UDPConn, error) { return net.ListenUDP("udp", &net.UDPAddr{Port: c.Port}) })
	if err != nil {
		log.Fatalf("udp port %d: %v", c.Port, err)
	}
	r := newRelay(c.Key, conn)
	r.hist, r.mem = hist, mem
	c.BSX.Rooms = func() []roomInfo { return r.list("") }
	c.BSX.Hold = newTownHold(time.Duration(c.BSXHold) * time.Minute)
	if c.BSX.On {
		if c.BSX.Boss != nil {
			c.BSX.Boss.rooms = c.BSX.Rooms
			go c.BSX.Boss.run()
			go c.BSX.Battle.run()
		}
		go c.BSX.Feeds.run()
	}

	ln, err := retryListen(func() (net.Listener, error) { return net.Listen("tcp", fmt.Sprintf(":%d", c.Port)) })
	if err != nil {
		log.Fatalf("tcp port %d: %v", c.Port, err)
	}
	// TLS on the same port (tlsport.go): the MiSTers' requests encrypted
	tlsPrint := ""
	if c.TLS {
		if cert, fp, err := serverCert(c.DataDir); err != nil {
			log.Printf("TLS: %v: the MiSTers' requests go unencrypted", err)
		} else {
			ln = newSniffListener(ln, &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12})
			tlsPrint = fp
			log.Printf("TLS on port %d besides plain HTTP; the certificate's fingerprint: %s", c.Port, printGroups(fp))
		}
	}
	if c.AdminKey == "" && c.Admin != "off" {
		c.AdminKey = randomHex(12)
		f, err := os.OpenFile(*cfgPath, os.O_APPEND|os.O_WRONLY, 0o600)
		if err == nil {
			fmt.Fprintf(f, "\n; the admin page, http://localhost:%d/admin (this computer and the home network only; admin=off: none)\n; its password is admin_key: copy what comes after the =\nadmin=lan\nadmin_key=%s\n", c.Port, c.AdminKey)
			f.Close()
			log.Printf("added admin_key (the admin page's password) to %s", *cfgPath)
		} else {
			log.Printf("could not save admin_key to %s (%v): the admin page is off", *cfgPath, err)
			c.Admin = "off"
		}
	}
	if c.BSX.On {
		os.MkdirAll(c.BSX.Dir, dirPerm)
	}
	lib.noGames, lib.noScores = !c.Games, !c.Scores
	adm := newAdmin(c.AdminKey, c.Admin, c.BSX, lib)
	adm.players = c.Key
	if c.BSX.Feeds != nil { // a webhook's call turned away goes in the admin's log
		c.BSX.Feeds.audit = adm.auditIP
	}
	adm.hist, adm.ini, adm.data, adm.members = hist, *cfgPath, c.DataDir, mem
	adm.feat = c.features()
	adm.upd = newUpdater()
	adm.tlsPrint = tlsPrint
	// time limits: a client that sends its request slowly, or holds a
	// connection open doing nothing, cannot keep the server's connections
	// (no limit on writing: the radio streams for hours)
	srv := &http.Server{Handler: lib.serve(c.Key, c.Catalog, c.PublicPage, r, c.BSX, adm),
		ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 10 * time.Minute, IdleTimeout: 2 * time.Minute,
		MaxHeaderBytes: 64 << 10}
	go srv.Serve(ln)
	go r.sweep()

	log.Printf("netplay-server on port %d (UDP + TCP), %d games in %s, %d in %s",
		c.Port, len(lib.list("NES"))+len(lib.list("SNES"))+len(lib.list("GB2P")), c.Roms, len(readCatalog(c.Catalog)), c.Catalog)
	log.Printf("features: %s", c.features().line())
	if c.PublicPage {
		log.Printf("status page in a browser: http://localhost:%d/  (public_page=yes: no key needed to look)", c.Port)
	} else {
		log.Printf("status page in a browser: http://localhost:%d/?key=%s", c.Port, c.Key)
	}
	log.Printf("MiSTer netplay.ini:  server=<this address>:%d   key=%s   name=<player>", c.Port, c.Key)
	if c.Admin != "off" {
		log.Printf("admin page (this computer and the home network only): http://localhost:%d/admin  password: admin_key in %s", c.Port, *cfgPath)
	}
	r.run()
}
