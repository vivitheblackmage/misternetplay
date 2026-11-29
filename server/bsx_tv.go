package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// The TV schedule (ROADMAP 5d P7, SPEC.md 16.8): channels, each a building's
// own plan of programs day by day, as many days ahead as the owner likes
// ("this day it sends these five games"). A building whose list is
// "tv:<channel>" shows what is on the channel now (to download), what comes
// later today (to book; also in the BIOS's Home) and the channel's week as
// its first line. A program is on the air while its own hours say so or a
// channel has it (bsx_programs.go onAir); one set to "only on a channel" is
// on only then. Dates and hours are the broadcast's clock (bsx_clock.go).
// Kept in bsx/tv.json; a slot over for a day goes by itself.

const (
	tvChannelsMax = 12
	tvNameMax     = 24
	tvSlotsMax    = 1000 // a channel's at most
	tvRepeatDays  = 92   // a repeat reaches at most this far
	tvKeep        = 24 * time.Hour
)

type tvSlot struct {
	ID      string `json:"id"`
	Date    string `json:"date"`    // 2006-01-02, the broadcast's zone
	From    int    `json:"from"`    // minutes into the day
	To      int    `json:"to"`      // at or before From: past midnight
	Program string `json:"program"` // its folder (bsx/programs)
}

type tvChannel struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Slots []tvSlot `json:"slots"` // in time order
}

type tvStore struct {
	path     string
	now      func() time.Time
	titleOf  func(folder string) string // a program's title (messages); nil: the folder
	mu       sync.Mutex
	Channels []*tvChannel `json:"channels"`
}

func newTV(bsxDir string) *tvStore {
	t := &tvStore{path: filepath.Join(bsxDir, "tv.json"), now: time.Now}
	if err := readDoc(t.path, func(b []byte) error { return json.Unmarshal(b, t) }); err != nil && !errors.Is(err, errNoDoc) {
		log.Printf("tv: %s: %v", t.path, err)
	}
	return t
}

func tvID(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// tvTimes: a slot's start and end (the broadcast's clock).
func tvTimes(sl tvSlot) (time.Time, time.Time) {
	d, err := time.ParseInLocation("2006-01-02", sl.Date, broadcastZone())
	if err != nil {
		return time.Time{}, time.Time{}
	}
	st := dayAt(d, sl.From)
	if sl.To > sl.From {
		return st, dayAt(d, sl.To)
	}
	return st, dayAt(d.AddDate(0, 0, 1), sl.To)
}

func (t *tvStore) title(folder string) string {
	if t.titleOf != nil {
		if s := t.titleOf(folder); s != "" {
			return s
		}
	}
	return folder
}

// save: with the slots over for a day gone (mu held).
func (t *tvStore) save() error {
	cut := t.now().Add(-tvKeep)
	for _, c := range t.Channels {
		keep := c.Slots[:0]
		for _, sl := range c.Slots {
			if _, en := tvTimes(sl); en.After(cut) {
				keep = append(keep, sl)
			}
		}
		c.Slots = keep
	}
	b, _ := json.MarshalIndent(t, "", "  ")
	return writeDoc(t.path, b)
}

func (t *tvStore) find(id string) *tvChannel {
	for _, c := range t.Channels {
		if c.ID == id {
			return c
		}
	}
	return nil
}

func tvName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > tvNameMax || strings.ContainsAny(name, "{}:\r\n\t") {
		return "", fmt.Errorf("A channel needs a name: at most %d characters, no { } or :.", tvNameMax)
	}
	return name, nil
}

func (t *tvStore) newChannel(name string) (tvChannel, error) {
	name, err := tvName(name)
	if err != nil {
		return tvChannel{}, err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.Channels) >= tvChannelsMax {
		return tvChannel{}, fmt.Errorf("At most %d channels.", tvChannelsMax)
	}
	for _, c := range t.Channels {
		if strings.EqualFold(c.Name, name) {
			return tvChannel{}, errors.New("There is a channel with that name.")
		}
	}
	c := &tvChannel{ID: tvID(6), Name: name}
	t.Channels = append(t.Channels, c)
	return *c, t.save()
}

func (t *tvStore) rename(id, name string) error {
	name, err := tvName(name)
	if err != nil {
		return err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	c := t.find(id)
	if c == nil {
		return errors.New("No such channel.")
	}
	c.Name = name
	return t.save()
}

func (t *tvStore) removeChannel(id string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	for i, c := range t.Channels {
		if c.ID == id {
			t.Channels = append(t.Channels[:i], t.Channels[i+1:]...)
			return t.save()
		}
	}
	return errors.New("No such channel.")
}

// channels: copies, in the order they were made.
func (t *tvStore) channels() []tvChannel {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := make([]tvChannel, len(t.Channels))
	for i, c := range t.Channels {
		out[i] = *c
		out[i].Slots = append([]tvSlot(nil), c.Slots...)
	}
	return out
}

func (t *tvStore) channel(id string) (tvChannel, bool) {
	for _, c := range t.channels() {
		if c.ID == id {
			return c, true
		}
	}
	return tvChannel{}, false
}

// tvAdd: a program on a channel: a day and its hours, once or again every
// day, every weekday (Monday to Friday) or every week until a day.
type tvAdd struct {
	Date     string
	From, To int
	Program  string
	Repeat   string // "", "daily", "weekdays", "weekly"
	Until    string
}

// clash: the slot of c (or of more) that st-en overlaps ("" none).
func (t *tvStore) clash(c *tvChannel, more []tvSlot, st, en time.Time) string {
	for _, o := range append(append([]tvSlot(nil), c.Slots...), more...) {
		ost, oen := tvTimes(o)
		if st.Before(oen) && ost.Before(en) {
			return fmt.Sprintf("%s %s-%s on %s", t.title(o.Program), hm(o.From), hm(o.To), ost.Format("Mon 2 Jan"))
		}
	}
	return ""
}

func sortSlots(s []tvSlot) {
	sort.SliceStable(s, func(i, j int) bool {
		a, _ := tvTimes(s[i])
		b, _ := tvTimes(s[j])
		return a.Before(b)
	})
}

// add: the program on the channel; how many slots that made. Nothing is
// added when one of them overlaps what the channel has.
func (t *tvStore) add(chID string, a tvAdd) (int, error) {
	zone := broadcastZone()
	d, err := time.ParseInLocation("2006-01-02", a.Date, zone)
	if err != nil {
		return 0, errors.New("Pick the day it is on.")
	}
	if a.From < 0 || a.From >= 24*60 || a.To < 0 || a.To >= 24*60 {
		return 0, errors.New("Give it a start and an end.")
	}
	if a.Program == "" {
		return 0, errors.New("Pick a program.")
	}
	days := []time.Time{d}
	if a.Repeat != "" {
		u, err := time.ParseInLocation("2006-01-02", a.Until, zone)
		if err != nil || !u.After(d) || u.After(d.AddDate(0, 0, tvRepeatDays)) {
			return 0, errors.New("Repeat it until a later day, at most three months on.")
		}
		days = nil
		for x := d; !x.After(u); x = x.AddDate(0, 0, 1) {
			switch a.Repeat {
			case "daily":
			case "weekdays":
				if x.Weekday() == time.Saturday || x.Weekday() == time.Sunday {
					continue
				}
			case "weekly":
				if x.Weekday() != d.Weekday() {
					continue
				}
			default:
				return 0, errors.New("No such repeat.")
			}
			days = append(days, x)
		}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	c := t.find(chID)
	if c == nil {
		return 0, errors.New("No such channel.")
	}
	now := t.now()
	var news []tvSlot
	for _, x := range days {
		sl := tvSlot{ID: tvID(5), Date: x.Format("2006-01-02"), From: a.From, To: a.To, Program: a.Program}
		st, en := tvTimes(sl)
		if !en.After(now) {
			if len(days) == 1 {
				return 0, errors.New("That time is over: pick a later one.")
			}
			continue // (a repeat from a day gone by)
		}
		if w := t.clash(c, news, st, en); w != "" {
			return 0, fmt.Errorf("%s at %s-%s on %s overlaps %s: nothing was added.", t.title(a.Program), hm(a.From), hm(a.To), st.Format("Mon 2 Jan"), w)
		}
		news = append(news, sl)
	}
	if len(news) == 0 {
		return 0, errors.New("Those days are over.")
	}
	if len(c.Slots)+len(news) > tvSlotsMax {
		return 0, fmt.Errorf("A channel holds at most %d programs ahead.", tvSlotsMax)
	}
	c.Slots = append(c.Slots, news...)
	sortSlots(c.Slots)
	return len(news), t.save()
}

func (t *tvStore) remove(chID, slotID string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	c := t.find(chID)
	if c == nil {
		return errors.New("No such channel.")
	}
	for i, sl := range c.Slots {
		if sl.ID == slotID {
			c.Slots = append(c.Slots[:i], c.Slots[i+1:]...)
			return t.save()
		}
	}
	return errors.New("That one is gone already.")
}

// copyWeek: the channel's week from monday (2006-01-02) again in each of the
// next weeks; the ones that would overlap something are left out.
func (t *tvStore) copyWeek(chID, monday string, weeks int) (added, skipped int, err error) {
	m, e := time.ParseInLocation("2006-01-02", monday, broadcastZone())
	if e != nil || weeks < 1 || weeks > 12 {
		return 0, 0, errors.New("Copy a week to 1 to 12 weeks after it.")
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	c := t.find(chID)
	if c == nil {
		return 0, 0, errors.New("No such channel.")
	}
	end := m.AddDate(0, 0, 7)
	var week []tvSlot
	for _, sl := range c.Slots {
		if d, e := time.ParseInLocation("2006-01-02", sl.Date, m.Location()); e == nil && !d.Before(m) && d.Before(end) {
			week = append(week, sl)
		}
	}
	if len(week) == 0 {
		return 0, 0, errors.New("That week has nothing to copy.")
	}
	now := t.now()
	var news []tvSlot
	for w := 1; w <= weeks; w++ {
		for _, sl := range week {
			d, _ := time.ParseInLocation("2006-01-02", sl.Date, m.Location())
			n := tvSlot{ID: tvID(5), Date: d.AddDate(0, 0, 7*w).Format("2006-01-02"), From: sl.From, To: sl.To, Program: sl.Program}
			st, en := tvTimes(n)
			if !en.After(now) || t.clash(c, news, st, en) != "" {
				skipped++
				continue
			}
			news = append(news, n)
		}
	}
	if len(c.Slots)+len(news) > tvSlotsMax {
		return 0, 0, fmt.Errorf("A channel holds at most %d programs ahead.", tvSlotsMax)
	}
	c.Slots = append(c.Slots, news...)
	sortSlots(c.Slots)
	return len(news), skipped, t.save()
}

// dropProgram: a removed program's slots gone.
func (t *tvStore) dropProgram(folder string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, c := range t.Channels {
		keep := c.Slots[:0]
		for _, sl := range c.Slots {
			if sl.Program != folder {
				keep = append(keep, sl)
			}
		}
		c.Slots = keep
	}
	t.save()
}

// tvAiring: a slot with its channel and times.
type tvAiring struct {
	Ch, ChName string
	Slot       tvSlot
	St, En     time.Time
}

// airings: the slots between from and to (overlapping it), of one channel
// ("" all), in time order.
func (t *tvStore) airings(ch string, from, to time.Time) []tvAiring {
	var out []tvAiring
	for _, c := range t.channels() {
		if ch != "" && c.ID != ch {
			continue
		}
		for _, sl := range c.Slots {
			st, en := tvTimes(sl)
			if st.Before(to) && en.After(from) {
				out = append(out, tvAiring{c.ID, c.Name, sl, st, en})
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].St.Before(out[j].St) })
	return out
}

// onAir: a channel has the program at t: the slot's start and end.
func (t *tvStore) onAir(folder string, at time.Time) (time.Time, time.Time, bool) {
	for _, a := range t.airings("", at, at.Add(time.Nanosecond)) {
		if a.Slot.Program == folder {
			return a.St, a.En, true
		}
	}
	return time.Time{}, time.Time{}, false
}

// next: the program's next slot after at on any channel (zero: none).
func (t *tvStore) next(folder string, at time.Time) (time.Time, time.Time) {
	var st, en time.Time
	for _, c := range t.channels() {
		for _, sl := range c.Slots {
			if sl.Program != folder {
				continue
			}
			s, e := tvTimes(sl)
			if s.After(at) && (st.IsZero() || s.Before(st)) {
				st, en = s, e
			}
		}
	}
	return st, en
}
