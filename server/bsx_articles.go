package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// Articles (ROADMAP 6K I1-I3): written on the admin page, each a title, a
// text, a category and pictures with captions; shown as an article (the first
// picture above the text, Y for all of them full screen) or as a slideshow
// (the pictures first, moving on by themselves). A building's list "articles"
// (or "articles:Category") shows them, newest first, and picking one
// downloads the viewer (bsx_view.go). Kept in bsx/articles/articles.json and
// per picture <id>.a.bin (above the text) and <id>.s.bin (full screen), the
// converted blocks only (bsx_pic.go).
const (
	articlesMax     = 200
	articleTitleMax = 80
	articleTextMax  = 6000
	articleCatMax   = 30
	articleCapMax   = 56
	articlePicsMax  = 30
	articleImageMax = 8 << 20 // an uploaded file
)

type articlePic struct {
	ID      string `json:"id"`
	Caption string `json:"caption,omitempty"`
}

type article struct {
	ID         string          `json:"id"`
	Title      string          `json:"title"`
	Text       string          `json:"text"`
	Category   string          `json:"category,omitempty"`
	When       time.Time       `json:"when"`
	Picture    bool            `json:"picture,omitempty"` // older: one picture in <id>.bin (made into Pictures on loading)
	Pictures   []articlePic    `json:"pictures,omitempty"`
	Show       string          `json:"show,omitempty"` // "": an article, "slides": a slideshow
	Seconds    int             `json:"seconds,omitempty"`
	Transition int             `json:"transition,omitempty"` // transFade, transMosaic, transCut
	Rev        int             `json:"rev,omitempty"`        // counts the changes (the pictures' name in the fast store)
	Draft      bool            `json:"draft,omitempty"`      // kept, not in the town
	Colours    *articleColours `json:"colours,omitempty"`    // its own (bsx_colours.go), nil: the viewer's
}

// articleInput: a form from the admin page.
type articleInput struct {
	ID, Title, Text, Category, Show string
	Seconds, Transition             int
	New                             [][]byte          // uploaded images, added at the end
	NewCaptions                     []string          // their captions
	Captions                        map[string]string // a picture's new caption
	Drop                            map[string]bool   // pictures to remove
	Order                           map[string]int    // a picture's new place (1..)
	Draft                           bool              // a new one: kept, not in the town yet
	Colours                         *articleColours   // its own colours (nil: the viewer's)
}

type articles struct {
	dir   string
	mu    sync.Mutex
	list  []*article
	now   func() time.Time
	cache map[string][]byte // picture files read
}

var reArticleID = regexp.MustCompile(`^[0-9a-f]{16}$`)

func newArticles(dir string) *articles {
	a := &articles{dir: filepath.Join(dir, "articles"), now: time.Now, cache: map[string][]byte{}}
	readDoc(filepath.Join(a.dir, "articles.json"), func(b []byte) error {
		var l []*article
		if err := json.Unmarshal(b, &l); err != nil {
			return err
		}
		a.list = l
		return nil
	})
	changed := false
	for _, x := range a.list {
		if x.Picture && len(x.Pictures) == 0 && reArticleID.MatchString(x.ID) {
			// the older single picture: the same block both sizes
			if old, err := os.ReadFile(filepath.Join(a.dir, x.ID+".bin")); err == nil {
				if b := picFromNPIM(old); b != nil {
					writeAtomic(a.picPath(x.ID, "a"), b, 0o644)
					writeAtomic(a.picPath(x.ID, "s"), b, 0o644)
					x.Pictures = []articlePic{{ID: x.ID}}
				}
				os.Remove(filepath.Join(a.dir, x.ID+".bin"))
			}
		}
		if x.Picture {
			x.Picture, changed = false, true
		}
	}
	if changed {
		a.save()
	}
	return a
}

func (a *articles) save() error {
	b, _ := json.MarshalIndent(a.list, "", "  ")
	return writeDoc(filepath.Join(a.dir, "articles.json"), append(b, '\n'))
}

// picPath: a picture's file, size "a" (above the text) or "s" (full screen).
func (a *articles) picPath(id, size string) string {
	return filepath.Join(a.dir, id+"."+size+".bin")
}

func (a *articles) removePic(id string) {
	for _, sz := range []string{"a", "s"} {
		os.Remove(a.picPath(id, sz))
		delete(a.cache, id+sz)
	}
}

// put adds an article (ID "") or changes one.
func (a *articles) put(in articleInput) (*article, error) {
	title := strings.Join(strings.Fields(in.Title), " ")
	category := strings.Join(strings.Fields(in.Category), " ")
	text := strings.TrimSpace(strings.ReplaceAll(in.Text, "\r\n", "\n"))
	switch {
	case title == "" || len([]rune(title)) > articleTitleMax:
		return nil, errors.New("Give the article a title (at most 80 characters).")
	case len([]rune(text)) > articleTextMax:
		return nil, errors.New("The text is too long (at most 6000 characters).")
	case len([]rune(category)) > articleCatMax || strings.ContainsAny(category, "{}:"):
		return nil, errors.New("The category: at most 30 characters, no { } or :.")
	case in.Show != "" && in.Show != "slides":
		return nil, errors.New("Show it as an article or a slideshow.")
	case in.Seconds < 0 || in.Seconds > 60:
		return nil, errors.New("Seconds a picture: 0 (by hand) to 60.")
	case in.Transition < transFade || in.Transition > transCut:
		return nil, errors.New("No such transition.")
	}
	var cols *articleColours
	if in.Colours != nil {
		c := *in.Colours
		for _, p := range []*string{&c.BG, &c.Text, &c.Head, &c.Foot} {
			v, ok := snesColour(strings.ToLower(strings.TrimSpace(*p)))
			if !ok {
				return nil, errors.New("A colour is #rrggbb (the background, the text, the header and the footer).")
			}
			*p = snesHex(v) // (as the SNES shows it)
		}
		cols = &c
	}
	// the new pictures, converted before anything changes
	type conv struct{ a, s []byte }
	var news []conv
	for i, img := range in.New {
		if len(img) > articleImageMax {
			return nil, fmt.Errorf("Picture %d is too large (at most 8 MB).", i+1)
		}
		pa, err := snesPicture(img, picArticleW, picArticleH)
		if err != nil {
			return nil, fmt.Errorf("Picture %d is not a JPEG or PNG the server can read.", i+1)
		}
		ps, _ := snesPicture(img, picSlideW, picSlideH)
		news = append(news, conv{pa, ps})
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	var it *article
	if in.ID != "" {
		for _, x := range a.list {
			if x.ID == in.ID {
				it = x
			}
		}
		if it == nil {
			return nil, errors.New("That article is gone.")
		}
	} else {
		if len(a.list) >= articlesMax {
			return nil, errors.New("At most 200 articles.")
		}
		it = &article{ID: randomHex(8), When: a.now(), Draft: in.Draft}
	}
	// the pictures it keeps, in their new order, then the new ones
	type placed struct {
		p   articlePic
		ord int
	}
	var keep []placed
	for i, p := range it.Pictures {
		if in.Drop[p.ID] {
			continue
		}
		if c, ok := in.Captions[p.ID]; ok {
			p.Caption = cleanCaption(c)
		}
		ord := (i + 1) * 2
		if o, ok := in.Order[p.ID]; ok && o > 0 {
			ord = o*2 - 1
		}
		keep = append(keep, placed{p, ord})
	}
	sort.SliceStable(keep, func(i, j int) bool { return keep[i].ord < keep[j].ord })
	if len(keep)+len(news) > articlePicsMax {
		return nil, fmt.Errorf("At most %d pictures in an article.", articlePicsMax)
	}
	os.MkdirAll(a.dir, dirPerm)
	pics := make([]articlePic, 0, len(keep)+len(news))
	for _, k := range keep {
		pics = append(pics, k.p)
	}
	for i, n := range news {
		id := randomHex(8)
		if err := writeAtomic(a.picPath(id, "a"), n.a, 0o644); err != nil {
			return nil, err
		}
		if err := writeAtomic(a.picPath(id, "s"), n.s, 0o644); err != nil {
			return nil, err
		}
		c := ""
		if i < len(in.NewCaptions) {
			c = cleanCaption(in.NewCaptions[i])
		}
		pics = append(pics, articlePic{ID: id, Caption: c})
	}
	for _, p := range it.Pictures {
		if in.Drop[p.ID] {
			a.removePic(p.ID)
		}
	}
	if in.ID == "" {
		a.list = append(a.list, it)
	}
	it.Title, it.Text, it.Category, it.Pictures = title, text, category, pics
	it.Show, it.Seconds, it.Transition = in.Show, in.Seconds, in.Transition
	it.Colours = cols
	it.Rev++
	return it, a.save()
}

func cleanCaption(c string) string {
	c = strings.Join(strings.Fields(c), " ")
	if r := []rune(c); len(r) > articleCapMax {
		c = string(r[:articleCapMax])
	}
	return c
}

// setDraft takes an article out of the town (kept) or puts it back.
func (a *articles) setDraft(id string, draft bool) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, x := range a.list {
		if x.ID == id {
			x.Draft = draft
			if !draft {
				x.When = a.now() // published now: the newest
			}
			a.save()
			return true
		}
	}
	return false
}

func (a *articles) remove(id string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	for i, x := range a.list {
		if x.ID == id {
			a.list = append(a.list[:i], a.list[i+1:]...)
			for _, p := range x.Pictures {
				a.removePic(p.ID)
			}
			a.save()
			return true
		}
	}
	return false
}

// all: the articles, newest first (copies).
func (a *articles) all() []article {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]article, 0, len(a.list))
	for _, x := range a.list {
		c := *x
		c.Pictures = append([]articlePic(nil), x.Pictures...)
		out = append(out, c)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].When.After(out[j].When) })
	return out
}

func (a *articles) categories() []string {
	seen := map[string]bool{}
	var out []string
	for _, x := range a.all() {
		if x.Category != "" && !seen[x.Category] {
			seen[x.Category] = true
			out = append(out, x.Category)
		}
	}
	sort.Strings(out)
	return out
}

// picture: a picture's block, size "a" or "s"; nil if none.
func (a *articles) picture(id, size string) []byte {
	if !reArticleID.MatchString(id) || (size != "a" && size != "s") {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if b, ok := a.cache[id+size]; ok {
		return b
	}
	b, err := os.ReadFile(a.picPath(id, size))
	if err != nil || !picValid(b) {
		return nil
	}
	a.cache[id+size] = b
	return b
}

// view: what the viewer shows for an article.
func (a *articles) view(x article) *viewDoc {
	head := x.When.Format("2006-01-02")
	if x.Category != "" {
		head = x.Category + " " + head
	}
	v := &viewDoc{Title: x.Title, Head: head, Body: x.Text, Slideshow: x.Show == "slides",
		Seconds: x.Seconds, Transition: x.Transition, Key: fmt.Sprintf("article:%s:%d", x.ID, x.Rev)}
	if c := x.Colours; c != nil {
		for i, s := range []string{c.BG, c.Text, c.Head, c.Foot} {
			v.Colours[i], _ = snesColour(s)
		}
	}
	if len(x.Pictures) > 0 && !v.Slideshow {
		v.Lead = a.picture(x.Pictures[0].ID, "a")
	}
	for i, p := range x.Pictures {
		if b := a.picture(p.ID, "s"); b != nil {
			v.Slides = append(v.Slides, picWithCaption(b, i, len(x.Pictures), p.Caption))
		}
	}
	return v
}

// listing: a building's list of articles (category "" for all): the title in
// the list, the start of the text when picked, the viewer when downloaded.
func (a *articles) listing(category string) []listEntry {
	var out []listEntry
	for _, x := range a.all() {
		if x.Draft || (category != "" && !strings.EqualFold(x.Category, category)) {
			continue
		}
		if len(out) == listMax {
			break
		}
		desc := strings.Join(strings.Fields(x.Text), " ")
		if r := []rune(desc); len(r) > 200 {
			desc = strings.TrimSpace(string(r[:197])) + "..."
		}
		if desc == "" {
			desc = x.Title
			if n := len(x.Pictures); n > 0 {
				desc = fmt.Sprintf("%s (%d pictures)", x.Title, n)
			}
		}
		out = append(out, listEntry{Name: x.Title, Text: desc, Room: nil, View: a.view(x)})
	}
	return out
}
