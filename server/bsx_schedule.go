package main

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// The town's week (SPEC.md 16.5, the schedule): the programs' and the radio
// stations' hours, the TV channels' slots, the boss's comings, a live quiz,
// the players' challenges and the game of the week, in the broadcast's zone
// (bsx_clock.go): what is on now, what is always on, then the week from
// today day by day. The same week is a page in the viewer (the list
// "schedule", and the first line of "programs"), the web page /schedule
// (schedule_page.go) and the admin page's Schedule.

// schedItem: a program or a station and its hours (none: always on); a
// station's name begins "Radio: ".
type schedItem struct {
	name  string
	hours []radioBlock
}

// schedDated: something on a day: a channel's slot (bsx_tv.go; kind ""),
// the boss coming, a live quiz, a challenge; en zero: a moment.
type schedDated struct {
	st, en time.Time
	name   string
	kind   string
}

// schedRow: a line of the week: its time ("20:00-22:00", "19:00", on now
// "until 22:00"), its kind (Program, Radio, TV, Boss, Boss rush, Live quiz,
// Challenge, Game of the week) and what.
type schedRow struct {
	from             int // minutes into its day: the order
	Time, Kind, Name string
}

type schedDay struct {
	Label string
	Rows  []schedRow
}

// schedWeek: the town's week from a moment.
type schedWeek struct {
	Zone   string // its name (the server's own: the abbreviation)
	Now    string
	OnNow  []schedRow
	Always []schedRow
	Days   []schedDay
	Night  bool // something ends before it starts: past midnight
}

func (w schedWeek) empty() bool { return len(w.OnNow) == 0 && len(w.Always) == 0 && len(w.Days) == 0 }

func hm(min int) string { return fmt.Sprintf("%02d:%02d", min/60%24, min%60) }

func itemKind(name string) (kind, what string) {
	if n, ok := strings.CutPrefix(name, "Radio: "); ok {
		return "Radio", n
	}
	return "Program", name
}

// scheduleWeek: the week at now: the hours of items, the dated things, and
// what else is on now (extra: the boss here, a live quiz asking, the game of
// the week).
func scheduleWeek(items []schedItem, dated []schedDated, extra []schedRow, now time.Time) schedWeek {
	zone := broadcastZone()
	now = now.In(zone)
	w := schedWeek{Zone: broadcastZoneName(), Now: now.Format("Mon 2 Jan 15:04")}
	if w.Zone == "" {
		w.Zone = now.Format("MST")
	}
	kindOf := func(d schedDated) string {
		if d.kind == "" {
			return "TV"
		}
		return d.kind
	}
	for _, it := range items {
		k, n := itemKind(it.name)
		if len(it.hours) == 0 {
			w.Always = append(w.Always, schedRow{Kind: k, Name: n})
		} else if _, en, ok := blocksOnAir(it.hours, now); ok {
			w.OnNow = append(w.OnNow, schedRow{Time: "until " + en.In(zone).Format("15:04"), Kind: k, Name: n})
		}
	}
	for _, d := range dated {
		if !d.en.IsZero() && !d.st.After(now) && d.en.After(now) {
			w.OnNow = append(w.OnNow, schedRow{Time: "until " + d.en.In(zone).Format("15:04"), Kind: kindOf(d), Name: d.name})
		}
	}
	w.OnNow = append(w.OnNow, extra...)
	for d := 0; d < 7; d++ {
		day := time.Date(now.Year(), now.Month(), now.Day()+d, 0, 0, 0, 0, zone)
		var rows []schedRow
		for _, it := range items {
			k, n := itemKind(it.name)
			for _, bl := range it.hours {
				if bl.Days&(1<<weekday(day)) != 0 {
					rows = append(rows, schedRow{bl.From, hm(bl.From) + "-" + hm(bl.To), k, n})
					if bl.To < bl.From {
						w.Night = true
					}
				}
			}
		}
		for _, x := range dated {
			st := x.st.In(zone)
			if !sameDay(st, day) {
				continue
			}
			t := st.Format("15:04")
			if !x.en.IsZero() {
				en := x.en.In(zone)
				t += "-" + en.Format("15:04")
				if !sameDay(en, day) {
					w.Night = true
				}
			}
			rows = append(rows, schedRow{st.Hour()*60 + st.Minute(), t, kindOf(x), x.name})
		}
		if len(rows) == 0 {
			continue
		}
		sort.SliceStable(rows, func(i, j int) bool { return rows[i].from < rows[j].from })
		label := day.Format("Monday 2 Jan")
		switch d {
		case 0:
			label = "Today, " + label
		case 1:
			label = "Tomorrow, " + label
		}
		w.Days = append(w.Days, schedDay{label, rows})
	}
	return w
}

// doc: the week as the viewer's page: On now and each day a heading, a
// row its time and kind, what under them (bsx_view.go viewMarkRow).
func (w schedWeek) doc() *viewDoc {
	var b strings.Builder
	row := func(r schedRow) { b.WriteString(viewMarkRow + r.Time + "\t" + r.Kind + "\t" + r.Name + "\n") }
	if len(w.OnNow) > 0 || len(w.Always) > 0 {
		b.WriteString(viewMarkHead + "On now\n")
		for _, r := range w.OnNow {
			row(r)
		}
		for _, r := range w.Always {
			r.Time = "always"
			row(r)
		}
		b.WriteString("\n")
	}
	for _, d := range w.Days {
		b.WriteString(viewMarkHead + d.Label + "\n")
		for _, r := range d.Rows {
			row(r)
		}
		b.WriteString("\n")
	}
	if w.empty() {
		b.WriteString("Nothing is on the schedule this week.")
	} else if w.Night {
		b.WriteString("An end before the start runs past midnight.")
	}
	return &viewDoc{Title: "Schedule", Head: "The town's week from today (" + w.Zone + ")", Body: strings.TrimRight(b.String(), "\n")}
}

// scheduleDoc: the viewer's page of the hours of items and the dated things
// alone (a TV channel's week, tests).
func scheduleDoc(items []schedItem, dated []schedDated, now time.Time) *viewDoc {
	return scheduleWeek(items, dated, nil, now).doc()
}

// scheduleEvents: the boss's comings, a live quiz, the players' challenges
// and the game of the week, in the week from now: as dated things, and what
// of them is on now.
func (c bsxConfig) scheduleEvents(now time.Time) (dated []schedDated, extra []schedRow) {
	zone := broadcastZone()
	end := now.AddDate(0, 0, 7)
	day := func(t time.Time) string { return t.In(zone).Format("Mon 15:04") }
	if b := c.Boss; b != nil {
		b.mu.Lock()
		if e := b.Ev; e != nil {
			kind, name := "Boss", e.Name
			if e.rush() {
				var n []string
				for _, st := range e.Rush {
					n = append(n, st.Name)
				}
				kind, name = "Boss rush", strings.Join(n, ", ")
			}
			rep := map[string]string{"daily": " (every day)", "weekly": " (every week)"}[e.Repeat]
			length := e.End.Sub(e.Start)
			switch b.phase(now) {
			case "coming":
				if e.Start.Before(end) {
					dated = append(dated, schedDated{st: e.Start, name: name + " comes, until " + day(e.End) + rep, kind: kind})
				}
			case "here":
				extra = append(extra, schedRow{Time: "until " + day(e.End), Kind: kind, Name: fmt.Sprintf("%s, %d HP left", name, e.Left)})
			}
			from := now
			if e.Start.After(now) {
				from = e.Start
			}
			for i := 0; i < 8; i++ {
				n := e.next(from)
				if n.IsZero() || !n.Before(end) {
					break
				}
				dated = append(dated, schedDated{st: n, name: name + " comes, until " + day(n.Add(length)) + rep, kind: kind})
				from = n
			}
		}
		b.mu.Unlock()
	}
	if p := c.Polls; p != nil {
		p.mu.Lock()
		if r, e := p.liveQuiz(); r != nil {
			switch st, q, _, _ := r.state(now, len(e.Questions)); st {
			case liveLobby:
				if r.Start.Before(end) {
					dated = append(dated, schedDated{st: r.Start, name: e.Title, kind: "Live quiz"})
				}
			case liveQuestion, liveAnswer:
				extra = append(extra, schedRow{Time: "now", Kind: "Live quiz", Name: fmt.Sprintf("%s, question %d of %d", e.Title, q+1, len(e.Questions))})
			}
		}
		p.mu.Unlock()
	}
	if bd := c.Board; bd != nil {
		bd.mu.Lock()
		for _, ch := range bd.Challenges {
			if ch.At.Before(now.Add(-boardKeep)) || !ch.At.Before(end) {
				continue
			}
			name := ch.Game
			if len(ch.In) > 0 {
				name += " (" + strings.Join(ch.In, ", ") + ")"
			}
			if ch.At.After(now) {
				dated = append(dated, schedDated{st: ch.At, name: name, kind: "Challenge"})
			} else {
				extra = append(extra, schedRow{Time: "since " + ch.At.In(zone).Format("15:04"), Kind: "Challenge", Name: name})
			}
		}
		bd.mu.Unlock()
	}
	if s := c.Scores; s != nil {
		if w := s.board().Week; w != nil {
			switch {
			case now.Before(w.Start):
				if w.Start.Before(end) {
					dated = append(dated, schedDated{st: w.Start, name: w.Game + " begins, until " + day(w.End), kind: "Game of the week"})
				}
			case now.Before(w.End):
				name := w.Game
				if len(w.Top) > 0 {
					name += fmt.Sprintf(", leader %s %d", w.Top[0].Name, w.Top[0].Score)
				}
				extra = append(extra, schedRow{Time: "until " + day(w.End), Kind: "Game of the week", Name: name})
			}
		}
	}
	return dated, extra
}

// scheduleWeek: the town's week at now, all of it.
func (c bsxConfig) scheduleWeek(now time.Time) schedWeek {
	ev, extra := c.scheduleEvents(now)
	return scheduleWeek(c.scheduleItems(), append(c.scheduleDated("", now), ev...), extra, now)
}

// scheduleItems: the programs (not off the list, nor only on channels) and
// the stations.
func (c bsxConfig) scheduleItems() []schedItem {
	var items []schedItem
	if c.Programs != nil {
		for _, p := range c.Programs.list() {
			if !p.Off && !p.Sched {
				items = append(items, schedItem{p.title(), p.Hours})
			}
		}
	}
	if c.Radio != nil {
		c.Radio.mu.Lock()
		for _, s := range c.Radio.Stations {
			items = append(items, schedItem{"Radio: " + s.Name, append([]radioBlock(nil), s.Hours...)})
		}
		c.Radio.mu.Unlock()
	}
	return items
}

// scheduleDated: the channels' slots in the week from now (ch "" all of
// them, each with its channel's name), of programs on the list.
func (c bsxConfig) scheduleDated(ch string, now time.Time) []schedDated {
	if c.Programs == nil || c.Programs.tv == nil {
		return nil
	}
	titles := map[string]string{}
	for _, p := range c.Programs.list() {
		if !p.Off {
			titles[p.Folder] = p.title()
		}
	}
	z := now.In(broadcastZone())
	day := time.Date(z.Year(), z.Month(), z.Day(), 0, 0, 0, 0, z.Location())
	var out []schedDated
	for _, a := range c.Programs.tv.airings(ch, now, day.AddDate(0, 0, 7)) {
		t, ok := titles[a.Slot.Program]
		if !ok {
			continue
		}
		if ch == "" {
			t += " (" + a.ChName + ")"
		}
		out = append(out, schedDated{st: a.St, en: a.En, name: t})
	}
	return out
}

// scheduleEntry: the schedule as a list's line.
func (c bsxConfig) scheduleEntry(now time.Time) listEntry {
	return listEntry{Name: "Schedule", Text: "The town's week: programs, radio, TV, the boss, quizzes, challenges.", View: c.scheduleWeek(now).doc()}
}

// tvList: a channel's building ("tv:<id>"): its week as the first line,
// then its slots (programStore.channelEntries).
func (c bsxConfig) tvList(ch string, now time.Time) []listEntry {
	if c.Programs == nil || c.Programs.tv == nil {
		return nil
	}
	tc, ok := c.Programs.tv.channel(ch)
	if !ok {
		return nil
	}
	d := scheduleDoc(nil, c.scheduleDated(ch, now), now)
	d.Title = clip(tc.Name, 28)
	name := broadcastZoneName()
	if name == "" {
		name = now.In(broadcastZone()).Format("MST")
	}
	d.Head = tc.Name + ": the week from today (" + name + ")"
	if strings.HasPrefix(d.Body, "Nothing is on the schedule") {
		d.Body = "Nothing is planned on " + tc.Name + " this week."
	}
	first := listEntry{Name: "Schedule", Text: tc.Name + "'s programs this week.", View: d}
	return append([]listEntry{first}, c.Programs.channelEntries(ch)...)
}
