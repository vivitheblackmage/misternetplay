package main

import (
	"errors"
	"os"
	"runtime"
	"strings"
)

// Features (SPEC.md 7): netplay (the lobby and the relay) is the server;
// the rest are features, each one line in netplay-server.ini, on or off. A
// new server has the games, the high scores and the history, and Satellaview
// off; the admin page's Features shows them and changes the ini (the server
// reads it again when it starts).

// features: what the server does besides netplay.
type features struct {
	Games, Scores, History, BSX bool
	Events                      bool
	Members                     bool
	Admin                       bool
	Updates                     bool
}

func (c config) features() features {
	return features{Games: c.Games, Scores: c.Scores, History: c.History, BSX: c.BSX.On, Events: c.Events, Members: c.Members != "off", Admin: c.Admin != "off", Updates: c.Updates}
}

// line: the features for the server's log.
func (f features) line() string {
	var on, off []string
	for _, x := range featureList {
		if x.on(f) {
			on = append(on, x.Key)
		} else {
			off = append(off, x.Key)
		}
	}
	s := "netplay"
	if len(on) > 0 {
		s += ", " + strings.Join(on, ", ")
	}
	if len(off) > 0 {
		s += " (off: " + strings.Join(off, ", ") + ")"
	}
	return s
}

// featureInfo: one feature for the admin page.
type featureInfo struct {
	Key, Label, Text string
	on               func(features) bool
}

var featureList = []featureInfo{
	{"games", "Games", "Hand out the games in the roms folder: the MiSTers show them in _Netplay/Server games (RAM only).",
		func(f features) bool { return f.Games }},
	{"scores", "High scores", "High scores read from the games' RAM (a description per game); the lists, the game of the week.",
		func(f features) bool { return f.Scores }},
	{"history", "History", "Who played what with whom and for how long, and the scores, kept in the data folder for history_months. The Players section.",
		func(f features) bool { return f.History }},
	{"members", "Member cards", "Each MiSTer logs in with a key of its own (nothing to type, nothing secret sent); a member's name is theirs alone, others with it show with ~. members=required in the settings lets only members play; members=approve too, and you approve each new card (Players). New member makes a card for someone.",
		func(f features) bool { return f.Members }},
	{"bsx", "Satellaview", "A BS-X town for MiSTers with a BS-X game: buildings, news, articles, polls, radio, magazines, TV.",
		func(f features) bool { return f.BSX }},
	{"events", "Boss and events", "In the Satellaview town: the boss and its fight, the armory (heroes, levels, gear), boss rushes, your own bosses and the arena's duels. Off, the Events section and those buildings' lists are gone.",
		func(f features) bool { return f.Events }},
	{"updates", "Updates", "The Updates section: while the admin page is open it asks GitHub (github.com, this project's releases) once a day whether a new release is out, and Install there puts it in place and restarts the server. Off: the server never contacts GitHub.",
		func(f features) bool { return f.Updates }},
}

// featureKey: a feature the admin page may switch.
func featureKey(k string) bool {
	for _, x := range featureList {
		if x.Key == k {
			return true
		}
	}
	return false
}

// privateIni: the ini holds the players' key and admin_key: only the server's
// own user may read it (Windows keeps its own rights).
func privateIni(path string) {
	if runtime.GOOS != "windows" {
		os.Chmod(path, filePerm)
	}
}

// setIniValue: key=value in the ini at path: the first line with that key
// changed (what follows its value, the comment, kept), else a line added at
// the end. Only the features' keys and on or off come here.
func setIniValue(path, key, value string) error {
	if !featureKey(key) || value != "on" && value != "off" {
		return errors.New("not a feature")
	}
	return writeIniValue(path, key, value)
}

// writeIniValue: key=value in the ini at path, as setIniValue (the caller has
// checked the value: one line, no comment characters).
func writeIniValue(path, key, value string) error {
	if strings.ContainsAny(value, "\r\n;#") {
		return errors.New("not a value for the settings file")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	done := false
	for i, line := range lines {
		body, comment := line, ""
		if j := strings.IndexAny(line, ";#"); j >= 0 {
			body, comment = line[:j], line[j:]
		}
		k, _, ok := strings.Cut(body, "=")
		if !ok || !strings.EqualFold(strings.TrimSpace(k), key) {
			continue
		}
		if done { // a later line would win when the ini is read: it goes
			lines[i] = "; " + line
			continue
		}
		pad := ""
		if comment != "" { // the comment where it was (one space at least)
			pad = strings.Repeat(" ", max(1, len(body)-len(key)-1-len(value)))
		}
		lines[i] = key + "=" + value + pad + comment
		done = true
	}
	if !done {
		lines = append(lines, key+"="+value)
	}
	return writeAtomic(path, []byte(strings.Join(lines, "\n")+"\n"), filePerm)
}
