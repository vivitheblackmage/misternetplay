package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"math/rand"
	"mime/multipart"
	"net/url"
	"strings"
	"testing"
	"time"
)

// pngPixels: a PNG's pixels (clear ones as zero) and its size
func pngPixels(t *testing.T, b []byte) ([]color.NRGBA, image.Point) {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	bd := img.Bounds()
	out := make([]color.NRGBA, 0, bd.Dx()*bd.Dy())
	for y := bd.Min.Y; y < bd.Max.Y; y++ {
		for x := bd.Min.X; x < bd.Max.X; x++ {
			c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			if c.A < 128 {
				c = color.NRGBA{}
			}
			out = append(out, c)
		}
	}
	return out, bd.Size()
}

func samePNG(t *testing.T, a, b []byte) bool {
	pa, sa := pngPixels(t, a)
	pb, sb := pngPixels(t, b)
	if sa != sb {
		t.Logf("size %v, %v", sa, sb)
		return false
	}
	for i := range pa {
		if pa[i] != pb[i] {
			t.Logf("pixel %d,%d: %v, %v", i%sa.X, i/sa.X, pa[i], pb[i])
			return false
		}
	}
	return true
}

// noisePNG: a w x h picture of a colour ramp and noise (alpha: an ellipse
// when clear is set), more colours and tiles than the SNES takes
func noisePNG(w, h int, clear bool) []byte {
	r := rand.New(rand.NewSource(7))
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			dx, dy := float64(x-w/2)/float64(w/2), float64(y-h/2)/float64(h/2)
			if clear && dx*dx+dy*dy > 1 {
				continue
			}
			img.SetNRGBA(x, y, color.NRGBA{uint8(x * 255 / w), uint8(y * 255 / h), uint8(r.Intn(256)), 255})
		}
	}
	var b bytes.Buffer
	png.Encode(&b, img)
	return b.Bytes()
}

// The fight's art out and in again (SPEC.md 16.5 "Own art"): the drawn
// bosses' frames and the battlefield as PNG, and back from those PNGs pixel
// for pixel (as the SNES has them, they fit); pictures that do not fit made
// to: at most 200 x 136 and 511 tiles for a boss, 256 x 144 for the
// battlefield with the marble below kept and 512 tiles at most.
func TestBossArtRoundTrip(t *testing.T) {
	for _, k := range bossArts {
		f := bossArt(k.Key)
		idle, err := spritePNG(bossFrame(f, 0))
		if err != nil {
			t.Fatal(err)
		}
		att, _ := spritePNG(bossFrame(f, 1))
		g, err := bossFramesFrom(idle, att)
		if err != nil || !bossFramesValid(g) {
			t.Fatalf("%s: %v", k.Key, err)
		}
		for i, want := range [][]byte{idle, att} {
			got, _ := spritePNG(bossFrame(g, i))
			if !samePNG(t, want, got) {
				t.Errorf("%s frame %d not kept pixel for pixel", k.Key, i)
			}
		}
	}
	scene := artFile("scene.bin")
	sp, err := scenePNG(scene)
	if err != nil {
		t.Fatal(err)
	}
	if _, sz := pngPixels(t, sp); sz != image.Pt(256, 144) {
		t.Fatalf("the battlefield %v", sz)
	}
	again, err := sceneFrom(sp, scene)
	if err != nil || !sceneValid(again) {
		t.Fatal(err)
	}
	if sp2, _ := scenePNG(again); !samePNG(t, sp, sp2) {
		t.Error("the battlefield not kept pixel for pixel")
	}
	// the marble (rows 18-27) as it was
	h0, _ := sceneParse(scene)
	h1, _ := sceneParse(again)
	for i := 18 * 32; i < sceneRows*32; i++ {
		m0 := binary.LittleEndian.Uint16(scene[h0.mapAt+i*2:])
		m1 := binary.LittleEndian.Uint16(again[h1.mapAt+i*2:])
		n0, n1 := int(m0&0x3FF), int(m1&0x3FF)
		if m0&^0x3FF != m1&^0x3FF || string(scene[16+n0*32:16+n0*32+32]) != string(again[16+n1*32:16+n1*32+32]) {
			t.Fatalf("the marble's place %d", i)
		}
	}
	if string(scene[h0.palAt+64:h0.palAt+96]) != string(again[h1.palAt+64:h1.palAt+96]) {
		t.Error("the marble's palette")
	}

	// too big, too many colours
	big, err := bossFramesFrom(noisePNG(640, 480, true), noisePNG(640, 480, true))
	if err != nil || !bossFramesValid(big) {
		t.Fatalf("a large boss: %v", err)
	}
	if p := bossFrame(big, 0); int(p[4])*8 > bossFightW || int(p[5])*8 > bossFightH || p[8] > bossFightPal {
		t.Errorf("a large boss: %dx%d tiles, %d palettes", p[4], p[5], p[8])
	}
	if p := bossFrame(big, 0); p[16*0+(picHead+int(p[8])*32)] != 0 || p[picHead+int(p[8])*32+1] != 0 {
		t.Error("its corner (outside the ellipse) not clear")
	}
	one, err := bossFramesFrom(noisePNG(100, 60, false), nil)
	if err != nil || !bossFramesValid(one) || one[4] != 1 {
		t.Errorf("one frame: %v", err)
	}
	field, err := sceneFrom(noisePNG(800, 600, false), scene)
	if err != nil || !sceneValid(field) {
		t.Fatalf("a large battlefield: %v", err)
	}
	if h, _ := sceneParse(field); h.tiles > sceneTilesMax {
		t.Errorf("%d tiles", h.tiles)
	}
	if _, err := bossFramesFrom([]byte("not a picture"), nil); err == nil {
		t.Error("not a picture taken")
	}
	if _, err := sceneFrom([]byte("not a picture"), scene); err == nil {
		t.Error("not a picture taken for the battlefield")
	}
}

// The admin page: the art's pictures, own frames (the look its own, the
// fight's part 5 them), an own battlefield (part 0, for the armory too)
// and back to the drawn one.
func TestAdminBossArt(t *testing.T) {
	f := newAdminFixture(t)
	f.a.bsx.Boss = newBoss(f.a.bsx.Dir)
	b := f.a.bsx.Boss
	f.login()
	get := func(q string) []byte {
		w := f.do("GET", "/admin/boss/art?"+q, "127.0.0.1:5000", nil, "", "")
		if w.Code != 200 || w.Header().Get("Content-Type") != "image/png" {
			t.Fatalf("%s: %d", q, w.Code)
		}
		return w.Body.Bytes()
	}
	if _, sz := pngPixels(t, get("f=view")); sz != image.Pt(256, 144) {
		t.Errorf("the view without a boss: %v", sz)
	}
	if v := f.form("/admin/boss/set", url.Values{"csrf": {f.csrf}, "name": {"Seraph Vorn"}, "hp": {"1000"}, "hours": {"2"}, "art": {"seraph"}}, ""); !strings.Contains(v.Header().Get("Location"), "ok=") {
		t.Fatal("no boss")
	}
	page := f.do("GET", "/admin", "127.0.0.1:5000", nil, "", "").Body.String()
	for _, s := range []string{`id="bossart"`, `action="/admin/boss/sprites"`, `action="/admin/boss/scene"`, `/admin/boss/art?f=attack&amp;dl=1`, "The battlefield: each boss's own arena", `href="#events/bossset">Boss settings: Its art on the SNES`} {
		if !strings.Contains(page, s) {
			t.Errorf("the page: no %s", s)
		}
	}
	if strings.Contains(page, `name="drawn"`) {
		t.Error("Back to the built-in one with no own one")
	}
	// the built-in starfield: picked, in the fight's program with its stars, drawn in the view; back
	if ok, msg := redirectMsg(f.form("/admin/boss/scenekind", url.Values{"csrf": {f.csrf}, "kind": {"space"}}, "")); ok == "" {
		t.Fatalf("the starfield: %s", msg)
	}
	if sp := b.scene(); string(sp) != string(artFile("scene_space.bin")) || !sceneValid(sp) {
		t.Fatal("the starfield is not the scene")
	}
	if h, _ := sceneParse(b.scene()); h.starsAt == 0 {
		t.Error("the starfield has no stars")
	} else {
		n := 0
		for y := 24; y < sceneH; y++ {
			for x := 0; x < sceneW; x++ {
				if _, ok := starPixel(b.scene()[h.starsAt:], x, y); ok {
					n++
				}
			}
		}
		if n < 50 {
			t.Errorf("the starfield: %d star pixels", n)
		}
	}
	if _, sz := pngPixels(t, get("f=scene")); sz != image.Pt(256, 144) {
		t.Errorf("the starfield's view: %v", sz)
	}
	if page := f.do("GET", "/admin", "127.0.0.1:5000", nil, "", "").Body.String(); !strings.Contains(page, "The battlefield: the starfield") || !strings.Contains(page, `value="space" selected`) {
		t.Error("the page: the starfield not shown as picked")
	}
	if ok, _ := redirectMsg(f.form("/admin/boss/scenekind", url.Values{"csrf": {f.csrf}, "kind": {"moon"}}, "")); ok != "" {
		t.Error("no such battlefield taken")
	}
	if ok, msg := redirectMsg(f.form("/admin/boss/scenekind", url.Values{"csrf": {f.csrf}, "kind": {"core"}}, "")); ok == "" || string(b.scene()) != string(artFile("scene.bin")) {
		t.Fatalf("the Heavenly Core: %s", msg)
	}
	if ok, msg := redirectMsg(f.form("/admin/boss/scenekind", url.Values{"csrf": {f.csrf}, "kind": {""}}, "")); ok == "" || string(b.scene()) != string(artFile("scene_seraph.bin")) {
		t.Fatalf("the boss's own arena (the seraph's): %s", msg)
	}
	w := f.do("GET", "/admin/boss/art?f=attack&dl=1", "127.0.0.1:5000", nil, "", "")
	if !strings.Contains(w.Header().Get("Content-Disposition"), `filename="boss_attack.png"`) {
		t.Error("the download's name")
	}
	idle, att := get("f=idle"), get("f=attack")
	if !samePNG(t, idle, mustPNG(t, bossFrame(bossArt("seraph"), 0))) {
		t.Error("the idle frame is not the seraph's")
	}
	// own frames: the seraph's attack as idle, its idle as attack
	post := func(path string, files map[string][]byte, fields map[string]string) (string, string) {
		if fields == nil {
			fields = map[string]string{}
		}
		fields["csrf"] = f.csrf
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		for k, v := range fields {
			mw.WriteField(k, v)
		}
		for k, v := range files {
			fw, _ := mw.CreateFormFile(k, k+".png")
			fw.Write(v)
		}
		mw.Close()
		return redirectMsg(f.do("POST", path, "127.0.0.1:5000", &body, mw.FormDataContentType(), ""))
	}
	if ok, msg := post("/admin/boss/sprites", map[string][]byte{"idle": att, "attack": idle}, nil); ok == "" {
		t.Fatalf("own frames: %s", msg)
	}
	if e, _, _ := b.snapshot(); e.Art != "" || !b.ownFrames() {
		t.Errorf("the look %q", e.Art)
	}
	if !samePNG(t, get("f=idle"), att) || !samePNG(t, get("f=attack"), idle) {
		t.Error("own frames not as uploaded")
	}
	if ok, _ := post("/admin/boss/sprites", map[string][]byte{"idle": []byte("no picture")}, nil); ok != "" {
		t.Error("not a picture taken")
	}
	// an own battlefield, in the fight and the armory
	own := noisePNG(256, 144, false)
	if ok, msg := post("/admin/boss/scene", map[string][]byte{"scene": own}, nil); ok == "" {
		t.Fatalf("own battlefield: %s", msg)
	}
	if !b.ownScene() {
		t.Fatal("no own battlefield")
	}
	l := b.entry()
	d := l[len(l)-1].View.Battle
	if d == nil || string(d.Scene) != string(b.scene()) || string(d.Scene) == string(artFile("scene.bin")) {
		t.Fatal("the fight's battlefield")
	}
	fast := newFastStore()
	parts, size := battleFile(d, time.Now(), fast)
	full := make([]byte, size)
	for _, p := range parts {
		copy(full[p.Off:], p.Data)
	}
	base := binary.LittleEndian.Uint16(full[battleDocOff+4:])
	if string(fast.get(base)) != string(b.scene()) {
		t.Error("the program's part 0 is not the own battlefield")
	}
	if string(fast.get(base+5)) != string(b.curFrames()) {
		t.Error("the program's part 5 is not the own frames")
	}
	page = f.do("GET", "/admin", "127.0.0.1:5000", nil, "", "").Body.String()
	if !strings.Contains(page, "The battlefield: its own") || !strings.Contains(page, `name="drawn"`) {
		t.Error("the page: its own battlefield")
	}
	if ok, _ := post("/admin/boss/scene", nil, map[string]string{"drawn": "1"}); ok == "" || b.ownScene() || string(b.scene()) != string(artFile("scene.bin")) {
		t.Error("back to the built-in one: its own frames and classic mechanics have no arena, the Heavenly Core")
	}
}

func mustPNG(t *testing.T, pic []byte) []byte {
	b, err := spritePNG(pic)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
