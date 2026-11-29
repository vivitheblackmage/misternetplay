package main

import "strings"

// The look both pages share (the status page, web.go, and the admin page,
// admin_page.go): the Super Nintendo's, drawn plainly. Dark greys by default
// (the admin page's from before), the console's light greys with the button in
// the header (data-theme="light", kept in the browser); the controller's four
// colours (A red, B yellow, X blue, Y green) for what can be pressed and as a
// thin band along the top; headings in the server's own condensed, slanted
// heading font (or the owner's, look.go). Panels are flat, with a one-pixel
// line: no shadows, no gradients, no glow, no animation. Colours are picked
// for contrast in both (text at least 4.5:1 on its background, large
// headings 3:1): red, blue, green and yellow words have their own lighter
// shades on the dark greys.
const uiCSS = `
:root{color-scheme:dark;
--page:#313338;--panel:#2b2d31;--panel2:#232428;--field:#1e1f22;--line:#3f4147;--line2:#6d707a;
--ink:#f2f3f5;--ink2:#dbdee1;--mute:#a3a8b0;--off:#7d818a;--ph:#8a8f98;
--red:#c8141c;--red2:#a30f16;--redhead:#ff3b41;--redtext:#ff7a7e;--redbg:#4a2326;
--yel:#f2be00;--yel2:#d9a900;--yeltext:#f2c94c;--yelbg:#3b3420;
--blu:#2b3fa6;--blu2:#213288;--blubg:#262c4a;--link:#8ea2ff;--link2:#b4c1ff;--focus:#8ea2ff;
--grn:#1e7a34;--grn2:#17612a;--grntext:#5fd27a;--grnbg:#1f3a27;
--tv:#18191c;
--display:"Netplay Display","Arial Narrow",Arial,sans-serif;
--sans:system-ui,-apple-system,"Segoe UI",Roboto,"Noto Sans",Helvetica,Arial,sans-serif;
--mono:ui-monospace,"Cascadia Mono",Consolas,Menlo,monospace;
--r:4px;
--cat-line:#0c0c10;--cat-fill:var(--ink);--cat-acc:var(--redhead)}
:root[data-theme=light]{color-scheme:light;--cat-line:#24242c;--cat-fill:#fff;
--page:#e3e3e7;--panel:#fbfbfc;--panel2:#f0f0f3;--field:#fff;--line:#c6c6cd;--line2:#9a9aa4;
--ink:#1c1c21;--ink2:#34343b;--mute:#575761;--off:#8a8a94;--ph:#74747e;
--redhead:#c8141c;--redtext:#c8141c;--redbg:#fbeaea;--yeltext:#6b5200;--yelbg:#fdf6dc;
--blubg:#e9ecf8;--link:#2b3fa6;--link2:#213288;--focus:#2b3fa6;--grntext:#1e7a34;--grnbg:#e6f2e8;--tv:#44444c}
*,*::before,*::after{box-sizing:border-box}
[hidden]{display:none!important}
html{-webkit-text-size-adjust:100%;text-size-adjust:100%}
body{margin:0;background:var(--page);color:var(--ink);font:15px/1.5 var(--sans)}
a{color:var(--link);text-decoration:underline;text-decoration-thickness:1px;text-underline-offset:2px}
a:hover{color:var(--link2)}
:focus-visible{outline:2px solid var(--focus);outline-offset:2px}
b,strong{font-weight:600}
p{margin:0 0 10px}
.disp{font-family:var(--display);font-weight:800;text-transform:uppercase;letter-spacing:.01em;line-height:1;font-synthesis:none}
code{font:.88em var(--mono);background:var(--panel2);border:1px solid var(--line);border-radius:3px;padding:0 4px;color:var(--ink2);overflow-wrap:anywhere}
.hint,.help{color:var(--mute);font-size:13.5px}
.help{margin-top:6px}
.nowrap{white-space:nowrap}
.mono{font-family:var(--mono)!important;font-size:13px!important}
.sr{position:absolute;width:1px;height:1px;overflow:hidden;clip:rect(0 0 0 0);white-space:nowrap}
.empty{color:var(--mute);margin:0;padding:6px 0}
/* the band along the top: the controller's four colours */
.stripe{display:flex;height:4px}
.stripe i{flex:1}
.stripe i:nth-child(1){background:var(--grn)}.stripe i:nth-child(2){background:var(--blu)}.stripe i:nth-child(3){background:var(--red)}.stripe i:nth-child(4){background:var(--yel)}
.top{background:var(--panel);border-bottom:1px solid var(--line)}
.top .bar{display:flex;align-items:center;gap:12px 24px;flex-wrap:wrap;min-height:68px;padding:10px 24px;max-width:1400px;margin:0 auto}
.brand{display:flex;align-items:center;gap:14px;color:var(--ink);text-decoration:none}
.brand:hover{color:var(--ink)}
.brand img{height:40px;width:auto;display:block}
/* MiSTer-Kun, the MiSTer FPGA cat, in the page's colours: black lines, the fur the ink, its pink the heading's red */
.mcat{position:relative;display:block;flex:none;height:40px;width:42px}
.mcat i{position:absolute;inset:0;-webkit-mask:center/contain no-repeat;mask:center/contain no-repeat}
.mcat .f{-webkit-mask-image:url(/cat-fill.png);mask-image:url(/cat-fill.png);background:var(--cat-fill)}
.mcat .a{-webkit-mask-image:url(/cat-acc.png);mask-image:url(/cat-acc.png);background:var(--cat-acc)}
.mcat .l{-webkit-mask-image:url(/cat-line.png);mask-image:url(/cat-line.png);background:var(--cat-line)}
@media (max-width:560px){.mcat{height:32px;width:34px}}
.brand .name{display:block;font-size:30px;line-height:1;color:var(--redhead)}
/* what the page is, beside its name (the name alone by the logo, centred on it) */
.tagline{margin:0;padding-left:16px;border-left:1px solid var(--line);font-size:13px;line-height:1.35;color:var(--mute);max-width:440px}
@media (max-width:760px){.tagline{display:none}}
.themebtn{flex:none}
.brand .sub{display:block;margin-top:4px;font-size:13px;color:var(--mute)}
.status{margin:0 0 0 auto;font-size:13.5px;color:var(--mute)}
.status b{color:var(--ink)}
/* panels */
.win{background:var(--panel);border:1px solid var(--line);border-radius:var(--r);padding:18px 20px}
.win>:first-child,.win>form>:first-child{margin-top:0}
.win>:last-child{margin-bottom:0}
/* buttons: A red (go), X blue (add), Y green (approve), B yellow (undo) */
button{display:inline-flex;align-items:center;justify-content:center;gap:8px;height:36px;padding:0 16px;margin:0;border:1px solid var(--red);border-radius:var(--r);
 background:var(--red);color:#fff;font:600 14px/1 var(--sans);white-space:nowrap;cursor:pointer}
button:hover{background:var(--red2);border-color:var(--red2)}
button.x{background:var(--blu);border-color:var(--blu)}button.x:hover{background:var(--blu2);border-color:var(--blu2)}
button.y{background:var(--grn);border-color:var(--grn)}button.y:hover{background:var(--grn2);border-color:var(--grn2)}
button.b{background:var(--yel);border-color:var(--yel2);color:#1c1c21}button.b:hover{background:var(--yel2)}
button.plain{background:var(--field);border-color:var(--line2);color:var(--ink)}button.plain:hover{background:var(--panel2)}
button.danger{background:var(--field);border-color:var(--redtext);color:var(--redtext)}button.danger:hover{background:var(--redbg)}
button.small{height:30px;padding:0 11px;font-size:13px}
button:disabled{opacity:.5;cursor:not-allowed}
/* forms: labels above, fields the same height, ticks in line with their words */
label,.lab{display:block;margin:14px 0 6px;font-size:13.5px;font-weight:600;color:var(--ink2)}
label .opt,.lab .opt{font-weight:400;color:var(--mute)}
input[type=text],input[type=password],input[type=number],input[type=time],input[type=date],input[type=datetime-local],input[type=url],input[type=search],input:not([type]),select,textarea{
 display:block;width:100%;height:36px;margin:0;padding:0 10px;border:1px solid var(--line2);border-radius:var(--r);background:var(--field);color:var(--ink);font:inherit;font-size:14.5px}
textarea{height:auto;min-height:84px;padding:8px 10px;line-height:1.45;resize:vertical}
textarea.one{min-height:36px;height:36px;padding-top:7px;resize:none}
select{padding-right:6px;cursor:pointer}
input:focus,select:focus,textarea:focus{outline:2px solid var(--focus);outline-offset:-1px;border-color:var(--focus)}
input::placeholder,textarea::placeholder{color:var(--ph)}
input[readonly]{background:var(--panel2)}
input:disabled,select:disabled,textarea:disabled{background:var(--panel2);color:var(--off);cursor:not-allowed}
input[type=file]{display:block;width:100%;height:36px;margin:0;padding:3px;border:1px solid var(--line2);border-radius:var(--r);background:var(--field);color:var(--mute);font:13.5px var(--sans)}
input[type=file]::file-selector-button{height:28px;margin-right:10px;padding:0 12px;border:1px solid var(--line2);border-radius:3px;background:var(--panel2);color:var(--ink);font:600 13px var(--sans);cursor:pointer}
input[type=color]{display:block;width:100%;height:36px;margin:0;padding:3px;border:1px solid var(--line2);border-radius:var(--r);background:var(--field);cursor:pointer}
input[type=color]::-webkit-color-swatch-wrapper{padding:0}
input[type=color]::-webkit-color-swatch{border:0;border-radius:2px}
input[type=color]::-moz-color-swatch{border:0;border-radius:2px}
input[type=checkbox],input[type=radio]{width:16px;height:16px;margin:0;flex:none;accent-color:var(--red);cursor:pointer}
label.check{display:inline-flex;align-items:center;gap:8px;margin:0;min-height:30px;font-size:14.5px;font-weight:400;color:var(--ink);cursor:pointer}
.checks{display:flex;flex-wrap:wrap;align-items:center;gap:4px 22px;margin:12px 0 0}
/* tables */
table{width:100%;border-collapse:collapse;font-size:14px}
th,td{padding:8px 10px;border-bottom:1px solid var(--line);text-align:left;vertical-align:middle}
th{font-size:12.5px;font-weight:600;color:var(--mute);border-bottom-color:var(--line2);white-space:nowrap}
tr:last-child td{border-bottom:0}
td.num,th.num,.right{text-align:right;font-variant-numeric:tabular-nums}
.right{white-space:nowrap}
/* messages */
.msg{margin:0 0 18px;padding:10px 14px;border:1px solid var(--grn);border-radius:var(--r);background:var(--grnbg);color:var(--ink);font-weight:600}
.msg.err{border-color:var(--red);background:var(--redbg)}
`

// uiThemeJS: the header's button between the dark look (the default) and the
// light one, kept in the browser (the page's head sets it before it is
// drawn, so it never flashes).
const uiThemeJS = `(function(){var b=document.querySelector(".themebtn");if(!b)return;var r=document.documentElement;
function lbl(){b.textContent=r.getAttribute("data-theme")==="light"?"Dark mode":"Light mode"}
b.hidden=false;lbl();b.addEventListener("click",function(){var l=r.getAttribute("data-theme")!=="light";
if(l)r.setAttribute("data-theme","light");else r.removeAttribute("data-theme");try{localStorage.setItem("np-theme",l?"light":"dark")}catch(e){}lbl()})})();`

// uiFavicon: the pages' icon without a logo of the owner's: the
// controller's four colours.
const uiFavicon = "/icon.png" // the MiSTer cat (assets/cat-icon.png); the owner's logo instead when there is one

// lookFace: the heading font's @font-face (the owner's or the server's own),
// none when there is neither.
func lookFace(l lookState) string {
	if l.Font == "" || strings.ContainsAny(l.Font, "\"'()\\ ") {
		return ""
	}
	return `@font-face{font-family:"Netplay Display";src:url("` + l.Font + `");font-weight:100 900;font-style:normal;font-display:swap}`
}
