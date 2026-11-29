package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// The town's news line (ROADMAP 6G G5): what happened among the players
// lately, newest first: a new high-score record, the game of the week won, a
// live quiz won, a challenge made. {ticker} in a text: the newest three of
// the last day. Kept in bsx/ticker.json (20 items).
const (
	tickerKept  = 20
	tickerShown = 3
	tickerAge   = 24 * time.Hour
)

type tickerItem struct {
	Text string    `json:"text"`
	When time.Time `json:"when"`
}

type ticker struct {
	dir   string
	mu    sync.Mutex
	Items []tickerItem `json:"items"` // oldest first
	now   func() time.Time
}

func newTicker(dir string) *ticker {
	t := &ticker{dir: dir, now: time.Now}
	readDoc(filepath.Join(dir, "ticker.json"), func(raw []byte) error {
		var n ticker
		if err := json.Unmarshal(raw, &n); err != nil {
			return err
		}
		return json.Unmarshal(raw, t)
	})
	return t
}

// add puts a line on the news line (nil: no news line).
func (t *ticker) add(text string) {
	if t == nil || strings.TrimSpace(text) == "" {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.Items = append(t.Items, tickerItem{text, t.now()})
	if len(t.Items) > tickerKept {
		t.Items = t.Items[len(t.Items)-tickerKept:]
	}
	t.save()
}

func (t *ticker) save() {
	raw, _ := json.MarshalIndent(t, "", "  ")
	writeDoc(filepath.Join(t.dir, "ticker.json"), append(raw, '\n'))
}

// recent: the items of the last day, newest first.
func (t *ticker) recent() []tickerItem {
	if t == nil {
		return nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.now()
	var out []tickerItem
	for i := len(t.Items) - 1; i >= 0; i-- {
		if now.Sub(t.Items[i].When) < tickerAge {
			out = append(out, t.Items[i])
		}
	}
	return out
}

func (t *ticker) clear() {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.Items = nil
	t.save()
}

// text: {ticker}.
func (t *ticker) text() string {
	items := t.recent()
	if len(items) == 0 {
		return "Nothing new in town today."
	}
	if len(items) > tickerShown {
		items = items[:tickerShown]
	}
	var parts []string
	for _, it := range items {
		parts = append(parts, it.Text)
	}
	return strings.Join(parts, " ")
}
