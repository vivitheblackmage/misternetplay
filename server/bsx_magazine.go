package main

import (
	"fmt"
	"strings"
	"time"
)

// Magazines (ROADMAP 6K I4): one line in a building's list whose download is
// the viewer with several documents as pages and a contents to pick them from
// (bsx_view.go, viewer.s). "magazine:Category": the category's articles;
// "daily": today's paper, made anew each day from the server's rooms, records
// and high scores, the articles of the last week and the news of the last day.
const (
	dailyArticleDays = 7
	dailyArticles    = 10
	dailyNews        = 20
)

// magazineEntry: the list line for pages under a title (nil: no pages).
func magazineEntry(title, head string, pages []viewDoc) *listEntry {
	if len(pages) == 0 {
		return nil
	}
	var names []string
	key := "magazine"
	for _, p := range pages {
		names = append(names, p.Title)
		if p.Lead != nil || len(p.Slides) > 0 {
			if p.Key == "" || key == "" {
				key = "" // a page named by its pictures' contents: the whole by its contents
			} else {
				key += "|" + p.Key
			}
		}
	}
	desc := fmt.Sprintf("%d pages: %s", len(pages), strings.Join(names, ", "))
	if r := []rune(desc); len(r) > 200 {
		desc = string(r[:197]) + "..."
	}
	if len(pages) == 1 {
		// one page: the document itself (a magazine needs two)
		p := pages[0]
		return &listEntry{Name: title, Text: desc, Room: nil, View: &p}
	}
	return &listEntry{Name: title, Text: desc, Room: nil, View: &viewDoc{Title: title, Head: head, Pages: pages, Key: key}}
}

// articleMagazine: a category's articles as a magazine.
func (a *articles) magazine(category string, now time.Time) []listEntry {
	var pages []viewDoc
	for _, e := range a.listing(category) {
		if e.View != nil {
			v := *e.View
			v.Slideshow = false // a page is read as an article
			pages = append(pages, v)
		}
	}
	name := category
	for _, c := range a.categories() {
		if strings.EqualFold(c, category) {
			name = c
		}
	}
	if e := magazineEntry(name, now.Format("2006-01-02"), pages); e != nil {
		return []listEntry{*e}
	}
	return nil
}

// dailyPaper: today's paper.
func (c bsxConfig) dailyPaper(f townFill, now time.Time) []listEntry {
	var pages []viewDoc
	var b strings.Builder
	fmt.Fprintf(&b, "Rooms now: %s\n\n", roomsText(f.Rooms, f.Public))
	if f.Record != "" {
		fmt.Fprintf(&b, "%s\n\n", f.Record)
	}
	if f.Scores != "" {
		fmt.Fprintf(&b, "High scores:\n%s\n", f.Scores)
	}
	pages = append(pages, viewDoc{Title: "On the server today", Head: now.Format("Monday 2 January 2006"), Body: strings.TrimSpace(b.String())})
	if c.Articles != nil {
		n := 0
		for _, x := range c.Articles.all() {
			if n == dailyArticles || now.Sub(x.When) > dailyArticleDays*24*time.Hour {
				break
			}
			if x.Draft {
				continue
			}
			v := *c.Articles.view(x)
			v.Slideshow = false
			pages = append(pages, v)
			n++
		}
	}
	if c.Feeds != nil {
		for _, l := range c.Feeds.headlines("", dailyNews) {
			if !l.When.IsZero() && now.Sub(l.When) > 24*time.Hour {
				continue
			}
			body := l.Text
			if body == "" {
				body = l.Summary
			}
			head := l.Source
			if !l.When.IsZero() {
				head = fmt.Sprintf("%s %s", l.Source, l.When.Format("2006-01-02 15:04"))
			}
			pages = append(pages, viewDoc{Title: l.Title, Head: head, Body: body, Lead: c.Feeds.thumb(l.ID), Key: "feed:" + l.ID})
		}
	}
	if e := magazineEntry("Daily paper "+now.Format("2006-01-02"), now.Format("Monday 2 January 2006"), pages); e != nil {
		return []listEntry{*e}
	}
	return nil
}
