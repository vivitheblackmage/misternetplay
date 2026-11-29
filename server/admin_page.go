package main

import (
	_ "embed"
	"encoding/base64"
)

// The admin page, "Broadcast Studio": html/template fills it in (every value
// escaped). The look is the one the status page shares (ui_style.go): the
// Super Nintendo's light greys, the controller's colours on what can be
// pressed (A red: save and go, B yellow: undo, X blue: add, Y green: approve),
// headings in the server's own font or the owner's (look.go); the BS-X windows
// and the SNES screen show what the MiSTer shows (the viewer's pixel font,
// bsxview/font.bin, drawn by the script). Without JavaScript every section
// shows, one under the other; with it the menu shows one at a time and the
// article and poll editors get a live picture of the SNES screen (as viewer.s
// draws it).

//go:embed bsxview/font.bin
var adminFont []byte

var adminFontB64 = base64.StdEncoding.EncodeToString(adminFont)

const adminHTML = adminHead + adminCSS + adminBody + adminJS

const adminHead = `<!doctype html><html lang="en"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<meta name="color-scheme" content="dark light">
<script>try{if(localStorage.getItem("np-theme")==="light")document.documentElement.setAttribute("data-theme","light")}catch(e){}</script>
<title>Broadcast Studio</title>
<link rel="icon" href="{{if .Look.Logo}}{{.Look.Logo}}{{else}}/icon.png{{end}}">
`

const adminCSS = `<style>
{{lookface .Look}}{{uicss}}
/* the admin page's own parts (the shared look: ui_style.go) */
.shell{display:grid;grid-template-columns:212px minmax(0,1fr);gap:28px;max-width:1400px;margin:0 auto;padding:24px}
.side{position:sticky;top:16px;align-self:start}
.menu{list-style:none;margin:0;padding:6px;background:var(--panel);border:1px solid var(--line);border-radius:var(--r)}
.menu a{display:flex;align-items:center;justify-content:space-between;gap:8px;height:34px;padding:0 10px;border-radius:3px;color:var(--ink2);font-size:14.5px;text-decoration:none}
.menu a:hover{background:var(--panel2);color:var(--ink)}
.menu a.on{background:var(--red);color:#fff;font-weight:600}
.menu .n{font-size:12.5px;color:var(--mute);font-variant-numeric:tabular-nums}
.menu a.on .n{color:#fff}
.side .logout{margin-top:12px}
main{min-width:0}
section{margin:0 0 44px;scroll-margin-top:16px}
section>*+*,.stack>*+*,.tabpanel>*+*{margin-top:16px}
.sechead{margin:0 0 20px}
.sechead h2{margin:0;font-size:46px;color:var(--redhead)}
.sechead p{margin:10px 0 0;color:var(--mute);max-width:78ch}
h3{margin:0 0 12px;font-size:17px;font-weight:600}
h3.disp{font-size:24px;font-weight:800;color:var(--ink)}
h3.subhead{margin:32px 0 0}
.head{display:flex;align-items:center;gap:10px 14px;flex-wrap:wrap;margin:0 0 12px}
.head h3{margin:0}
.head details.fold{margin-top:0}
form.inline+.hint{margin-top:8px}
.gap{margin-top:14px}
.head .end,.head>.badge:first-of-type{margin-left:auto}
.head .meta{font-size:13.5px;color:var(--mute)}
h3.disp .badge{font:inherit;font-size:inherit;color:var(--mute);margin-left:4px}
.head .ttl{display:flex;flex-direction:column;min-width:0;flex:1;line-height:1.3}
.ttl .t{font-size:16px;font-weight:600;color:var(--ink);overflow:hidden;text-overflow:ellipsis}
.ttl .sub{font-size:13px;color:var(--mute)}
.badge{font-size:13px;font-weight:600;color:var(--mute);white-space:nowrap}
.badge.red{color:var(--redtext)}.badge.grn{color:var(--grntext)}.badge.yel{color:var(--yeltext)}
.grid2{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:16px;align-items:start}
.grid2>*{min-width:0}
.win .grid2{gap:12px 24px}
.split{display:grid;grid-template-columns:minmax(0,1fr) minmax(360px,500px);gap:24px;align-items:start}
.split>*{min-width:0}
.cards{display:grid;grid-template-columns:repeat(auto-fill,minmax(300px,1fr));gap:16px;align-items:start}
/* cards and forms side by side: the same height, their buttons on one line at the bottom */
.cards.feats,.grid2.even{align-items:stretch}
.feats>.win,.even>.win{display:flex;flex-direction:column}
.feats>.win>p{flex:1}
.even>.win>.actions:last-child{margin-top:auto;padding-top:16px}
.radiotop>:only-child{grid-column:1/-1}
.radiotop .win>label{margin-top:0}
form.drop+table{margin-top:14px}
.cards>*{min-width:0}
.row{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:0 16px;align-items:end}
.row.three{grid-template-columns:repeat(3,minmax(0,1fr))}
.row.four{grid-template-columns:repeat(4,minmax(0,1fr))}
.contrast{margin:10px 0 0;font-size:13.5px;color:var(--yeltext)}
.fields{display:flex;flex-wrap:wrap;gap:0 16px;align-items:flex-end}
.fields>.f{flex:1 1 220px}
.fields>.f.narrow{flex:0 0 150px}
.fields>.f.mid{flex:0 1 260px}
.fields>button{margin-top:14px}
.row>*,.f{min-width:0}
.row .f.narrow,.row .f.mid{max-width:none}
.field-row{display:flex;gap:10px;align-items:center}
.field-row select,.field-row input{flex:1}
.count{font-size:12.5px;color:var(--mute);text-align:right;margin-top:4px}
.count:empty{display:none}
.count.bad{color:var(--redtext);font-weight:600}
.bad-chars{color:var(--redtext);font-size:13px}
.bad-chars:empty{display:none}
.actions{display:flex;flex-wrap:wrap;align-items:center;gap:10px;margin-top:16px}
.actions.tight{margin:14px 0 10px}
.actions>form{display:inline-flex;flex-wrap:wrap;gap:6px;margin:0}
form>label.check,details>label.check{display:flex;margin-top:12px}
.head label.check{margin:0}
.win>.empty:first-child,.win>.empty:first-of-type{padding-top:0}
.win>input[type=hidden]:first-child+*,.win>input[type=hidden]:first-child+input[type=hidden]+*{margin-top:0}
.actions.end{justify-content:flex-end}
form.btns{display:inline-flex;gap:6px;align-items:center;margin:0;vertical-align:middle}
form.inline{display:flex;flex-wrap:wrap;gap:10px;align-items:center;margin:0}
form.inline input[type=text],form.inline input:not([type]){width:16em;flex:none}
form.inline button,.songedit button,.field-row button,.fields>button{height:36px;padding:0 14px;font-size:14px}
td.acts{white-space:nowrap;text-align:right}
td.acts form.btns+form.btns{margin-left:6px}
ul.plain{list-style:none;margin:4px 0 0;padding:0;font-size:14px}
ul.list{margin:4px 0 0;padding-left:20px}
ol.steps{margin:0;padding-left:20px;line-height:1.7}
/* the overview's figures */
.facts{margin:0}
.facts>div{display:grid;grid-template-columns:minmax(0,1fr) auto minmax(120px,auto);gap:12px;align-items:baseline;padding:9px 0;border-bottom:1px solid var(--line)}
.facts>div:last-child{border-bottom:0}
.facts dt{color:var(--ink2)}
.facts dd{margin:0;font-weight:600;font-variant-numeric:tabular-nums;text-align:right}
.facts dd+dd{font-weight:400;text-align:left}
.facts.four{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:0 24px}
@supports (grid-template-columns:subgrid){.facts:not(.four){display:grid;grid-template-columns:minmax(0,1fr) auto auto;column-gap:12px}.facts:not(.four)>div{grid-column:1/-1;grid-template-columns:subgrid}}
.facts.four>div{display:block;border:0;padding:0}
.facts.four dd{text-align:left;font-size:22px;margin-top:2px}
.facts.four dd.hint{font-size:13px;font-weight:400}
/* folds */
details>summary{cursor:pointer;list-style:none;font-weight:600}
details>summary::-webkit-details-marker{display:none}
details.fold{margin-top:16px;padding:0 14px;border:1px solid var(--line);border-radius:var(--r);background:var(--panel2)}
details.fold>summary{padding:10px 0}
details.fold[open]{padding-bottom:14px}
details.fold>summary::before,details.panelfold>summary::before,details.progfold>summary::before{content:"";display:inline-block;width:0;height:0;margin-right:10px;vertical-align:1px;border-left:6px solid var(--mute);border-top:4px solid transparent;border-bottom:4px solid transparent}
details[open]>summary::before{transform:rotate(90deg)}
details.panelfold>summary{font-size:15px}
details.panelfold[open]>summary{margin-bottom:6px}
details.fold>form,details.panelfold>form{margin-top:4px}
details.hours summary b{font-weight:600}
pre.log{margin:0;white-space:pre-wrap;font:12.5px/1.6 var(--mono);color:var(--ink2);background:var(--panel2);border:1px solid var(--line);border-radius:var(--r);padding:10px 12px;max-height:540px;overflow:auto}
pre.log.short{max-height:170px}
.win pre.log{background:var(--field)}
details.fold pre.log{background:var(--field)}
/* the town */
.seg{display:inline-flex;flex-wrap:wrap;gap:2px;padding:2px;border:1px solid var(--line2);border-radius:var(--r);background:var(--panel2)}
.seg label{display:flex;align-items:center;gap:8px;margin:0;height:30px;padding:0 12px;border-radius:3px;font-weight:400;color:var(--ink2);cursor:pointer}
.seg label:has(input:checked){background:var(--field);color:var(--ink);font-weight:600;box-shadow:0 0 0 1px var(--line2)}
.seg label:has(input:disabled){color:var(--off);cursor:not-allowed}
/* help */
.helptbl td{vertical-align:top}
.helptbl td:first-child{white-space:nowrap;font-weight:600}
.helptbl td:last-child{color:var(--ink2)}
.helplist li+li{margin-top:6px}
.howto{margin:0;max-width:92ch}
.howto dt{margin-top:14px;font-weight:600}.howto dt:first-child{margin-top:0}
.howto dt::before{content:"How do I "}
.howto dd{margin:4px 0 0;color:var(--ink2)}
/* a long list's search and pages */
.lpbar{display:flex;flex-wrap:wrap;align-items:center;gap:8px;margin-left:auto}
.lpbar.solo{justify-content:flex-end;margin:14px 0 0}
.lpbar input[type=search]{width:220px;height:30px;font-size:13.5px}
.lpbar .of,.lpbar .pg{font-size:13.5px;color:var(--ink2);font-variant-numeric:tabular-nums;white-space:nowrap}
.lpbar .of:empty{display:none}
/* a row of tabs for channels: scrolls sideways when they do not fit */
.chbar{display:none;align-items:center;gap:6px;padding:4px;background:var(--panel);border:1px solid var(--line);border-radius:var(--r)}
.js .chbar{display:flex}
#tvplan .chbar{margin:-4px 0 16px;background:var(--panel2)}
.chstrip{position:relative;display:flex;flex:1;gap:2px;min-width:0;overflow-x:auto;scrollbar-width:none}
.chstrip::-webkit-scrollbar{display:none}
button.chtab{flex:none;gap:8px;height:34px;padding:0 14px;border:0;border-radius:3px;background:none;color:var(--ink2);font:600 14px/1 var(--sans)}
button.chtab:hover{background:var(--panel2);color:var(--ink)}
#tvplan button.chtab:hover{background:var(--field)}
button.chtab[aria-selected=true]{background:var(--field);color:var(--ink);box-shadow:inset 0 0 0 1px var(--line2)}
.chtab .n{font-weight:400;font-size:12.5px;color:var(--mute)}
.chnav{flex:none}
/* the TV schedule: the form in one row, a week of days or a month of cells */
.tvaddrow{display:grid;grid-template-columns:minmax(0,2fr) repeat(5,minmax(0,1fr)) auto;gap:0 12px;align-items:end}
.tvtop{display:flex;flex-wrap:wrap;align-items:center;justify-content:space-between;gap:12px 24px}
.tvnav{display:flex;align-items:center;gap:8px}
.tvrange{min-width:15em;text-align:center;font-weight:600;font-variant-numeric:tabular-nums}
.seg button{height:30px;padding:0 14px;border:0;border-radius:3px;background:none;color:var(--ink2);font-weight:400}
.seg button:hover{background:var(--field);color:var(--ink)}
.seg button[aria-pressed=true]{background:var(--field);color:var(--ink);font-weight:600;box-shadow:0 0 0 1px var(--line2)}
.tvwhere{margin:12px 0 0}
.tvweek{display:grid;grid-template-columns:repeat(7,minmax(0,1fr));gap:8px;margin-top:14px}
.tvday{display:flex;flex-direction:column;min-width:0;min-height:200px;padding:8px 10px 10px;border:1px solid var(--line);border-radius:var(--r);background:var(--panel2)}
.tvday.today{border-color:var(--focus)}
.tvday .dh{display:flex;align-items:baseline;gap:6px;margin:0 0 4px;padding-bottom:6px;border-bottom:1px solid var(--line);font-size:13.5px;color:var(--ink2)}
.tvday .dh b{color:var(--ink)}
.tvday .dh .now{margin-left:auto;font-size:12.5px;font-weight:600;color:var(--link)}
.tvday.past .dh,.tvday.past .slots{color:var(--mute)}
.slots{flex:1;margin:0;padding:0;list-style:none}
.slots li{display:grid;grid-template-columns:auto minmax(0,1fr);align-items:center;gap:0 4px;padding:7px 0;border-bottom:1px solid var(--line)}
.slots .tm{grid-column:1;grid-row:1;white-space:nowrap}.slots .pt{grid-column:1/-1;grid-row:2}.slots form{grid-column:2;grid-row:1;justify-self:end}
.slots form button{height:20px;padding:0 2px;border:0;background:none;color:var(--mute);font-size:11.5px;font-weight:600}
.slots form button:hover{background:none;color:var(--redtext);text-decoration:underline}

.slots .tm{font-size:12.5px;color:var(--mute);font-variant-numeric:tabular-nums}
.slots li.on{margin:0 -10px;padding-left:10px;padding-right:10px;background:var(--grnbg)}
.slots li.on .tm{color:var(--grntext);font-weight:600}
.slots .pt{font-size:14px;font-weight:600}
.slots .pt,.tvcell .l{display:block;min-width:0;overflow:hidden;white-space:nowrap;text-overflow:ellipsis}
@keyframes tvroll{0%,20%{transform:translateX(0)}80%,100%{transform:translateX(var(--d))}}
@media(prefers-reduced-motion:no-preference){.slots li:hover .long,.slots li:focus-within .long,.tvcell:hover .long,.tvcell:focus-visible .long{text-overflow:clip}
 .slots li:hover .long>span,.slots li:focus-within .long>span,.tvcell:hover .long>span,.tvcell:focus-visible .long>span{display:inline-block;animation:tvroll var(--t) ease-in-out infinite alternate}}
.tvday .none{flex:1;margin:6px 0 0;font-size:13px;color:var(--mute)}
.tvday .tvaddday{width:100%;margin-top:10px}
.tvmonth{display:grid;grid-template-columns:repeat(7,minmax(0,1fr));gap:6px;margin-top:14px}
.tvmonth .wd{padding:0 8px;font-size:12.5px;font-weight:600;color:var(--mute)}
button.tvcell{display:flex;flex-direction:column;align-items:stretch;justify-content:flex-start;gap:2px;height:auto;min-height:104px;min-width:0;padding:6px 8px;border:1px solid var(--line);border-radius:var(--r);background:var(--panel2);color:var(--ink);font:400 13px/1.35 var(--sans);text-align:left;white-space:normal}
button.tvcell:hover{background:var(--field);border-color:var(--line2)}
.tvcell .d{font-weight:600;font-size:13.5px}
.tvcell .l{font-size:12.5px;color:var(--ink2)}
.tvcell .more{font-size:12px;color:var(--mute)}
.tvcell .cnt{display:none}
button.tvcell.out{background:none}.tvcell.out .d{color:var(--off)}
button.tvcell.today{border-color:var(--focus)}
.tvcell.past .l{color:var(--mute)}
.tvcopy{display:flex;flex-wrap:wrap;align-items:center;gap:8px 10px;margin-top:16px;padding-top:14px;border-top:1px solid var(--line)}
.tvcopy label{margin:0;font-size:14px;font-weight:400;color:var(--ink2)}
.tvcopy select{width:auto}
.tvchans td{vertical-align:middle}
.tvchans form.inline input[type=text]{max-width:260px}
@media(max-width:1399px){.tvaddrow{grid-template-columns:repeat(3,minmax(0,1fr))}.tvaddrow .f:first-child{grid-column:1/-1}.tvaddrow>button{grid-column:1/-1;justify-self:start;margin-top:16px}
 .tvweek{grid-template-columns:minmax(0,1fr)}.tvday{min-height:0}.tvday .tvaddday{width:auto;align-self:flex-start}
 .slots li{grid-template-columns:8.5em minmax(0,1fr) auto}.slots .tm{grid-column:1;grid-row:1}.slots .pt{grid-column:2;grid-row:1}.slots form{grid-column:3;grid-row:1}}
@media(max-width:700px){.tvaddrow{grid-template-columns:repeat(2,minmax(0,1fr))}.tvnav{margin-left:0;flex-wrap:wrap}.tvrange{min-width:0}
 button.tvcell{min-height:56px;padding:4px}.tvcell .l,.tvcell .more{display:none}.tvcell .cnt{display:block;font-size:12px;color:var(--link)}}
.boxhead{display:flex;align-items:flex-end;gap:12px 20px;flex-wrap:wrap}
.boxhead>div{flex:1;min-width:260px}
.boxhead h3{margin:0}
.boxhead .hint{margin:6px 0 0}
.card{padding:16px 18px}
.card .head{margin-bottom:4px}
.cardfoot{display:flex;align-items:center;justify-content:space-between;gap:10px;margin-top:14px;padding-top:10px;border-top:1px solid var(--line)}
label.rm{display:inline-flex;align-items:center;gap:8px;margin:0;min-height:30px;font-size:14px;font-weight:600;color:var(--redtext);cursor:pointer}
.card.removing>*:not(.cardfoot):not(.rmnote){opacity:.45}
.card.removing{border-color:var(--red)}
.rmnote{display:none;margin-top:8px;font-size:13px;color:var(--redtext);font-weight:600}
.card.removing .rmnote{display:block}
.card.new{border:1px dashed var(--focus);background:var(--blubg)}
.card.new.closed{display:none}
.people{display:grid;grid-template-columns:repeat(auto-fill,minmax(200px,1fr));gap:0 16px;margin-top:8px}
.bsxbox{background:#1d3aa8;border:3px solid #f0c75e;border-radius:4px;padding:6px}
.bsxbox canvas{max-width:100%;image-rendering:pixelated;display:block;margin:0 auto}
.win .bsxbox+p,.win p+.bsxbox{margin-top:8px}
.win .bsxbox+.help{margin-top:8px}
.dock{position:sticky;bottom:0;z-index:5;display:flex;flex-wrap:wrap;align-items:center;gap:10px;padding:10px 14px;background:var(--panel);border:1px solid var(--line2);border-radius:var(--r)}
.win .dock{margin:18px -20px -18px;border-width:1px 0 0;border-color:var(--line);border-radius:0 0 var(--r) var(--r);padding:12px 20px}
.dirty{display:none;font-size:13.5px;font-weight:600;color:var(--yeltext)}.dirty.on{display:inline}
/* articles and polls: the MiSTer's screen beside the form */
.screen{position:sticky;top:16px}
.tv{background:var(--tv);border-radius:6px;padding:12px}
.tv canvas{width:100%;aspect-ratio:256/224;display:block;image-rendering:pixelated;background:#000;border-radius:2px}
.tv .cap{display:flex;justify-content:space-between;align-items:center;gap:10px;flex-wrap:wrap;margin-top:10px;font-size:13px;color:#d0d0d8}
.tv .pads{display:flex;gap:6px;align-items:center;margin-left:auto}
.tv .pads button.plain{min-width:34px}
.alist>*+*{margin-top:12px}
.alist summary{display:grid;grid-template-columns:120px minmax(0,1fr) auto;gap:16px;align-items:center}
.alist summary img,.alist summary .noimg{width:120px;aspect-ratio:256/192;object-fit:contain;image-rendering:pixelated;background:#ece4cc;border-radius:3px;border:1px solid var(--line)}
.alist .noimg{display:grid;place-items:center;color:#6e5e36;font-size:13px;font-weight:600}
.alist .meta{font-size:13px;color:var(--mute)}
.alist .t{font-weight:600;font-size:16px;color:var(--ink)}
.alist .edit{display:inline-flex;align-items:center;height:30px;padding:0 12px;border:1px solid var(--line2);border-radius:var(--r);background:var(--field);font-size:13px;font-weight:600}
.alist details[open] .edit{background:var(--panel2)}
.alist details>.split{margin-top:16px}
.thumbs{display:grid;grid-template-columns:repeat(auto-fill,minmax(180px,1fr));gap:12px;margin:14px 0 0}
.thumb{background:var(--panel2);border:1px solid var(--line);border-radius:var(--r);padding:8px}
.thumb img{width:100%;display:block;image-rendering:pixelated;background:#000;border-radius:2px}
.thumb .row{grid-template-columns:minmax(0,1fr) 64px;gap:0 8px}
.thumb label{margin:10px 0 4px;font-size:12.5px}
.thumb label.check{margin-top:8px;font-size:13.5px}
.bars{display:grid;gap:8px;margin:12px 0 4px}
.bar{display:grid;grid-template-columns:22px minmax(0,1.2fr) minmax(0,2fr) 96px;gap:10px;align-items:center;font-size:14px}
.bar .lbl{overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.bar .track{height:12px;border-radius:2px;background:var(--panel2);border:1px solid var(--line);overflow:hidden}
.bar .fill{display:block;height:100%}
.bar .num{text-align:right;color:var(--mute);font-size:13px;font-variant-numeric:tabular-nums}
.kk{display:inline-grid;place-items:center;width:20px;height:20px;border-radius:50%;color:#fff;font:700 12px/1 var(--sans)}
.k0{background:var(--red)}.k1{background:var(--yel);color:#1c1c21!important}.k2{background:var(--blu)}.k3{background:var(--grn)}
.live{border-color:var(--red)}
.livetag{font-weight:700;color:var(--redtext)}
.livegrid{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:12px 24px;margin:8px 0 4px}
.livegrid .k{font-size:13px;color:var(--mute)}
.livegrid .v{font-size:22px;font-weight:600;font-variant-numeric:tabular-nums}
.golive{display:grid;grid-template-columns:150px 150px auto;gap:0 16px;align-items:end;margin-top:12px}
.golive button{justify-self:start}
.top5{margin:10px 0 0;padding:0;list-style:none;counter-reset:t}
.top5 li{display:flex;gap:10px;padding:6px 0;border-bottom:1px solid var(--line);font-size:14px}
.top5 li:last-child{border-bottom:0}
.top5 li::before{counter-increment:t;content:counter(t);min-width:22px;color:var(--mute);font-variant-numeric:tabular-nums}
.top5 li b{margin-left:auto}
/* the radio */
.radioqueue p{margin:0 0 6px}
.rqbar{height:10px;max-width:420px;border:1px solid var(--line2);background:var(--field);margin:0 0 10px}.rqbar>div{height:100%;background:var(--grn)}
.airline{display:flex;align-items:baseline;gap:8px;flex-wrap:wrap;margin-top:14px}
.airline .lbl{font-size:13px;font-weight:600;color:var(--grntext)}
.meter{height:8px;margin-top:6px;border:1px solid var(--line2);border-radius:2px;background:var(--field);overflow:hidden}
.meter>div{height:100%;background:var(--grn)}
.meter.hp{height:16px}.meter.hp>div{background:var(--red)}
p.hp{margin:8px 0 2px}
table.playlist{margin-top:4px}
table.playlist td{padding-top:6px;padding-bottom:6px}
table.playlist td.c-check{width:36px}
table.playlist td.right{width:1%}
table.playlist td.c-num{width:56px;color:var(--mute);font-variant-numeric:tabular-nums}
table.playlist tr.off td:not(.c-check){color:var(--off)}
table.playlist tr.off .t{color:var(--off)}
table.playlist tr.playing td{background:var(--grnbg)}
table.playlist .now{color:var(--grntext);font-weight:600}
table.playlist .t{font-weight:600}
.dropzone{position:relative;display:flex;flex-direction:column;align-items:center;justify-content:center;gap:4px;min-height:88px;margin:0;padding:14px;border:1px dashed var(--line2);border-radius:var(--r);background:var(--panel2);text-align:center;cursor:pointer;font-weight:400;color:var(--ink)}
.dropzone:hover,.dropzone.over{border-color:var(--focus);background:var(--blubg)}
.dropzone input{position:absolute;inset:0;opacity:0;cursor:pointer}
.dropzone b{font-size:15px}.dropzone span{font-size:13px;color:var(--mute)}.dropzone em{display:none;font-style:normal;font-weight:600;color:var(--link)}
form.busy .dropzone em{display:block}form.busy .dropzone span{display:none}
.libpick{max-height:184px;overflow:auto;margin:0 0 4px;padding:4px 10px;border:1px solid var(--line2);border-radius:var(--r);background:var(--field)}
/* under a station's list: new songs and the library's, two boxes side by side, the same height */
.addsongs{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:12px 24px;margin-top:18px}
.addsongs>form{display:flex;flex-direction:column;margin:0;min-width:0}
.addsongs .lab{margin-top:0}
.addsongs .dropzone{flex:1;min-height:104px}
.libbox{flex:1;display:flex;flex-direction:column;min-height:104px;border:1px solid var(--line2);border-radius:var(--r);background:var(--field)}
.libbox .libpick{flex:1;margin:0;border:0;border-radius:var(--r) var(--r) 0 0;background:none}
.libfoot{display:flex;justify-content:flex-end;padding:8px 10px;border-top:1px solid var(--line)}
table.playlist td.c-check form,.head>form{display:flex;align-items:center}
.libpick label.check{display:flex}
.songedit{display:flex;gap:8px;align-items:center;flex-wrap:wrap}
.songedit input[type=text]{flex:1 1 160px;width:auto}
.songedit .where{flex-basis:100%;font-size:12.5px}
@media(min-width:900px){.songedit{display:grid;grid-template-columns:minmax(0,1fr) minmax(0,1fr) 3.6em 180px auto auto}
 .songedit input[type=text]{width:100%}.songedit>.nowrap{text-align:right;font-variant-numeric:tabular-nums}
 .songedit .where{overflow:hidden;text-overflow:ellipsis;white-space:nowrap}}
.hoursgrid{width:auto;margin-top:8px}
.hoursgrid th,.hoursgrid td{padding:3px 4px;text-align:center;border:0}
.hoursgrid input[type=time]{width:112px}
.day{display:inline-block;position:relative;width:26px;height:26px;margin:0;cursor:pointer;vertical-align:middle}
.day input{position:absolute;opacity:0;width:100%;height:100%;margin:0}
.day span{position:absolute;inset:0;border-radius:3px;background:var(--field);border:1px solid var(--line2)}
.day input:checked+span{background:var(--focus);border-color:var(--focus)}
.day input:focus-visible+span{outline:2px solid var(--focus);outline-offset:2px}
table.proglist td{vertical-align:top}
table.proglist tr.progedit td{padding-top:0}
table.proglist tr.off td{color:var(--off)}
details.progfold>summary{padding:2px 0 6px;font-size:13.5px;font-weight:600;color:var(--link)}
details.progfold>form{max-width:660px}
/* magazines */
table.maglist td.bad{color:var(--redtext)}
form.bossback{margin-top:16px;padding-top:14px;border-top:1px solid var(--line)}
.bossrow{display:flex;flex-wrap:wrap;align-items:center;gap:8px 12px;margin-top:8px}
.bossrow select{width:auto;min-width:150px}
.bossrow input.num{width:72px}
.bossrow .check,.bossrow>label{margin:0}
.bossrow>span{color:var(--ink2)}
details.progfold>form+form{margin-top:12px}
.magbar{display:flex;flex-wrap:wrap;align-items:flex-end;gap:12px 24px}
.magbar .f{display:flex;flex-direction:column;gap:6px;min-width:0}
.magbar .f>label,.magbar .lbl{margin:0;font-size:13.5px;font-weight:600;color:var(--ink2)}
.magbar select{width:auto;min-width:240px;max-width:100%}
.pgnav{display:flex;align-items:center;gap:8px}
.pgnav input{width:84px}
.pgnav .of{color:var(--ink2);font-variant-numeric:tabular-nums;white-space:nowrap}
.magedit{display:grid;grid-template-columns:minmax(0,1.5fr) minmax(300px,1fr);gap:16px;align-items:start}
.magside>*+*{margin-top:16px}
.magstage{position:relative;user-select:none;-webkit-user-select:none;touch-action:none;cursor:crosshair;background:var(--field);border:1px solid var(--line);min-height:120px}
.magstage img{display:block;width:100%;height:auto;-webkit-user-drag:none}
.magstage.px img{image-rendering:pixelated}
.magstage.over{cursor:default}
.mbox{position:absolute;border:2px solid var(--red);outline:1px solid #fff;cursor:pointer}
.mbox span{position:absolute;left:-2px;top:-2px;max-width:calc(100% + 4px);padding:1px 6px;background:var(--red);color:#fff;font-size:12.5px;font-weight:600;line-height:1.5;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.mbox.sel{border-color:var(--blu);cursor:crosshair}
.mbox.sel span{background:var(--blu)}
ul.marklist{margin:0;padding:0;list-style:none}
ul.marklist li{display:flex;align-items:baseline;gap:10px;padding:6px 0;border-bottom:1px solid var(--line)}
ul.marklist li:last-child{border-bottom:0}
ul.marklist button{flex:none;max-width:100%;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
ul.marklist button[aria-pressed=true]{background:var(--field);box-shadow:inset 0 0 0 1px var(--line2)}
#magform textarea{min-height:200px}
@media(max-width:960px){.magedit{grid-template-columns:minmax(0,1fr)}}
/* events */
.tabs{display:none;flex-wrap:wrap;gap:2px;padding:4px;margin:0 0 16px;background:var(--panel);border:1px solid var(--line);border-radius:var(--r)}
.js .tabs{display:flex}
.tabs a{display:inline-flex;align-items:center;gap:8px;height:34px;padding:0 14px;border-radius:3px;color:var(--ink2);font-weight:600;text-decoration:none}
.tabs a:hover{background:var(--panel2);color:var(--ink)}
.tabs a.on{background:var(--red);color:#fff}
.tabs a .n{font-size:12.5px;font-weight:400;color:var(--mute)}
.tabs a.on .n{color:#fff}
.tabpanel+.tabpanel{margin-top:16px}.js .tabpanel+.tabpanel{margin-top:0}
.bosspic{display:block;width:100%;max-width:448px;margin-top:6px;image-rendering:pixelated;border-radius:3px}
.artview{display:block;width:100%;max-width:512px;height:auto;image-rendering:pixelated;border:1px solid var(--line)}
.ownlook{display:block;height:272px;width:auto;max-width:100%;image-rendering:pixelated;background:var(--field);border:1px solid var(--line)}
.ownnames{display:grid;grid-template-columns:repeat(auto-fill,minmax(150px,1fr));gap:8px 12px}
.ownnames .f{margin:0}
.artform+.artform{margin-top:20px;padding-top:16px;border-top:1px solid var(--line)}
.tbl{font-size:13.5px}
.tbl td{vertical-align:top}
.tbl tr.waits td{background:var(--yelbg)}
.tbl .sub td{padding-top:14px;font-weight:600;border-bottom:1px solid var(--line2)}
textarea.code{font:12px/1.45 var(--mono);tab-size:2;white-space:pre}
.jsonbar{display:flex;align-items:center;gap:12px;margin-top:8px;min-height:30px}
.jsonmsg{font-size:13px;font-weight:600}.jsonmsg.ok{color:var(--grntext)}.jsonmsg.bad{color:var(--redtext)}
.jsonview{font-size:13.5px;max-height:640px;overflow:auto}
.phase{margin-top:10px;padding:10px 12px;border:1px solid var(--line);border-radius:var(--r);background:var(--panel2)}
.phase .ph{display:flex;align-items:center;gap:8px;flex-wrap:wrap;font-weight:600}
.phase .hint{margin-top:4px}
.chips{display:flex;flex-wrap:wrap;gap:6px;margin-top:8px}
.chipx{font-size:12.5px;padding:2px 8px;border:1px solid var(--line);border-radius:3px;background:var(--field);color:var(--ink2)}
.chipx i{color:var(--mute);font-style:normal}
.chipx.rare{border-style:dashed}
/* news */
.hookinfo{display:grid;gap:8px;margin:12px 0 4px}
.hookex{margin:8px 0 4px;padding:10px 12px;border:1px solid var(--line);border-radius:var(--r);background:var(--field);font:12px var(--mono);white-space:pre-wrap;word-break:break-all}
.feed .items td:first-child{color:var(--mute);white-space:nowrap;width:96px}
.feed .items td.right{width:1%}
.newmember{margin-top:16px;padding-top:14px;border-top:1px solid var(--line)}
.newmember .lab{margin:0 0 8px}
.rushthen label{margin-top:0}
/* the look */
.lookpv{display:flex;align-items:center;gap:6px 14px;flex-wrap:wrap;min-height:92px;padding:12px 14px;border:1px solid var(--line);border-radius:var(--r);background:var(--field)}
.lookpv img{height:40px;width:auto;display:block}
.lookpv .sample{font-size:30px;color:var(--redhead)}
/* the login */
.login{max-width:440px;margin:12vh auto 0;padding:0 16px}
.login .brand{justify-content:center;margin-bottom:22px;text-align:left}
.login .brand .name{font-size:40px;white-space:nowrap}
.login .win{padding:22px 24px}
.login p{color:var(--ink2)}
@media(max-width:1200px){.split{grid-template-columns:minmax(0,1fr)}.screen{position:static;max-width:540px}}
@media(max-width:900px){.addsongs{grid-template-columns:minmax(0,1fr)}.shell{grid-template-columns:minmax(0,1fr);padding:16px}.side{position:static}.menu{display:flex;flex-wrap:wrap;gap:2px}.menu a{height:32px}.menu .n{margin-left:8px}
 .grid2,.row,.row.three{grid-template-columns:minmax(0,1fr)}.row.four{grid-template-columns:repeat(2,minmax(0,1fr))}.facts.four{grid-template-columns:repeat(2,minmax(0,1fr));gap:12px 24px}.status{margin-left:0}}
@media(max-width:560px){.top .bar{padding:10px 16px}.brand .name{font-size:26px}.sechead h2{font-size:36px}.win{padding:14px 16px}.win .dock{margin:14px -16px -14px;padding:10px 16px}
 .alist summary{grid-template-columns:84px minmax(0,1fr)}.alist summary img,.alist summary .noimg{width:84px}.alist .edit{display:none}
 .livegrid{grid-template-columns:repeat(2,minmax(0,1fr))}.golive{grid-template-columns:1fr 1fr}.bar{grid-template-columns:22px minmax(0,1fr) 80px}.bar .track{display:none}
 .facts>div,.facts:not(.four)>div{grid-template-columns:minmax(0,1fr) auto}.facts:not(.four){grid-template-columns:minmax(0,1fr) auto}.facts dd+dd{grid-column:1/-1}
 table.playlist td.c-num{display:none}table.playlist td.right{white-space:normal}table.playlist td.right form.btns{flex-wrap:wrap;justify-content:flex-end}table.playlist td{padding-left:6px;padding-right:6px}}
@media(prefers-reduced-motion:reduce){*{transition:none!important;scroll-behavior:auto!important}}
</style></head>
`

const adminBody = `<body>
{{if not .LoggedIn}}
<div class="stripe" aria-hidden="true"><i></i><i></i><i></i><i></i></div>
<div class="login">
<div class="brand">{{if .Look.Logo}}<img src="{{.Look.Logo}}" alt="">{{else}}<span class="mcat" role="img" aria-label="MiSTer-Kun, the MiSTer FPGA cat"><i class="f"></i><i class="a"></i><i class="l"></i></span>{{end}}<span><span class="name disp">Broadcast Studio</span><span class="sub">The netplay server's admin page</span></span></div>
<div class="win">
<p>The netplay server's Satellaview broadcast: the BS-X town, articles, news and games. This page only answers on this computer and the home network.</p>
{{if .Err}}<div class="msg err" role="alert">{{.Err}}</div>{{end}}
<form method="post" action="/admin/login">
<label for="pw">Admin password</label>
<input id="pw" type="password" name="password" autofocus autocomplete="current-password">
<div class="help"><code>admin_key</code> in netplay-server.ini, next to the program.</div>
<div class="actions"><button>Log in</button></div>
</form></div></div>
{{else}}
<header class="top"><div class="stripe" aria-hidden="true"><i></i><i></i><i></i><i></i></div>
<div class="bar">
<a class="brand" href="#overview">{{if .Look.Logo}}<img src="{{.Look.Logo}}" alt="">{{else}}<span class="mcat" role="img" aria-label="MiSTer-Kun, the MiSTer FPGA cat"><i class="f"></i><i class="a"></i><i class="l"></i></span>{{end}}<span class="name disp">Broadcast Studio</span></a><p class="tagline">{{if .BSXOn}}Netplay &middot; Satellaview{{else}}Netplay server{{end}}</p>
<p class="status">{{if .BSXOn}}On the air: broadcast version <b>{{.Version}}</b>. MiSTers pick up changes within 30&nbsp;s.{{else}}<b>{{.RoomsNow}}</b> {{if eq .RoomsNow 1}}room{{else}}rooms{{end}} open{{if .HistoryOn}}, <b>{{.HSum.MatchesToday}}</b> {{if eq .HSum.MatchesToday 1}}match{{else}}matches{{end}} today{{end}}.{{end}}</p>
<button type="button" class="plain small themebtn" hidden>Light mode</button>
</div></header>
<div class="shell">
<aside class="side">
<nav aria-label="Sections"><ul class="menu">
<li><a href="#overview" data-sec="overview">Overview</a></li>
{{if .BSXOn}}<li><a href="#town" data-sec="town">Town<span class="n">{{len .Rows}}</span></a></li>
<li><a href="#schedule" data-sec="schedule">Schedule</a></li>{{end}}
{{if .ArticlesOn}}<li><a href="#articles" data-sec="articles">Articles<span class="n">{{len .Articles}}</span></a></li>{{end}}
{{if .PollsOn}}<li><a href="#polls" data-sec="polls">Polls<span class="n">{{len .Polls}}</span></a></li>{{end}}
{{if .RadioOn}}<li><a href="#radio" data-sec="radio">Radio<span class="n">{{len .Radio}}</span></a></li>{{end}}
{{if .ProgramsOn}}<li><a href="#programs" data-sec="programs">Programs<span class="n">{{len .Programs}}</span></a></li>{{end}}
{{if .MagsOn}}<li><a href="#magazines" data-sec="magazines">Magazines<span class="n">{{len .Mags}}</span></a></li>{{end}}
{{if .BossOn}}<li><a href="#events" data-sec="events">Events{{if .Boss}}<span class="n">1</span>{{end}}</a></li>{{end}}
{{if .NewsOn}}<li><a href="#news" data-sec="news">News feeds<span class="n">{{len .Feeds}}</span></a></li>{{end}}
<li><a href="#games" data-sec="games">Games</a></li>
{{if or .HistoryOn .MembersOn}}<li><a href="#players" data-sec="players">Players<span class="n">{{if .HistoryOn}}{{len .HPlayers}}{{else}}{{len .Members}}{{end}}</span></a></li>{{end}}
{{if .BSXOn}}<li><a href="#satellawave" data-sec="satellawave">SatellaWave</a></li>{{end}}
<li><a href="#features" data-sec="features">Features</a></li>
{{if .UpdatesOn}}<li><a href="#updates" data-sec="updates">Updates</a></li>{{end}}
<li><a href="#look" data-sec="look">Look</a></li>
<li><a href="#log" data-sec="log">Log</a></li>
<li><a href="#help" data-sec="help">Help</a></li>
</ul></nav>
<form class="logout" method="post" action="/admin/logout"><input type="hidden" name="csrf" value="{{.CSRF}}"><button class="plain small">Log out</button></form>
</aside>
<main>
{{if .OK}}<div class="msg" role="status">{{.OK}}</div>{{end}}
{{if .Err}}<div class="msg err" role="alert">{{.Err}}</div>{{end}}

<section id="overview">
<div class="sechead"><h2 class="disp">Overview</h2><p>{{if .BSXOn}}The server and its broadcast at a glance.{{else}}The netplay server at a glance. More it can do is under <a href="#features">Features</a>.{{end}} New here? <a href="#help">Help</a> shows where to start.</p></div>
<div class="grid2">
<div class="win"><h3 class="disp">The server</h3>
<dl class="facts">
<div><dt>Rooms open</dt><dd>{{.RoomsNow}}</dd><dd><a href="/" target="_blank" rel="noopener">The status page</a></dd></div>
{{if .HistoryOn}}<div><dt>Matches this week</dt><dd>{{.HSum.MatchesWeek}}</dd><dd><a href="#players">Players</a></dd></div>
<div><dt>Players</dt><dd>{{.HSum.Players}}</dd><dd><a href="#players">Who played what</a></dd></div>{{end}}
<div><dt>Games handed out</dt><dd>{{$n := 0}}{{range .Games}}{{$n = add $n (len .Files)}}{{end}}{{$n}}</dd><dd><a href="#games">Games</a></dd></div>
<div><dt>Version</dt><dd>{{.ServerVersion}}</dd>{{if and .UpdatesOn .Upd.Newer}}<dd><a href="#updates">{{.Upd.Latest}} is out</a></dd>{{end}}{{if not .Release}}<dd class="hint">A modified build: the MiSTers warn their players that it is not an official release.</dd>{{end}}</div>
</dl></div>
{{if .BSXOn}}<div class="win"><h3 class="disp">The broadcast</h3>
<dl class="facts">
<div><dt>Buildings</dt><dd>{{len .Rows}}</dd><dd><a href="#town">Edit the town</a></dd></div>
<div><dt>Articles</dt><dd>{{len .Articles}}</dd><dd>{{if .ArticlesOn}}<a href="#articles">Write one</a>{{end}}</dd></div>
<div><dt>News feeds</dt><dd>{{len .Feeds}}</dd><dd>{{if .NewsOn}}<a href="#news">Add a feed</a>{{end}}</dd></div>
<div><dt>What goes out</dt><dd>{{if eq .Town.Source "satdata"}}SatellaWave{{else}}This town{{end}}</dd><dd><a href="#town">Change</a></dd></div>
</dl></div>{{end}}
</div>
{{if .BSXOn}}<div class="grid2">
<div class="win"><h3 class="disp">On the air now</h3>
<p class="hint">The welcome message as it goes out, placeholders filled in:</p>
<div class="bsxbox"><canvas class="bsxmsg" data-text="{{.NowWelcome}}" width="232" height="56"></canvas></div>
<pre class="sr">{{.NowWelcome}}</pre>
{{if .NowRoom}}<p class="hint gap">The first building's message:</p><div class="bsxbox"><canvas class="bsxmsg" data-text="{{.NowRoom}}" width="232" height="56"></canvas></div>{{end}}
</div>
<div class="win"><h3 class="disp">How it fits together</h3>
<ol class="steps">
<li>The <b>town</b> is the BS-X map: give buildings a name, a message and a list.</li>
<li>A list is what a building offers: rooms to join, games, high scores, <b>articles</b>, a magazine, the daily paper or <b>news</b>.</li>
<li>Picking a line with a text downloads the viewer: text, pictures, slideshows.</li>
<li>Publish, then reload the <code>.bs</code> game on the MiSTer (or wait 30 s).</li>
</ol></div>
</div>{{end}}
</section>

{{if .BSXOn}}<section id="town">
<div class="sechead"><h2 class="disp">The BS-X town</h2><p>What MiSTers with a Satellaview (BS-X) game see.</p></div>
<nav class="tabs" role="tablist" aria-label="Town">
<a href="#town/welcome" data-tab="welcome" role="tab">Welcome</a>
<a href="#town/buildings" data-tab="buildings" role="tab">Buildings<span class="n">{{len .Rows}}</span></a>
<a href="#town/people" data-tab="people" role="tab">People</a>
</nav>
<form method="post" action="/admin/town" id="townform" class="stack">
<input type="hidden" name="csrf" value="{{.CSRF}}">
<div class="tabpanel" data-tab="welcome">
<div class="win">
<div class="grid2">
<div>
<span class="lab">Broadcast</span>
<div class="seg">
<label><input type="radio" name="source" value="town" {{if eq .Town.Source "town"}}checked{{end}}> This town</label>
<label><input type="radio" name="source" value="satdata" {{if eq .Town.Source "satdata"}}checked{{end}} {{if not .SatData}}disabled{{end}}> SatellaWave {{if not .SatData}}(import one first){{end}}</label>
</div>
<label for="welcome">Welcome message <span class="opt">{{.Max}} characters</span></label>
<textarea id="welcome" name="welcome" data-max="{{.Max}}" data-preview="pv" rows="4">{{.Town.Welcome}}</textarea>
<div class="count"></div><div class="bad-chars"></div>
<div class="row three">
<div class="f"><label>Season</label><select name="season">{{range $i, $s := .Seasons}}<option value="{{$i}}" {{if sel $i $.Town.Season}}selected{{end}}>{{$s}}</option>{{end}}</select></div>
<div class="f"><label>Month <span class="opt">the fountain</span></label><select name="month">{{range $i, $s := .Months}}<option value="{{$i}}" {{if sel $i $.Town.Month}}selected{{end}}>{{$s}}</option>{{end}}</select></div>
<div class="f"><label>Music <span class="opt">in the town</span></label><select name="music"><option value="0" {{if sel 0 $.Town.Music}}selected{{end}}>The usual tune</option><option value="3" {{if sel 3 $.Town.Music}}selected{{end}}>The other tune</option><option value="2" {{if sel 2 $.Town.Music}}selected{{end}}>Sound effects only</option><option value="1" {{if sel 1 $.Town.Music}}selected{{end}}>Silent</option></select></div>
</div>
</div>
<div>
<span class="lab">Preview</span>
<div class="bsxbox"><canvas class="bsxmsg" id="pvc" width="232" height="56"></canvas></div>
<div class="sr" id="pv"></div>
<div class="help">Roughly as the MiSTer shows it; the placeholders are filled in when it goes out.</div>
<p class="hint"><code>{rooms}</code> the open rooms ("Alex hosts F-Zero."), <code>{players}</code> the number of players, <code>{online}</code> the MiSTers in town now ("Alex and Bo are in town."), <code>{challenges}</code> and <code>{messages}</code> the challenge board, <code>{games}</code> the games this server hands out, <code>{scores}</code> and <code>{record}</code> the high scores, <code>{week}</code> the game of the week, <code>{ticker}</code> the news line (records, weeks and quizzes won, challenges), <code>{boss}</code> the boss event, <code>{radio}</code> what plays on the radio, <code>{programs}</code> the programs on now, {{if .MagsOn}}<code>{magazines}</code> the newest magazine on the shelf, {{end}}<code>{news}</code>, <code>{news:Name}</code> and <code>{latest}</code> the headlines{{if .MembersOn}}, <code>{me}</code> the player's own member card in a line{{end}}. The BS-X menus fold accents (å becomes a); the viewer shows them.</p>
</div>
</div>

<details class="fold"><summary>The news line <code>{ticker}</code>{{if .Ticker}} <span class="badge">{{len .Ticker}}</span>{{end}}</summary>
<p class="hint">What happened among the players in the last day, newest first; <code>{ticker}</code> shows the newest three. It fills by itself: new records, the game of the week won, a live quiz won, a challenge made.</p>
{{if .Ticker}}<pre class="log short">{{range .Ticker}}{{.}}
{{end}}</pre><div class="actions"><button class="danger small" form="tickerclear">Clear it</button></div>{{else}}<p class="empty">Nothing yet.</p>{{end}}</details>
</div>
<div class="win">
<label for="zone">The broadcast's time zone <span class="opt">the radio's and the programs' hours, and the time in the MiSTers' BS-X; empty: the server's own ({{.ZoneOwn}})</span></label>
<div class="field-row"><input id="zone" form="clockform" type="text" name="zone" value="{{.Zone}}" list="zones" placeholder="Europe/Stockholm" maxlength="64" autocomplete="off" spellcheck="false"><button form="clockform">Save</button></div>
<datalist id="zones"><option value="Europe/Stockholm"><option value="Europe/London"><option value="Europe/Berlin"><option value="Europe/Paris"><option value="Europe/Madrid"><option value="Europe/Helsinki"><option value="Europe/Moscow"><option value="America/New_York"><option value="America/Chicago"><option value="America/Denver"><option value="America/Los_Angeles"><option value="America/Sao_Paulo"><option value="Asia/Tokyo"><option value="Asia/Seoul"><option value="Asia/Shanghai"><option value="Asia/Kolkata"><option value="Australia/Sydney"><option value="Pacific/Auckland"><option value="UTC"></datalist>
<p class="help">The broadcast's clock now: {{.ServerTime}}.</p>
</div>
</div>
<div class="tabpanel" data-tab="buildings">
<div class="boxhead"><div><h3 class="disp">Buildings <span class="badge">{{len .Rows}}</span></h3>
<p class="hint">Each card is one building in the town: where it stands, the name on it, what it says when someone walks in, and what is inside. Changes go out when you publish.</p></div>
<button type="button" class="x" data-add="newbld">Add a building</button></div>
<div class="cards">
<div class="win card bld new" id="newbld"><input type="hidden" name="b{{.NewRow}}_present" value="1"><input type="hidden" name="b{{.NewRow}}_new" value="1">
<div class="head"><div class="ttl"><strong class="t" data-title data-empty="New building">New building</strong><span class="sub">give it a name or a message, then Publish</span></div><button type="button" class="plain small" data-cancel="newbld">Cancel</button></div>
<label>Where in the town</label><select name="b{{.NewRow}}_building">{{range $j, $n := .Buildings}}<option value="{{$j}}">{{$n}}</option>{{end}}</select>
<label>Name on the building <span class="opt">20 characters</span></label><input type="text" name="b{{.NewRow}}_name" data-max="20" placeholder="Netplay Center"><div class="count"></div><div class="bad-chars"></div>
<label>Message <span class="opt">shown inside, 60 characters as it goes out (the BIOS halts on longer ones; they are cut)</span></label><textarea name="b{{.NewRow}}_message" data-max="60" rows="3" placeholder="Join a room, or host one."></textarea><div class="count"></div><div class="bad-chars"></div>
<label>What is inside</label><select name="b{{.NewRow}}_list">{{range .Lists}}<option value="{{.Value}}">{{.Label}}</option>{{end}}</select>
<label>Face inside</label><select name="b{{.NewRow}}_face">{{range $j, $n := .Faces}}<option value="{{$j}}" {{if sel $j 16}}selected{{end}}>{{$n}}</option>{{end}}</select>
<div class="cardfoot"><label class="check"><input type="checkbox" name="b{{.NewRow}}_shop"> A shop</label></div>
</div>
{{range $i, $b := .Rows}}
<div class="win card bld"><input type="hidden" name="b{{$i}}_present" value="1">
<div class="head"><div class="ttl"><strong class="t" data-title data-empty="(no name)">{{if $b.Name}}{{$b.Name}}{{else}}(no name){{end}}</strong><span class="sub">{{range $j, $n := $.Buildings}}{{if sel $j $b.Building}}{{$n}}{{end}}{{end}}</span></div>{{if $b.Shop}}<span class="badge">Shop</span>{{end}}</div>
<label>Where in the town</label><select name="b{{$i}}_building" data-where>{{range $j, $n := $.Buildings}}<option value="{{$j}}" {{if sel $j $b.Building}}selected{{end}}>{{$n}}</option>{{end}}</select>
<label>Name on the building <span class="opt">20 characters</span></label><input type="text" name="b{{$i}}_name" value="{{$b.Name}}" data-max="20"><div class="count"></div><div class="bad-chars"></div>
<label>Message <span class="opt">shown inside, 60 characters as it goes out (the BIOS halts on longer ones; they are cut)</span></label><textarea name="b{{$i}}_message" data-max="60" rows="3">{{$b.Message}}</textarea><div class="count"></div><div class="bad-chars"></div>
<label>What is inside</label><select name="b{{$i}}_list">{{range $.Lists}}<option value="{{.Value}}" {{if eq .Value $b.List}}selected{{end}}>{{.Label}}</option>{{end}}</select>
<label>Face inside</label><select name="b{{$i}}_face">{{range $j, $n := $.Faces}}<option value="{{$j}}" {{if sel $j $b.Face}}selected{{end}}>{{$n}}</option>{{end}}</select>
<div class="cardfoot"><label class="check"><input type="checkbox" name="b{{$i}}_shop" {{if $b.Shop}}checked{{end}}> A shop</label><label class="rm"><input type="checkbox" name="b{{$i}}_remove"> Remove</label></div>
<div class="rmnote">This building goes when you publish (untick Remove to keep it).</div>
</div>
{{end}}
</div>
</div>
<div class="tabpanel" data-tab="people">
<div class="win"><h3 class="disp">People in the town</h3>
<p class="hint">Who is out in the town. Changes go out when you publish.</p>
<label class="check"><input type="checkbox" name="people_online" {{if .PeopleOnline}}checked{{end}}> As many of them as MiSTers are in town now (the first ones ticked)</label>
<div class="people">
{{range $i, $p := .People}}<label class="check"><input type="checkbox" name="people" value="{{$i}}" {{if index $.PeopleOn $i}}checked{{end}}> {{$p}}</label>{{end}}
</div></div>
</div>
<div class="dock"><button>Publish</button><button class="b" type="submit" form="undoform">Undo the last publish</button><span class="dirty">Unsaved changes</span></div>
</form>
<form method="post" action="/admin/clock" id="clockform"><input type="hidden" name="csrf" value="{{.CSRF}}"></form>
<form method="post" action="/admin/undo" id="undoform"><input type="hidden" name="csrf" value="{{.CSRF}}"></form>
<form method="post" action="/admin/ticker/clear" id="tickerclear"><input type="hidden" name="csrf" value="{{.CSRF}}"></form>
</section>{{end}}

{{if .BSXOn}}<section id="schedule">
<div class="sechead"><h2 class="disp">Schedule</h2><p>The town's week as the players see it in a building with the list <em>Schedule</em>: what is on now, then day by day. Each thing's hours are set in its own section.</p></div>
<form method="post" action="/admin/schedule/page" class="win">
<input type="hidden" name="csrf" value="{{.CSRF}}">
<label class="check"><input type="checkbox" name="public" value="on" {{if .SchedPublic}}checked{{end}}> A page of its own for everyone with the server's address</label>
<p class="help">{{if .SchedPublic}}At <a href="/schedule">/schedule</a>{{else}}At <code>/schedule</code>{{end}}, linked from the status page. Off: the week shows only here and in the town.</p>
<div class="actions"><button>Save</button></div>
</form>
{{.SchedHTML}}
</section>{{end}}
{{if .ArticlesOn}}<section id="articles">
<div class="sechead"><h2 class="disp">Articles and slideshows</h2><p>Text and pictures for the town. Put a building's list on <em>Articles</em>, a <em>Magazine</em> or the <em>Daily paper</em> under Town.</p></div>
<nav class="tabs" role="tablist" aria-label="Articles">
<a href="#articles/write" data-tab="write" role="tab">Write</a>
<a href="#articles/published" data-tab="published" role="tab">Published<span class="n">{{len .Articles}}</span></a>
</nav>
<div class="tabpanel" data-tab="write">
<div class="split">
<form method="post" action="/admin/articles/save" enctype="multipart/form-data" class="win art" data-date="today">
<input type="hidden" name="csrf" value="{{.CSRF}}">
<h3 class="disp">New article</h3>
<div class="row">
<div class="f"><label>Title</label><input type="text" name="title" maxlength="80" data-v="title" placeholder="Winter tournament 2027"></div>
<div class="f"><label>Category <span class="opt">optional</span></label><input type="text" name="category" maxlength="30" data-v="category" placeholder="News"></div>
</div>
<div class="help">Each category can also be a magazine of its own.</div>
<label>Text</label><textarea name="text" rows="9" maxlength="6000" data-v="text" placeholder="Write here. An empty line starts a new paragraph."></textarea>
<div class="row">
<div class="f"><label>Pictures <span class="opt">JPEG or PNG, up to 30</span></label><input type="file" name="pictures" multiple accept="image/jpeg,image/png" data-v="files"></div>
<div class="f"><label>Captions <span class="opt">one line each</span></label><textarea name="captions" rows="1" data-v="captions" class="one" placeholder="One per picture"></textarea></div>
</div>
<div class="row three">
<div class="f"><label>Show as</label><select name="show" data-v="show"><option value="">Article</option><option value="slides">Slideshow</option></select></div>
<div class="f"><label>Seconds</label><input type="text" name="seconds" value="6" maxlength="2" inputmode="numeric" data-v="seconds"></div>
<div class="f"><label>Transition</label><select name="transition"><option value="0">Fade</option><option value="1">Mosaic</option><option value="2">Cut</option></select></div>
</div>
<div class="help">An article shows its text with the first picture above it (Y: all pictures); a slideshow shows the pictures first. Seconds 0: the player turns them.</div>
<div class="checks"><label class="check"><input type="checkbox" name="colours" value="1"> Own colours</label></div>
<div class="cols" hidden>{{$c := defcol}}
<div class="row four">
<div class="f"><label>Background</label><input type="color" name="col_bg" value="{{$c.BG}}" data-v="col_bg"></div>
<div class="f"><label>Text</label><input type="color" name="col_text" value="{{$c.Text}}" data-v="col_text"></div>
<div class="f"><label>Header</label><input type="color" name="col_head" value="{{$c.Head}}" data-v="col_head"></div>
<div class="f"><label>Footer</label><input type="color" name="col_foot" value="{{$c.Foot}}" data-v="col_foot"></div>
</div>
<div class="help">The header colours the band at the top and the headings. The SNES has 32 steps a channel: the preview shows the colours as they will be.</div>
<p class="contrast" hidden></p>
</div>
<div class="dock"><button class="x">Add the article</button><button class="plain" name="draft" value="1">Save as draft</button></div>
</form>
<div class="screen"><div class="tv"><canvas width="256" height="224" class="snes"></canvas>
<div class="cap"><span>The MiSTer's screen, live (pictures get their 105 colours when saved)</span><span class="pads"><button type="button" class="plain small" data-pv="up" title="Scroll up">Up</button><button type="button" class="plain small" data-pv="down" title="Scroll down">Down</button><button type="button" class="y small" data-pv="y">Pictures</button></span></div></div></div>
</div>

</div>
<div class="tabpanel" data-tab="published">
<div class="alist">
{{range $a := .Articles}}<div class="win card">
<details>
<summary>{{if $a.Pics}}<img src="/admin/articles/picture?id={{(index $a.Pics 0).ID}}&amp;size=s" alt="">{{else}}<span class="noimg">Text</span>{{end}}
<span><span class="t">{{$a.Title}}</span><br><span class="meta">{{if $a.Category}}<span class="badge">{{$a.Category}}</span> &middot; {{end}}{{if $a.Draft}}<span class="badge yel">Draft</span> &middot; {{end}}{{if eq $a.Show "slides"}}<span class="badge red">Slideshow</span> &middot; {{end}}{{len $a.Pics}} {{if eq (len $a.Pics) 1}}picture{{else}}pictures{{end}} &middot; {{$a.Date}}</span></span>
<span class="edit">Edit</span></summary>
<div class="split">
<form method="post" action="/admin/articles/save" enctype="multipart/form-data" class="art" data-date="{{$a.Date}}">
<input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="id" value="{{$a.ID}}">
<div class="row"><div class="f"><label>Title</label><input type="text" name="title" maxlength="80" value="{{$a.Title}}" data-v="title"></div>
<div class="f"><label>Category <span class="opt">optional</span></label><input type="text" name="category" maxlength="30" value="{{$a.Category}}" data-v="category"></div></div>
<label>Text</label><textarea name="text" rows="8" maxlength="6000" data-v="text">{{$a.Text}}</textarea>
<div class="row three"><div class="f"><label>Show as</label><select name="show" data-v="show"><option value="" {{if eq $a.Show ""}}selected{{end}}>Article</option><option value="slides" {{if eq $a.Show "slides"}}selected{{end}}>Slideshow</option></select></div>
<div class="f"><label>Seconds</label><input type="text" name="seconds" value="{{$a.Seconds}}" maxlength="2" inputmode="numeric" data-v="seconds"></div>
<div class="f"><label>Transition</label><select name="transition"><option value="0" {{if sel $a.Transition 0}}selected{{end}}>Fade</option><option value="1" {{if sel $a.Transition 1}}selected{{end}}>Mosaic</option><option value="2" {{if sel $a.Transition 2}}selected{{end}}>Cut</option></select></div></div>
<div class="checks"><label class="check"><input type="checkbox" name="colours" value="1"{{if $a.Colours}} checked{{end}}> Own colours</label></div>
<div class="cols"{{if not $a.Colours}} hidden{{end}}>{{$c := $a.Col}}
<div class="row four">
<div class="f"><label>Background</label><input type="color" name="col_bg" value="{{$c.BG}}" data-v="col_bg"></div>
<div class="f"><label>Text</label><input type="color" name="col_text" value="{{$c.Text}}" data-v="col_text"></div>
<div class="f"><label>Header</label><input type="color" name="col_head" value="{{$c.Head}}" data-v="col_head"></div>
<div class="f"><label>Footer</label><input type="color" name="col_foot" value="{{$c.Foot}}" data-v="col_foot"></div>
</div>
<div class="help">The header colours the band at the top and the headings. The SNES has 32 steps a channel: the preview shows the colours as they will be.</div>
<p class="contrast" hidden></p>
</div>
{{if $a.Pics}}<div class="thumbs">{{range $p := $a.Pics}}<div class="thumb" data-lead="/admin/articles/picture?id={{$p.ID}}&amp;size=a" data-slide="/admin/articles/picture?id={{$p.ID}}&amp;size=s">
<img src="/admin/articles/picture?id={{$p.ID}}&amp;size=s" alt="Picture {{$p.N}}" loading="lazy">
<div class="row"><div class="f"><label>Caption</label><input type="text" name="cap_{{$p.ID}}" maxlength="56" value="{{$p.Caption}}" data-v="cap"></div>
<div class="f"><label>Place</label><input type="text" name="ord_{{$p.ID}}" value="{{$p.N}}" maxlength="2" inputmode="numeric"></div></div>
<label class="check"><input type="checkbox" name="del_{{$p.ID}}"> Remove</label></div>{{end}}</div>{{end}}
<div class="row"><div class="f"><label>Add pictures</label><input type="file" name="pictures" multiple accept="image/jpeg,image/png" data-v="files"></div>
<div class="f"><label>Captions <span class="opt">one line each</span></label><textarea name="captions" rows="1" data-v="captions" class="one"></textarea></div></div>
<details class="fold"><summary>The text as the MiSTer wraps it (28 characters a line)</summary><pre class="log">{{$a.Preview}}</pre></details>
<div class="actions"><button>Save</button></div>
</form>
<div class="screen"><div class="tv"><canvas width="256" height="224" class="snes"></canvas>
<div class="cap"><span>As the MiSTer shows it</span><span class="pads"><button type="button" class="plain small" data-pv="up" title="Scroll up">Up</button><button type="button" class="plain small" data-pv="down" title="Scroll down">Down</button><button type="button" class="y small" data-pv="y">Pictures</button></span></div></div>
<div class="actions">
<form method="post" action="/admin/articles/publish"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="id" value="{{$a.ID}}">{{if $a.Draft}}<button class="y small">Publish</button>{{else}}<input type="hidden" name="draft" value="1"><button class="plain small">Unpublish (keep it)</button>{{end}}</form>
<form method="post" action="/admin/articles/remove" onsubmit="return confirm('Remove this for good?')"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="id" value="{{$a.ID}}"><button class="danger small">Remove</button></form></div></div>
</div></details></div>
{{else}}<p class="empty">No articles yet: write the first one under <a href="#articles/write">Write</a>.</p>{{end}}
</div>
</div>
</section>{{end}}

{{if .PollsOn}}<section id="polls">
<div class="sechead"><h2 class="disp">Polls and quizzes</h2><p>Questions for the town, answered with the controller's A, B, X and Y. Put a building's list on <em>Polls and quizzes</em> under Town; the results go out with the next broadcast.</p></div>
<div class="win live" id="livebox" {{if not .Live.On}}hidden{{end}}>
<div class="head"><span class="livetag">Live quiz</span><h3 class="disp" id="lv-title">{{.Live.Title}}</h3>
<form method="post" action="/admin/polls/stoplive" class="end" onsubmit="return confirm('Stop the live quiz?')"><input type="hidden" name="csrf" value="{{.CSRF}}"><button class="danger small">Stop</button></form></div>
<div class="livegrid">
<div><div class="k">Now</div><div class="v" id="lv-state">{{.Live.State}}</div></div>
<div><div class="k">Question</div><div class="v"><span id="lv-q">{{.Live.Question}}</span>/<span id="lv-of">{{.Live.Of}}</span></div></div>
<div><div class="k">Seconds left</div><div class="v" id="lv-left">{{.Live.Left}}</div></div>
<div><div class="k">Players</div><div class="v" id="lv-players">{{.Live.Players}}</div></div>
</div>
<ol class="top5" id="lv-rank">{{range .Live.Ranking}}<li>{{.Name}}<b>{{.Points}}</b></li>{{end}}</ol>
<div class="help">Starts {{.Live.Start}}. Players join by downloading "LIVE: {{.Live.Title}}" from the town's list of polls; their names come from <code>name=</code> in netplay.ini.</div>
</div>
<nav class="tabs" role="tablist" aria-label="Polls">
<a href="#polls/ask" data-tab="ask" role="tab">Ask</a>
<a href="#polls/published" data-tab="published" role="tab">Published<span class="n">{{len .Polls}}</span></a>
<a href="#polls/board" data-tab="board" role="tab">Challenge board</a>
</nav>
<div class="tabpanel" data-tab="ask">
<div class="split">
<form method="post" action="/admin/polls/save" class="win poll">
<input type="hidden" name="csrf" value="{{.CSRF}}">
<h3 class="disp">New poll or quiz</h3>
<div class="row">
<div class="f"><span class="lab">Kind</span><div class="seg"><label><input type="radio" name="kind" value="poll" checked> Poll</label><label><input type="radio" name="kind" value="quiz"> Quiz</label></div></div>
<div class="f"><label>Title</label><input type="text" name="title" maxlength="40" data-v="title" placeholder="Best SNES game"></div>
</div>
<label>Questions and answers</label>
<textarea name="questions" rows="11" data-v="questions" placeholder="Which game should we play on Friday?&#10;Super Mario Kart&#10;F-Zero&#10;Street Fighter II&#10;Bomberman"></textarea>
<div class="help">The question on the first line, then 2 to 4 answers, one a line (26 characters each): they go on A, B, X and Y. A quiz has up to 15 questions with an empty line between them, and a <code>*</code> before each right answer.</div>
<div class="dock"><button class="x">Add</button><button class="plain" name="draft" value="1">Save as draft</button></div>
</form>
<div class="screen"><div class="tv"><canvas width="256" height="224" class="snes"></canvas>
<div class="cap"><span>The MiSTer's screen, live</span><span class="pads"><button type="button" class="plain small" data-pv="up" title="The question before">Up</button><button type="button" class="plain small" data-pv="down" title="The next question">Down</button><button type="button" class="y small" data-pv="y">Answer</button></span></div></div></div>
</div>
</div>
<div class="tabpanel" data-tab="published">
{{range $p := .Polls}}<div class="win card">
<div class="head"><span class="ttl"><b class="t">{{$p.Title}}</b><span class="sub">{{if eq $p.Kind "quiz"}}{{len $p.Questions}} questions{{else}}{{(index $p.Questions 0).Text}}{{end}} &middot; {{$p.Date}}</span></span>{{if $p.Draft}}<span class="badge">Draft</span>{{end}}<span class="badge {{if eq $p.Kind "quiz"}}red{{end}}">{{if eq $p.Kind "quiz"}}Quiz &middot; {{$p.Total}} {{if eq $p.Total 1}}player{{else}}players{{end}}{{else}}Poll &middot; {{$p.Total}} {{if eq $p.Total 1}}vote{{else}}votes{{end}}{{end}}</span></div>
{{if eq $p.Kind "poll"}}<div class="bars">{{range $i, $a := (index $p.Questions 0).Answers}}<div class="bar"><i class="kk k{{$i}}">{{key $i}}</i><span class="lbl">{{$a}}</span><span class="track"><span class="fill k{{$i}}" style="width:{{index $p.Pct $i}}%"></span></span><span class="num">{{index $p.Counts $i}} &middot; {{index $p.Pct $i}}%</span></div>{{end}}</div>
{{else}}{{if $p.Top}}<ol class="top5">{{range $i, $t := $p.Top}}{{if lt $i 10}}<li>{{$t.Name}}<b>{{$t.Score}}/{{len $p.Questions}}</b></li>{{end}}{{end}}</ol>{{else}}<p class="empty">Nobody has played it yet.</p>{{end}}{{end}}
{{if eq $p.Kind "quiz"}}<form method="post" action="/admin/polls/live" class="golive">
<input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="id" value="{{$p.ID}}">
<div class="f"><label>Start in <span class="opt">minutes</span></label><input type="text" name="minutes" value="0" maxlength="3" inputmode="numeric"></div>
<div class="f"><label>Seconds <span class="opt">a question</span></label><input type="text" name="seconds" value="15" maxlength="2" inputmode="numeric"></div>
<button>Go live</button>
</form>{{end}}
<details class="fold"><summary>Edit</summary>
<form method="post" action="/admin/polls/save" class="poll">
<input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="id" value="{{$p.ID}}">
<div class="row"><div class="f"><span class="lab">Kind</span><div class="seg"><label><input type="radio" name="kind" value="poll" {{if eq $p.Kind "poll"}}checked{{end}}> Poll</label><label><input type="radio" name="kind" value="quiz" {{if eq $p.Kind "quiz"}}checked{{end}}> Quiz</label></div></div>
<div class="f"><label>Title</label><input type="text" name="title" maxlength="40" value="{{$p.Title}}"></div></div>
<label>Questions and answers</label><textarea name="questions" rows="8">{{$p.Text}}</textarea>
<div class="help">Changed questions start the votes again.</div>
<div class="actions"><button>Save</button></div>
</form>
<div class="actions">
<form method="post" action="/admin/polls/publish"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="id" value="{{$p.ID}}">{{if $p.Draft}}<button class="y small">Publish</button>{{else}}<input type="hidden" name="draft" value="1"><button class="plain small">Unpublish (keep it)</button>{{end}}</form>
<form method="post" action="/admin/polls/reset" onsubmit="return confirm('Start the votes again?')"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="id" value="{{$p.ID}}"><button class="b small">Start the votes again</button></form>
<form method="post" action="/admin/polls/remove" onsubmit="return confirm('Remove this?')"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="id" value="{{$p.ID}}"><button class="danger small">Remove</button></form>
</div></details>
</div>
{{else}}<p class="empty">No polls or quizzes yet.</p>{{end}}
</div>
<div class="tabpanel" data-tab="board">
<div class="win"><h3 class="disp">Challenge board</h3>
<p class="hint">Players make challenges (a game and a time), say "I'm in" and post fixed phrases from a building with the list <em>Challenge board</em>; in texts <code>{challenges}</code> and <code>{messages}</code>. Challenges go 30 minutes after their time, messages after a day.</p>
<div class="grid2"><div><span class="lab">Challenges</span>{{if .Challenges}}<table>{{range .Challenges}}<tr><td>{{.Line}}<br><span class="hint">{{.Who}}</span></td><td class="right"><form method="post" action="/admin/board/remove"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="n" value="{{.N}}"><button class="danger small">Remove</button></form></td></tr>{{end}}</table>{{else}}<p class="empty">None.</p>{{end}}</div>
<div><span class="lab">Messages</span>{{if .Messages}}<pre class="log short">{{range .Messages}}{{.}}
{{end}}</pre><form method="post" action="/admin/board/clear" class="actions"><input type="hidden" name="csrf" value="{{.CSRF}}"><button class="danger small">Clear the messages</button></form>{{else}}<p class="empty">None.</p>{{end}}</div></div></div>
</div>
</section>{{end}}

{{if .RadioOn}}<section id="radio">
<div class="sechead"><h2 class="disp">Radio</h2><p>Each station plays its list round and round on one clock: everybody who tunes in hears the same. Untick a song to skip it without taking it off. Put a building's list on <em>Radio</em>; the MiSTer plays it through the core's MSU-1, over the town's own music. In texts <code>{radio}</code>. MP3 files; songs you may play to others.</p></div>
{{with .RadioQueue}}{{if or .Now .Recent}}<div class="radioqueue" id="radioqueue"{{if .Now}} data-poll="1"{{end}}>
<p><b>Made into MP3 in the background:</b> <span id="rq-now">{{if .Now}}{{.Now}}, {{if ge .Pct 0}}{{.Pct}} % ({{.Progress}}){{else}}{{.Progress}}{{end}}{{if .Waiting}}, {{.Waiting}} more waiting{{end}}{{else}}nothing waiting{{end}}</span></p>
{{if .Now}}<div class="rqbar"{{if lt .Pct 0}} hidden{{end}}><div id="rq-bar" style="width:{{if ge .Pct 0}}{{.Pct}}{{else}}0{{end}}%"></div></div>{{end}}
{{if .Recent}}<ul class="hint list">{{range .Recent}}<li>{{.}}</li>{{end}}</ul>{{end}}</div>{{end}}{{end}}
<nav class="tabs" role="tablist" aria-label="Radio">
<a href="#radio/stations" data-tab="stations" role="tab">Stations<span class="n">{{len .Radio}}</span></a>
<a href="#radio/library" data-tab="library" role="tab">Library<span class="n">{{len .RadioLib}}</span></a>
</nav>
<div class="tabpanel" data-tab="stations">
<div class="grid2 even radiotop">
<form method="post" action="/admin/radio/look" class="win"><input type="hidden" name="csrf" value="{{.CSRF}}">
<label for="radiolook">In the town</label>
<div class="field-row"><select id="radiolook" name="look"><option value="player"{{if not .RadioPlain}} selected{{end}}>Its own program: clock, spectrum, playlist, tracker</option><option value="plain"{{if .RadioPlain}} selected{{end}}>A plain page with the stations</option></select>
<button>Save</button></div></form>
{{if lt (len .Radio) 8}}<form method="post" action="/admin/radio/station" class="win" data-newch="radio"><input type="hidden" name="csrf" value="{{.CSRF}}">
<label for="newstation">{{if .Radio}}Another station{{else}}The first station{{end}}</label>
<div class="field-row"><input id="newstation" type="text" name="name" maxlength="24" placeholder="Netplay FM" required><button class="x">Put it on the air</button></div></form>{{end}}
</div>
{{if .Radio}}<div class="chbar" data-for="radio"><button type="button" class="plain small chnav" data-dir="-1" hidden>Previous</button><div class="chstrip" role="tablist" aria-label="Stations">{{range $st := .Radio}}<button type="button" role="tab" class="chtab" data-ch="{{$st.ID}}">{{$st.Name}}<span class="n">{{len $st.Tracks}}</span></button>{{end}}</div><button type="button" class="plain small chnav" data-dir="1" hidden>Next</button></div>{{end}}
{{range $st := .Radio}}<div class="win radio" data-chpanel="{{$st.ID}}">
<div class="head"><h3 class="disp">{{$st.Name}}</h3><span class="meta">{{$st.NOn}} of {{len $st.Tracks}} on · {{$st.On}}</span>
<form method="post" action="/admin/radio/track" class="end"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="st" value="{{$st.ID}}"><input type="hidden" name="i" value="0">
<label class="check"><input type="checkbox" {{if $st.Shuffle}}checked{{end}} onchange="this.form.querySelector('[name=do]').value=this.checked?'shuffle':'inorder';this.form.requestSubmit()"> Shuffle</label><input type="hidden" name="do" value=""></form>
<details class="fold"><summary>Rename or remove</summary>
<div class="actions"><form method="post" action="/admin/radio/rename" class="inline"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="st" value="{{$st.ID}}"><input type="text" name="name" value="{{$st.Name}}" maxlength="24" aria-label="The station's name"><button class="plain small">Rename</button></form>
<form method="post" action="/admin/radio/remove" onsubmit="return confirm('Remove this station? Its songs stay in the library.')"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="st" value="{{$st.ID}}"><button class="danger small">Remove the station</button></form></div></details></div>
<details class="fold hours"><summary>On the air: <b>{{$st.Status}}</b></summary>
<form method="post" action="/admin/radio/hours"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="st" value="{{$st.ID}}">
<div class="checks"><label class="check"><input type="radio" name="mode" value="always" {{if not $st.Timed}}checked{{end}}> Always (24/7)</label><label class="check"><input type="radio" name="mode" value="times" {{if $st.Timed}}checked{{end}}> At these times</label></div>
<table class="hoursgrid"><tr class="hint"><th>Mo</th><th>Tu</th><th>We</th><th>Th</th><th>Fr</th><th>Sa</th><th>Su</th><th>From</th><th>To</th></tr>
{{range $h := $st.Hours}}<tr>{{range $d, $on := $h.Days}}<td><label class="day"><input type="checkbox" name="days_{{$h.N}}" value="{{$d}}" {{if $on}}checked{{end}}><span></span></label></td>{{end}}
<td><input type="time" name="from_{{$h.N}}" value="{{$h.From}}"></td><td><input type="time" name="to_{{$h.N}}" value="{{$h.To}}"></td></tr>{{end}}</table>
<p class="hint">The broadcast's clock (its zone under <a href="#town">Town</a>). An end at or before the start runs past midnight (22:00 to 02:00). Each time starts the list from its first song; a row with no days is left out.</p>
<div class="actions"><button class="a">Save the times</button></div></form></details>
<div class="addsongs"><form method="post" action="/admin/radio/upload" enctype="multipart/form-data" class="drop"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="st" value="{{$st.ID}}">
<span class="lab">New songs</span><label class="dropzone"><input type="file" name="songs" accept="{{$.RadioAccept}}" multiple onchange="if(this.files.length){this.closest('form').classList.add('busy');this.form.requestSubmit()}"><b>Drop files here or click</b><span>MP3{{if $.RadioFormats}}, {{$.RadioFormats}}{{end}}. MP3s and music modules go on at once, other formats when they are made.</span><em>Uploading...</em></label></form>
{{if $st.Missing}}<form method="post" action="/admin/radio/add" class="libadd"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="st" value="{{$st.ID}}">
<span class="lab">From the library</span><div class="libbox"><div class="libpick">{{range $st.Missing}}<label class="check"><input type="checkbox" name="file" value="{{.File}}"> {{.Title}}{{if .Artist}} <span class="hint">{{.Artist}}</span>{{end}} <span class="hint">{{.Time}}</span></label>{{end}}</div>
<div class="libfoot"><button class="x small">Add the ticked</button></div></div></form>{{end}}</div>
<div class="airline" data-airline="{{$st.ID}}"{{if not $st.Now}} hidden{{end}}><span class="lbl">Playing</span> <b class="oa-now">{{$st.Now}}</b> <span class="hint oa-time">{{$st.Elapsed}}</span></div>
<div class="meter" data-airbar="{{$st.ID}}"{{if not $st.Now}} hidden{{end}}><div style="width:{{$st.Pct}}%"></div></div>
{{if $st.Tracks}}<div class="actions tight">
<form method="post" action="/admin/radio/track"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="st" value="{{$st.ID}}"><input type="hidden" name="i" value="0"><button class="plain small" name="do" value="allon">Tick all</button><button class="plain small" name="do" value="alloff">Untick all</button></form><div class="lpbar" data-for="pl-{{$st.ID}}"></div></div>
<table class="playlist" data-st="{{$st.ID}}" data-pager="pl-{{$st.ID}}">{{range $t := $st.Tracks}}<tr class="{{if $t.Off}}off{{end}}{{if $t.Playing}} playing{{end}}">
<td class="c-check"><form method="post" action="/admin/radio/track"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="st" value="{{$st.ID}}"><input type="hidden" name="i" value="{{$t.I}}"><input type="hidden" name="do" value=""><input type="checkbox" title="In the round" {{if not $t.Off}}checked{{end}} onchange="this.form.querySelector('[name=do]').value=this.checked?'on':'off';this.form.requestSubmit()"></form></td>
<td class="c-num">{{if $t.Playing}}<span class="now">Now</span>{{else}}{{add $t.I 1}}{{end}}</td>
<td><b class="t">{{$t.Title}}</b>{{if $t.Artist}}<br><span class="hint">{{$t.Artist}}</span>{{end}}</td><td class="right hint">{{$t.Time}}</td>
<td class="right"><form method="post" action="/admin/radio/track" class="btns"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="st" value="{{$st.ID}}"><input type="hidden" name="i" value="{{$t.I}}"><button class="plain small" name="do" value="up" title="Earlier in the list">Up</button><button class="plain small" name="do" value="down" title="Later in the list">Down</button><button class="plain small" name="do" value="remove" title="Off the list (it stays in the library)">Remove</button></form></td></tr>{{end}}</table>
{{else}}<p class="empty">No songs on this station yet: drop songs above or add them from the library.</p>{{end}}
</div>{{end}}
</div>
<div class="tabpanel" data-tab="library">
<div class="win"><h3 class="disp">Library <span class="badge">{{len .RadioLib}}</span></h3>
<p class="hint">Every song uploaded. Fix a title or artist here (it changes on every station); deleting a song takes it off every station.</p>
<p class="hint">Other formats become MP3 when they are added{{if .RadioFormats}}: this server takes {{.RadioFormats}}{{end}}. A module's name and a SID's name and author become the title; a SID plays 3 minutes of its main tune. Modules and WAV need nothing installed: the server converts them itself.{{if .RadioSlow}} {{.RadioSlow}}{{end}}{{if .RadioNoTools}} Missing here: {{.RadioNoTools}}. On a Raspberry Pi or Debian: <code>sudo apt install openmpt123 sidplayfp lame ffmpeg</code>; on Windows: put openmpt123.exe, sidplayfp.exe and lame.exe (or ffmpeg.exe) in the server's folder, then restart the server.{{end}}</p>
<form method="post" action="/admin/radio/upload" enctype="multipart/form-data" class="drop"><input type="hidden" name="csrf" value="{{.CSRF}}"><input type="hidden" name="st" value="0">
<label class="dropzone"><input type="file" name="songs" accept="{{.RadioAccept}}" multiple onchange="if(this.files.length){this.closest('form').classList.add('busy');this.form.requestSubmit()}"><b>Add to the library</b><span>Drop MP3{{if .RadioFormats}}, {{.RadioFormats}}{{end}} files here or click</span><em>Uploading...</em></label></form>
{{if .RadioLib}}<div class="lpbar solo" data-for="lib"></div><table data-pager="lib">{{range .RadioLib}}<tr><td colspan="2"><form method="post" action="/admin/radio/song" class="songedit"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="file" value="{{.File}}">
<input type="text" name="title" value="{{.Title}}" maxlength="60" aria-label="Title"><input type="text" name="artist" value="{{.Artist}}" maxlength="60" placeholder="Artist" aria-label="Artist">
<span class="hint nowrap">{{.Time}}</span><span class="hint where">{{.Where}}</span>
<button class="plain small" name="do" value="save">Save</button><button class="danger small" name="do" value="delete" onclick="return confirm('Delete this song from the library and every station?')">Delete</button></form></td></tr>{{end}}</table>{{else}}<p class="empty">No songs yet.</p>{{end}}
</div>
</div>
</section>{{end}}

{{if .ProgramsOn}}<section id="programs">
<div class="sechead"><h2 class="disp">Programs</h2><p>The broadcast list: Satellaview games (<code>.bs</code>) and SNES games with MSU-1 (their <code>.msu</code> and <code>.pcm</code> files), for one player. Put a building's list on <em>Programs</em>: it shows what is on now, to download and start, and what comes later. The MiSTer plays a program straight from the broadcast, in its memory: nothing goes on its SD card (<code>bsx_keep=on</code> in its <code>netplay.ini</code> keeps them in <code>Programs</code> there). Only games you own; this list is for your own server.</p></div>
<nav class="tabs" role="tablist" aria-label="Programs">
<a href="#programs/list" data-tab="list" role="tab">Programs<span class="n">{{len .Programs}}</span></a>
<a href="#programs/tv" data-tab="tv" role="tab">TV schedule<span class="n">{{len .TV.Channels}}</span></a>
</nav>
<p class="hint">Times follow the broadcast's clock (its zone is set under <a href="#town">Town</a>): now {{.ServerTime}}.</p>
<div class="tabpanel" data-tab="list">
<div class="win">{{if .Programs}}<table class="proglist">
<tr><th>Program</th><th>Kind</th><th class="right">Size</th><th>On the air</th></tr>
{{range $p := .Programs}}<tr class="{{if $p.Off}}off{{end}}"><td><b>{{if $p.Title}}{{$p.Title}}{{else}}{{$p.Folder}}{{end}}</b>{{if $p.Title}}<br><span class="hint">{{$p.Folder}}</span>{{end}}</td>
<td>{{$p.Kind}}{{if eq $p.Tracks 1}}, 1 track{{else if $p.Tracks}}, {{$p.Tracks}} tracks{{end}}</td><td class="right">{{$p.Size}}</td><td>{{$p.Status}}</td></tr>
<tr class="progedit"><td colspan="4"><details class="progfold"><summary>Title and times</summary>
<form method="post" action="/admin/programs/save"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="folder" value="{{$p.Folder}}">
<label for="pt-{{$p.ID}}">Title in the town</label><input id="pt-{{$p.ID}}" type="text" name="title" value="{{$p.Title}}" maxlength="60" placeholder="{{$p.Folder}}">
<div class="checks"><label class="check"><input type="radio" name="mode" value="always" {{if and (not $p.Timed) (not $p.Sched)}}checked{{end}}> Always</label><label class="check"><input type="radio" name="mode" value="times" {{if $p.Timed}}checked{{end}}> At these times</label><label class="check"><input type="radio" name="mode" value="sched" {{if $p.Sched}}checked{{end}}> Only when a channel has it</label><label class="check"><input type="checkbox" name="off" value="1" {{if $p.Off}}checked{{end}}> Off the list</label></div>
<table class="hoursgrid"><tr class="hint"><th>Mo</th><th>Tu</th><th>We</th><th>Th</th><th>Fr</th><th>Sa</th><th>Su</th><th>From</th><th>To</th></tr>
{{range $h := $p.Hours}}<tr>{{range $d, $on := $h.Days}}<td><label class="day"><input type="checkbox" name="days_{{$h.N}}" value="{{$d}}" {{if $on}}checked{{end}}><span></span></label></td>{{end}}
<td><input type="time" name="from_{{$h.N}}" value="{{$h.From}}"></td><td><input type="time" name="to_{{$h.N}}" value="{{$h.To}}"></td></tr>{{end}}</table>
<p class="hint">An end at or before the start runs past midnight. A channel's <a href="#programs/tv">TV schedule</a> puts it on at its times too. A MiSTer that began a download before the end gets it whole (up to three hours after).</p>
<div class="actions"><button class="a">Save</button></div></form>
<form method="post" action="/admin/programs/remove" onsubmit="return confirm('Remove this program and delete its files on the server?')" class="actions"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="folder" value="{{$p.Folder}}"><button class="danger small">Remove the program and its files</button></form>
</details></td></tr>{{end}}</table>
{{else}}<p class="empty">No programs yet.</p>{{end}}</div>
<form method="post" action="/admin/programs/upload" enctype="multipart/form-data" class="win"><input type="hidden" name="csrf" value="{{.CSRF}}">
<h3 class="disp">Add a program</h3>
<label for="progfiles">Files</label>
<input id="progfiles" type="file" name="files" multiple accept=".bs,.sfc,.smc,.msu,.pcm">
<p class="help">A game file (<code>.bs</code>, <code>.sfc</code> or <code>.smc</code>) starts a new program, with its <code>.msu</code> and <code>.pcm</code> files if it has them; MSU-1 files alone go to the program picked here. At most 64 MB at a time.</p>
{{if .Programs}}<label for="progto">MSU-1 files alone go to</label><select id="progto" name="folder"><option value="">(a new program needs its game file)</option>{{range $p := .Programs}}<option value="{{$p.Folder}}">{{$p.Folder}}</option>{{end}}</select>{{end}}
<div class="actions"><button class="x">Upload</button></div></form>
<p class="hint">Larger sets (an MSU-1 game is often 1 to 3 GB): copy the program's folder, the game file with its <code>.msu</code> and <code>.pcm</code> files, into <code>{{.ProgramsDir}}</code> on the server. It is on this list at once.</p>
</div>
<div class="tabpanel" data-tab="tv">
<script type="application/json" id="tvdata">{{.TV}}</script>
{{if .TV.Channels}}{{if .Programs}}<form method="post" action="/admin/tv/add" class="win" id="tvadd">
<input type="hidden" name="csrf" value="{{.CSRF}}"><input type="hidden" name="ch" value="">
<h3 class="disp">Put a program on <span class="tvchname"></span></h3>
<div class="tvaddrow">
<div class="f"><label for="tv-prog">Program</label><select id="tv-prog" name="program" required>{{range .TV.Programs}}<option value="{{.Folder}}">{{.Title}}</option>{{end}}</select></div>
<div class="f"><label for="tv-date">Day</label><input id="tv-date" type="date" name="date" required></div>
<div class="f"><label for="tv-from">From</label><input id="tv-from" type="time" name="from" required></div>
<div class="f"><label for="tv-to">To</label><input id="tv-to" type="time" name="to" required></div>
<div class="f"><label for="tv-rep">Repeat</label><select id="tv-rep" name="repeat"><option value="">Only that day</option><option value="daily">Every day</option><option value="weekdays">Every weekday</option><option value="weekly">Every week</option></select></div>
<div class="f"><label for="tv-until">Until</label><input id="tv-until" type="date" name="until" disabled></div>
<button class="x">Put it on</button>
</div>
<p class="help">An end at or before the start runs past midnight. A repeat goes on up to three months; nothing is put on when one of its days overlaps what the channel has.</p>
</form>{{else}}<div class="win"><p class="empty">No programs to put on yet: add one under <a href="#programs/list">Programs</a>.</p></div>{{end}}
<div class="win" id="tvplan" data-csrf="{{.CSRF}}">
<div class="chbar" data-for="tv"><button type="button" class="plain small chnav" data-dir="-1" hidden>Previous</button><div class="chstrip" role="tablist" aria-label="Channels">{{range .TV.Channels}}<button type="button" role="tab" class="chtab" data-ch="{{.ID}}">{{.Name}}</button>{{end}}</div><button type="button" class="plain small chnav" data-dir="1" hidden>Next</button></div>
<div class="tvtop">

<div class="tvnav" role="group" aria-label="The days shown"><button type="button" class="plain" data-tvgo="-1">Previous</button><span class="tvrange" id="tvrange"></span><button type="button" class="plain" data-tvgo="1">Next</button><button type="button" class="plain" data-tvgo="0">Today</button></div>
<div class="seg" role="group" aria-label="Show"><button type="button" class="plain" data-tvview="week" aria-pressed="true">Week</button><button type="button" class="plain" data-tvview="month" aria-pressed="false">Month</button></div>
</div>
<p class="hint tvwhere" id="tvwhere"></p>
<div id="tvgrid" class="tvweek"></div>
<form method="post" action="/admin/tv/copy" class="tvcopy" id="tvcopy"><input type="hidden" name="csrf" value="{{.CSRF}}"><input type="hidden" name="ch" value=""><input type="hidden" name="week" value="">
<label for="tv-weeks">Copy this week to the next</label><select id="tv-weeks" name="weeks">{{range $w := weeksN}}<option value="{{$w}}"{{if eq $w 3}} selected{{end}}>{{$w}}</option>{{end}}</select><span>weeks</span><button class="plain">Copy</button>
<span class="hint">What would overlap something there is left out.</span></form>
</div>
<div class="win">
<h3 class="disp">Channels</h3>
<p class="hint">A channel is a building's own TV schedule. Put a building's list on it under <a href="#town/buildings">Town</a> (What is inside: <em>TV channel</em>): the building shows what is on now to download, what comes later today to book (also in the BS-X's own Home), the other days of the week, and the channel's week as its first line.</p>
<table class="tvchans">{{range .TV.Channels}}<tr><td><form method="post" action="/admin/tv/rename" class="inline"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="ch" value="{{.ID}}"><input type="text" name="name" value="{{.Name}}" maxlength="24" aria-label="The channel's name"><button class="plain small">Rename</button></form></td>
<td class="hint">{{if .Where}}Shown in {{range $i, $w := .Where}}{{if $i}}, {{end}}{{$w}}{{end}}{{else}}No building shows it yet{{end}} &middot; {{len .Slots}} on the schedule</td>
<td class="right"><form method="post" action="/admin/tv/remove" onsubmit="return confirm('Remove this channel and its schedule? A building that shows it is left with an empty list.')"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="ch" value="{{.ID}}"><button class="danger small">Remove</button></form></td></tr>{{end}}</table>
{{if lt (len .TV.Channels) 12}}<form method="post" action="/admin/tv/channel" data-newch="tv"><input type="hidden" name="csrf" value="{{.CSRF}}"><label for="tv-new">Another channel</label><div class="field-row"><input id="tv-new" type="text" name="name" maxlength="24" placeholder="Channel {{add (len .TV.Channels) 1}}" required><button class="x">Add the channel</button></div></form>{{end}}
</div>
{{else}}<form method="post" action="/admin/tv/channel" class="win">
<input type="hidden" name="csrf" value="{{.CSRF}}">
<h3 class="disp">The first channel</h3>
<p class="hint">A channel is a building's own TV schedule: day by day which programs it sends and when ("this day: these five games"), as far ahead as you like, a week copied on to the next ones. Put a building's list on it under <a href="#town/buildings">Town</a>: the building shows what is on now to download, what comes later today to book (also in the BS-X's own Home) and the channel's week.</p>
<label for="tv-first">Its name</label><div class="field-row"><input id="tv-first" type="text" name="name" maxlength="24" placeholder="Channel 1" required><button class="x">Make the channel</button></div>
</form>{{end}}
</div>
</section>{{end}}

{{if .MagsOn}}<section id="magazines">
<div class="sechead"><h2 class="disp">Magazines</h2><p>Scanned magazines for the town's shelf. Each one is unpacked and its pages made for the SNES in the background; a building with the list <em>Magazines</em> (under <a href="#town/buildings">Town</a>) shows those that are ready. Picking one downloads a reader: the whole page first, then A reads where its frame is and L and R turn the page. Only magazines you own; this shelf is for your own server.</p></div>
<nav class="tabs" role="tablist" aria-label="Magazines">
<a href="#magazines/shelf" data-tab="shelf" role="tab">Shelf<span class="n">{{len .Mags}}</span></a>
<a href="#magazines/marks" data-tab="marks" role="tab">Pages and marks<span class="n">{{.MagsReady}}</span></a>
</nav>
<div class="tabpanel" data-tab="shelf">
{{if .MagsBusy}}<div class="radioqueue" id="magqueue" data-poll="1">
<p><b>Made in the background:</b> <span id="mq-now">{{.MagsNow}}</span></p>
<div class="rqbar"{{if lt .MagsPct 0}} hidden{{end}}><div id="mq-bar" style="width:{{if ge .MagsPct 0}}{{.MagsPct}}{{else}}0{{end}}%"></div></div></div>{{end}}
<div class="win">{{if .Mags}}<table class="proglist maglist">
<tr><th>Magazine</th><th class="right">Pages</th><th>State</th><th class="right">Added</th></tr>
{{range $m := .Mags}}<tr><td><b>{{$m.Title}}</b>{{if $m.Issue}}, {{$m.Issue}}{{end}}<br><span class="hint">{{$m.Source}}</span></td>
<td class="right">{{if $m.Pages}}{{$m.Pages}}{{end}}</td><td data-magstate="{{$m.ID}}"{{if $m.Err}} class="bad"{{end}}>{{$m.State}}</td><td class="right">{{$m.Added}}</td></tr>
<tr class="progedit"><td colspan="4"><details class="progfold"><summary>Title and issue{{if $m.Done}}, marks{{end}}</summary>
<form method="post" action="/admin/magazines/save"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="id" value="{{$m.ID}}">
<div class="grid2"><div><label for="mt-{{$m.ID}}">Title</label><input id="mt-{{$m.ID}}" type="text" name="title" value="{{$m.Title}}" maxlength="28" required></div>
<div><label for="mi-{{$m.ID}}">Issue</label><input id="mi-{{$m.ID}}" type="text" name="issue" value="{{$m.Issue}}" maxlength="28" placeholder="Sep 1991"></div></div>
<div class="actions"><button class="a">Save</button>{{if $m.Done}}<a href="#magazines/marks" data-magopen="{{$m.ID}}">Pages and marks{{if $m.Marks}} ({{$m.Marks}}){{end}}</a>{{end}}</div></form>
{{if $m.Err}}<form method="post" action="/admin/magazines/retry" class="actions"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="id" value="{{$m.ID}}"><button class="plain">Try again</button></form>{{end}}
<form method="post" action="/admin/magazines/remove" onsubmit="return confirm('Remove this magazine and delete its files on the server?')" class="actions"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="id" value="{{$m.ID}}"><button class="danger small">Remove the magazine and its files</button></form>
</details></td></tr>{{end}}</table>
{{else}}<p class="empty">No magazines yet.</p>{{end}}</div>
<form method="post" action="/admin/magazines/upload" enctype="multipart/form-data" class="win" id="magupload"><input type="hidden" name="csrf" value="{{.CSRF}}">
<h3 class="disp">Add a magazine</h3>
<label for="magfile">Files</label>
<input id="magfile" type="file" name="file" accept="{{.MagsAccept}}" multiple required>
<p class="help">One or more: a <code>.npmag</code> made on a PC (below) goes on the shelf at once. A CBR, CBZ, CBT or CB7, a PDF, a ZIP or RAR of pictures, or one picture is made here first; a ZIP of several magazines becomes one each. Up to 2 GB a file. The title and issue come from the file's name, <code>Nintendo Power 028 (Sep 1991).cbr</code>, and can be changed after.</p>
<p class="hint" id="magup" hidden></p>
<div class="actions"><button class="x">Upload</button></div></form>
<p class="hint">Faster: on a PC, put <code>make-magazine.bat</code> next to <code>netplay-server.exe</code> (both come with the server) and drag the magazines onto it, a whole lot at once. The PC makes their pages with all its cores into <code>.npmag</code> files next to them, to upload here. Or copy a file into <code>{{.MagsInbox}}</code> on the server: it is taken in within a minute.</p>
</div>
<div class="tabpanel" data-tab="marks">
{{if .MagsReady}}<script type="application/json" id="magdata">{{.MagsJS}}</script>
<div class="win magbar">
<div class="f"><label for="mag-sel">Magazine</label><select id="mag-sel"></select></div>
<div class="f"><label for="mag-p">Page</label><div class="pgnav"><button type="button" class="plain" data-magp="-1">Previous</button><input id="mag-p" type="number" min="1" value="1"><span class="of" id="mag-of"></span><button type="button" class="plain" data-magp="1">Next</button></div></div>
<div class="f"><span class="lbl">Show</span><div class="seg" role="group" aria-label="Show"><button type="button" class="plain" data-magv="scan" aria-pressed="true">The scan</button><button type="button" class="plain" data-magv="snes" aria-pressed="false">Reading on the SNES</button><button type="button" class="plain" data-magv="over" aria-pressed="false">Whole page on the SNES</button></div></div>
</div>
<div class="magedit">
<div class="win magpage"><div class="magstage" id="magstage"><img id="magimg" alt=""><div id="magboxes"></div></div>
<p class="hint" id="maghint">Drag on the page to mark a region: an article, a review, a map. Pick a mark to change it; drag again to move it.</p></div>
<div class="magside">
<div class="win"><h3 class="disp">Marks on this page</h3><ul class="list marklist" id="maglist"></ul><p class="empty" id="magnone">None yet.</p>
<p class="hint">The magazine has <span id="magcount"></span> in all, at most 120.</p></div>
<form method="post" action="/admin/magazines/mark" class="win" id="magform">
<input type="hidden" name="csrf" value="{{.CSRF}}"><input type="hidden" name="id"><input type="hidden" name="mark"><input type="hidden" name="page"><input type="hidden" name="x"><input type="hidden" name="y"><input type="hidden" name="w"><input type="hidden" name="h">
<h3 class="disp" id="magformh">A new mark</h3>
<p class="hint" id="magwhere">Drag on the page first.</p>
<label for="mag-title">Title</label><input id="mag-title" type="text" name="title" maxlength="28" required placeholder="Super Metroid review">
<label for="mag-text">Text</label><textarea id="mag-text" name="text" rows="10" maxlength="20000"></textarea>
<p class="help">On the SNES, Select lists the marks and goes to one; Y there shows its text in large letters.</p>
<div class="actions"><button class="a">Save the mark</button><button type="button" class="plain" id="magnew">A new mark</button></div>
</form>
{{if .MagsOCR}}<form method="post" action="/admin/magazines/ocr" class="win" id="magocr" hidden><input type="hidden" name="csrf" value="{{.CSRF}}"><input type="hidden" name="id"><input type="hidden" name="mark">
<h3 class="disp">Read the text from the page</h3>
<p class="help">Tesseract on the server reads the mark's region of the scan into its text, in place of what it has. Look it over after: a scan's text has mistakes.</p>
<label for="mag-lang">Language</label><select id="mag-lang" name="lang">{{range .MagsLangs}}<option>{{.}}</option>{{end}}</select>
<div class="actions"><button class="x">Read the text</button></div></form>{{else}}<p class="hint">{{.MagsOCRHelp}}</p>{{end}}
<form method="post" action="/admin/magazines/unmark" id="magdel" hidden onsubmit="return confirm('Remove this mark?')" class="actions"><input type="hidden" name="csrf" value="{{.CSRF}}"><input type="hidden" name="id"><input type="hidden" name="mark"><button class="danger small">Remove the mark</button></form>
</div></div>
<noscript><p class="hint">The pages and their marks need JavaScript.</p></noscript>
{{else}}<div class="win"><p class="empty">No magazine is on the shelf yet: its pages show here when one is.</p></div>{{end}}
</div>
</section>{{end}}
{{if .BossOn}}<section id="events">
<div class="sechead"><h2 class="disp">Events</h2><p>A boss comes to town: every netplay session hits it, one HP a minute for each player, and a new high-score record takes 25. While it is in town its building has <em>FIGHT</em>: a battle in the boss's own program where everyone in it fights it together. Put a building's list on <em>Boss event</em>; in texts <code>{boss}</code>. The news line tells when it comes, falls or escapes.</p></div>
<nav class="tabs" role="tablist" aria-label="Events">
<a href="#events/boss" data-tab="boss" role="tab">The boss{{with .Boss}}<span class="n">{{if eq .Phase "coming"}}coming{{else if eq .Phase "here"}}in town{{else if eq .Phase "defeated"}}defeated{{else}}escaped{{end}}</span>{{end}}</a>
<a href="#events/bossset" data-tab="bossset" role="tab">Boss settings</a>
<a href="#events/send" data-tab="send" role="tab">{{if .Boss}}A new boss{{else}}Send a boss{{end}}</a>
<a href="#events/rush" data-tab="rush" role="tab">Boss rush<span class="n">{{len .Rush}}</span></a>
<a href="#events/own" data-tab="own" role="tab">Own bosses<span class="n">{{len .OwnBosses}}</span></a>
{{if .ArenaOn}}<a href="#events/arena" data-tab="arena" role="tab">The arena</a>
{{end}}{{if .ArmoryOn}}<a href="#events/players" data-tab="players" role="tab">Players<span class="n">{{len .Heroes}}</span></a>
<a href="#events/playerset" data-tab="playerset" role="tab">Player settings</a>{{end}}
</nav>
<div class="tabpanel" data-tab="boss">
{{with .Boss}}<div class="win">
<div class="head"><h3 class="disp">{{.Name}}</h3>
<span class="badge">{{if eq .Phase "coming"}}Coming{{else if eq .Phase "here"}}In town{{else if eq .Phase "defeated"}}Defeated{{else}}Escaped{{end}}</span></div>
<div class="grid2"><div>
<div class="meter hp"><div style="width:{{.Pct}}%"></div></div>
<p class="hp"><b>HP {{.Left}} / {{.HP}}</b> <span class="hint">· now: {{.PhaseNow}}</span></p>
<p class="hint">From {{.Start}} until {{.End}}.{{if .Next}} Comes back {{.Next}}{{if .Hide}}, its secrets hidden again{{end}}.{{end}}</p>
{{if .RushOf}}<p class="hint">Boss rush, boss {{.RushNow}} of {{.RushOf}}: {{range $i, $n := .RushNames}}{{if $i}}, {{end}}{{$n}}{{end}}. Its ranking is under <a href="#events/rush">Boss rush</a>.</p>{{end}}
<div class="actions">
{{if eq .Phase "here"}}<form method="post" action="/admin/boss/hit"><input type="hidden" name="csrf" value="{{$.CSRF}}"><button class="y small" title="To try it with one MiSTer">Test hit (10 HP)</button></form>{{end}}
<form method="post" action="/admin/boss/remove" onsubmit="return confirm('Remove the boss?')"><input type="hidden" name="csrf" value="{{$.CSRF}}"><button class="danger small">Remove</button></form></div>
{{if or (eq .Phase "defeated") (eq .Phase "escaped")}}<form method="post" action="/admin/boss/again" class="bossback"><input type="hidden" name="csrf" value="{{$.CSRF}}">
<span class="lab">Again: the same boss with all its HP, a new fight</span>
<div class="bossrow"><label for="ba-min">In</label><input id="ba-min" type="text" name="minutes" value="0" maxlength="5" inputmode="numeric" class="num"><span>minutes, for</span><input id="ba-h" type="text" name="hours" value="{{.Hours}}" maxlength="3" inputmode="numeric" class="num" aria-label="hours"><span>hours</span></div>
<div class="bossrow"><label class="check"><input type="checkbox" name="hide"> Hide its secrets again</label><button class="a small">Bring it back</button></div></form>{{end}}
<form method="post" action="/admin/boss/repeat" class="bossback"><input type="hidden" name="csrf" value="{{$.CSRF}}">
<label class="lab" for="br-rep">Comes back</label>
<div class="bossrow"><select id="br-rep" name="repeat">{{$rp := .Repeat}}{{range $.BossRepeats}}<option value="{{.Key}}" {{if eq $rp .Key}}selected{{end}}>{{.Label}}</option>{{end}}</select><label class="check"><input type="checkbox" name="hide" {{if .Hide}}checked{{end}}> Its secrets hidden again</label><button class="a small">Save</button></div>
<p class="hint">At its start's hour, for as long as it stays. Once it is defeated or escapes and its time is over, it is set for the next day or week with all its HP; the town says when.</p></form>
<div class="grid2"><div>
<span class="lab">Who hit it most</span>{{if .Hitters}}<ul class="plain">{{range .Hitters}}<li>{{.}}</li>{{end}}</ul>{{else}}<p class="empty">No hits yet.</p>{{end}}</div><div>
<span class="lab">In its fight now</span>{{if .Fighters}}<ul class="plain">{{range .Fighters}}<li>{{.}}</li>{{end}}</ul>{{else}}<p class="empty">Nobody.</p>{{end}}</div></div>
<span class="lab">What the players found</span>
{{if .Found}}<ul class="plain">{{range .Found}}<li>{{.}}</li>{{end}}</ul>
<form method="post" action="/admin/boss/forget" class="actions"><input type="hidden" name="csrf" value="{{$.CSRF}}"><button class="small" title="The players find them again">Hide its secrets again</button></form>{{else}}<p class="hint">Nothing found yet: the players find its secrets by hitting it and with Scope.</p>{{end}}
</div><div>{{if .Pic}}<span class="lab">As the SNES shows it</span><img class="bosspic" src="/admin/boss/picture?v={{.Rev}}" alt="">{{else}}<p class="empty">No picture.</p>{{end}}</div></div>
</div>{{else}}<div class="win"><p class="empty">No boss in town.</p><p class="hint">Send one under <a href="#events/send">Send a boss</a>; its fight and mechanics are set under Boss settings then.</p></div>{{end}}
</div>
<div class="tabpanel" data-tab="bossset">
{{with .Boss}}<div class="grid2">
<div class="win"><h3 class="disp">Its mechanics</h3>
<p class="hint">Hidden from the players: they find its elements by hitting it and with Scope. A change takes effect in the fight going on.</p>
<form method="post" action="/admin/boss/mech"><input type="hidden" name="csrf" value="{{$.CSRF}}">
<div class="f"><label>Mechanics <span class="opt">a preset; changes the fight going on</span></label><select name="mech">{{$m := .Mech}}{{range $.Mechs}}<option value="{{.Key}}" {{if eq $m .Key}}selected{{end}}>{{.Label}}</option>{{end}}</select></div>
<div class="actions"><button class="a" name="use" value="preset">Use it</button></div>
<label>Its own <span class="opt">the mechanics now as JSON: hint, atk, mag, drop; phases from 100 % down, each with its elements (weak, resist, immune, absorb), speed, power, def, mdef, moves (strike, sweep, charge, barrier, status, mark, execute, heal), regen and sear, counter, double</span></label>
<textarea name="json" rows="24" spellcheck="false" class="code" data-json="boss">{{.DefJSON}}</textarea>
<div class="jsonbar"><button type="button" class="plain small" data-fmt>Format</button><span class="jsonmsg" aria-live="polite"></span></div>
<div class="actions"><button class="b" name="use" value="json">Use this JSON</button></div></form></div>
<div class="win"><h3 class="disp">At a glance</h3>
<div class="jsonview" data-view="boss"><p class="hint">The mechanics in words show here (with JavaScript).</p></div></div>
</div>
<div class="win"><h3 class="disp">Its fight{{if .Music}} <span class="badge">music</span>{{end}}</h3>
<form method="post" action="/admin/boss/fight" enctype="multipart/form-data"><input type="hidden" name="csrf" value="{{$.CSRF}}">
<div class="fields"><div class="f mid"><label>Its look <span class="opt">changes the fight going on</span></label><select name="look">{{$art := .Art}}{{range $.BossArts}}<option value="{{.Key}}" {{if eq $art .Key}}selected{{end}}>{{.Label}}</option>{{end}}{{if .OwnPic}}<option value="" {{if eq .Art ""}}selected{{end}}>Its own frames</option>{{end}}</select></div></div>
<div class="fields"><div class="f narrow"><label for="bf-lv">Level <span class="opt">1-99</span></label><input id="bf-lv" type="text" name="level" value="{{.Level}}" maxlength="2" inputmode="numeric"></div>
<div class="f narrow"><label for="bf-ev">Everyone on level <span class="opt">empty: their own</span></label><input id="bf-ev" type="text" name="even" value="{{if .Even}}{{.Even}}{{end}}" maxlength="2" inputmode="numeric"></div></div>
<p class="hint">On level {{.Level}} about {{.SuggestHP}} HP is a fight of 3 to 5 minutes; it has {{.HP}}.</p>
{{$pw := .Power}}{{$wk := .Weak}}{{$pc := .Pace}}<div class="fields"><div class="f narrow"><label>Strength <span class="opt">in its fight</span></label><select name="power"><option value="1" {{if sel 1 $pw}}selected{{end}}>Weak</option><option value="2" {{if or (sel 2 $pw) (sel 0 $pw)}}selected{{end}}>Normal</option><option value="3" {{if sel 3 $pw}}selected{{end}}>Strong</option></select></div>
<div class="f narrow"><label>Pace <span class="opt">of its moves</span></label><select name="pace"><option value="1" {{if sel 1 $pc}}selected{{end}}>Calm</option><option value="2" {{if or (sel 2 $pc) (sel 0 $pc)}}selected{{end}}>Normal</option><option value="3" {{if sel 3 $pc}}selected{{end}}>Hectic</option></select></div>
<div class="f narrow"><label>Weakness</label><select name="weak"><option value="0" {{if sel 0 $wk}}selected{{end}}>None</option><option value="1" {{if sel 1 $wk}}selected{{end}}>Fire</option><option value="2" {{if sel 2 $wk}}selected{{end}}>Ice</option><option value="3" {{if sel 3 $wk}}selected{{end}}>Bolt</option></select></div>
<div class="f"><label>Battle music <span class="opt">MP3, plays through the MSU-1 in the fight</span></label><input type="file" name="music" accept=".mp3,audio/mpeg"></div></div>
{{if .Music}}<label class="check"><input type="checkbox" name="nomusic"> No music any more</label>{{end}}
<div class="actions"><button class="a">Save</button></div></form></div>
{{else}}<div class="win"><p class="empty">No boss in town.</p><p class="hint">Send one first (<a href="#events/send">Send a boss</a>); its mechanics and fight are set here then.</p></div>{{end}}
<div class="win" id="bossart"><h3 class="disp">Its art on the SNES</h3>
<div class="grid2"><div>
<img class="artview" src="/admin/boss/art?f=view&amp;v={{.ArtV}}" width="256" height="144" alt="The boss on its battlefield as its fight shows it">
<p class="hint">As its fight starts, 256 &times; 144 pixels on the SNES. The heroes stand on the right, the menus below.</p>
<p>Download to touch up, as the SNES has them (PNG): <a href="/admin/boss/art?f=idle&amp;dl=1" download>idle frame</a>{{if .Boss}}{{if .Boss.Attack}}, <a href="/admin/boss/art?f=attack&amp;dl=1" download>attack frame</a>{{end}}{{end}}, <a href="/admin/boss/art?f=scene&amp;dl=1" download>battlefield</a>.</p>
</div><div>
{{if .Boss}}<form method="post" action="/admin/boss/sprites" enctype="multipart/form-data" class="artform"><input type="hidden" name="csrf" value="{{.CSRF}}">
<span class="lab">Its own frames</span>
<div class="f"><label for="ba-idle">Idle <span class="opt">PNG</span></label><input id="ba-idle" type="file" name="idle" accept="image/png" required></div>
<div class="f"><label for="ba-att">Attack <span class="opt">optional: a PNG on the same canvas as the idle one</span></label><input id="ba-att" type="file" name="attack" accept="image/png"></div>
<p class="hint">At most 200 &times; 136 pixels, transparent around the boss; 4 palettes of 15 colours, each 8 &times; 8 block in one of them; 511 different blocks in both frames. A frame that fits (a downloaded one, touched up) is kept pixel for pixel; a larger one is scaled down and its colours made to fit. They replace its look, in the fight going on too.</p>
<div class="actions"><button class="a">Use them</button></div></form>{{end}}
<form method="post" action="/admin/boss/scenekind" class="artform"><input type="hidden" name="csrf" value="{{.CSRF}}">
<span class="lab">The battlefield{{if .OwnScene}}: its own{{else if eq .SceneKind "space"}}: the starfield{{else if eq .SceneKind "core"}}: the Heavenly Core{{else}}: each boss's own arena{{end}}</span>
<div class="f"><label for="ba-kind">Built in</label><select id="ba-kind" name="kind">{{range .SceneKinds}}<option value="{{.Key}}"{{if eq .Key $.SceneKind}} selected{{end}}>{{.Label}}</option>{{end}}</select></div>
<p class="hint">For every boss and the armory, in fights started from then on (the arena's duels have a battlefield of their own, a cave). Each boss's own arena: Seraph Vorn fights in a ruined temple in the clouds, the Abyssal Maw in a sunken temple, a boss of your own as its look or base, others on the Heavenly Core. The starfield's stars drift at their depth and its seal lights up in turn. An own picture (below) comes before them.</p>
<div class="actions"><button class="a">Use it</button></div></form>
<form method="post" action="/admin/boss/scene" enctype="multipart/form-data" class="artform"><input type="hidden" name="csrf" value="{{.CSRF}}">
<span class="lab">An own battlefield</span>
<div class="f"><label for="ba-scene">Picture <span class="opt">PNG or JPEG</span></label><input id="ba-scene" type="file" name="scene" accept="image/png,image/jpeg"></div>
<p class="hint">256 &times; 144 pixels; 2 palettes of 15 colours, each 8 &times; 8 block in one of them; about 350 different blocks (the most alike are merged). A picture of exactly 256 &times; 144 that fits is kept pixel for pixel; another fills the field, cut at the sides or the top and bottom, and its colours are made to fit. For every boss and the armory until set back; fights started from then on show it.</p>
<div class="actions"><button class="a">Use it</button>{{if .OwnScene}}<button class="plain small" name="drawn" value="1">Back to the built-in one</button>{{end}}</div></form>
</div></div></div>
</div>
<div class="tabpanel" data-tab="send">
<form method="post" action="/admin/boss/set" enctype="multipart/form-data" class="win">
<input type="hidden" name="csrf" value="{{.CSRF}}">
<h3 class="disp">{{if .Boss}}A new boss{{else}}Send a boss{{end}}</h3>
<div class="fields"><div class="f"><label>Name{{if .OwnBosses}} <span class="opt">empty: your boss's own</span>{{end}}</label><input type="text" name="name" maxlength="24" placeholder="Mecha Kong"{{if not .OwnBosses}} required{{end}}></div>
<div class="f narrow"><label for="bs-lv">Level <span class="opt">1-99</span></label><input id="bs-lv" type="text" name="level" value="5" maxlength="2" inputmode="numeric" data-hpfor="bs-hp"></div>
<div class="f narrow"><label for="bs-hp">HP</label><input id="bs-hp" type="text" name="hp" value="1000" maxlength="6" inputmode="numeric"></div>
<div class="f narrow"><label for="bs-ev">Everyone on level <span class="opt">empty: their own</span></label><input id="bs-ev" type="text" name="even" maxlength="2" inputmode="numeric"></div></div>
<div class="fields"><div class="f mid"><label>Comes <span class="opt">empty: now</span></label><input type="datetime-local" name="at"></div>
<div class="f narrow"><label>Stays <span class="opt">hours</span></label><input type="text" name="hours" value="24" maxlength="3" inputmode="numeric"></div>
<div class="f narrow"><label>Comes back</label><select name="repeat">{{range .BossRepeats}}<option value="{{.Key}}">{{.Label}}</option>{{end}}</select></div>
<div class="f"><label>Its look <span class="opt">in its fight</span></label><select name="art">{{range .BossArts}}<option value="{{.Key}}">{{.Label}}</option>{{end}}</select></div></div>
{{if .OwnBosses}}<div class="row"><div class="f"><label for="bs-own">Or one of yours <span class="opt">its look and mechanics instead of the two above (<a href="#events/own">Own bosses</a>)</span></label><select id="bs-own" name="own"><option value="">None</option>{{range .OwnBosses}}<option value="{{.Key}}">{{.Name}}</option>{{end}}</select></div></div>{{end}}
<div class="row"><div class="f"><label>Its mechanics <span class="opt">Classic is the fight as it was; the others have phases and secrets; the card edits them as JSON</span></label><select name="mech">{{range .Mechs}}<option value="{{.Key}}">{{.Label}}</option>{{end}}</select></div></div>
<div class="row"><div class="f"><label>Or a picture of its own <span class="opt">a PNG with a transparent background; it replaces the look</span></label><input type="file" name="picture" accept="image/*"></div></div>
<span class="lab">Then, as a boss rush <span class="opt">optional: each comes when the one before falls, on the same level and HP</span></span>
<div class="fields rushthen">{{range $i, $_ := (seq 4)}}<div class="f narrow"><label for="bs-then{{$i}}">Boss {{add $i 2}}</label><select id="bs-then{{$i}}" name="then"><option value="">None</option>{{range $.RushKinds}}<option value="{{.Key}}">{{.Name}}</option>{{end}}</select></div>{{end}}</div>
{{$pw := 2}}{{$wk := 0}}<div class="fields"><div class="f narrow"><label>Strength <span class="opt">in its fight</span></label><select name="power"><option value="1" {{if sel 1 $pw}}selected{{end}}>Weak</option><option value="2" {{if or (sel 2 $pw) (sel 0 $pw)}}selected{{end}}>Normal</option><option value="3" {{if sel 3 $pw}}selected{{end}}>Strong</option></select></div>
<div class="f narrow"><label>Pace <span class="opt">of its moves</span></label><select name="pace"><option value="1">Calm</option><option value="2" selected>Normal</option><option value="3">Hectic</option></select></div>
<div class="f narrow"><label>Weakness</label><select name="weak"><option value="0" {{if sel 0 $wk}}selected{{end}}>None</option><option value="1" {{if sel 1 $wk}}selected{{end}}>Fire</option><option value="2" {{if sel 2 $wk}}selected{{end}}>Ice</option><option value="3" {{if sel 3 $wk}}selected{{end}}>Bolt</option></select></div>
<div class="f"><label>Battle music <span class="opt">MP3, plays through the MSU-1 in the fight</span></label><input type="file" name="music" accept=".mp3,audio/mpeg"></div></div>
<p class="hint">It comes at that hour on the broadcast's clock (its zone is under <a href="#town">Town</a>). Its HP follows its level until you type one: about 3 to 5 minutes in its fight for players on its level, one alone or a party (it holds out longer and strikes more often the more there are; 1000 on level 5, 11300 on 20). Players above its level have it easier, below harder; Everyone on level puts all of them on one level, with their own gear. Netplay takes 1 HP a minute off for each player (two players: about 8 hours). Pick one of the bosses drawn for the fight, or give it a PNG of its own (a transparent background stands best). {{if .Boss}}A new boss replaces the one now.{{end}}</p>
<div class="actions"><button class="a">Send it</button></div>
</form>
</div>
<div class="tabpanel" data-tab="rush">
<div class="win"><h3 class="disp">Boss rush</h3>
<p class="hint">A boss rush is several bosses in a row: send one under <a href="#events/send">A new boss</a> with bosses under Then. When one falls the next comes at once; the players keep a quarter of their HP and MP back. A run scores 1000 a boss felled, less 2 a second from the first blow to the last boss that fell. Each player keeps their best run{{if .MembersOn}} (members only, by their card){{end}}. Give a building the list Boss rush to show it in town.</p>
{{if .Rush}}<table class="list"><tr><th class="num">#</th><th>Player</th><th class="num">Score</th><th class="num">Bosses</th><th class="num">Time</th><th>When</th><th>Rush</th></tr>
{{range .Rush}}<tr><td class="num">{{.Rank}}</td><td>{{.Name}}</td><td class="num">{{.Score}}</td><td class="num">{{.Bosses}} of {{.Of}}</td><td class="num">{{.Time}}</td><td>{{.At}}</td><td>{{.Rush}}</td></tr>{{end}}</table>
<form method="post" action="/admin/boss/rushclear" class="actions" onsubmit="return confirm('Forget every run?')"><input type="hidden" name="csrf" value="{{.CSRF}}"><button class="danger small">Clear the ranking</button></form>{{else}}<p class="empty">No runs yet.</p>{{end}}
</div></div>
<div class="tabpanel" data-tab="own">
<form method="post" action="/admin/boss/own/add" class="win"><input type="hidden" name="csrf" value="{{.CSRF}}">
<h3 class="disp">Make a boss</h3>
<p class="hint">A boss of your own fights as one of the bosses here (its base): its strength, defence, phases and moves stay its base's, and its HP follows its level as any boss's. Its own are its name, its look, the element it is weak to and the one it is strong in (its moves change with them), its temper and, on its card below, the names of its phases and moves. Send it under <a href="#events/send">A new boss</a> (Or one of yours) or as one of a rush's bosses.</p>
<div class="fields"><div class="f"><label for="ob-name">Name</label><input id="ob-name" type="text" name="name" maxlength="24" placeholder="The Ink Queen" required></div>
<div class="f mid"><label for="ob-base">Based on</label><select id="ob-base" name="base">{{range .Mechs}}<option value="{{.Key}}"{{if eq .Key "seraph"}} selected{{end}}>{{.Label}}</option>{{end}}</select></div></div>
<div class="fields"><div class="f mid"><label for="ob-look">Its look</label><select id="ob-look" name="look">{{range .BossArts}}<option value="{{.Key}}">{{.Label}}</option>{{end}}<option value="own">Its own frames (on its card)</option></select></div>
<div class="f narrow"><label for="ob-weak">Weak to</label><select id="ob-weak" name="weak"><option value="">As its base</option>{{range .OwnElems}}<option value="{{.Key}}">{{.Label}}</option>{{end}}</select></div>
<div class="f narrow"><label for="ob-strong">Strong in</label><select id="ob-strong" name="strong"><option value="">As its base</option>{{range .OwnElems}}<option value="{{.Key}}">{{.Label}}</option>{{end}}</select></div>
<div class="f mid"><label for="ob-temper">Temper</label><select id="ob-temper" name="temper">{{range .OwnTempers}}<option value="{{.Key}}"{{if eq .Key ""}} selected{{end}}>{{.Label}}</option>{{end}}</select></div></div>
<div class="row"><div class="f"><label for="ob-hint">Its riddle <span class="opt">the armory's hint, 48 characters; empty: made from its elements</span></label><input id="ob-hint" type="text" name="hint" maxlength="48"></div></div>
<div class="actions"><button class="a">Make it</button></div></form>
{{range .OwnBosses}}{{$o := .}}<div class="win" id="own-{{.Key}}"><h3 class="disp">{{.Name}}</h3>
<div class="grid2"><div>
<img class="ownlook" src="/admin/boss/own/art?k={{.Key}}&amp;v={{$.ArtV}}" height="272" alt="{{.Name}} as its fight shows it">
<p class="hint">Based on {{.BaseLabel}}. Its look: {{.LookLabel}}.{{if .Riddle}} Its riddle: {{.Riddle}}{{end}}</p>
<form method="post" action="/admin/boss/own/frames" enctype="multipart/form-data" class="artform"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="key" value="{{.Key}}">
<span class="lab">Its own frames</span>
<div class="f"><label for="of-idle-{{.Key}}">Idle <span class="opt">PNG</span></label><input id="of-idle-{{.Key}}" type="file" name="idle" accept="image/png" required></div>
<div class="f"><label for="of-att-{{.Key}}">Attack <span class="opt">optional: a PNG on the same canvas as the idle one</span></label><input id="of-att-{{.Key}}" type="file" name="attack" accept="image/png"></div>
<p class="hint">As the boss's own frames under <a href="#events/bossset">Boss settings</a>: at most 200 &times; 136 pixels, transparent around it; a larger one is scaled down and its colours made to fit.</p>
<div class="actions"><button class="a">Use them</button></div></form>
<form method="post" action="/admin/boss/own/music" enctype="multipart/form-data" class="artform"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="key" value="{{.Key}}">
<span class="lab">Its battle music</span>
<p class="hint">{{if .HasMusic}}Its own song plays in its fights, and in a boss rush when it comes.{{else}}None yet: its fights play the music sent with it under A new boss.{{end}}</p>
<div class="f"><label for="om-{{.Key}}">Battle music <span class="opt">MP3</span></label><input id="om-{{.Key}}" type="file" name="music" accept=".mp3,audio/mpeg"></div>
{{if .HasMusic}}<label class="check"><input type="checkbox" name="nomusic" value="1"> None</label>{{end}}
<div class="actions"><button class="a">Save</button></div></form>
<form method="post" action="/admin/boss/own/remove" onsubmit="return confirm('Remove this boss from your bosses?')"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="key" value="{{.Key}}"><div class="actions"><button class="danger small">Remove it</button></div></form>
</div><div>
<form method="post" action="/admin/boss/own/save"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="key" value="{{.Key}}">
<div class="fields"><div class="f"><label for="ob-name-{{.Key}}">Name</label><input id="ob-name-{{.Key}}" type="text" name="name" maxlength="24" value="{{.Name}}" required></div>
<div class="f mid"><label for="ob-base-{{.Key}}">Based on</label><select id="ob-base-{{.Key}}" name="base">{{range $.Mechs}}<option value="{{.Key}}"{{if eq .Key $o.Base}} selected{{end}}>{{.Label}}</option>{{end}}</select></div></div>
<div class="fields"><div class="f mid"><label for="ob-look-{{.Key}}">Its look</label><select id="ob-look-{{.Key}}" name="look">{{range $.BossArts}}<option value="{{.Key}}"{{if eq .Key $o.Look}} selected{{end}}>{{.Label}}</option>{{end}}<option value="own"{{if eq $o.Look ""}} selected{{end}}>Its own frames</option></select></div>
<div class="f narrow"><label for="ob-weak-{{.Key}}">Weak to</label><select id="ob-weak-{{.Key}}" name="weak"><option value="">As its base</option>{{range $.OwnElems}}<option value="{{.Key}}"{{if eq .Key $o.Weak}} selected{{end}}>{{.Label}}</option>{{end}}</select></div>
<div class="f narrow"><label for="ob-strong-{{.Key}}">Strong in</label><select id="ob-strong-{{.Key}}" name="strong"><option value="">As its base</option>{{range $.OwnElems}}<option value="{{.Key}}"{{if eq .Key $o.Strong}} selected{{end}}>{{.Label}}</option>{{end}}</select></div>
<div class="f mid"><label for="ob-temper-{{.Key}}">Temper</label><select id="ob-temper-{{.Key}}" name="temper">{{range $.OwnTempers}}<option value="{{.Key}}"{{if eq .Key $o.Temper}} selected{{end}}>{{.Label}}</option>{{end}}</select></div></div>
<div class="row"><div class="f"><label for="ob-hint-{{.Key}}">Its riddle <span class="opt">empty: from its elements</span></label><input id="ob-hint-{{.Key}}" type="text" name="hint" maxlength="48" value="{{.Hint}}"></div></div>
<span class="lab">Its phases <span class="opt">a name of 14 characters and the line it begins with (48); empty: its base's (a new base: all its base's)</span></span>
{{range .Phases}}<div class="fields"><div class="f mid"><label>{{.Base}}</label><input type="text" name="phase.{{.Base}}" maxlength="14" value="{{.Now}}" placeholder="{{.Base}}"></div><div class="f"><label>Its line</label><input type="text" name="line.{{.Base}}" maxlength="48" value="{{.Line}}"></div></div>{{end}}
<span class="lab">Its moves <span class="opt">12 characters; empty: its base's</span></span>
<div class="ownnames">{{range .Moves}}<div class="f"><label>{{.Base}}</label><input type="text" name="name.{{.Base}}" maxlength="12" value="{{.Now}}" placeholder="{{.Base}}"></div>{{end}}</div>
<div class="actions"><button class="a">Save</button></div></form>
</div></div></div>{{end}}
</div>
{{if .ArenaOn}}<div class="tabpanel" data-tab="arena">
<form method="post" action="/admin/arena/music" enctype="multipart/form-data" class="win"><input type="hidden" name="csrf" value="{{.CSRF}}">
<h3 class="disp">The arena's battle music</h3>
<p class="hint">Every duel in the arena plays it through the MSU-1, round and round, from the count to the result. {{if .ArenaMusic}}<b>A song is set.</b>{{else}}None yet: the duels are silent.{{end}} The bosses have their own: sent with a boss under <a href="#events/send">A new boss</a>, or on each of your <a href="#events/own">own bosses</a>.</p>
<div class="f"><label for="arena-music">Battle music <span class="opt">MP3</span></label><input id="arena-music" type="file" name="music" accept=".mp3,audio/mpeg"></div>
{{if .ArenaMusic}}<label class="check"><input type="checkbox" name="nomusic" value="1"> None: the duels silent</label>{{end}}
<div class="actions"><button class="a">Save</button></div></form>
</div>{{end}}
{{if .ArmoryOn}}<div class="tabpanel" data-tab="players">
<div class="win"><h3 class="disp">The players</h3>
<p class="hint">Kept by name between fights: the shards victories gave, what each bought and found, what they wear, the four spells they carry.</p>
{{if .Heroes}}<table class="tbl"><tr><th>Name</th><th>Level</th><th>Power</th><th>Shards</th><th>Wins</th><th>Bought</th><th>Found</th><th>Wears</th><th>Spells</th><th>Bosses' own</th><th></th></tr>
{{range .Heroes}}<tr><td>{{.Name}}</td><td>{{.Level}}{{if .Need}} <span class="hint">{{.XP}}/{{.Need}} XP</span>{{end}}</td><td>{{.Power}}</td><td>{{.Shards}}</td><td>{{.Wins}}</td><td>{{.Owned}}</td><td>{{.Found}}</td><td>{{.Gear}}</td><td>{{.Spells}}</td><td>{{.Drops}}</td>
<td><form method="post" action="/admin/armory/forget" onsubmit="return confirm('Start {{.Name}} over?')"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="name" value="{{.Name}}"><button class="danger small">Start over</button></form></td></tr>{{end}}</table>{{else}}<p class="empty">Nobody has been in the armory yet.</p>{{end}}
<form method="post" action="/admin/armory/give" class="fields"><input type="hidden" name="csrf" value="{{.CSRF}}">
<div class="f"><label>Give shards to <span class="opt">a name</span></label><input type="text" name="name" maxlength="24"></div>
<div class="f narrow"><label>Shards <span class="opt">- takes</span></label><input type="text" name="shards" value="50" maxlength="6"></div>
<button class="y">Give</button></form>
<form method="post" action="/admin/armory/level" class="fields"><input type="hidden" name="csrf" value="{{.CSRF}}">
<div class="f"><label>Set the level of <span class="opt">a name</span></label><input type="text" name="name" maxlength="24"></div>
<div class="f narrow"><label>Level <span class="opt">5-99</span></label><input type="text" name="level" value="5" maxlength="2" inputmode="numeric"></div>
<button class="y">Set</button></form>
</div></div>
<div class="tabpanel" data-tab="playerset">
<div class="grid2">
<div class="win"><h3 class="disp">Gear and base stats</h3>
<p class="hint">Before the fight each player picks a hero, a weapon, an armour and a charm. The free ones (price 0) keep the fight as it was; the others cost shards, which victories give (some for being in it, the rest by what each did); price -1 is a boss's own (its <code>drop</code>). HP and MP come from a player's level (its table, by the class their gear makes them: taunt a Knight, heal a Healer, more magic than strength a Mage, else a Hybrid); the base's <code>hp</code> and <code>mp</code> are added on top (0 at first), its other stats are where everyone starts. Specials: twin, heal, sunder, taunt, life, mana, lucky, scope, ribbon, haste, firewall, mirror, feather, pearl, crest. Names 10 characters, tags 8.</p>
<form method="post" action="/admin/armory/gear"><input type="hidden" name="csrf" value="{{.CSRF}}">
<label>The catalog and every player's base stats <span class="opt">JSON</span></label>
<textarea name="json" rows="24" spellcheck="false" class="code" data-json="gear">{{.GearJSON}}</textarea>
<div class="jsonbar"><button type="button" class="plain small" data-fmt>Format</button><span class="jsonmsg" aria-live="polite"></span></div>
<div class="actions"><button class="a">Save</button><button class="plain" form="armoryreset" title="The catalog and base stats as the server came with them">As it came</button></div></form>
<form id="armoryreset" method="post" action="/admin/armory/reset" onsubmit="return confirm('The catalog and base stats as they came?')"><input type="hidden" name="csrf" value="{{.CSRF}}"></form></div>
<div class="win"><h3 class="disp">At a glance</h3>
<div class="jsonview" data-view="gear"><p class="hint">The catalog as a table shows here (with JavaScript).</p></div></div>
</div></div>{{end}}
</section>{{end}}

{{if .NewsOn}}<section id="news">
<div class="sechead"><h2 class="disp">News feeds</h2><p>Headlines from RSS or Atom feeds, fetched every 30 minutes, and from webhooks, sent to the server.</p></div>
<nav class="tabs" role="tablist" aria-label="News feeds">
<a href="#news/add" data-tab="add" role="tab">Add</a>
<a href="#news/feeds" data-tab="feeds" role="tab">Feeds<span class="n">{{len .Feeds}}</span></a>
</nav>
<div class="tabpanel" data-tab="add">
<div class="grid2 even">
<form method="post" action="/admin/news/add#news/feeds" class="win" data-newch="news">
<input type="hidden" name="csrf" value="{{.CSRF}}">
<h3 class="disp">Add a feed</h3>
<p class="hint">Paste an ordinary address: a YouTube channel, a GitHub project (its releases), a subreddit, a Bluesky profile or a web site; the server finds the feed.</p>
<div class="row"><div class="f"><label>Name <span class="opt">before its headlines</span></label><input type="text" name="name" maxlength="40" placeholder="MiSTer releases"></div>
<div class="f"><label>Address</label><input type="text" name="url" placeholder="https://github.com/MiSTer-devel/Main_MiSTer"></div></div>
<div class="checks"><label class="check"><input type="checkbox" name="approve"> Approve each headline first</label></div>
<div class="actions"><button class="x">Add</button></div>
</form>
<form method="post" action="/admin/news/hook#news/feeds" class="win" data-newch="news">
<input type="hidden" name="csrf" value="{{.CSRF}}">
<h3 class="disp">Add a webhook</h3>
<p class="hint">For news posted to the server instead of fetched: GitHub (releases and pushes) or anything that can post a title and a text.</p>
<div class="row"><div class="f"><label>Name</label><input type="text" name="name" maxlength="40" placeholder="Our server"></div>
<div class="f"><label>Kind</label><select name="kind"><option value="generic">Generic (title and text)</option><option value="github">GitHub</option></select></div></div>
<div class="checks"><label class="check"><input type="checkbox" name="approve" checked> Approve each headline first</label></div>
<div class="help">It gets an address and a key of its own; nothing else on the server is reached with them.</div>
<div class="actions"><button class="x">Add</button></div>
</form>
<div class="win"><h3 class="disp">In the town</h3>
<p class="hint">In a building's text: <code>{news}</code> the 3 newest from all feeds, <code>{news:Name}</code> one feed, <code>{latest}</code> the newest one. As a list: <em>News</em>; videos get their description and thumbnail in the viewer. Only headlines and the feed's name are shown; addresses on this computer or the home network are never fetched.</p>
<form method="post" action="/admin/news/refresh"><input type="hidden" name="csrf" value="{{.CSRF}}"><button class="plain small">Fetch all again</button></form>
</div>
</div>
</div>
<div class="tabpanel" data-tab="feeds">
{{if .Feeds}}<div class="chbar" data-for="news"><button type="button" class="plain small chnav" data-dir="-1" hidden>Previous</button><div class="chstrip" role="tablist" aria-label="Feeds">{{range $f := .Feeds}}<button type="button" role="tab" class="chtab" data-ch="{{$f.Name}}">{{$f.Name}}<span class="n">{{len $f.Items}}</span></button>{{end}}</div><button type="button" class="plain small chnav" data-dir="1" hidden>Next</button></div>{{end}}
{{range $f := .Feeds}}<div class="win card feed" data-chpanel="{{$f.Name}}">
<div class="head"><span class="ttl"><b class="t">{{$f.Name}}</b><span class="sub">{{if $f.Hook}}{{if eq $f.Hook "github"}}GitHub webhook{{else}}Webhook{{end}}{{if $f.Heard}} &middot; last call {{$f.Heard}}{{else}} &middot; no call yet{{end}}{{else}}{{$f.URL}}{{if $f.Fetched}} &middot; fetched {{$f.Fetched}}{{end}}{{end}}</span></span>{{if $f.Approve}}<span class="badge">Approve first</span>{{end}}</div>
{{if $f.Error}}<div class="msg err">{{$f.Error}}</div>{{end}}
{{if $f.Hook}}<div class="hookinfo">
<div class="f"><label>Address</label><input type="text" readonly value="{{$f.HookURL}}" onclick="this.select()"></div>
<div class="f"><label>Key</label><input type="text" readonly value="{{$f.Secret}}" onclick="this.select()"></div>
<div class="help">{{if eq $f.Hook "github"}}In the GitHub project: Settings, Webhooks, Add webhook. Payload URL: the address (your server's address on the internet for YOUR-SERVER); Content type: application/json; Secret: the key; events: Releases and Pushes. GitHub signs every call with the key and never sends the key itself.{{else}}POST to the address (your server's address on the internet for YOUR-SERVER): JSON <code>{"title": "...", "text": "..."}</code>, a form with title and text, or plain text whose first line is the title. Sign each call as GitHub does: the body's HMAC-SHA256 with the key in the header <code>X-Hub-Signature-256: sha256=&lt;hex&gt;</code>. The key itself is never sent (without HTTPS it could be read on the way). For example:
<pre class="hookex">body='{"title":"Server restart at 20:00"}'
sig=$(printf %s "$body" | openssl dgst -sha256 -hmac '{{$f.Secret}}' | sed 's/.* //')
curl -H 'Content-Type: application/json' -H "X-Hub-Signature-256: sha256=$sig" -d "$body" {{$f.HookURL}}</pre>{{end}} The same body twice is one headline. Anyone with the key can post headlines here: keep it like a password.</div>
{{if $f.Refused}}<div class="msg err">Turned away: {{$f.Refused}}</div>{{end}}
<form method="post" action="/admin/news/hooktest" class="actions"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="name" value="{{$f.Name}}"><button class="plain small">Send a test</button></form>
</div>{{end}}
<details class="fold" open><summary>{{len $f.Items}} headlines</summary>
<table class="items">{{range $f.Items}}<tr><td>{{.When}}</td><td>{{.Title}}</td><td class="right">{{if .Rejected}}<span class="badge red">Rejected</span>{{else if .Approved}}<span class="badge grn">Shown</span>{{else}}
<form method="post" action="/admin/news/decide" class="btns"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="name" value="{{$f.Name}}"><input type="hidden" name="id" value="{{.ID}}"><input type="hidden" name="ok" value="1"><button class="y small">Approve</button></form>
<form method="post" action="/admin/news/decide" class="btns"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="name" value="{{$f.Name}}"><input type="hidden" name="id" value="{{.ID}}"><button class="danger small">Reject</button></form>{{end}}</td></tr>{{end}}</table>
</details>
<form method="post" action="/admin/news/remove" onsubmit="return confirm('Remove this {{if $f.Hook}}webhook? Its address stops working.{{else}}feed?{{end}}')" class="actions end"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="name" value="{{$f.Name}}"><button class="danger small">Remove the {{if $f.Hook}}webhook{{else}}feed{{end}}</button></form></div>
{{else}}<p class="empty">No feeds yet: add one under <a href="#news/add">Add</a>.</p>{{end}}
</div>
</section>{{end}}

<section id="games">
<div class="sechead"><h2 class="disp">Games</h2><p>The games the server hands out: they show on the MiSTers in <code>_Netplay/Server games</code> (RAM only).</p></div>
<nav class="tabs" role="tablist" aria-label="Games">
{{range .Games}}<a href="#games/{{.Key}}" data-tab="{{.Key}}" role="tab">{{.Tab}}<span class="n">{{len .Files}}</span></a>
{{end}}<a href="#games/week" data-tab="week" role="tab">Game of the week</a>
</nav>
{{range $g := .Games}}<div class="tabpanel" data-tab="{{$g.Key}}">
<form method="post" action="/admin/games/upload" enctype="multipart/form-data" class="win">
<input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="core" value="{{$g.Key}}">
<p class="hint">Only add games you may share, such as your own and homebrew. You can also put files straight into the server's <code>roms/{{$g.Dir}}</code> folder.</p>
<div class="row"><div class="f"><label>{{$g.Label}} <span class="opt">{{$g.Exts}}</span></label><input type="file" name="files" multiple></div></div>
<div class="actions"><button class="x">Add</button></div></form>
<div class="win">{{if $g.Files}}<table>{{range $g.Files}}<tr><td>{{.Name}}</td><td class="right hint">{{kb .Size}}</td><td class="right">
<form method="post" action="/admin/games/delete" onsubmit="return confirm('Delete this game from the server?')"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="core" value="{{$g.Key}}"><input type="hidden" name="name" value="{{.Name}}"><button class="danger small">Delete</button></form></td></tr>{{end}}</table>
{{else}}<p class="empty">No {{$g.Tab}} games yet.</p>{{end}}</div>
</div>{{end}}
<div class="tabpanel" data-tab="week">
<div class="win"><h3 class="disp">Game of the week</h3>
<p class="hint">The best score of each player in that time ranks them (games with a score description, played on netplay). When it ends the winner goes on the news line. In texts <code>{week}</code>; first in a building's <em>High scores</em> list.</p>
{{if .Week}}<div class="grid2"><div><span class="lab">Now</span><p><b>{{.Week.Game}}</b> until {{.Week.Until}}{{if .Week.Again}} (then again){{end}}</p>
{{if .Week.Top}}<ul class="plain">{{range .Week.Top}}<li>{{.}}</li>{{end}}</ul>{{else}}<p class="empty">No scores yet.</p>{{end}}
<form method="post" action="/admin/week/stop" class="actions" onsubmit="return confirm('End the week now? Its leader wins.')"><input type="hidden" name="csrf" value="{{.CSRF}}"><button class="danger small">End it now</button></form></div>
<div><span class="lab">Earlier weeks</span>{{if .Weeks}}<ul class="hint list">{{range .Weeks}}<li>{{.}}</li>{{end}}</ul>{{else}}<p class="empty">None.</p>{{end}}</div></div>{{end}}
{{if .WeekGames}}<form method="post" action="/admin/week/start"><input type="hidden" name="csrf" value="{{.CSRF}}">
<div class="fields"><div class="f"><label>Game</label><select name="game">{{range .WeekGames}}<option>{{.}}</option>{{end}}</select></div>
<div class="f narrow"><label>Days</label><input type="number" name="days" min="1" max="14" value="7"></div></div>
<label class="check"><input type="checkbox" name="again" checked> Start the same game again when it ends</label>
<div class="actions"><button class="a">{{if .Week}}Start a new week{{else}}Start the week{{end}}</button></div></form>
{{else}}<p class="empty">No game has a score description yet.</p>{{end}}
{{if and (not .Week) .Weeks}}<span class="lab">Earlier weeks</span><ul class="hint list">{{range .Weeks}}<li>{{.}}</li>{{end}}</ul>{{end}}
</div>
</div>
</section>

{{if .BSXOn}}<section id="satellawave">
<div class="sechead"><h2 class="disp">SatellaWave import</h2><p>A broadcast made with SatellaWave replaces the town while it is chosen under Town.</p></div>
<div class="grid2">
<form method="post" action="/admin/satdata" enctype="multipart/form-data" class="win">
<input type="hidden" name="csrf" value="{{.CSRF}}">
<p class="hint">From <a href="https://github.com/LuigiBlood/sat_wave">SatellaWave</a> ("Export as BSX*-*.bin"): pick all files of the export folder, or one zip of them.</p>
<label>Files</label><input type="file" name="files" multiple accept=".bin,.zip">
<div class="checks"><label class="check"><input type="checkbox" name="use" checked> Send it right away</label></div>
<div class="actions"><button class="x">Import</button></div></form>
<div class="win">
{{if .SatData}}<table><tr><th>File</th><th class="right">Bytes</th></tr>{{range .SatData}}<tr><td>BSX{{hex .LCI}}-{{.N}}.bin</td><td class="right">{{len .Data}}</td></tr>{{end}}</table>
<form method="post" action="/admin/satdata/remove" class="actions"><input type="hidden" name="csrf" value="{{.CSRF}}"><button class="danger small">Remove the imported broadcast</button></form>
{{else}}<p class="empty">No SatellaWave broadcast imported.</p>{{end}}
</div></div>
</section>{{end}}

{{if or .HistoryOn .MembersOn}}<section id="players">
<div class="sechead"><h2 class="disp">Players</h2><p>Who played what with whom, kept by the server itself: a match is a host (player 1) and a join (player 2) the server paired, from MiSTers, Mesen or anything that speaks its lobby. Kept {{.HSum.Months}} months in the data folder; the names are the ones in each <code>netplay.ini</code>.</p></div>
{{if .HistoryOn}}<div class="win"><dl class="facts four">
<div><dt>Matches today</dt><dd>{{.HSum.MatchesToday}}</dd></div>
<div><dt>This week</dt><dd>{{.HSum.MatchesWeek}}</dd><dd class="hint">{{.HSum.HoursWeek}} h of play</dd></div>
<div><dt>Kept</dt><dd>{{.HSum.Total}}</dd><dd class="hint">matches in {{.HSum.Months}} months</dd></div>
<div><dt>Players</dt><dd>{{.HSum.Players}}</dd></div>
</dl></div>{{end}}
<nav class="tabs" role="tablist" aria-label="Players">
{{if .HistoryOn}}<a href="#players/list" data-tab="list" role="tab">Players<span class="n">{{.HSum.Players}}</span></a>
{{end}}{{if .MembersOn}}<a href="#players/members" data-tab="members" role="tab">Member cards<span class="n">{{len .Members}}</span></a>
{{end}}{{if .HistoryOn}}<a href="#players/matches" data-tab="matches" role="tab">Matches</a>
{{end}}<a href="#players/backup" data-tab="backup" role="tab">Backup</a>
</nav>
{{if .HistoryOn}}<div class="tabpanel" data-tab="list">
<div class="win"><h3 class="disp">The players</h3>
{{if .HPlayers}}<table class="tbl"><tr><th>Name</th><th>Last seen</th><th class="num">Matches</th><th class="num">Played</th><th>Plays most</th><th>Plays most with</th><th class="num">Scores</th><th></th></tr>
{{range .HPlayers}}<tr><td><b>{{.Name}}</b>{{if .Member}} <code class="hint">{{.Number}}</code>{{else}} <span class="hint">guest</span>{{end}}</td><td>{{when .Last}}</td><td class="num">{{.Matches}}</td><td class="num">{{hours .Minutes}}</td><td>{{if .Game}}{{.Game}} <span class="hint">({{.GameN}})</span>{{end}}</td><td>{{if .Rival}}{{.Rival}} <span class="hint">({{.RivalN}})</span>{{end}}</td><td class="num">{{.Scores}}</td>
<td><form method="post" action="/admin/history/forget" onsubmit="return confirm('Forget {{.Name}}? Their scores go, and their name goes from the matches.')"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="key" value="{{.Key}}"><input type="hidden" name="name" value="{{.Name}}"><button class="danger small">Forget</button></form></td></tr>{{end}}</table>
{{else}}<p class="empty">Nobody yet: a player shows here after a match, a score or a visit to the town.</p>{{end}}
</div>

</div>{{end}}
{{if .MembersOn}}<div class="tabpanel" data-tab="members">
<div class="win">
<div class="boxhead"><div><h3 class="disp">Member cards <span class="badge">{{len .Members}}</span></h3>
<p class="hint">Each MiSTer logs in with a key of its own, made by itself (nothing to type). A member's name is theirs alone: anyone else with it shows as Name~.
{{if eq .MembersMode "approve"}}<b>Closed server, you approve:</b> only members play, and a new card waits here until you approve it.{{else if eq .MembersMode "required"}}<b>Closed server:</b> only members play; anyone with the server's key becomes a member.{{else}}<b>Open server:</b> anyone with the server's key plays; members keep their names.{{end}} (<code>members=</code> in {{.Ini}}: on, required, approve or off.)</p></div></div>
<div class="newmember"><span class="lab">New member</span>
<form method="post" action="/admin/members/new" class="inline"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="text" name="name" maxlength="12" placeholder="Their name" required aria-label="Their name"><button class="x small">Make a card</button></form>
<p class="hint">For someone you let in yourself: your browser saves <code>member.key</code>; it goes on their SD card as <code>/media/fat/netplay/member.key</code> (in place of the card their MiSTer made). The server keeps only its public half, so the file is given this once. Reload this page to see them below.</p></div>
{{if .Members}}<table class="tbl"><tr><th>Name</th><th>Member number</th><th>Since</th><th>Last login</th><th></th></tr>
{{range .Members}}<tr{{if .Pending}} class="waits"{{end}}><td><b>{{.Name}}</b>{{if .Pending}} <span class="badge yel">Waits for approval</span>{{end}}{{if .Blocked}} <span class="badge red">Blocked</span>{{end}}</td><td><code>{{.Number}}</code></td><td>{{day .Created}}</td><td>{{if .Last.IsZero}}<span class="hint">never</span>{{else}}{{when .Last}}{{end}}</td>
<td class="acts"><form method="post" action="/admin/members" class="btns"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="key" value="{{.Key}}">{{if .Pending}}<button class="y small" name="what" value="approve">Approve</button> {{end}}{{if .Blocked}}<button class="plain small" name="what" value="unblock">Unblock</button>{{else}}<button class="plain small" name="what" value="block">Block</button>{{end}}</form>
<form method="post" action="/admin/members" class="btns" onsubmit="return confirm('Remove {{.Name}}\'s card? The name becomes free; their matches and scores stay under it.')"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="key" value="{{.Key}}"><button class="danger small" name="what" value="remove">{{if .Pending}}Turn away{{else}}Remove{{end}}</button></form>
{{if and $.HistoryOn (not .Pending)}}<form method="post" action="/admin/members" class="btns" onsubmit="return confirm('Remove {{.Name}}\'s card and forget them? Their scores go, and their name goes from the matches.')"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="key" value="{{.Key}}"><button class="danger small" name="what" value="forget">Remove and forget</button></form>{{end}}</td></tr>{{end}}</table>
<p class="hint">Block stops a card working here (Unblock lets it back). Remove frees the name: their matches and scores stay under it, and that MiSTer becomes a new member if it logs in again. Remove and forget also takes their scores and their name out of the matches.</p>
{{else}}<p class="empty">No member yet: a MiSTer shows here when it logs in (or when you make a card).</p>{{end}}
</div>
</div>{{end}}
{{if .HistoryOn}}<div class="tabpanel" data-tab="matches">
<div class="win"><h3 class="disp">The latest matches</h3>
{{if .HMatches}}<table class="tbl"><tr><th>Ended</th><th>Player 1</th><th>Player 2</th><th>Game</th><th class="num">Time</th><th>How</th></tr>
{{range .HMatches}}<tr><td>{{when .When}}</td><td>{{if .P1}}{{.P1}}{{else}}<span class="hint">someone</span>{{end}}</td><td>{{if .P2}}{{.P2}}{{else}}<span class="hint">someone</span>{{end}}</td><td>{{.Game}} <span class="hint">{{.Core}}</span></td><td class="num">{{hours .Minutes}}</td><td>{{if .Direct}}direct{{else}}through the server{{end}}</td></tr>{{end}}</table>
{{else}}<p class="empty">No matches yet.</p>{{end}}
</div>
</div>{{end}}
<div class="tabpanel" data-tab="backup">
<div class="win"><h3 class="disp">Backup</h3>
<p class="hint">Everything the server keeps, as a zip: the data folder (the players, the history{{if .BSXOn}}, the scores{{end}}) and the Satellaview folder. Not the settings file (it has the keys) and not the games. To put one back: stop the server, unpack it next to the program, start it.</p>
<form method="post" action="/admin/backup"><input type="hidden" name="csrf" value="{{.CSRF}}"><button class="plain small">Download a backup</button></form>
</div>
</div>
</section>{{end}}

<section id="features">
<div class="sechead"><h2 class="disp">Features</h2><p>Netplay (the lobby and the relay) is the server; the rest is up to you. Each is one line in <code>{{.Ini}}</code>, on or off; a change here is saved there and takes effect when the server starts again.</p></div>
<div class="cards feats">
{{range .Features}}<div class="win"><div class="head"><h3 class="disp">{{.Label}}</h3>
<span class="badge {{if .On}}grn{{end}}">{{if .On}}On{{else}}Off{{end}}</span>{{if .Restart}}<span class="badge red">{{if .Ini}}on{{else}}off{{end}} after a restart</span>{{end}}</div>
<p class="hint">{{.Text}}</p>
<form method="post" action="/admin/features"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="feature" value="{{.Key}}">
{{if .Ini}}<button class="plain small" name="value" value="off">Turn off</button>{{else}}<button class="y small" name="value" value="on">Turn on</button>{{end}}
<span class="hint"><code>{{.Key}}={{if .Ini}}on{{else}}off{{end}}</code></span></form>
</div>{{end}}
</div>
<div class="win" id="encryption"><div class="head"><h3 class="disp">Encryption</h3><span class="badge {{if .TLSPrint}}grn{{end}}">{{if .TLSPrint}}On{{else}}Off{{end}}</span></div>
{{if .TLSPrint}}<p class="hint">The MiSTers' requests (the games, the rooms, the town, the member cards) go encrypted on the same port; plain HTTP still works for older MiSTers and Mesen. The certificate is this server's own. A MiSTer keeps its fingerprint the first time it connects and refuses any other, so nobody on the way can pose as this server. To give it to a MiSTer ahead, put <code>server_pin=</code> and the fingerprint (spaces or not) in its <code>netplay.ini</code>.</p>
<div class="f"><label>Fingerprint (SHA-256 of the certificate)</label><input type="text" readonly value="{{.TLSPrint}}" onclick="this.select()" class="mono"></div>
<p class="hint">The certificate and its key are <code>tls-cert.pem</code> and <code>tls-key.pem</code> in the data folder: keep them with the backup. A new pair means a new fingerprint, and every MiSTer that has met this server refuses it until its line in <code>netplay/servers.txt</code> is removed.</p>
{{else}}<p class="hint">The MiSTers' requests go unencrypted: <code>tls=off</code> in the settings file, or the certificate could not be read (the server's log says why).</p>{{end}}
</div>
<p class="hint"><code>admin=off</code> turns this page off; that one is only in the settings file.</p>
</section>

{{if .UpdatesOn}}<section id="updates">
<div class="sechead"><h2 class="disp">Updates</h2><p>New releases of this server, from this project's releases on GitHub. The server asks once a day while this page is open; Install puts a new one in place and restarts.</p></div>
<div class="grid2">
<div class="win"><h3 class="disp">This server</h3>
<dl class="facts">
<div><dt>Running</dt><dd>{{.Upd.Version}}</dd><dd class="hint">{{.Upd.Platform}}</dd></div>
<div><dt>Latest release</dt><dd>{{if .Upd.Latest}}{{.Upd.Latest}}{{else}}not known yet{{end}}</dd><dd class="hint">{{if .Upd.Checked}}asked {{.Upd.Checked}}{{else}}not asked yet{{end}}</dd></div>
</dl>
{{if .Upd.Err}}<p class="msg err">The last check: {{.Upd.Err}}</p>{{end}}
{{if .Upd.Newer}}<p class="lead">{{.Upd.Latest}} is out. <a href="{{.Upd.ReleaseURL}}" target="_blank" rel="noopener">What is new in it</a></p>
{{if .Upd.Why}}<p class="hint">{{.Upd.Why}}</p>{{else}}<form method="post" action="/admin/update/install" id="upd-install"><input type="hidden" name="csrf" value="{{.CSRF}}">
<p class="hint">It fetches the server for this computer from the release, checks it against the release's signed list and that it starts, keeps this one as <code>.old</code> beside it and restarts.{{if .RoomsNow}} The {{.RoomsNow}} room{{if gt .RoomsNow 1}}s{{end}} open now end{{if eq .RoomsNow 1}}s{{end}}: the players host again.{{end}} This page is back in a few seconds.</p></form>{{end}}
{{else if and .Upd.Latest (not .Upd.Err)}}<p class="lead">This is the latest release.</p>{{end}}
{{if and .Upd.Why (not .Upd.Newer)}}<p class="hint">{{.Upd.Why}}</p>{{end}}
<form method="post" action="/admin/update/check" id="upd-check"><input type="hidden" name="csrf" value="{{.CSRF}}"></form>
<div class="actions">{{if and .Upd.Newer (not .Upd.Why)}}<button class="y" form="upd-install"{{if .Upd.Busy}} disabled{{end}}>Install {{.Upd.Latest}} and restart</button>{{end}}<button class="plain" form="upd-check">Check now</button></div>
</div>
<div class="win"><h3 class="disp">The MiSTers</h3>
<p>A MiSTer gets new netplay cores, <code>MiSTer_online</code> and the scripts from the same releases with <b>update_all</b> or downloader, once <code>downloader_misternetplay.ini</code> from the release's zip is in the root of its SD card. After an update its player runs Scripts, <code>netplay_on</code>; the MiSTer says so when it starts.</p>
<p class="hint">Without the file a MiSTer is updated as before: the release's SD card folder copied over, then <code>netplay_on</code>.</p>
</div>
</div>
</section>{{end}}

<section id="look">
<div class="sechead"><h2 class="disp">Look</h2><p>The logo and the heading font of this page and the status page. Without them the pages use the server's own heading font, Netplay Display, and MiSTer-Kun, the MiSTer FPGA cat, in their own colours (also the tab's icon). The files can also be put in <code>{{if .LookDir}}{{.LookDir}}{{else}}look{{end}}</code> by hand: <code>logo.png</code> (or <code>.jpg</code>, <code>.gif</code>, <code>.webp</code>) and <code>heading.ttf</code> (or <code>.otf</code>, <code>.woff</code>, <code>.woff2</code>).</p></div>
<div class="grid2">
<form method="post" action="/admin/look" enctype="multipart/form-data" class="win">
<input type="hidden" name="csrf" value="{{.CSRF}}">
<h3 class="disp">Logo</h3>
<div class="lookpv">{{if .Look.Logo}}<img src="{{.Look.Logo}}" alt="The logo now">{{else}}<span class="hint">No logo of your own: the pages show MiSTer-Kun, the MiSTer FPGA cat, in their colours.</span>{{end}}</div>
<label for="lk-logo">A picture <span class="opt">PNG, JPEG, GIF or WebP, at most 512 KB, shown 40 pixels high</span></label>
<input id="lk-logo" type="file" name="logo" accept="image/png,image/jpeg,image/gif,image/webp">
<div class="actions"><button>Use it</button>{{if .Look.Logo}}<button class="danger" form="lk-nologo">Remove the logo</button>{{end}}</div>
</form>
<form method="post" action="/admin/look" enctype="multipart/form-data" class="win">
<input type="hidden" name="csrf" value="{{.CSRF}}">
<h3 class="disp">Heading font</h3>
<div class="lookpv"><span class="disp sample">Broadcast Studio</span><span class="hint">{{if .Look.OwnFont}}Your font.{{else}}The server's own: Netplay Display.{{end}}</span></div>
<label for="lk-font">A font <span class="opt">TTF, OTF, WOFF or WOFF2, at most 2 MB</span></label>
<input id="lk-font" type="file" name="heading" accept=".ttf,.otf,.woff,.woff2">
<div class="actions"><button>Use it</button>{{if .Look.OwnFont}}<button class="plain" form="lk-nofont">The server's own again</button>{{end}}</div>
</form>
</div>
<form id="lk-nologo" method="post" action="/admin/look/remove"><input type="hidden" name="csrf" value="{{.CSRF}}"><input type="hidden" name="what" value="logo"></form>
<form id="lk-nofont" method="post" action="/admin/look/remove"><input type="hidden" name="csrf" value="{{.CSRF}}"><input type="hidden" name="what" value="heading"></form>
<p class="hint">Use only a logo and a font you may put on a web page: your own, or ones whose licence allows it.</p>
</section>

<section id="help">
<div class="sechead"><h2 class="disp">Help</h2><p>What this server does, where to start, and where each thing is. Parts that are turned off under <a href="#features">Features</a> are left out here.</p></div>
<div class="grid2 even">
<div class="win"><h3 class="disp">Start here</h3>
<ol class="steps">
<li><b>Netplay works already.</b> A MiSTer with this server in its <code>netplay.ini</code> (<code>server=</code> the address, <code>key=</code> the key) hosts and joins rooms from the OSD: Netplay, then Host or Join. The <a href="/">status page</a> shows the open rooms and the games.</li>
<li><b>Share games</b> under <a href="#games">Games</a>, only ones you may share: the MiSTers find them in <code>_Netplay/Server games</code>.</li>
{{if .BSXOn}}<li><b>Build the town</b> under <a href="#town/buildings">Town: Buildings</a>: each building gets a name, a message and a list, what is inside; the welcome message is under <a href="#town/welcome">Welcome</a>. <b>Publish</b> sends all three tabs to the MiSTers with the BS-X game.</li>
<li><b>Fill it</b>: {{if .ArticlesOn}}write <a href="#articles">articles</a>, {{end}}{{if .PollsOn}}ask a <a href="#polls">poll or quiz</a>, {{end}}{{if .RadioOn}}put <a href="#radio">radio stations</a> on the air, {{end}}{{if .ProgramsOn}}plan <a href="#programs">programs</a> on a <a href="#programs/tv">TV channel</a>, {{end}}{{if .MagsOn}}put scanned <a href="#magazines">magazines</a> on the shelf, {{end}}{{if .BossOn}}send a <a href="#events">boss</a>, {{end}}{{if .NewsOn}}add <a href="#news">news feeds</a>, {{end}}then give a building that list under Town.</li>{{end}}
<li><b>Make it yours</b> under <a href="#look">Look</a> (a logo and a heading font for these pages) and <a href="#features">Features</a> (what the server runs).</li>
</ol></div>
<div class="win"><h3 class="disp">Good to know</h3>
<ul class="list helplist">
{{if .BSXOn}}<li>The MiSTers get changes within 30 seconds; a program going on or off the air goes out at once.</li>
<li>Times (the radio, the programs, the TV channels and the BS-X's own clock) follow the broadcast's clock: its zone is under <a href="#town/welcome">Town: Welcome</a>.</li>
<li>A building's message can hold placeholders filled in as it goes out, such as <code>{rooms}</code>, <code>{online}</code>{{if .RadioOn}}, <code>{radio}</code>{{end}}{{if .ProgramsOn}}, <code>{programs}</code>{{end}}{{if .NewsOn}}, <code>{news}</code>{{end}}: Town lists them all.</li>
<li>The screens beside the forms show the SNES's screen as it will be.</li>{{end}}
{{if .ProgramsOn}}<li>A MiSTer plays a program straight from the broadcast and keeps nothing of it on its SD card, unless its <code>netplay.ini</code> has <code>bsx_keep=on</code>.</li>{{end}}
<li>Sections with several parts have tabs at the top; a long row of them (the radio's stations, the news feeds) scrolls with Previous and Next. After a form you come back to the same tab and place on this page.</li>
{{if .MagsOn}}<li>A magazine's pages are made in the background, a few seconds each on a Raspberry Pi. Faster: drag the magazines onto <code>make-magazine.bat</code> on a PC and upload the <code>.npmag</code> files it makes (Magazines, Add a magazine). A large file can also be copied into <code>{{.MagsInbox}}</code> on the server.</li>{{end}}
{{if .RadioOn}}<li>A long list of songs (a station's, the library) has a search above it and shows 50 at a time.</li>{{end}}
{{if or .HistoryOn .MembersOn}}<li>Everything the server keeps goes into one zip under <a href="#players/backup">Players: Backup</a>.</li>{{end}}
<li>The server's version is on the <a href="#overview">Overview</a> and on the status page. A build that is not an official release says "modified", and the MiSTers tell their players so; a MiSTer of another version than the server warns too.</li>
{{if .UpdatesOn}}<li>New releases show under <a href="#updates">Updates</a>, with Install for this server. A MiSTer updates with update_all once <code>downloader_misternetplay.ini</code> from the release's zip is on its SD card.</li>{{end}}
<li>The <a href="#log">Log</a> keeps what was changed here, and when.</li>
</ul></div>
</div>
<div class="win"><h3 class="disp">Where things are</h3>
<table class="helptbl"><tr><th>Section</th><th>What it is for</th>{{if .BSXOn}}<th>A building's list</th>{{end}}</tr>
<tr><td><a href="#overview">Overview</a></td><td>The server{{if .BSXOn}} and its broadcast{{end}} at a glance.</td>{{if .BSXOn}}<td></td>{{end}}</tr>
{{if .BSXOn}}<tr><td><a href="#town">Town</a></td><td>The BS-X map, in three tabs. Welcome: the broadcast (this town or SatellaWave), the welcome message, the season and the music, the news line, the broadcast's time zone. Buildings: their names, messages and lists. People: who walks about. Publish sends all three.</td><td>Rooms, The server's games, High scores</td></tr>
<tr><td><a href="#schedule">Schedule</a></td><td>The town's week, what is on now and day by day: {{if .ProgramsOn}}the programs and the TV channels, {{end}}{{if .RadioOn}}the radio, {{end}}{{if .BossOn}}the boss, {{end}}{{if .PollsOn}}a live quiz, the players' challenges, {{end}}the game of the week. Also a page for everyone at /schedule unless you turn it off there.</td><td>Schedule</td></tr>{{end}}
{{if .ArticlesOn}}<tr><td><a href="#articles">Articles</a></td><td>Text, pictures and slideshows, with colours of their own: Write a new one, Published to change or remove one. A category is also a magazine; the daily paper gathers the day.</td><td>Articles, Articles: a category, Magazine, Daily paper</td></tr>{{end}}
{{if .PollsOn}}<tr><td><a href="#polls">Polls</a></td><td>Polls and quizzes answered with A, B, X and Y (Ask a new one, Published with their votes and Go live, a quiz live for everyone at once), and the Challenge board.</td><td>Polls and quizzes, Challenge board</td></tr>{{end}}
{{if .RadioOn}}<tr><td><a href="#radio">Radio</a></td><td>Stations that play their songs round and round, always or at set hours; the library of every song.</td><td>Radio</td></tr>{{end}}
{{if .ProgramsOn}}<tr><td><a href="#programs">Programs</a></td><td>Satellaview and MSU-1 games the MiSTers download and start, with their hours; TV channels, a building's own schedule day by day.</td><td>Programs, TV channel</td></tr>{{end}}
{{if .MagsOn}}<tr><td><a href="#magazines">Magazines</a></td><td>Scanned magazines: the shelf (add one, how far each is made, its title), and the pages with their marks, regions with a title and their text{{if .MagsOCR}}, typed or read from the scan{{end}}.</td><td>Magazines</td></tr>{{end}}
{{if .BossOn}}<tr><td><a href="#events">Events</a></td><td>A boss that comes to town and its fight (its strength, pace, mechanics and art), or a boss rush of several in a row and its ranking, bosses of your own made from the drawn ones, and the players' levels and gear. Between fights the same lists give the armory, where players dress their hero; the arena's players duel each other. Battle music: a boss's own, and the arena's under The arena. Boss and events under Features turns all of it on or off.</td><td>Boss event, Boss fight only, Boss rush, The arena</td></tr>{{end}}
{{if .NewsOn}}<tr><td><a href="#news">News feeds</a></td><td>Headlines from RSS, YouTube, GitHub, Reddit or Bluesky, and from webhooks: Add one, Feeds shows one at a time with its headlines.</td><td>News, News: a feed</td></tr>{{end}}
<tr><td><a href="#games">Games</a></td><td>The games the server hands out, a tab for each core (add and delete them there), and the game of the week.</td>{{if .BSXOn}}<td>The server's games, High scores</td>{{end}}</tr>
{{if or .HistoryOn .MembersOn}}<tr><td><a href="#players">Players</a></td><td>Who played what with whom, in tabs: Players, Member cards, Matches and Backup.</td>{{if .BSXOn}}<td>Member Office</td>{{end}}</tr>{{end}}
{{if .BSXOn}}<tr><td><a href="#satellawave">SatellaWave</a></td><td>A broadcast made with SatellaWave, sent in place of the town.</td><td></td></tr>{{end}}
<tr><td><a href="#features">Features</a></td><td>Turn parts of the server on or off.</td>{{if .BSXOn}}<td></td>{{end}}</tr>
{{if .UpdatesOn}}<tr><td><a href="#updates">Updates</a></td><td>Whether a new release is out, and Install for this server.</td>{{if .BSXOn}}<td></td>{{end}}</tr>{{end}}
<tr><td><a href="#look">Look</a></td><td>Your logo and heading font on these pages and the status page.</td>{{if .BSXOn}}<td></td>{{end}}</tr>
<tr><td><a href="#log">Log</a></td><td>What was changed on this page.</td>{{if .BSXOn}}<td></td>{{end}}</tr>
</table></div>
<div class="win"><h3 class="disp">Common tasks</h3>
<dl class="howto">
<dt>let a friend play here?</dt><dd>Their MiSTer's <code>netplay.ini</code> gets <code>server=</code> this server's address and <code>key=</code> its key.{{if .MembersOn}} With member cards each MiSTer also gets a card of its own: see <a href="#players/members">Players: Member cards</a>.{{end}}</dd>
{{if .ProgramsOn}}<dt>put a game on in the town every Friday at 20:00?</dt><dd>Add the game under <a href="#programs/list">Programs</a>. Under <a href="#programs/tv">TV schedule</a> make a channel, then Put a program on: the day, 20:00 to 22:00, Repeat every week. Under <a href="#town/buildings">Town: Buildings</a> give a building the list TV channel. Tick "Only when a channel has it" on the program to keep it off the air otherwise.</dd>
<dt>fill a whole month?</dt><dd>Plan one week on the channel, then Copy this week to the next weeks. What would overlap is left out.</dd>{{end}}
{{if .RadioOn}}<dt>play music in the town?</dt><dd>Under <a href="#radio">Radio</a> put a station on the air and drop MP3s or music modules on it; give a building the list Radio.</dd>{{end}}
{{if .MagsOn}}<dt>put a scanned magazine in the town?</dt><dd>Under <a href="#magazines/shelf">Magazines</a> upload its CBR, CBZ or PDF (or a <code>.npmag</code> made with <code>make-magazine.bat</code> on a PC: quicker); under <a href="#town/buildings">Town: Buildings</a> give a building the list Magazines. Under <a href="#magazines/marks">Pages and marks</a> drag over an article to mark it: the reader lists the marks on Select{{if .MagsOCR}}, and Read the text puts the article's words on its mark for Y{{end}}.</dd>{{end}}
{{if .BSXOn}}<dt>show what is on in the town this week?</dt><dd>Give a building the list Schedule under <a href="#town/buildings">Town: Buildings</a>. The same week is under <a href="#schedule">Schedule</a>, and for everyone at <code>/schedule</code>, linked from the status page, unless you turn that off there.</dd>{{end}}
{{if .ArticlesOn}}<dt>write news for the town?</dt><dd>Under <a href="#articles/write">Articles: Write</a> write it, with pictures if you like (they get the SNES's colours), and give a building the list Articles. Own colours sets its background, text, header and footer.</dd>{{end}}
{{if .PollsOn}}<dt>run a quiz night?</dt><dd>Under <a href="#polls/ask">Polls: Ask</a> pick Quiz and put a <code>*</code> before each right answer; under <a href="#polls/published">Published</a> Go live at the time you like.</dd>{{end}}
{{if .BossOn}}<dt>send a boss?</dt><dd>Under <a href="#events/send">Events: A new boss</a> give it a name, its level and when it comes (its HP follows the level); give a building the list Boss event. Its fight lasts about 3 to 5 minutes for players on its level, alone or as a party; its pace (calm, normal, hectic) and Everyone on level are set with its fight. Players earn XP and levels in every fight; under <a href="#events/players">Players</a> a level can be set. Each player has one life: one knocked out stays down until a friend throws a Phoenix Down (each brings two, set under Player settings) or casts Life; when everyone in the fight is down, the party has fallen and is out until the boss comes again, while others in town may still fight it. Between fights the building gives ARMORY instead of FIGHT, a page of its own (after a victory A on the victory's screen goes there): there players pick their hero, its colours (Left and Right in the hero list) and gear, and keep them for the next fight. The heroes differ a little: Cael sturdier with a stronger guard, Veyra's spells stronger, Brann quicker with more critical blows, Astra heals more; the armory shows each one's lean.</dd>
<dt>give the arena or a boss its own music?</dt><dd>Under <a href="#events/arena">Events: The arena</a> give the duels an MP3; every duel plays it. A boss's music is sent with it under <a href="#events/send">A new boss</a>; each of your <a href="#events/own">own bosses</a> can have its own on its card, and plays it wherever it is sent. In a boss rush each boss plays its own as it comes, and one without plays the first boss's.</dd>
<dt>hold duels between players?</dt><dd>Give a building the list Arena. Its DUEL program shows who else is in the arena: a player challenges one with A, the other accepts or declines. A duel is one against one with their own hero, level and gear: the bar fills all the time (who waits in the menus loses turns), a spell takes 1.5 s to cast and the other sees only that something is cast, and Reflect, Protect, Shell and Guard defend against what is coming. A win moves the rating (Elo) and gives a few shards, a day's first ten wins; the list's second page is the ranking.</dd>
<dt>give players a choice of spells?</dt><dd>Every player carries four spells, the same in the boss fight and the arena's duels, and picks them in the armory's SPELLS row. Fire, Ice, Bolt, Cure and Life are everyone's (Fire, Ice, Cure and Life carried at first); Holy, Drain, Poison, Slow, Silence, Regen, Haste and Dispel are bought there with shards. On a boss: Holy is its own element, Drain gives the caster half of its damage, Poison bites it for 30 s, Slow makes its moves rarer, Silence takes its magic away for a while, Dispel breaks its barrier and stops its regeneration, Haste and Regen help a friend. In a duel the same spells go on the other (Reflect sends them back), Haste and Regen on oneself, and Dispel takes the other's Reflect, Protect, Shell, Haste and Regen; Life is no use there. The spells are built in (not in the gear's JSON); <a href="#events/players">Players</a> shows what each one carries.</dd>
<dt>make gear worth having?</dt><dd>Every item a player owns can be refined in the armory with Y, +1 to +9, each step on a higher level (+1 on 5, +2 on 15, +9 on 85) and dearer (the item's price about times the step to the power 1.5). A step adds half of its bonuses again and a weapon 2 power, and a weapon's power counts in every blow, so a refined weapon on a high level hits far harder. Fights against bosses of higher levels give more shards (8 times on level 50), so the dear steps come within reach. <a href="#events/players">Players</a> shows each one's power and what they wear with its steps; a weapon's power is set in the gear's JSON under <a href="#events/playerset">Player settings</a> (power, 10 when none).</dd>
<dt>make a boss of your own?</dt><dd>Under <a href="#events/own">Events: Own bosses</a> give it a name and pick the boss it is based on, its look (a drawn one, or its own two frames on its card), the element it is weak to and the one it is strong in, and its temper. It fights as its base does (its strength, defence, phases and moves; its HP from its level), so it stays fair; its moves change element with it. On its card name its phases and moves and write the lines its phases begin with. Send it under <a href="#events/send">A new boss</a> (Or one of yours) or pick it as one of a rush's bosses.</dd>
<dt>hold a boss rush?</dt><dd>Under <a href="#events/send">A new boss</a> send the first boss as usual and pick up to four more under Then. They come one after another in the same fight, on the same level and HP. The best runs are under <a href="#events/rush">Boss rush</a>; give a building the list Boss rush to show them in town. With Comes back the rush comes again from its first boss.</dd>
<dt>change how the boss or its battlefield looks?</dt><dd>Under <a href="#events/bossset">Boss settings: Its art on the SNES</a> the fight shows as the SNES draws it. Download the boss's frames and the battlefield as PNG, touch them up in a paint program and upload them there again: what still fits the SNES (the sizes and colours are written beside the fields) is kept pixel for pixel, anything else is scaled and its colours made to fit. Own frames replace the boss's look; an own battlefield stays for every boss until Back to the built-in one. Built in there are three ways to pick from: each boss's own arena (Seraph Vorn's ruined temple in the clouds, the Abyssal Maw's sunken temple; the Heavenly Core for others), the Heavenly Core (golden light) for all, and the Starfield (space: stars drifting at their depth, a seal on the floor that lights up in turn); the pick holds for every boss and the armory. The arena's duels have a battlefield of their own: a cave with torches and a waterfall.</dd>
<dt>have the boss come every Thursday?</dt><dd>Under <a href="#events/send">A new boss</a> set Comes to a Thursday at the hour it should come, and Comes back: Every week. After each defeat or escape it is set for the next Thursday with all its HP. A defeated boss can also be brought back at once under <a href="#events/boss">The boss</a>: Again.</dd>{{end}}
<dt>change how these pages look?</dt><dd>Under <a href="#look">Look</a> give a logo and a heading font; the button at the top switches between dark and light.</dd>
{{if .UpdatesOn}}<dt>update the server and the MiSTers?</dt><dd>Under <a href="#updates">Updates</a> press Install when a new release is out: the server restarts by itself. On each MiSTer, update_all brings the new netplay files when <code>downloader_misternetplay.ini</code> is in the root of its SD card; then Scripts, <code>netplay_on</code>.</dd>{{end}}
</dl></div>
</section>
<section id="log">
<div class="sechead"><h2 class="disp">Log</h2><p>What was done on this page, newest first.</p></div>
<div class="win"><pre class="log">{{range .Audit}}{{.}}
{{else}}Nothing yet.{{end}}</pre></div>
</section>
</main></div>
{{end}}
`

const adminJS = `<script>
(function(){
"use strict";
document.documentElement.classList.add("js");
var FONT=atob("{{font}}"),F=new Uint8Array(FONT.length);for(var i=0;i<FONT.length;i++)F[i]=FONT.charCodeAt(i);
// the viewer's characters (bsx_view.go viewChars): ASCII and Latin-1, a few others folded
var FOLD={"‘":"'","’":"'","“":"\"","”":"\"","–":"-","—":"-","…":"...","Ł":"L","ł":"l","Š":"S","š":"s","Ž":"Z","ž":"z","Œ":"OE","œ":"oe","ą":"a","ę":"e","ć":"c","č":"c","ń":"n","ś":"s","ź":"z","ż":"z","ř":"r","ě":"e","ů":"u"};
function chars(s){var o="";s=s.replace(/\r\n/g,"\n");for(var i=0;i<s.length;i++){var c=s[i],n=s.charCodeAt(i);
 if(c=="\n"||c=="\r"||c=="\t"||n==0xA0)o+=" ";else if((n>=0x20&&n<0x7F)||(n>0xA0&&n<=0xFF))o+=c;else if(FOLD[c])o+=FOLD[c]}return o}
function wrap(s,n){var out=[],line="",w=s.split(/ +/).filter(function(x){return x.length});
 for(var i=0;i<w.length;i++){var x=w[i];while(x.length>n){if(line){out.push(line);line=""}out.push(x.slice(0,n));x=x.slice(n)}
  if(!line)line=x;else if(line.length+1+x.length<=n)line+=" "+x;else{out.push(line);line=x}}
 if(line||!out.length)out.push(line);return out}
function gi(n){if(n>=0x20&&n<0x7F)return n-0x20;if(n>=0xA0&&n<=0xFF)return n-0x41;return 0}
function c5(v){var r=v&31,g=v>>5&31,b=v>>10&31;return "rgb("+(r<<3|r>>2)+","+(g<<3|g>>2)+","+(b<<3|b>>2)+")"}
// an article's own colours as the server works them out (bsx_colours.go)
function s5(h){var n=parseInt(String(h).slice(1),16)||0;function q(x){return Math.floor((x*31+127)/255)}return q(n&255)<<10|q(n>>8&255)<<5|q(n>>16&255)}
function lum5(c){function ch(x){x=(x<<3|x>>2)/255;return x<=0.04045?x/12.92:Math.pow((x+0.055)/1.055,2.4)}return 0.2126*ch(c&31)+0.7152*ch(c>>5&31)+0.0722*ch(c>>10&31)}
function con5(a,b){var x=lum5(a),y=lum5(b);return (Math.max(x,y)+0.05)/(Math.min(x,y)+0.05)}
function let5(band,bg,tx){if(con5(bg,band)>=4.5)return bg;if(con5(tx,band)>=4.5)return tx;return con5(0x7FFF,band)>=con5(0,band)?0x7FFF:0}
function grey5(tx,bg){for(var k=2;;k--){var g=0;for(var s=0;s<15;s+=5){g|=Math.floor(((tx>>s&31)*(6-k)+(bg>>s&31)*k+3)/6)<<s}if(k==0||con5(g,bg)>=4.5)return g}}
// the viewer's colours (viewer.s paper and dark)
var P={bg:c5(0x679D),ink:c5(0x1463),foot:c5(0x2083),footT:c5(0x6BBE),head:c5(0x0C75),band:c5(0x1074),bandT:c5(0x6BBE),grey:c5(0x298D)};
var D={bg:c5(0x1042),ink:c5(0x7FFF),foot:c5(0x0821),footT:c5(0x6F7B)};
function glyph(ctx,x,y,code,col,s){var g=gi(code)*8;ctx.fillStyle=col;for(var r=0;r<8;r++){var b=F[g+r];if(!b)continue;for(var c=0;c<8;c++)if(b&(0x80>>c))ctx.fillRect(x+c*s,y+r*s,s,s)}}
function tall(ctx,x,y,str,col){ctx.fillStyle=col;for(var i=0;i<str.length;i++){var g=gi(str.charCodeAt(i))*8;for(var r=0;r<8;r++){var b=F[g+r];if(!b)continue;for(var c=0;c<8;c++)if(b&(0x80>>c))ctx.fillRect(x+i*8+c,y+r*2,1,2)}}}
function text(ctx,x,y,str,col,s){s=s||1;for(var i=0;i<str.length;i++)glyph(ctx,x+i*8*s,y,str.charCodeAt(i),col,s)}
// a BS-X message window (roughly: the BIOS has its own font)
function bsxmsg(cv,str){var lines=[];String(str).split(/\r|\n/).forEach(function(p){wrap(chars(p),28).forEach(function(l){lines.push(l)})});
 var rows=Math.max(4,lines.length),h=rows*12+8;if(cv.height!=h)cv.height=h;cv.style.width=(cv.width*2)+"px";var ctx=cv.getContext("2d");ctx.clearRect(0,0,cv.width,cv.height);
 lines.forEach(function(l,i){text(ctx,5,5+i*12,l,"rgba(0,0,0,.5)");text(ctx,4,4+i*12,l,"#f6efdc")})}
document.querySelectorAll("canvas.bsxmsg[data-text]").forEach(function(cv){bsxmsg(cv,cv.dataset.text)});
// the counters, the characters that cannot be shown, the welcome preview
function fold(s){return s.normalize("NFD").replace(/[̀-ͯ]/g,"").replace(/ß/g,"ss").replace(/[æÆ]/g,"ae").replace(/[‘’´\u0060]/g,"'").replace(/[“”«»]/g,'"').replace(/[–—]/g,"-")}
function check(el){var max=+el.dataset.max,f=fold(el.value.replace(/\r\n/g,"\n")),bad=[];
 for(var c of f){var o=c.charCodeAt(0);if(c!=="\n"&&(o<32||o>126)&&bad.indexOf(c)<0)bad.push(c)}
 var kept=f.split("").filter(function(c){var o=c.charCodeAt(0);return c==="\n"||(o>=32&&o<=127)}).join("");
 var cnt=el.nextElementSibling,bc=cnt.nextElementSibling,ph=/\{(rooms|players|online|challenges|messages|games|scores|record|week|ticker|boss|radio|news[^}]*|latest)\}/.test(el.value);
 cnt.textContent=kept.length+" / "+max+(ph?" (before the {…} placeholders are filled in)":"");cnt.className="count"+(kept.length>max?" bad":"");
 bc.textContent=bad.length?"Cannot be shown, will be left out: "+bad.join(" "):"";
 if(el.dataset.preview){var p=document.getElementById(el.dataset.preview);p.textContent=kept.slice(0,max);var cv=document.getElementById("pvc");if(cv)bsxmsg(cv,kept.slice(0,max))}}
document.querySelectorAll("[data-max]").forEach(function(el){el.addEventListener("input",function(){check(el)});check(el)});
var tf=document.getElementById("townform");if(tf)tf.addEventListener("input",function(e){if(e.target.form!==tf)return;var d=tf.querySelector(".dirty");if(d)d.classList.add("on")});
// the buildings: Add opens the new card (first in the list), Cancel empties and closes it;
// a card's title follows its name and its place; Remove marks the card until you publish
var nb=document.getElementById("newbld");if(nb){var ni=nb.querySelector("input[type=text]");if(ni&&!ni.value)nb.classList.add("closed")}
document.querySelectorAll("[data-add]").forEach(function(b){b.addEventListener("click",function(){var c=document.getElementById(b.dataset.add);if(!c)return;c.classList.remove("closed");c.scrollIntoView({behavior:"smooth",block:"center"});var i=c.querySelector("input[type=text]");if(i)setTimeout(function(){i.focus()},300)})});
document.querySelectorAll("[data-cancel]").forEach(function(b){b.addEventListener("click",function(){var c=document.getElementById(b.dataset.cancel);if(!c)return;c.querySelectorAll("input[type=text],textarea").forEach(function(e){e.value="";e.dispatchEvent(new Event("input",{bubbles:true}))});c.querySelectorAll("input[type=checkbox]").forEach(function(e){e.checked=false});c.classList.add("closed")})});
document.querySelectorAll(".card.bld").forEach(function(c){var n=c.querySelector("input[name$=_name]"),t=c.querySelector("[data-title]"),w=c.querySelector("select[data-where]"),sub=c.querySelector(".ttl .sub");
if(n&&t)n.addEventListener("input",function(){t.textContent=n.value.trim()||t.dataset.empty});
if(w&&sub)w.addEventListener("change",function(){sub.textContent=w.options[w.selectedIndex].text});
var r=c.querySelector("input[name$=_remove]");if(r)r.addEventListener("change",function(){c.classList.toggle("removing",r.checked)})});
// one section at a time from the menu
var secs=[].slice.call(document.querySelectorAll("main>section")),links=[].slice.call(document.querySelectorAll(".menu a[data-sec]"));
// tabs inside a section: #section/tab (the first when none or unknown)
function showTab(sec,tab){var bar=sec.querySelector(".tabs");if(!bar)return;var tl=[].slice.call(bar.querySelectorAll("a[data-tab]"));
 if(!tl.some(function(a){return a.dataset.tab==tab}))tab=tl.length?tl[0].dataset.tab:"";
 tl.forEach(function(a){var on=a.dataset.tab==tab;a.classList.toggle("on",on);a.setAttribute("aria-selected",on?"true":"false")});
 sec.querySelectorAll(".tabpanel").forEach(function(p){p.hidden=p.dataset.tab!=tab})}
function show(){var h=(location.hash||"#overview").slice(1),k=h.indexOf("/"),id=k<0?h:h.slice(0,k),tab=k<0?"":h.slice(k+1);if(!secs.some(function(s){return s.id==id}))id="overview";
 secs.forEach(function(s){s.hidden=s.id!=id;if(s.id==id)showTab(s,tab)});links.forEach(function(a){var on=a.dataset.sec==id;a.classList.toggle("on",on);if(on)a.setAttribute("aria-current","page");else a.removeAttribute("aria-current")});window.scrollTo({top:0,behavior:"instant"})}
// a form posts back to the same section and place (the answer's redirect has no hash)
document.addEventListener("submit",function(e){var f=e.target;if(!f||!f.method||f.method.toLowerCase()!="post")return;var h=location.hash||"";if(h&&f.action.indexOf("#")<0)f.action=f.action+h;try{sessionStorage.setItem("npplace",h+"|"+Math.round(window.scrollY))}catch(x){}},true);
function back(){try{var p=sessionStorage.getItem("npplace");if(!p)return;sessionStorage.removeItem("npplace");var k=p.lastIndexOf("|");if(p.slice(0,k)==(location.hash||""))window.scrollTo({top:+p.slice(k+1),behavior:"instant"})}catch(x){}}
// drop files on a drop zone: they go up at once
document.querySelectorAll(".dropzone").forEach(function(z){var inp=z.querySelector("input[type=file]");["dragenter","dragover"].forEach(function(t){z.addEventListener(t,function(e){e.preventDefault();z.classList.add("over")})});["dragleave","drop"].forEach(function(t){z.addEventListener(t,function(){z.classList.remove("over")})});z.addEventListener("drop",function(e){e.preventDefault();if(e.dataTransfer&&e.dataTransfer.files.length){inp.files=e.dataTransfer.files;inp.dispatchEvent(new Event("change"))}})});
if(secs.length){if("scrollRestoration" in history)history.scrollRestoration="manual";window.addEventListener("hashchange",show);window.addEventListener("load",function(){setTimeout(function(){show();back()},0)});show()}
// the JSON editors: Format, a check as you type, the mechanics or the catalog in words
function esc(v){return String(v==null?"":v).replace(/[&<>"']/g,function(c){return{"&":"&amp;","<":"&lt;",">":"&gt;",'"':"&quot;","'":"&#39;"}[c]})}
function affs(a){a=a||{};var out=[];["weak","resist","immune","absorb"].forEach(function(k){var el=Object.keys(a).filter(function(e){return a[e]==k});if(el.length)out.push(k+" "+el.join(", "))});return out.join(" · ")}
function moveText(m){var t=m.kind||"";if(m.power)t+=" "+m.power+" %";if(m.magic)t+=" magic";if(m.elem)t+=" "+m.elem;if(m.status)t+=" "+m.status;if(m.all)t+=" on all";
 if(m.kind=="charge")t+=" then "+(m.then||"?")+(m.break?", broken by "+m.break:", cannot be broken");if(m.kind=="barrier")t+=" against "+(m.shield||"?")+", "+(m.hits||"?")+" hits break it";if(m.kind=="heal")t+=" "+(m.heal||0)+" %";return t}
function bossView(d){var h='<p class="hint" style="margin-top:0">'+(d.hint?"The armory's riddle: <b>"+esc(d.hint)+"</b><br>":"")+"ATK "+esc(d.atk)+" · MAG "+esc(d.mag)+(d.drop?" · its own item: <b>"+esc(d.drop)+"</b>":"")+"</p>";
 (d.phases||[]).forEach(function(p){var tw=(p.moves||[]).reduce(function(a,m){return a+(m.weight||0)},0),ex=[],a=affs(p.aff);
  h+='<div class="phase"><div class="ph"><span class="badge red">from '+esc(p.at)+' %</span><b>'+esc(p.name)+'</b><span class="hint" style="margin:0">a move every '+esc(p.speed)+' s · power '+esc(p.power)+' % · DEF '+esc(p.def||0)+' % · MDEF '+esc(p.mdef||0)+' %</span></div>';
  if(a)ex.push(a);if(p.regen)ex.push("regenerates "+p.regen+" %"+(p.sear?" ("+p.sear+" sears it)":""));if(p.counter)ex.push("counters "+p.counter);if(p.double)ex.push("two moves a turn");
  if(ex.length)h+='<div class="hint">'+esc(ex.join(" · "))+'</div>';if(p.line)h+='<div class="hint">It says: '+esc(p.line)+'</div>';
  h+='<div class="chips">'+(p.moves||[]).map(function(m){var w=tw&&m.weight?Math.round(m.weight*100/tw)+" %":"by a charge or trigger";return '<span class="chipx'+(m.weight?'':' rare')+'"><b>'+esc(m.name)+'</b> '+esc(moveText(m))+' <i>'+esc(w)+'</i></span>'}).join("")+'</div>';
  if((p.triggers||[]).length)h+='<div class="hint">Once: '+p.triggers.map(function(t){return "at "+esc(t.at)+" % "+esc(t.move)}).join(" · ")+'</div>';
  if((p.parts||[]).length)h+='<div class="hint">Parts: '+p.parts.map(function(q){var w=affs(q.aff);return "<b>"+esc(q.name)+"</b> "+esc(q.hp)+" HP, "+esc(q.pos)+", "+esc(q.role)+(q.power?" "+esc(q.power)+" %":"")+(w?" ("+esc(w)+")":"")+((q.moves||[]).length?", casts "+q.moves.map(function(m){return esc(m.name)}).join(", "):"")}).join(" · ")+'</div>';
  h+='</div>'});return h}
function gearView(d){var b=d.base||{},h='<p class="hint" style="margin-top:0">Every player: HP '+esc(b.hp)+' · MP '+esc(b.mp)+' · STR '+esc(b.str)+' · MAG '+esc(b.mag)+' · DEF '+esc(b.def)+' · MDEF '+esc(b.mdef)+' · SPD '+esc(b.spd)+' · LCK '+esc(b.lck)+'<br>One life · '+esc(b.phoenix)+' Phoenix Downs, '+esc(b.potions)+' potions, '+esc(b.tonics)+' tonics, '+esc(b.scopes)+' scopes · a victory on level 5: '+esc(b.shards_win)+' shards and '+esc(b.shards_share)+' shared by what each did, more for bosses of higher levels (8 times on 50)<br>Owned gear is refined +1 to +9 in the armory (Y) for shards, each step on a higher level (+1 on 5, +9 on 85): half its bonuses again a step, a weapon 2 power</p>';
 var keys=[["str","STR"],["mag","MAG"],["def","DEF"],["mdef","MDEF"],["spd","SPD"],["lck","LCK"],["hp","HP"],["mp","MP"]];
 h+='<table class="tbl"><tr><th>Name</th><th>Price</th><th>Stats</th><th>Special</th><th>Tag</th></tr>';
 ["weapon","armor","charm"].forEach(function(sl){var items=(d.gear||[]).filter(function(g){return g.slot==sl});if(!items.length)return;h+='<tr class="sub"><td colspan="5">'+sl+'s</td></tr>';
  items.forEach(function(g){var st=keys.filter(function(k){return g[k[0]]}).map(function(k){return k[1]+(g[k[0]]>0?"+":"")+g[k[0]]}).join(" ");if(g.elem)st+=(st?" ":"")+g.elem+" blows";if(g.slot=="weapon")st="power "+(g.power||10)+(st?" ":"")+st;
   var pr=g.price<0?"a boss's own":g.price?g.price:"free";h+='<tr><td><b>'+esc(g.name)+'</b></td><td class="num">'+esc(pr)+'</td><td>'+esc(st||"-")+'</td><td>'+esc(g.special||"")+'</td><td>'+esc(g.tag||"")+'</td></tr>'})});
 return h+'</table>'}
function jsonCheck(ta){var f=ta.form,msg=f&&f.querySelector(".jsonmsg"),box=document.querySelector('.jsonview[data-view="'+ta.dataset.json+'"]'),d;
 try{d=JSON.parse(ta.value)}catch(e){if(msg){msg.textContent=e.message;msg.className="jsonmsg bad"}return}
 if(msg){msg.textContent="JSON OK";msg.className="jsonmsg ok"}if(box)try{box.innerHTML=ta.dataset.json=="boss"?bossView(d):gearView(d)}catch(e){box.textContent=""}}
document.querySelectorAll("textarea[data-json]").forEach(function(ta){ta.addEventListener("input",function(){jsonCheck(ta)});jsonCheck(ta);
 var b=ta.form&&ta.form.querySelector("[data-fmt]");if(b)b.addEventListener("click",function(){try{ta.value=JSON.stringify(JSON.parse(ta.value),null,2);jsonCheck(ta)}catch(e){jsonCheck(ta)}})});
// the SNES screen: the viewer's article page or its slides (viewer.s), live
var DN=4; // the text and picture this many lines under the band (viewer.s DOWN)
function today(){var d=new Date();return d.getFullYear()+"-"+String(d.getMonth()+1).padStart(2,"0")+"-"+String(d.getDate()).padStart(2,"0")}
function loadImg(src,cb){var im=new Image();im.onload=function(){cb(im)};im.src=src}
document.querySelectorAll("form.art").forEach(function(form){
 var cv=form.parentElement.querySelector("canvas.snes");if(!cv)return;var ctx=cv.getContext("2d");ctx.imageSmoothingEnabled=false;
 var st={top:0,slides:false,cur:0,lead:null,slideImgs:[],newImgs:[]},thumbs=[].slice.call(form.querySelectorAll(".thumb"));
 if(thumbs.length){loadImg(thumbs[0].dataset.lead,function(im){st.lead=im;draw()});thumbs.forEach(function(t,i){loadImg(t.dataset.slide,function(im){st.slideImgs[i]=im;draw()})})}
 function v(n){var e=form.querySelector('[data-v="'+n+'"]');return e?e.value:""}
 var oc=form.querySelector("[name=colours]"),cols=form.querySelector(".cols"),cw=form.querySelector(".contrast");
 function own(){var bg=s5(v("col_bg")),tx=s5(v("col_text")),hd=s5(v("col_head")),ft=s5(v("col_foot"));return{bg:bg,tx:tx,hd:hd,ft:ft,fl:let5(ft,bg,tx),hl:let5(hd,bg,tx),gr:grey5(tx,bg)}}
 function pal(){if(!oc||!oc.checked)return P;var c=own();return{bg:c5(c.bg),ink:c5(c.tx),foot:c5(c.ft),footT:c5(c.fl),head:c5(c.hd),band:c5(c.hd),bandT:c5(c.hl),grey:c5(c.gr)}}
 function warn(){if(cols)cols.hidden=!(oc&&oc.checked);if(!cw)return;var w=[];
  if(oc&&oc.checked){var c=own();[[c.tx,c.bg,"the text on the background"],[c.hd,c.bg,"the headings on the background"],[c.hl,c.hd,"the letters on the header"],[c.fl,c.ft,"the letters on the footer"]].forEach(function(x){var r=con5(x[0],x[1]);if(r<4.5)w.push(x[2]+" "+(Math.floor(r*10)/10)+":1")})}
  cw.hidden=!w.length;cw.innerHTML=w.length?"<b>Low contrast</b>, hard to read on a TV (WCAG AA wants 4.5:1): "+w.join(", ")+".":""}
 function kept(t){var del=t.querySelector('input[type=checkbox]');return !del||!del.checked}
 function pics(){var a=[];thumbs.forEach(function(t,i){if(kept(t))a.push({slide:st.slideImgs[i],lead:i==0?st.lead:null,snes:true,cap:(t.querySelector('[data-v="cap"]')||{}).value||""})});
  var nc=v("captions").split(/\r?\n/);st.newImgs.forEach(function(im,i){if(im)a.push({slide:im,lead:im,snes:false,cap:nc[i]||""})});return a}
 function fit(im,mw,mh,snes){if(snes)return{w:im.naturalWidth/2,h:im.naturalHeight/2};var w=mw,h=Math.round(im.naturalHeight*mw/im.naturalWidth);if(h>mh){w=Math.round(im.naturalWidth*mh/im.naturalHeight);h=mh}
  return{w:Math.max(8,Math.round(w/8)*8),h:Math.max(8,Math.round(h/8)*8)}}
 function band(y,col){ctx.fillStyle=col;ctx.fillRect(0,y*8,256,8)}
 function draw(){var p=pics(),slides=v("show")=="slides"||st.slides,P=pal();warn();
  if(slides&&p.length){var c=Math.min(st.cur,p.length-1),pic=p[c];ctx.fillStyle=D.bg;ctx.fillRect(0,0,256,224);
   if(pic.slide){var f=fit(pic.slide,256,192,pic.snes);ctx.drawImage(pic.slide,(256-f.w)>>1,((24-f.h/8)>>1)*8,f.w,f.h)}
   wrap(chars(pic.cap),28).slice(0,2).forEach(function(l,i){text(ctx,16,(24+i)*8,l,D.ink)});
   band(26,D.foot);band(27,D.foot);text(ctx,16,208,String(c+1).padStart(2,"0")+"/"+String(p.length).padStart(2,"0"),D.footT);
   text(ctx,72,208,(+v("seconds")||0)?"<>:Pick A:Stop B:Back":"<>:Pick B:Back",D.footT);return}
  var date=form.dataset.date=="today"?today():form.dataset.date.slice(0,10),cat=v("category").trim(),head=(cat?cat+" ":"")+date,lead=p.length?p[0]:null,lr=0,L=[],im=null,f=null;
  if(lead){im=lead.snes?lead.lead:lead.slide;if(im){f=fit(im,224,128,lead.snes);lr=f.h/8+1}}
  for(var i=0;i<lr;i++)L.push({t:"",a:0});
  wrap(chars(v("title")||"Title"),28).forEach(function(l,i){if(i==0){L.push({t:l,a:4});L.push({t:"",a:5})}else L.push({t:l,a:1})});wrap(chars(head),28).forEach(function(l){L.push({t:l,a:2})});L.push({t:"",a:3});
  v("text").replace(/\r\n/g,"\n").split("\n").forEach(function(par){wrap(chars(par),28).forEach(function(l){L.push({t:l,a:0})})});
  var maxtop=Math.max(0,L.length-24);st.top=Math.min(st.top,maxtop);
  ctx.fillStyle=P.bg;ctx.fillRect(0,0,256,224);
  if(im&&st.top<lr)ctx.drawImage(im,(256-f.w)>>1,(1-st.top)*8+DN,f.w,f.h);
  ctx.save();ctx.beginPath();ctx.rect(0,8+DN,256,200-DN);ctx.clip();
  for(var r=0;r<24;r++){var ln=L[st.top+r];if(!ln)break;var y=(1+r)*8+DN;
   if(ln.a==3){ctx.fillStyle=P.ink;ctx.fillRect(16,y+3,224,1)}
   else if(ln.a==4)tall(ctx,16,y,ln.t,P.head);
   else if(ln.a==5){if(r==0&&st.top>0)tall(ctx,16,y-8,L[st.top-1].t,P.head)}
   else text(ctx,16,y,ln.t,ln.a==1?P.head:ln.a==2?P.grey:P.ink)}
  ctx.restore();band(0,P.band);text(ctx,8,0,wrap(chars(head),28)[0],P.bandT);if(st.top>0)text(ctx,248,0,"^",P.bandT);
  band(26,P.foot);band(27,P.foot);text(ctx,16,208,p.length?"B:Town Y:Pictures L/R:Page":"B:Town  Up/Dn:Line  L/R:Page",P.footT);
  if(st.top<maxtop)text(ctx,248,208,"v",P.footT)}
 form.addEventListener("input",function(e){if(e.target.type!="file")draw()});
 form.addEventListener("change",function(e){if(e.target.type!="file"){draw();return}st.newImgs=[];var fs=[].slice.call(e.target.files||[]).slice(0,30);
  fs.forEach(function(file,i){loadImg(URL.createObjectURL(file),function(im){st.newImgs[i]=im;draw()})});draw()});
 form.parentElement.querySelectorAll("[data-pv]").forEach(function(b){b.addEventListener("click",function(){var k=b.dataset.pv;
  if(k=="y"){st.slides=!st.slides;st.cur=0;b.classList.toggle("on",st.slides)}
  else if(st.slides||v("show")=="slides"){var n=Math.max(1,pics().length);st.cur=(st.cur+(k=="down"?1:n-1))%n}
  else st.top=Math.max(0,st.top+(k=="down"?6:-6));draw()})});
 draw()});
// the songs being made into MP3: how far, every 2 seconds; when they are
// done the page again (the new songs on their stations)
var rq=document.getElementById("radioqueue");
if(rq&&rq.dataset.poll){var rt=setInterval(function(){fetch("/admin/radio/queue",{credentials:"same-origin"}).then(function(r){return r.json()}).then(function(s){
 if(!s.Now){clearInterval(rt);var u="/admin"+(location.hash.indexOf("#radio")==0?location.hash:"#radio");if(location.pathname+location.search+location.hash==u)location.reload();else location.replace(u);return}
 document.getElementById("rq-now").textContent=s.Now+", "+(s.Pct>=0?s.Pct+" % ("+s.Progress+")":s.Progress)+(s.Waiting?", "+s.Waiting+" more waiting":"");
 var b=document.getElementById("rq-bar");if(b){b.parentElement.hidden=s.Pct<0;b.style.width=Math.max(0,s.Pct)+"%"}}).catch(function(){})},2000)}
// a new boss's HP follows its level until one is typed (bossHPFor:
// 1000 x (level / 5)^1.75, to 50, at most 100000)
document.querySelectorAll("[data-hpfor]").forEach(function(lv){var hp=document.getElementById(lv.dataset.hpfor),typed=false;if(!hp)return;
 hp.addEventListener("input",function(){typed=true});
 lv.addEventListener("input",function(){var l=parseInt(lv.value,10);if(typed||!(l>=1&&l<=99))return;hp.value=Math.min(100000,Math.round(1000*Math.pow(l/5,1.75)/50)*50)})});
// the magazines being made: how far, every 2 seconds; when none is, the page
// again (the new ones in the marks editor)
var mq=document.getElementById("magqueue");
if(mq&&mq.dataset.poll){var mt=setInterval(function(){fetch("/admin/magazines/status",{credentials:"same-origin"}).then(function(r){return r.json()}).then(function(s){
 s.Mags.forEach(function(m){var td=document.querySelector('[data-magstate="'+m.ID+'"]');if(td){td.textContent=m.State;td.classList.toggle("bad",m.Error)}});
 if(!s.Busy){clearInterval(mt);var u="/admin"+(location.hash.indexOf("#magazines")==0?location.hash:"#magazines");if(location.pathname+location.search+location.hash==u)location.reload();else location.replace(u);return}
 document.getElementById("mq-now").textContent=s.Now;var b=document.getElementById("mq-bar");b.parentElement.hidden=s.Pct<0;b.style.width=Math.max(0,s.Pct)+"%"}).catch(function(){})},2000)}
// a magazine's upload with how far it is (up to 2 GB); without the script
// the form goes as it is
(function(){var f=document.getElementById("magupload");if(!f||!window.FormData)return;var out=document.getElementById("magup");
 function mb(n){return(n/1048576).toFixed(n<10485760?1:0)+" MB"}
 f.addEventListener("submit",function(e){var fs=f.elements.file.files;if(!fs||!fs.length)return;e.preventDefault();var x=new XMLHttpRequest(),btn=f.querySelector("button");
  var what=fs.length==1?fs[0].name:fs.length+" files";
  btn.disabled=true;out.hidden=false;out.textContent="Uploading "+what;
  x.upload.onprogress=function(ev){if(ev.lengthComputable)out.textContent="Uploading "+what+": "+Math.floor(ev.loaded*100/ev.total)+" % ("+mb(ev.loaded)+" of "+mb(ev.total)+")"};
  x.onload=function(){if(x.status==200&&x.responseURL){location.href=x.responseURL.replace(/#.*$/,"")+"#magazines/shelf";return}btn.disabled=false;out.textContent=x.responseText||"The upload was refused."};
  x.onerror=function(){btn.disabled=false;out.textContent="The upload stopped: try again."};
  x.open("POST",f.action.replace(/#.*$/,""));x.send(new FormData(f))})})();
// the pages and their marks: a page with its marks drawn on it; drag on it to
// mark a region, pick a mark to change it (drag again to move it)
(function(){var dEl=document.getElementById("magdata");if(!dEl)return;var D=JSON.parse(dEl.textContent)||[];if(!D.length)return;
 function $(id){return document.getElementById(id)}
 var sel=$("mag-sel"),pin=$("mag-p"),of=$("mag-of"),img=$("magimg"),stage=$("magstage"),boxes=$("magboxes"),list=$("maglist"),none=$("magnone"),
  form=$("magform"),ocr=$("magocr"),del=$("magdel"),fh=$("magformh"),where=$("magwhere"),hint=$("maghint"),E=form.elements;
 var st={id:D[0].id,p:1,v:"scan",mk:"",r:null};
 try{var k=JSON.parse(localStorage.getItem("np-mag")||"{}");if(D.some(function(m){return m.id==k.id})){st.id=k.id;st.p=+k.p||1;st.mk=k.mk||""}if(k.v=="snes"||k.v=="over")st.v=k.v}catch(e){}
 D.forEach(function(m){var o=document.createElement("option");o.value=m.id;o.textContent=m.title;sel.appendChild(o)});
 function mag(){for(var i=0;i<D.length;i++)if(D[i].id==st.id)return D[i];return D[0]}
 function keep(){try{localStorage.setItem("np-mag",JSON.stringify({id:st.id,p:st.p,v:st.v,mk:st.mk}))}catch(e){}}
 function pc(x){return(x*100).toFixed(3)+"%"}
 function box(r,cls,label){var b=document.createElement("div");b.className="mbox"+(cls?" "+cls:"");b.style.left=pc(r.x);b.style.top=pc(r.y);b.style.width=pc(r.w);b.style.height=pc(r.h);
  var s=document.createElement("span");s.textContent=label;b.appendChild(s);return b}
 function region(){E.page.value=st.p;["x","y","w","h"].forEach(function(k){E[k].value=st.r?st.r[k].toFixed(5):""});
  where.textContent=st.r?"Page "+st.p+": the region drawn on it.":"Drag on the page first."}
 function draw(){var m=mag(),on=m.marks.filter(function(k){return k.page==st.p});boxes.textContent="";list.textContent="";
  if(st.v!="over"){on.forEach(function(k){if(k.id==st.mk)return;var b=box(k,"",k.title);b.dataset.mk=k.id;boxes.appendChild(b)});if(st.r)boxes.appendChild(box(st.r,"sel",E.title.value||"A new mark"))}
  on.forEach(function(k){var li=document.createElement("li"),b=document.createElement("button");b.type="button";b.className="plain small";b.textContent=k.title;b.dataset.mk=k.id;
   b.setAttribute("aria-pressed",k.id==st.mk?"true":"false");li.appendChild(b);if(k.text){var h=document.createElement("span");h.className="hint";h.textContent="with its text";li.appendChild(h)}list.appendChild(li)});
  none.hidden=on.length>0;$("magcount").textContent=m.marks.length==1?"1 mark":m.marks.length+" marks"}
 // a mark to change, or null: a new one
 function edit(mk){var m=mag();st.mk=mk?mk.id:"";st.r=mk?{x:mk.x,y:mk.y,w:mk.w,h:mk.h}:null;E.id.value=m.id;E.mark.value=st.mk;E.title.value=mk?mk.title:"";E.text.value=mk?mk.text:"";
  fh.textContent=mk?"Change a mark":"A new mark";[ocr,del].forEach(function(x){if(!x)return;x.hidden=!mk;x.elements.id.value=m.id;x.elements.mark.value=st.mk});region();draw();keep()}
 function find(id){var r=null;mag().marks.forEach(function(k){if(k.id==id)r=k});return r}
 function pick(id){var k=find(id);if(k)edit(k)}
 function view(){stage.classList.toggle("px",st.v!="scan");stage.classList.toggle("over",st.v=="over");hint.hidden=st.v=="over";
  document.querySelectorAll("[data-magv]").forEach(function(b){b.setAttribute("aria-pressed",b.dataset.magv==st.v?"true":"false")});
  var m=mag();img.src="/admin/magazines/page?id="+m.id+"&p="+st.p+"&v="+st.v+"&r="+m.rev;img.alt="Page "+st.p+" of "+m.title;draw();keep()}
 // a page (the mark st.mk kept when it is on it)
 function show(){var m=mag();st.p=Math.max(1,Math.min(m.pages,Math.floor(st.p)||1));sel.value=m.id;pin.max=m.pages;pin.value=st.p;of.textContent="of "+m.pages;
  var k=find(st.mk);edit(k&&k.page==st.p?k:null);view()}
 sel.addEventListener("change",function(){st.id=sel.value;st.p=1;st.mk="";show()});
 pin.addEventListener("change",function(){st.p=+pin.value;st.mk="";show()});
 document.querySelectorAll("[data-magp]").forEach(function(b){b.addEventListener("click",function(){st.p+= +b.dataset.magp;st.mk="";show()})});
 document.querySelectorAll("[data-magv]").forEach(function(b){b.addEventListener("click",function(){st.v=b.dataset.magv;view()})});
 document.querySelectorAll("[data-magopen]").forEach(function(a){a.addEventListener("click",function(){st.id=a.dataset.magopen;st.p=1;st.mk="";show()})});
 list.addEventListener("click",function(e){var b=e.target.closest("[data-mk]");if(b)pick(b.dataset.mk)});
 $("magnew").addEventListener("click",function(){edit(null);E.title.focus()});
 E.title.addEventListener("input",draw);
 form.addEventListener("submit",function(e){if(!st.r){e.preventDefault();where.textContent="Drag on the page first: the region the mark is for."}});
 // drawing: a drag makes the region (a click on another mark picks it)
 var drag=null,prev=null;
 function at(e){var b=stage.getBoundingClientRect();return{x:Math.max(0,Math.min(1,(e.clientX-b.left)/b.width)),y:Math.max(0,Math.min(1,(e.clientY-b.top)/b.height))}}
 stage.addEventListener("pointerdown",function(e){if(st.v=="over"||e.button!==0)return;var t=e.target.closest(".mbox[data-mk]");if(t){pick(t.dataset.mk);return}
  drag=at(e);prev=st.r;try{stage.setPointerCapture(e.pointerId)}catch(_){}e.preventDefault()});
 stage.addEventListener("pointermove",function(e){if(!drag)return;var p=at(e);st.r={x:Math.min(drag.x,p.x),y:Math.min(drag.y,p.y),w:Math.abs(p.x-drag.x),h:Math.abs(p.y-drag.y)};draw()});
 function up(){if(!drag)return;drag=null;if(!st.r||st.r.w<0.01||st.r.h<0.01)st.r=prev;region();draw();if(st.r&&!E.title.value)E.title.focus()}
 stage.addEventListener("pointerup",up);stage.addEventListener("pointercancel",up);
 window.addEventListener("keydown",function(e){if(e.key=="Escape"&&drag){drag=null;st.r=prev;region();draw()}});
 show()})();
// each station's song: its time and bar counted on here every second (the
// page is made once), asked for again at the song's end and every 15 seconds;
// the song playing marked in its list
(function(){var lines=document.querySelectorAll("[data-airline]");if(!lines.length)return;var st={},asked=0;
 function p2(n){return(n<10?"0":"")+n}
 function mss(ms){var s=Math.floor(ms/1000);return s>=3600?Math.floor(s/3600)+":"+p2(Math.floor(s/60)%60)+":"+p2(s%60):Math.floor(s/60)+":"+p2(s%60)}
 function mark(id,song){var tb=document.querySelector('table.playlist[data-st="'+id+'"]');if(!tb)return;
  Array.prototype.forEach.call(tb.rows,function(tr,i){var on=i==song,td=tr.cells[1];if(tr.classList.contains("playing")==on||!td)return;tr.classList.toggle("playing",on);td.textContent="";
   if(on){var e=document.createElement("span");e.className="now";e.textContent="Now";td.appendChild(e)}else td.textContent=i+1})}
 function draw(){var t=Date.now();lines.forEach(function(l){var id=l.dataset.airline,s=st[id],bar=document.querySelector('[data-airbar="'+id+'"]');if(!s||!bar)return;
  l.hidden=bar.hidden=!s.On;if(!s.On)return;var ms=Math.min(s.Len,s.Ms+(t-s.at));
  l.querySelector(".oa-now").textContent=s.Now;l.querySelector(".oa-time").textContent=mss(ms)+" / "+mss(s.Len);
  bar.firstElementChild.style.width=(s.Len?Math.floor(ms*100/s.Len):0)+"%";if(s.Ms+(t-s.at)>=s.Len)ask()})}
 function ask(){var t=Date.now();if(t-asked<2000)return;asked=t;fetch("/admin/radio/now",{credentials:"same-origin"}).then(function(r){return r.json()}).then(function(a){var t=Date.now();
  a.forEach(function(s){s.at=t;var o=st[s.ID];st[s.ID]=s;if(!o||o.Song!=s.Song||o.On!=s.On)mark(s.ID,s.On?s.Song:-1)});draw()}).catch(function(){})}
 ask();setInterval(draw,1000);setInterval(ask,15000)})();
// the live quiz's state, every 2 seconds
var lb=document.getElementById("livebox");
if(lb){var lt=function(){fetch("/admin/live",{credentials:"same-origin"}).then(function(r){return r.json()}).then(function(s){
 lb.hidden=!s.On;if(!s.On)return;var set=function(id,v){var e=document.getElementById(id);if(e)e.textContent=v};
 set("lv-state",s.State);set("lv-q",s.Question);set("lv-of",s.Of);set("lv-left",s.Left);set("lv-players",s.Players);
 var ol=document.getElementById("lv-rank");ol.textContent="";(s.Ranking||[]).slice(0,10).forEach(function(p){var li=document.createElement("li");li.textContent=p.Name;var b=document.createElement("b");b.textContent=p.Points;li.appendChild(b);ol.appendChild(li)})}).catch(function(){})};
 setInterval(lt,2000)}
// the poll's or quiz's screen (viewer.s renderpoll), live
var KEYS=["A","B","X","Y"],KC=[c5(0x0C3F),c5(0x0FFF),c5(0x7C41),c5(0x1345)],KT=["#fff",c5(0x0842),"#fff","#fff"];
document.querySelectorAll("form.poll").forEach(function(form){
 var cv=form.parentElement.querySelector("canvas.snes");if(!cv)return;var ctx=cv.getContext("2d"),st={q:0,ans:false};
 function badge(x,y,i){ctx.fillStyle=KC[i];ctx.beginPath();ctx.arc(x+4,y+4,4,0,7);ctx.fill();text(ctx,x,y,KEYS[i],KT[i])}
 function band(y,col){ctx.fillStyle=col;ctx.fillRect(0,y*8,256,8)}
 function parse(){var t=(form.querySelector("[data-v=questions]")||{}).value||"",qs=[];
  t.replace(/\r\n/g,"\n").split(/\n\s*\n/).forEach(function(b){var l=b.split("\n").map(function(x){return x.trim()}).filter(function(x){return x});if(!l.length)return;
   var q={t:l[0],a:[],c:-1};l.slice(1,5).forEach(function(a){if(a[0]=="*"){q.c=q.a.length;a=a.slice(1).trim()}q.a.push(chars(a).slice(0,26))});qs.push(q)});return qs}
 function draw(){var qs=parse(),quiz=(form.querySelector("input[name=kind]:checked")||{}).value=="quiz",title=(form.querySelector("[data-v=title]")||{}).value||"Title";
  if(!qs.length)qs=[{t:"Your question",a:["First answer","Second answer"],c:0}];if(!quiz)qs=qs.slice(0,1);st.q=Math.min(st.q,qs.length-1);var q=qs[st.q];
  ctx.fillStyle=P.bg;ctx.fillRect(0,0,256,224);band(0,P.band);text(ctx,8,0,chars(title).slice(0,28),P.bandT);
  if(quiz){text(ctx,200,0," "+String(st.q+1).padStart(2,"0")+"/"+String(qs.length).padStart(2,"0"),P.bandT)}
  var ql=wrap(chars(q.t),28).slice(0,5);ql.forEach(function(l,i){text(ctx,16,(2+i)*8,l,P.head)});
  var row=2+ql.length+1,pct=[46,31,15,8];
  q.a.forEach(function(a,i){badge(16,row*8,i);text(ctx,32,row*8,a,st.ans&&i==0?P.head:P.ink);
   if(st.ans&&!quiz){ctx.fillStyle=KC[i];ctx.fillRect(32,(row+1)*8,Math.floor(pct[i]/5)*8,8);text(ctx,32+Math.floor(pct[i]/5)*8+8,(row+1)*8,pct[i]+"%",P.ink)}row+=2});
  if(st.ans){var ok=!quiz||q.c==0;band(22,ok?KC[3]:KC[0]);text(ctx,16,176,!quiz?"THANK YOU! YOUR VOTE IS IN.":(ok?"RIGHT!":"WRONG! THE ANSWER IS "+KEYS[Math.max(0,q.c)]),"#fff");
   if(!quiz)text(ctx,16,192,"12 votes so far.",c5(0x298D))}
  band(26,P.foot);band(27,P.foot);text(ctx,16,208,!st.ans?"A B X Y: Answer  Start: Town":(quiz?"A: Next   Start: Town":"B or Start: Town"),P.footT)}
 form.addEventListener("input",draw);form.addEventListener("change",draw);
 form.parentElement.querySelectorAll("[data-pv]").forEach(function(b){b.addEventListener("click",function(){var k=b.dataset.pv;
  if(k=="y")st.ans=!st.ans;else st.q=Math.max(0,st.q+(k=="down"?1:-1));draw()})});
 draw()});
})();
// long lists (a station's songs, the library): a search and 50 at a time;
// the page and the search are kept for the way back after a form, and at
// first the page with the song playing shows
document.querySelectorAll("table[data-pager]").forEach(function(t){var id=t.dataset.pager,bar=document.querySelector('.lpbar[data-for="'+id+'"]'),rows=[].slice.call(t.rows);
 if(!bar||rows.length<=10)return;var per=50,st={p:0,q:""};try{var k=JSON.parse(sessionStorage.getItem("np-lp-"+id)||"{}");st.p=+k.p||0;st.q=k.q||""}catch(e){}
 if(!st.p){var pl=rows.findIndex(function(r){return r.classList.contains("playing")});st.p=pl>=0?Math.floor(pl/per)+1:1}
 function mk(tag,cls,x){var e=document.createElement(tag);if(cls)e.className=cls;if(x)e.textContent=x;return e}
 var q=mk("input");q.type="search";q.placeholder=id=="lib"?"Find a song":"Find a song here";q.setAttribute("aria-label",q.placeholder);
 var of=mk("span","of"),pv=mk("button","plain small","Previous"),pg=mk("span","pg"),nx=mk("button","plain small","Next");pv.type=nx.type="button";
 [q,of,pv,pg,nx].forEach(function(e){bar.appendChild(e)});
 function txt(r){return (r.textContent+" "+[].map.call(r.querySelectorAll("input[type=text]"),function(i){return i.value}).join(" ")).toLowerCase()}
 function paint(){var w=st.q.trim().toLowerCase(),hit=rows.filter(function(r){return !w||txt(r).indexOf(w)>=0}),n=hit.length,last=Math.max(1,Math.ceil(n/per));
  st.p=Math.min(Math.max(1,st.p),last);var a=(st.p-1)*per,b=a+per;rows.forEach(function(r){r.hidden=true});hit.forEach(function(r,i){r.hidden=i<a||i>=b});
  of.textContent=!n?"None found":last>1?(a+1)+"–"+Math.min(n,b)+" of "+n:w?(n==1?"1 found":n+" found"):"";
  pg.textContent="Page "+st.p+" of "+last;pv.disabled=st.p<=1;nx.disabled=st.p>=last;[pv,pg,nx].forEach(function(e){e.hidden=last<=1});
  try{sessionStorage.setItem("np-lp-"+id,JSON.stringify(st))}catch(e){}}
 q.value=st.q;q.addEventListener("input",function(){st.q=q.value;st.p=1;paint()});
 pv.addEventListener("click",function(){st.p--;paint()});nx.addEventListener("click",function(){st.p++;paint()});paint()});
// a row of tabs for channels (the radio's stations, the TV channels): one
// shown at a time; when they do not fit, the row scrolls with Previous and
// Next; the arrow keys move between them. Returns a function that selects one.
function chbar(bar,cur,pick){if(!bar)return null;var strip=bar.querySelector(".chstrip"),prev=bar.querySelector('[data-dir="-1"]'),next=bar.querySelector('[data-dir="1"]'),
 tabs=[].slice.call(strip.querySelectorAll("[data-ch]"));
 function nav(){var o=strip.scrollWidth>strip.clientWidth+1;prev.hidden=next.hidden=!o;prev.disabled=strip.scrollLeft<=1;next.disabled=strip.scrollLeft+strip.clientWidth>=strip.scrollWidth-1}
 function sel(id){tabs.forEach(function(t){var on=t.dataset.ch==id;t.setAttribute("aria-selected",String(on));t.tabIndex=on?0:-1;
  if(on&&strip.clientWidth){var l=t.offsetLeft,r=l+t.offsetWidth;if(l<strip.scrollLeft)strip.scrollLeft=l-8;else if(r>strip.scrollLeft+strip.clientWidth)strip.scrollLeft=r-strip.clientWidth+8}});nav()}
 tabs.forEach(function(t,i){t.addEventListener("click",function(){cur=t.dataset.ch;sel(cur);pick(cur)});
  t.addEventListener("keydown",function(e){var k=e.key=="ArrowRight"?1:e.key=="ArrowLeft"?-1:0;if(!k)return;e.preventDefault();var n=tabs[(i+k+tabs.length)%tabs.length];n.focus();n.click()})});
 prev.addEventListener("click",function(){strip.scrollBy({left:-strip.clientWidth*0.8,behavior:"smooth"})});
 next.addEventListener("click",function(){strip.scrollBy({left:strip.clientWidth*0.8,behavior:"smooth"})});
 strip.addEventListener("scroll",nav);window.addEventListener("resize",nav);window.addEventListener("hashchange",function(){setTimeout(function(){sel(cur)},0)});
 sel(cur);setTimeout(function(){sel(cur)},0);window.addEventListener("load",function(){sel(cur)});return function(id){cur=id;sel(id)}}
// a channel just made: its tab is picked on the way back
function chNew(kind){try{var v=sessionStorage.getItem("np-newch");if(v==kind){sessionStorage.removeItem("np-newch");return true}}catch(e){}return false}
document.querySelectorAll("form[data-newch]").forEach(function(f){f.addEventListener("submit",function(){try{sessionStorage.setItem("np-newch",f.dataset.newch)}catch(e){}})});
// the radio: one station at a time
(function(){var bar=document.querySelector('.chbar[data-for="radio"]');if(!bar)return;var panels=[].slice.call(document.querySelectorAll(".win.radio[data-chpanel]"));if(!panels.length)return;
 var ids=panels.map(function(p){return p.dataset.chpanel}),cur=ids[0];
 try{var k=localStorage.getItem("np-radio-st");if(ids.indexOf(k)>=0)cur=k}catch(e){}
 if(chNew("radio"))cur=ids[ids.length-1];
 function show(id){panels.forEach(function(p){p.hidden=p.dataset.chpanel!=id});try{localStorage.setItem("np-radio-st",id)}catch(e){}}
 show(cur);chbar(bar,cur,show)})();
// the news feeds: one at a time (a feed just added is the last)
(function(){var bar=document.querySelector('.chbar[data-for="news"]');if(!bar)return;var panels=[].slice.call(document.querySelectorAll(".win.feed[data-chpanel]"));if(!panels.length)return;
 var ids=panels.map(function(p){return p.dataset.chpanel}),cur=ids[0];
 try{var k=localStorage.getItem("np-news-feed");if(ids.indexOf(k)>=0)cur=k}catch(e){}
 if(chNew("news"))cur=ids[ids.length-1];
 function show(id){panels.forEach(function(p){p.hidden=p.dataset.chpanel!=id});try{localStorage.setItem("np-news-feed",id)}catch(e){}}
 show(cur);chbar(bar,cur,show)})();
// the TV schedule: a channel's week or month, drawn from the page's data;
// the channel, the view and the day shown are kept in the browser
(function(){var root=document.getElementById("tvplan"),de=document.getElementById("tvdata");if(!root||!de)return;
var D;try{D=JSON.parse(de.textContent)}catch(e){return}if(!D.channels||!D.channels.length)return;
var csrf=root.dataset.csrf,grid=document.getElementById("tvgrid"),range=document.getElementById("tvrange"),where=document.getElementById("tvwhere"),
 copy=document.getElementById("tvcopy"),add=document.getElementById("tvadd"),pickTab=null;
var WD=["Mon","Tue","Wed","Thu","Fri","Sat","Sun"],MO=["Jan","Feb","Mar","Apr","May","Jun","Jul","Aug","Sep","Oct","Nov","Dec"],
 ML=["January","February","March","April","May","June","July","August","September","October","November","December"];
function pd(s){var a=s.split("-");return Date.UTC(+a[0],+a[1]-1,+a[2])}
function fd(t){var d=new Date(t);return d.getUTCFullYear()+"-"+("0"+(d.getUTCMonth()+1)).slice(-2)+"-"+("0"+d.getUTCDate()).slice(-2)}
function plus(s,n){return fd(pd(s)+n*864e5)}
function wday(s){return (new Date(pd(s)).getUTCDay()+6)%7}
function monday(s){return plus(s,-wday(s))}
function hm(m){m=((m%1440)+1440)%1440;return ("0"+Math.floor(m/60)).slice(-2)+":"+("0"+m%60).slice(-2)}
function wk(s){var th=pd(s)+(3-wday(s))*864e5;return 1+Math.floor((th-Date.UTC(new Date(th).getUTCFullYear(),0,1))/864e5/7)}
function dm(s){return (+s.slice(8))+" "+MO[+s.slice(5,7)-1]}
var st={ch:D.channels[0].id,view:"week",at:D.today};
try{var k=JSON.parse(localStorage.getItem("np-tv")||"{}");if(D.channels.some(function(c){return c.id==k.ch}))st.ch=k.ch;if(k.view=="month")st.view="month";if(/^\d{4}-\d\d-\d\d$/.test(k.at||""))st.at=k.at}catch(e){}
if(chNew("tv"))st.ch=D.channels[D.channels.length-1].id;
function keep(){try{localStorage.setItem("np-tv",JSON.stringify(st))}catch(e){}}
function chan(){for(var i=0;i<D.channels.length;i++)if(D.channels[i].id==st.ch)return D.channels[i];return D.channels[0]}
function on(c,d){return c.slots.filter(function(x){return x.date==d}).sort(function(a,b){return a.from-b.from})}
function el(t,c,x){var e=document.createElement(t);if(c)e.className=c;if(x!=null)e.textContent=x;return e}
// a title on one line: "..." when it does not fit, rolled sideways and back
// while its slot is pointed at or focused (long: measured after drawing)
function line(c,x){var o=el("span",c);o.title=x;o.appendChild(el("span",null,x));return o}
function measure(){grid.querySelectorAll(".pt,.l").forEach(function(o){var d=o.scrollWidth-o.clientWidth;o.classList.toggle("long",d>1);
 if(d>1){o.style.setProperty("--d",(-d)+"px");o.style.setProperty("--t",Math.max(2.5,d/25).toFixed(1)+"s")}})}
function del(c,x){var f=el("form");f.method="post";f.action="/admin/tv/del";[["csrf",csrf],["ch",c.id],["slot",x.id]].forEach(function(p){var i=el("input");i.type="hidden";i.name=p[0];i.value=p[1];f.appendChild(i)});
 var b=el("button","plain small","Remove");b.setAttribute("aria-label","Take "+x.title+" at "+hm(x.from)+" off the schedule");f.appendChild(b);return f}
function week(c){var m=monday(st.at),e=plus(m,6);grid.className="tvweek";grid.innerHTML="";
 for(var i=0;i<7;i++){var d=plus(m,i),past=d<D.today,col=el("div","tvday"+(d==D.today?" today":"")+(past?" past":"")),h=el("div","dh");
  h.appendChild(el("b",null,WD[i]));h.appendChild(el("span",null,dm(d)));if(d==D.today)h.appendChild(el("span","now","Today"));col.appendChild(h);
  var l=on(c,d);if(l.length){var ol=el("ol","slots");l.forEach(function(x){var now=d==D.today&&x.from<=D.now&&(x.to>x.from?D.now<x.to:true),li=el("li",now?"on":"");
    var tm=el("span","tm",hm(x.from)+"–"+hm(x.to));if(now)tm.appendChild(el("span","sr",", on now"));li.appendChild(tm);li.appendChild(line("pt",x.title));if(!past)li.appendChild(del(c,x));ol.appendChild(li)});col.appendChild(ol)}
  else col.appendChild(el("p","none",past?"":"Nothing yet"));
  if(!past&&add){var b=el("button","plain small tvaddday","Add on this day");b.type="button";b.dataset.day=d;col.appendChild(b)}
  grid.appendChild(col)}
 range.textContent="Week "+wk(m)+", "+(m.slice(5,7)==e.slice(5,7)?(+m.slice(8)):dm(m))+"–"+dm(e)+" "+e.slice(0,4);
 copy.hidden=false;copy.elements.week.value=m}
function month(c){var y=+st.at.slice(0,4),mo=+st.at.slice(5,7),last=plus(fd(Date.UTC(y,mo,1)),-1),d=monday(st.at.slice(0,8)+"01");
 grid.className="tvmonth";grid.innerHTML="";WD.forEach(function(w){grid.appendChild(el("div","wd",w))});
 for(;d<=last||wday(d)!=0;d=plus(d,1)){var l=on(c,d),out=+d.slice(5,7)!=mo,b=el("button","tvcell"+(out?" out":"")+(d==D.today?" today":"")+(d<D.today?" past":""));
  b.type="button";b.dataset.day=d;b.appendChild(el("span","d",String(+d.slice(8))));
  l.slice(0,3).forEach(function(x){b.appendChild(line("l",hm(x.from)+" "+x.title))});
  if(l.length>3)b.appendChild(el("span","more",(l.length-3)+" more"));
  if(l.length)b.appendChild(el("span","cnt",String(l.length)));
  b.setAttribute("aria-label",WD[wday(d)]+" "+dm(d)+": "+(l.length?l.length+(l.length==1?" program":" programs"):"nothing")+". Show its week");grid.appendChild(b)}
 range.textContent=ML[mo-1]+" "+y;copy.hidden=true}
function draw(){var c=chan();if(pickTab)pickTab(c.id);st.ch=c.id;(st.view=="month"?month:week)(c);measure();
 root.querySelectorAll("[data-tvview]").forEach(function(b){b.setAttribute("aria-pressed",String(b.dataset.tvview==st.view))});
 where.textContent=c.where.length?"Shown in "+c.where.join(", ")+".":"No building shows "+c.name+" yet: put a building's list on it under Town.";
 copy.elements.ch.value=c.id;if(add){add.elements.ch.value=c.id;add.querySelector(".tvchname").textContent=c.name;
  if(!add.elements.date.value){var m=monday(st.at);add.elements.date.value=m<D.today?D.today:m}}
 keep()}
pickTab=chbar(root.querySelector('.chbar[data-for="tv"]'),st.ch,function(id){st.ch=id;draw()});
window.addEventListener("resize",measure);window.addEventListener("hashchange",function(){setTimeout(measure,0)});
root.querySelectorAll("[data-tvview]").forEach(function(b){b.addEventListener("click",function(){st.view=b.dataset.tvview;draw()})});
root.querySelectorAll("[data-tvgo]").forEach(function(b){b.addEventListener("click",function(){var n=+b.dataset.tvgo;
 if(!n)st.at=D.today;else if(st.view=="week")st.at=plus(st.at,7*n);else{var y=+st.at.slice(0,4),m=+st.at.slice(5,7)-1+n;st.at=fd(Date.UTC(y,m,1))}draw()})});
grid.addEventListener("click",function(e){var b=e.target.closest("button[data-day]");if(!b)return;
 if(b.classList.contains("tvcell")){st.view="week";st.at=b.dataset.day;draw();return}
 if(add){add.elements.date.value=b.dataset.day;fixUntil();add.scrollIntoView({block:"start",behavior:"smooth"});add.elements.program.focus({preventScroll:true})}});
function fixUntil(){if(!add)return;var r=add.elements.repeat.value,u=add.elements.until,d=add.elements.date.value||D.today;u.disabled=!r;u.required=!!r;
 if(r&&(!u.value||u.value<=d))u.value=plus(d,27)}
if(add){add.elements.repeat.addEventListener("change",fixUntil);add.elements.date.addEventListener("change",fixUntil);fixUntil()}
draw()})();
` + uiThemeJS + `
</script>
</body></html>`
