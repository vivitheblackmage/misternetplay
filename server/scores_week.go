package main

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// The game of the week (ROADMAP 6G G5): the admin picks a game with a score
// description and how long (1 to 14 days); the best score of each player in
// that time ranks them. When it ends the winner goes on the news line and
// in the list of weeks, and with "again" the same game starts another
// week. {week}: the leader now, or who won the last one (3 days).
type scoreWeek struct {
	Game  string       `json:"game"`
	Start time.Time    `json:"start"`
	End   time.Time    `json:"end"`
	Again bool         `json:"again,omitempty"` // another week of the same game when it ends
	Top   []scoreEntry `json:"top"`
}

type weekResult struct {
	Game  string    `json:"game"`
	Name  string    `json:"name,omitempty"` // "": nobody scored
	Score int64     `json:"score,omitempty"`
	End   time.Time `json:"end"`
}

const weeksKept = 10

// closeWeek ends the week if its time is up (locked); true: b changed.
func (s *scores) closeWeek(b *scoreBoard, now time.Time) bool {
	changed := false
	for b.Week != nil && !now.Before(b.Week.End) {
		w := b.Week
		r := weekResult{Game: w.Game, End: w.End}
		if len(w.Top) > 0 {
			r.Name, r.Score = w.Top[0].Name, w.Top[0].Score
			s.ticker.add(fmt.Sprintf("%s won the %s week with %d!", r.Name, w.Game, r.Score))
		}
		b.Weeks = append([]weekResult{r}, b.Weeks...)
		if len(b.Weeks) > weeksKept {
			b.Weeks = b.Weeks[:weeksKept]
		}
		b.Week = nil
		if w.Again {
			d := w.End.Sub(w.Start)
			b.Week = &scoreWeek{Game: w.Game, Start: w.End, End: w.End.Add(d), Again: true}
		}
		changed = true
	}
	return changed
}

// board: the scores with the week closed if it is over (saved then).
func (s *scores) board() scoreBoard {
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.load()
	if s.closeWeek(&b, s.now()) {
		s.save(b)
	}
	return b
}

// startWeek: game (a description's name) for days days from now; a week
// running ends first.
func (s *scores) startWeek(game string, days int, again bool) error {
	if days < 1 || days > 14 {
		return errors.New("1 to 14 days.")
	}
	found := false
	for _, g := range scoreGames(s.dir) {
		found = found || g == game
	}
	if !found {
		return errors.New("No score description for that game.")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.load()
	now := s.now().Truncate(time.Minute)
	if b.Week != nil {
		b.Week.End, b.Week.Again = now, false
		s.closeWeek(&b, now)
	}
	b.Week = &scoreWeek{Game: game, Start: now, End: now.Add(time.Duration(days) * 24 * time.Hour), Again: again}
	return s.save(b)
}

// stopWeek ends the week now (its winner counts).
func (s *scores) stopWeek() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.load()
	if b.Week == nil {
		return false
	}
	now := s.now()
	b.Week.End, b.Week.Again = now, false
	s.closeWeek(&b, now)
	s.save(b)
	return true
}

// scoreGames: the games with a score description, sorted.
func scoreGames(dir string) []string {
	set := map[string]bool{}
	for _, d := range scoreDefs(dir) {
		set[d.Game] = true
	}
	var out []string
	for g := range set {
		out = append(out, g)
	}
	sort.Strings(out)
	return out
}

func weekUntil(end time.Time) string {
	return end.Format("Mon 15:04")
}

// weekText: {week}.
func (s *scores) weekText() string {
	b := s.board()
	if w := b.Week; w != nil {
		if s.now().Before(w.Start) {
			return fmt.Sprintf("Game of the week from %s: %s.", weekUntil(w.Start), w.Game)
		}
		if len(w.Top) == 0 {
			return fmt.Sprintf("Game of the week: %s, until %s. No scores yet: be the first!", w.Game, weekUntil(w.End))
		}
		return fmt.Sprintf("Game of the week: %s, until %s. Leader: %s %d.", w.Game, weekUntil(w.End), w.Top[0].Name, w.Top[0].Score)
	}
	if len(b.Weeks) > 0 && s.now().Sub(b.Weeks[0].End) < 3*24*time.Hour {
		r := b.Weeks[0]
		if r.Name == "" {
			return "The " + r.Game + " week ended without scores."
		}
		return fmt.Sprintf("%s won the %s week with %d!", r.Name, r.Game, r.Score)
	}
	return "No game of the week."
}

// weekEntry: the week's line first in a scores list (nil: none).
func (s *scores) weekEntry() *listEntry {
	b := s.board()
	w := b.Week
	if w == nil {
		return nil
	}
	var top []string
	for i, e := range w.Top {
		top = append(top, fmt.Sprintf("%d. %s %d", i+1, e.Name, e.Score))
	}
	text := "Until " + weekUntil(w.End) + ". "
	if len(top) == 0 {
		text += "No scores yet: play it on netplay and be the first!"
	} else {
		text += strings.Join(top, "  ")
	}
	return &listEntry{Name: "WEEK: " + w.Game, Text: "Game of the week: " + w.Game + ". " + text, Room: nil, View: nil}
}
