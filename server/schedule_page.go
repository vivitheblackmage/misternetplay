package main

import (
	"errors"
	"fmt"
	"html"
	"net/http"
	"strings"
	"sync"
	"time"
)

// The town's week as a web page (SPEC.md 16.5, the schedule): /schedule, the
// same week as the town's list Schedule (bsx_schedule.go), for anyone with
// the server's address and linked from the status page. bsx_schedule_page=off
// (set on the admin page) keeps it to the admin page's Schedule and the town.

var schedPage struct {
	mu   sync.Mutex
	off  bool
	week func(time.Time) schedWeek // nil: no town (Satellaview off)
}

// setSchedulePage: the page for everyone or not.
func setSchedulePage(on bool) {
	schedPage.mu.Lock()
	schedPage.off = !on
	schedPage.mu.Unlock()
}

// schedulePublic: /schedule answers.
func schedulePublic() bool {
	schedPage.mu.Lock()
	defer schedPage.mu.Unlock()
	return schedPage.week != nil && !schedPage.off
}

// schedHTML: the week as HTML, for the page and the admin page.
func schedHTML(w schedWeek) string {
	e := html.EscapeString
	var b strings.Builder
	b.WriteString(`<div class="schedwk">`)
	table := func(title string, now bool, rows []schedRow) {
		cls := "sday"
		if now {
			cls += " now"
		}
		fmt.Fprintf(&b, `<section class="%s"><h3>%s</h3><table class="sched">`, cls, e(title))
		for _, r := range rows {
			fmt.Fprintf(&b, `<tr><td class="t">%s</td><td class="k">%s</td><td class="w">%s</td></tr>`, e(r.Time), e(r.Kind), e(r.Name))
		}
		b.WriteString(`</table></section>`)
	}
	if len(w.OnNow) > 0 || len(w.Always) > 0 {
		rows := append([]schedRow(nil), w.OnNow...)
		for _, r := range w.Always {
			r.Time = "always"
			rows = append(rows, r)
		}
		table("On now", true, rows)
	}
	for _, d := range w.Days {
		table(d.Label, false, d.Rows)
	}
	if w.empty() {
		b.WriteString(`<p class="empty">Nothing is on the schedule this week.</p>`)
	} else if w.Night {
		b.WriteString(`<p class="hint">An end before the start runs past midnight.</p>`)
	}
	b.WriteString(`</div>`)
	return b.String()
}

// schedCSS: the week's look (the page and the admin page).
const schedCSS = `
.schedwk .sday+.sday{margin-top:28px}
.schedwk h3{margin:0 0 8px;font-size:17px;font-weight:600;color:var(--ink)}
.schedwk .now h3{color:var(--redtext)}
.schedwk table.sched{table-layout:fixed;background:var(--panel);border:1px solid var(--line);border-collapse:separate;border-spacing:0;border-radius:var(--r)}
.schedwk .sched td{padding:9px 14px;vertical-align:baseline}
.schedwk .sched tr:last-child td{border-bottom:0}
.schedwk .sched td.t{width:10em;white-space:nowrap;font-variant-numeric:tabular-nums;font-weight:600}
.schedwk .sched td.k{width:11.5em;white-space:nowrap;color:var(--mute)}
.schedwk>.hint,.schedwk>.empty{margin-top:20px}
@media (max-width:560px){
.schedwk .sched,.schedwk .sched tbody,.schedwk .sched tr{display:block}
.schedwk .sched tr{padding:9px 12px;border-bottom:1px solid var(--line)}
.schedwk .sched tr:last-child{border-bottom:0}
.schedwk .sched td{display:inline;padding:0;border:0;width:auto}
.schedwk .sched td.k::before{content:" \00b7  "}
.schedwk .sched td.w{display:block;margin-top:2px}}
.schedpage{max-width:860px;margin:0 auto;padding:28px 24px 56px}
.schedpage h1{margin:0 0 8px;font-size:44px;color:var(--redhead)}
.schedpage .lead{margin:0 0 28px;color:var(--mute)}
@media (max-width:560px){.schedpage{padding:20px 16px 40px}.schedpage h1{font-size:34px}}
`

// writeSchedulePage: /schedule.
func writeSchedulePage(w http.ResponseWriter, wk schedWeek) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	lk := siteLook.state()
	logo, icon := misterMark, uiFavicon
	if lk.Logo != "" {
		logo, icon = `<img src="`+lk.Logo+`" alt="">`, lk.Logo
	}
	fmt.Fprintf(w, `<!doctype html><html lang="en"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1"><meta name="referrer" content="no-referrer"><meta name="color-scheme" content="dark light"><link rel="icon" href="%s"><script>try{if(localStorage.getItem("np-theme")==="light")document.documentElement.setAttribute("data-theme","light")}catch(e){}</script>
<meta http-equiv="refresh" content="300"><title>Netplay schedule</title><style>%s%s%s</style></head><body>
<header class="top"><div class="stripe" aria-hidden="true"><i></i><i></i><i></i><i></i></div><div class="bar">
<a class="brand" href="/">%s<span class="name disp">Netplay</span></a><p class="tagline">The Satellaview town's week</p>
<p class="status">Times in <b>%s</b> &middot; now %s</p><button type="button" class="plain small themebtn" hidden>Light mode</button></div></header>
<main class="schedpage"><h1 class="disp">Schedule</h1>
<p class="lead">The programs, the radio, the TV channels, the boss, live quizzes, the players' challenges and the game of the week, as the town's Schedule shows them. <a href="/">The lobby</a></p>
%s</main><script>%s</script></body></html>`,
		icon, lookFace(lk), uiCSS, schedCSS, logo, html.EscapeString(wk.Zone), html.EscapeString(wk.Now), schedHTML(wk), uiThemeJS)
}

// postSchedulePage: the admin page's switch: /schedule for everyone or not,
// at once and in the settings file.
func (a *admin) postSchedulePage(q *http.Request) (string, error) {
	on := q.FormValue("public") == "on"
	setSchedulePage(on)
	v := map[bool]string{true: "on", false: "off"}[on]
	if a.ini != "" {
		if err := writeIniValue(a.ini, "bsx_schedule_page", v); err != nil {
			return "", errors.New("Set, but the settings file could not be written: " + err.Error())
		}
	}
	a.audit(q, "set the schedule's own page "+v)
	if on {
		return "The schedule is a page for everyone at /schedule.", nil
	}
	return "The schedule shows only here and in the town.", nil
}

// scheduleHandler: /schedule, while it is for everyone.
func scheduleHandler(w http.ResponseWriter, q *http.Request) {
	schedPage.mu.Lock()
	week, off := schedPage.week, schedPage.off
	schedPage.mu.Unlock()
	if week == nil || off {
		http.NotFound(w, q)
		return
	}
	writeSchedulePage(w, week(time.Now()))
}
