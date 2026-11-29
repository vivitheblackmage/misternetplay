package main

// The status page: rooms, the server's games per core, and the catalog.
// Everything is inline (no fonts, images or scripts from elsewhere): the page's
// address carries the key, and a request to another site could leak it.

import (
	"embed"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
)

// MiSTer-Kun, the MiSTer FPGA cat by HeWhoIsRed (free to use; assets/README.md) as three
// masks the pages colour with their theme (its lines, its fur, its pink:
// ui_style.go .mcat), and the tab's icon (assets/cat_masks.py).
//
//go:embed assets/cat-line.png assets/cat-fill.png assets/cat-acc.png assets/cat-icon.png
var misterArt embed.FS

func serveMisterArt(name string) http.HandlerFunc {
	b, _ := misterArt.ReadFile("assets/" + name)
	return func(w http.ResponseWriter, q *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "max-age=86400")
		w.Write(b)
	}
}

// misterMark: the MiSTer cat in the page's colours (no logo of the owner's)
const misterMark = `<span class="mcat" role="img" aria-label="MiSTer-Kun, the MiSTer FPGA cat"><i class="f"></i><i class="a"></i><i class="l"></i></span>`

const pageCSS = `
.sel,.vsel{position:absolute;opacity:0;pointer-events:none}
body{display:flex;flex-direction:column;min-height:100vh}
.layout{flex:1 0 auto;width:100%}
.top .bar{max-width:1240px}
.layout{display:grid;grid-template-columns:232px minmax(0,1fr);gap:28px;max-width:1240px;margin:0 auto;padding:24px}
aside{position:sticky;top:16px;align-self:start}
.navhead{margin:0 0 8px;font-size:13.5px;font-weight:600;color:var(--ink2)}
#side{background:var(--panel);border:1px solid var(--line);border-radius:var(--r);padding:6px}
.tab{display:grid;grid-template-columns:minmax(0,1fr) auto;align-items:center;gap:0 10px;margin:0;padding:6px 10px;border-radius:3px;font-weight:400;color:var(--ink);cursor:pointer;user-select:none}
.tab:hover{background:var(--panel2)}
.tab b{font-weight:600;font-size:14.5px}
.tab small{grid-column:1;font-size:12.5px;color:var(--mute)}
.tab .cnt{grid-row:1/3;grid-column:2;font-size:13.5px;color:var(--mute);font-variant-numeric:tabular-nums}
#t-NES:checked~.layout .tab.NES,#t-SNES:checked~.layout .tab.SNES,#t-GB2P:checked~.layout .tab.GB2P,#t-ARC:checked~.layout .tab.ARC,#t-GBA:checked~.layout .tab.GBA,#t-NEO:checked~.layout .tab.NEO,#t-PC:checked~.layout .tab.PC,#t-BYO:checked~.layout .tab.BYO{background:var(--red);color:#fff}
#t-NES:checked~.layout .tab.NES *,#t-SNES:checked~.layout .tab.SNES *,#t-GB2P:checked~.layout .tab.GB2P *,#t-ARC:checked~.layout .tab.ARC *,#t-GBA:checked~.layout .tab.GBA *,#t-NEO:checked~.layout .tab.NEO *,#t-PC:checked~.layout .tab.PC *,#t-BYO:checked~.layout .tab.BYO *{color:#fff}
#t-NES:focus-visible~.layout .tab.NES,#t-SNES:focus-visible~.layout .tab.SNES,#t-GB2P:focus-visible~.layout .tab.GB2P,#t-ARC:focus-visible~.layout .tab.ARC,#t-GBA:focus-visible~.layout .tab.GBA,#t-NEO:focus-visible~.layout .tab.NEO,#t-PC:focus-visible~.layout .tab.PC,#t-BYO:focus-visible~.layout .tab.BYO{outline:2px solid var(--focus);outline-offset:2px}
.lib{display:none}
#t-NES:checked~.layout .lib.NES,#t-SNES:checked~.layout .lib.SNES,#t-GB2P:checked~.layout .lib.GB2P,#t-ARC:checked~.layout .lib.ARC,#t-GBA:checked~.layout .lib.GBA,#t-NEO:checked~.layout .lib.NEO,#t-PC:checked~.layout .lib.PC,#t-BYO:checked~.layout .lib.BYO{display:flex}
aside .hint{margin:10px 2px 0}
main{min-width:0}
section+section{margin-top:36px}
h2{margin:0 0 6px;font-size:36px;color:var(--redhead)}
h2 .n{color:var(--mute);margin-left:4px}
main p.hint{margin:0 0 12px;max-width:78ch}
.flush{padding:0;overflow:hidden}
.flush table{font-size:14px}
.flush th:first-child,.flush td:first-child{padding-left:16px}
.flush th:last-child,.flush td:last-child{padding-right:16px}
.flush th{background:var(--panel2)}
td.mono{font:12.5px var(--mono);color:var(--ink2);overflow-wrap:anywhere}
td.num{white-space:nowrap}
td.core{width:1%;white-space:nowrap;font-weight:600}
.ext{color:var(--mute)}
.state{white-space:nowrap}
.state.waiting{color:var(--yeltext);font-weight:600}.state.playing{color:var(--grntext);font-weight:600}
.empty{padding:18px 16px;color:var(--mute)}
.empty b{display:block;color:var(--ink);margin-bottom:2px}
/* the bar at the bottom of the window, always there: the page's line and the list's pages */
.foot{position:sticky;bottom:0;z-index:5;margin-top:20px;background:var(--panel);border-top:1px solid var(--line2)}
.foot .in{display:flex;align-items:center;gap:8px 20px;flex-wrap:wrap;max-width:1240px;margin:0 auto;padding:10px 24px}
.foot .note{flex:1 1 300px;margin:0;color:var(--mute);font-size:13px}
.pager{display:flex;align-items:center;gap:8px;flex-wrap:wrap;margin-left:auto;font-size:13.5px;color:var(--ink2)}
.pager .of{min-width:8.5em;text-align:right;font-variant-numeric:tabular-nums;white-space:nowrap}
.pager .pg{min-width:7.5em;text-align:center;font-variant-numeric:tabular-nums;white-space:nowrap}
.pager label{display:inline-flex;align-items:center;gap:6px;margin:0 0 0 8px;font-weight:400;font-size:13.5px;color:var(--ink2)}
.pager select{width:auto;height:30px;padding:0 4px 0 8px;font-size:13.5px}
/* two views, Rooms and Games, as tabs (radio inputs: no script needed) */
.view{display:none;flex-direction:column;min-height:0}
.view+.view{margin-top:0}
#v-rooms:checked~.layout .view.rooms,#v-games:checked~.layout .view.games{display:flex}
.lib{flex-direction:column;min-height:0}
.vtabs{display:flex;flex-wrap:wrap;gap:2px;padding:4px;margin:0 0 20px;background:var(--panel);border:1px solid var(--line);border-radius:var(--r)}
.vtab{display:inline-flex;align-items:center;gap:8px;height:34px;margin:0;padding:0 14px;border-radius:3px;color:var(--ink2);font-weight:600;cursor:pointer;user-select:none}
.vtab:hover{background:var(--panel2);color:var(--ink)}
.vtab .n{font-size:12.5px;font-weight:400;color:var(--mute);font-variant-numeric:tabular-nums}
#v-rooms:checked~.layout .vtab.rooms,#v-games:checked~.layout .vtab.games{background:var(--red);color:#fff}
#v-rooms:checked~.layout .vtab.rooms .n,#v-games:checked~.layout .vtab.games .n{color:#fff}
#v-rooms:focus-visible~.layout .vtab.rooms,#v-games:focus-visible~.layout .vtab.games{outline:2px solid var(--focus);outline-offset:2px}
.view .pager{margin:12px 0 0;justify-content:flex-end}
.view .pager[hidden]{display:none}
/* wide: the page fits the window; the header, the tabs and the footer stay,
   the table scrolls (its head row stays at its top) */
@media (min-width:861px){
body{height:100vh;min-height:0;overflow:hidden}
.layout{flex:1 1 auto;min-height:0;grid-template-rows:minmax(0,1fr)}
aside{position:static;align-self:stretch;min-height:0;overflow:auto}
main{display:flex;flex-direction:column;min-height:0}
.view{flex:1 1 auto}
#libs{display:flex;flex-direction:column;flex:1 1 auto;min-height:0}
.lib{flex:1 1 auto}
.view .win.flush{flex:0 1 auto;min-height:0;overflow:auto}
.view .win.flush th{position:sticky;top:0;z-index:1}
.foot{position:static;margin-top:0}}
@media (max-width:860px){.layout{grid-template-columns:minmax(0,1fr);padding:16px}aside{position:static}#side{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:2px}aside .hint{display:none}.status{margin-left:0}}
@media (max-width:560px){.top .bar{padding:10px 16px}.brand img{height:32px}.brand .name{font-size:26px}h2{font-size:30px}.hide-sm{display:none}.flush th:first-child,.flush td:first-child{padding-left:12px}.foot .in{padding:8px 16px}.foot .note{font-size:12px}.pager label{margin-left:0}}
`

// Keeps the picked library across updates: only the parts with live data are
// replaced, fetched from the same address (no other site is contacted).
const pageJS = `
(function(){
var ids=["stats","rooms","side","libs","vt-rooms"];
try{var t=localStorage.getItem("np-lib");if(t){var e=document.getElementById("t-"+t);if(e)e.checked=true}}catch(e){}
try{var v=localStorage.getItem("np-view");if(v){var e2=document.getElementById("v-"+v);if(e2)e2.checked=true}}catch(e){}
function view(v){var e=document.getElementById("v-"+v);if(e)e.checked=true;try{localStorage.setItem("np-view",v)}catch(x){}}
document.querySelectorAll(".vsel").forEach(function(r){r.addEventListener("change",function(){view(r.value)})});
document.querySelectorAll(".sel").forEach(function(r){r.addEventListener("change",function(){try{localStorage.setItem("np-lib",r.value)}catch(e){}view("games")})});
// the picked library's list a page at a time (all rows come; the rest hide)
var per=50,pages={},pager=document.getElementById("pager"),of=document.getElementById("pg-of"),pg=document.getElementById("pg-n"),
 prev=document.getElementById("pg-prev"),next=document.getElementById("pg-next"),size=document.getElementById("pg-size");
try{var p=localStorage.getItem("np-per");if(p!==null&&/^(0|25|50|100|200)$/.test(p))per=+p}catch(e){}
if(size)size.value=String(per);
function lib(){var r=document.querySelector(".sel:checked");return r?r.value:"NES"}
function paint(){var l=lib(),t=document.querySelector(".lib."+l+" table.paged");if(!pager)return;
 if(!t){pager.hidden=true;return}
 var rows=t.tBodies[0]?[].slice.call(t.tBodies[0].rows):[],n=rows.length,k=per>0?per:n||1,last=Math.max(1,Math.ceil(n/k)),
  at=Math.min(Math.max(pages[l]||1,1),last),a=(at-1)*k,b=Math.min(n,a+k);pages[l]=at;
 rows.forEach(function(r,i){r.hidden=i<a||i>=b});
 pager.hidden=n<=25;
 of.textContent=n?(last>1?(a+1)+"\u2013"+b+" of "+n:n+(n==1?" game":" games")):"";
 pg.textContent="Page "+at+" of "+last;prev.disabled=at<=1;next.disabled=at>=last;
 [prev,next,pg].forEach(function(e){e.hidden=last<=1})}
function top(){var w=document.querySelector(".lib."+lib()+" .win");if(w)w.scrollTop=0;var s=document.querySelector(".view.games");if(s&&s.getBoundingClientRect().top<0)window.scrollTo(0,window.scrollY+s.getBoundingClientRect().top-16)}
if(pager){prev.addEventListener("click",function(){pages[lib()]--;paint();top()});
 next.addEventListener("click",function(){pages[lib()]++;paint();top()});
 size.addEventListener("change",function(){per=+size.value;pages={};try{localStorage.setItem("np-per",size.value)}catch(e){}paint()});
 document.querySelectorAll(".sel").forEach(function(r){r.addEventListener("change",paint)});paint()}
setInterval(function(){
fetch(location.href,{cache:"no-store",credentials:"same-origin"}).then(function(r){return r.ok?r.text():null}).then(function(h){
if(!h)return;var d=new DOMParser().parseFromString(h,"text/html"),ch=false;
ids.forEach(function(id){var a=document.getElementById(id),b=d.getElementById(id);if(a&&b&&a.innerHTML!==b.innerHTML){a.innerHTML=b.innerHTML;ch=true}});
if(ch)paint();
}).catch(function(){});
},10000);
})();
` + uiThemeJS + `
`

// coreCat: the page's category of a room's core. Arcade rooms carry the core's
// own name (JTBUBL, ...), so anything not known is arcade (SPEC 12.5).
func coreCat(core string) string {
	switch c := strings.ToUpper(core); c {
	case "NES", "SNES", "GB2P", "GBA":
		return c
	case "NEOGEO":
		return "NEO"
	case "AO486":
		return "PC"
	}
	return "ARC"
}

// roomCats: the categories whose games are never sent by the server, shown as
// their open rooms instead of a library
var roomCats = []struct{ id, ico, label, title, hint, none string }{
	{"GBA", "GBA", "GBA wireless", "GBA wireless adapter", "Each player runs their own game (FireRed and LeafGreen talk). OSD Hardware: Link Port &rarr; Wireless Adapter. Host: Netplay &rarr; Host and load a game. Join: Netplay &rarr; Join and load any GBA game.", "No GBA rooms open."},
	{"NEO", "NEO", "Neo Geo", "Neo Geo", "Neo Geo games are not sent: each player uses their own ROM set, and the program must be the same (a Darksoft folder, a MAME zip and a .neo of one game match). Host: OSD Netplay &rarr; Host, load the game. Join: Netplay &rarr; Join, load the same game.", "No Neo Geo rooms open."},
	{"PC", "486", "ao486 (PC)", "ao486 network card", "A LAN of up to eight ao486 MiSTers with the network card, the server as its switch: IPX games such as Doom, Duke Nukem 3D and Warcraft II. OSD Hardware: Network &rarr; On. Host: Netplay &rarr; Host. Join: Netplay &rarr; Join (as many as eight). Then the game's own network setup (Doom: IPXSETUP -nodes 3).", "No ao486 rooms open."},
	{"ARC", "ARC", "Arcade", "Arcade", "Arcade games are not sent: each player uses their own MRA and zip, and the ROM check makes sure both are the same. Host: the netplay MRA, OSD Netplay &rarr; Host. Join: the room in <b>_Arcade/_Netplay</b>, or OSD Netplay &rarr; Join.", "No arcade rooms open."},
}

// gameName shows the name without its extension, the extension dimmed.
func gameName(name string) string {
	ext := filepath.Ext(name)
	if ext == "" || len(ext) > 5 || strings.ContainsAny(ext, " )]") {
		return htmlEscape(name)
	}
	return htmlEscape(strings.TrimSuffix(name, ext)) + `<span class="ext">` + htmlEscape(ext) + `</span>`
}

func writePage(w http.ResponseWriter, l *library, catalog string, r *relay) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")

	rooms := r.list("")
	games := map[string][]romInfo{"NES": l.list("NES"), "SNES": l.list("SNES"), "GB2P": l.list("GB2P")}
	cat := readCatalog(catalog)
	waiting, playing := 0, 0
	roomsBy := map[string]int{}
	byCat := map[string][]roomInfo{}
	for _, ri := range rooms {
		c := coreCat(ri.core)
		byCat[c] = append(byCat[c], ri)
		roomsBy[c]++
		if ri.join != "" {
			playing++
		} else {
			waiting++
		}
	}
	lk := siteLook.state()
	logo := misterMark
	if lk.Logo != "" {
		logo = `<img src="` + lk.Logo + `" alt="">`
	}
	icon := uiFavicon
	if lk.Logo != "" {
		icon = lk.Logo
	}
	plural := func(n int, one, many string) string {
		if n == 1 {
			return "1 " + one
		}
		return fmt.Sprintf("%d %s", n, many)
	}

	schedLink := ""
	if schedulePublic() {
		schedLink = ` &middot; <a href="/schedule">Schedule</a>`
	}

	var b strings.Builder
	fmt.Fprintf(&b, `<!doctype html><html lang="en"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1"><meta name="referrer" content="no-referrer"><meta name="color-scheme" content="dark light"><link rel="icon" href="%s"><script>try{if(localStorage.getItem("np-theme")==="light")document.documentElement.setAttribute("data-theme","light")}catch(e){}</script>
<noscript><meta http-equiv="refresh" content="10"></noscript><title>Netplay lobby</title><style>%s%s%s</style></head><body>
<input class="vsel sel-v" type="radio" name="view" id="v-rooms" value="rooms" checked><input class="vsel sel-v" type="radio" name="view" id="v-games" value="games"><input class="sel" type="radio" name="lib" id="t-NES" value="NES" checked><input class="sel" type="radio" name="lib" id="t-SNES" value="SNES"><input class="sel" type="radio" name="lib" id="t-GB2P" value="GB2P"><input class="sel" type="radio" name="lib" id="t-GBA" value="GBA"><input class="sel" type="radio" name="lib" id="t-NEO" value="NEO"><input class="sel" type="radio" name="lib" id="t-PC" value="PC"><input class="sel" type="radio" name="lib" id="t-ARC" value="ARC"><input class="sel" type="radio" name="lib" id="t-BYO" value="BYO">
<header class="top"><div class="stripe" aria-hidden="true"><i></i><i></i><i></i><i></i></div><div class="bar">
<a class="brand" href="">%s<span class="name disp">Netplay</span></a><p class="tagline">Lobby and relay: NES, SNES, Game Boy 2P, GBA, Neo Geo, ao486 and arcade</p>
<p class="status" id="stats"><b>%d</b> waiting &middot; <b>%d</b> playing &middot; <b>%d</b> %s on the server%s</p><button type="button" class="plain small themebtn" hidden>Light mode</button></div></header>
<div class="layout">`,
		icon, lookFace(lk), uiCSS, pageCSS, logo, waiting, playing, len(games["NES"])+len(games["SNES"])+len(games["GB2P"]),
		map[bool]string{true: "game", false: "games"}[len(games["NES"])+len(games["SNES"])+len(games["GB2P"]) == 1], schedLink)

	// Sidebar: the libraries. Labels for the radio inputs above, so picking
	// one needs no script.
	roomsText := func(c string) string {
		if roomsBy[c] == 0 {
			return "no rooms"
		}
		return plural(roomsBy[c], "room open", "rooms open")
	}
	b.WriteString(`<aside><p class="navhead" id="libhead">Libraries</p><nav id="side" aria-labelledby="libhead">`)
	tabs := []struct {
		id, label, sub string
		n              int
	}{
		{"NES", "NES", roomsText("NES"), len(games["NES"])},
		{"SNES", "Super NES", roomsText("SNES"), len(games["SNES"])},
		{"GB2P", "Game Boy 2P", roomsText("GB2P"), len(games["GB2P"])},
	}
	for _, rc := range roomCats {
		tabs = append(tabs, struct {
			id, label, sub string
			n              int
		}{rc.id, rc.label, roomsText(rc.id), len(byCat[rc.id])})
	}
	tabs = append(tabs, struct {
		id, label, sub string
		n              int
	}{"BYO", "Bring your own", "a catalog by MD5", len(cat)})
	for _, t := range tabs {
		fmt.Fprintf(&b, `<label class="tab %s" for="t-%s"><b>%s</b><small>%s</small><span class="cnt">%d</span></label>`,
			t.id, t.id, t.label, t.sub, t.n)
	}
	b.WriteString(`</nav><p class="hint">Pick a library to see its games.</p></aside><main>`)
	fmt.Fprintf(&b, `<div class="vtabs"><label class="vtab rooms" for="v-rooms">Rooms <span class="n" id="vt-rooms">%d</span></label><label class="vtab games" for="v-games">Games</label></div>`, len(rooms))

	// The rooms, as a table.
	b.WriteString(`<section class="view rooms"><h2 class="disp">Rooms</h2><p class="hint">On the MiSTer: the core's folder <b>_Netplay/Rooms</b>. This page updates by itself.</p><div class="win flush" id="rooms">`)
	if len(rooms) == 0 {
		b.WriteString(`<div class="empty"><b>No open rooms</b>Host a game from the OSD: Netplay, then Host.</div>`)
	} else {
		b.WriteString(`<table><tr><th>Core</th><th>Game</th><th>Host</th><th>Player 2</th><th class="hide-sm">State</th></tr>`)
		for _, ri := range rooms {
			state, join := "waiting", `<span class="hint">open seat</span>`
			if ri.join != "" {
				state, join = "playing", htmlEscape(ri.join)
			}
			fmt.Fprintf(&b, `<tr><td class="core">%s</td><td>%s</td><td>%s</td><td>%s</td><td class="hide-sm"><span class="state %s">%s</span></td></tr>`,
				htmlEscape(strings.ToUpper(ri.core)), gameName(ri.game), htmlEscape(ri.host), join, state, map[string]string{"waiting": "Waiting", "playing": "Playing"}[state])
		}
		b.WriteString(`</table>`)
	}
	b.WriteString(`</div></section>`)

	// The libraries; CSS shows the picked one.
	b.WriteString(`<section class="view games"><div id="libs">`)
	for _, core := range []string{"NES", "SNES", "GB2P"} {
		title := map[string]string{"NES": "NES games", "SNES": "Super NES games", "GB2P": "Game Boy games"}[core]
		extra := map[string]string{"NES": " (or roms itself)", "SNES": "", "GB2P": ""}[core]
		folder := map[string]string{"NES": "NES", "SNES": "SNES", "GB2P": "GB"}[core]
		fmt.Fprintf(&b, `<div class="lib %s"><h2 class="disp">%s <span class="n">%d</span></h2><p class="hint">On the MiSTer: <b>_Netplay/Server games</b>, held in RAM only. Folder on the server: <b>roms/%s</b>%s.</p><div class="win flush">`,
			core, title, len(games[core]), folder, extra)
		if len(games[core]) == 0 {
			fmt.Fprintf(&b, `<div class="empty">No %s games in the roms folder.</div>`, map[string]string{"NES": "NES", "SNES": "SNES", "GB2P": "Game Boy"}[core])
		} else {
			b.WriteString(`<table class="paged"><thead><tr><th>Game</th><th class="num hide-sm">Size</th><th class="hide-sm">MD5</th></tr></thead><tbody>`)
			for _, g := range games[core] {
				fmt.Fprintf(&b, `<tr><td>%s</td><td class="num hide-sm">%d KB</td><td class="mono hide-sm">%s</td></tr>`,
					gameName(g.name), (g.size+1023)/1024, g.md5)
			}
			b.WriteString(`</tbody></table>`)
		}
		b.WriteString(`</div></div>`)
	}
	// GBA, Neo Geo, ao486 and arcade: no games from the server, so their open
	// rooms instead of a library
	for _, rc := range roomCats {
		list := byCat[rc.id]
		fmt.Fprintf(&b, `<div class="lib %s"><h2 class="disp">%s <span class="n">%d</span></h2><p class="hint">%s</p><div class="win flush">`, rc.id, rc.title, len(list), rc.hint)
		if len(list) == 0 {
			fmt.Fprintf(&b, `<div class="empty">%s</div>`, rc.none)
		} else {
			b.WriteString(`<table><tr><th>Game</th><th class="hide-sm">Core</th><th>Host</th><th class="hide-sm">State</th></tr>`)
			for _, ri := range list {
				state := "Waiting"
				if ri.join != "" {
					state = "Playing with " + ri.join
				}
				fmt.Fprintf(&b, `<tr><td>%s</td><td class="mono hide-sm">%s</td><td>%s</td><td class="hide-sm">%s</td></tr>`,
					htmlEscape(ri.game), htmlEscape(strings.ToUpper(ri.core)), htmlEscape(ri.host), htmlEscape(state))
			}
			b.WriteString(`</table>`)
		}
		b.WriteString(`</div></div>`)
	}
	fmt.Fprintf(&b, `<div class="lib BYO"><h2 class="disp">Bring your own <span class="n">%d</span></h2><p class="hint">Versions everyone brings themselves: your file must have exactly this MD5.</p><div class="win flush">`, len(cat))
	if len(cat) == 0 {
		b.WriteString(`<div class="empty">The catalog is empty.</div>`)
	} else {
		b.WriteString(`<table class="paged"><thead><tr><th>Game</th><th>MD5</th></tr></thead><tbody>`)
		for _, c := range cat {
			fmt.Fprintf(&b, `<tr><td>%s</td><td class="mono">%s</td></tr>`, gameName(c.name), c.md5)
		}
		b.WriteString(`</tbody></table>`)
	}
	b.WriteString(`</div></div></div>`)
	// the list's pages, under its table
	b.WriteString(`<nav class="pager" id="pager" aria-label="The list's pages" hidden><span class="of" id="pg-of"></span>` +
		`<button type="button" class="plain small" id="pg-prev">Previous</button><span class="pg" id="pg-n"></span><button type="button" class="plain small" id="pg-next">Next</button>` +
		`<label>Per page <select id="pg-size"><option value="25">25</option><option value="50">50</option><option value="100">100</option><option value="200">200</option><option value="0">All</option></select></label></nav>`)
	b.WriteString(`</section></main></div>`)
	fmt.Fprintf(&b, `<footer class="foot"><div class="in"><p class="note">%s. Only share games you are allowed to share. MiSTer-Kun, the MiSTer FPGA cat, by HeWhoIsRed.</p></div></footer>`+
		`<script>%s</script></body></html>`, htmlEscape(versionText()), pageJS)
	fmt.Fprint(w, b.String())
}
