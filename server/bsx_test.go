package main

import (
	"bytes"
	"encoding/binary"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestBsxText(t *testing.T) {
	if got := string(bsxText("Hallå\nÄpple ö™\r\nx", true)); got != "Halla\rApple o\rx" {
		t.Errorf("lines: %q", got)
	}
	if got := string(bsxText("a\nb", false)); got != "a b" {
		t.Errorf("no lines: %q", got)
	}
	if got := string(bsxText("Straße – “ok”", true)); got != "Strasse - \"ok\"" {
		t.Errorf("fold: %q", got)
	}
}

func TestBsxMessage(t *testing.T) {
	m := bsxMessage(strings.Repeat("x", 150))
	if len(m) != bsxMessageMax+1 || m[len(m)-1] != 0 {
		t.Errorf("long message: %d bytes, last %d", len(m), m[len(m)-1])
	}
	if got := bsxMessage("Hi\nthere"); !bytes.Equal(got, []byte("Hi\rthere\x00")) {
		t.Errorf("message % x", got)
	}
}

// The town status as SatellaWave's ExportBSX writes it.
func TestBsxTownStatus(t *testing.T) {
	town := bsxTown{ID: 7, Radio: 1, APU: 3, Fountain: 2, Season: 3}
	town.NPC[0], town.NPC[9], town.NPC[63] = true, true, true
	want := []byte{0, 7, 7, 0, 0, 0, 0, 0x70, 0,
		0x01, 0x02, 0, 0, 0, 0, 0, 0x80,
		0x02, 0x40, 0, 0, 0, 0,
		0}
	if got := bsxTownStatus(town); !bytes.Equal(got, want) {
		t.Errorf("town status\n got % x\nwant % x", got, want)
	}
	if got := bsxTownStatus(bsxTown{ID: 1}); got[17] != 0 || got[18] != 0 {
		t.Errorf("no fountain/season: % x", got[17:19])
	}
}

func TestBsxDirectory(t *testing.T) {
	got, err := bsxDirectory(9, []bsxFolder{{Name: "Abc", Message: "Hi\nyo", Purpose: 1, Type: 0, ID: 8, Mugshot: 0x10}})
	if err != nil {
		t.Fatal(err)
	}
	want := []byte{9, 1, 0, 0, 0, 0, 0, 'A', 'b', 'c'}
	want = append(want, make([]byte, 17)...)
	want = append(want, 0, 6, 'H', 'i', '\r', 'y', 'o', 0, 0x01, 8, 0, 0, 0x10, 0, 0, 0, 0)
	if !bytes.Equal(got, want) {
		t.Errorf("directory\n got % x\nwant % x", got, want)
	}
	long, _ := bsxDirectory(1, []bsxFolder{{Name: strings.Repeat("N", 30), Type: 1}})
	if long[5+2+19] != 'N' || long[5+2+20] != 0 || long[5+2+21] != 1 {
		t.Errorf("long name not cut at 20: % x", long[:32])
	}
	if long[len(long)-9] != 1<<1 {
		t.Errorf("person type bit: % x", long[len(long)-10:])
	}
	if _, err := bsxDirectory(1, make([]bsxFolder, 256)); err == nil {
		t.Error("256 folders accepted")
	}
}

func TestBsxChannelMap(t *testing.T) {
	m, err := bsxChannelMap([]bsxChannel{
		{0x0101, 0x0004, 1, 10, 0, 0x0121},
		{0x0102, 0x0030, 0, 10, 0, 0x0000},
		{0x0101, 0x0005, 2, 0x0102, 0x07, 0x0123},
	})
	if err != nil {
		t.Fatal(err)
	}
	body := []byte{'S', 'F', 0, 0, 0, 0, 2, 0x53 + 0x46 + 2,
		0x01, 0x01, 2,
		1, 0x00, 0x04, 0, 0, 0, 0, 0, 0x00, 0x0A, 0, 0x21, 0x01,
		2, 0x00, 0x05, 0, 0, 0, 0, 0, 0x01, 0x02, 0x07, 0x23, 0x01,
		0x01, 0x02, 1,
		0, 0x00, 0x30, 0, 0, 0, 0, 0, 0x00, 0x0A, 0, 0x00, 0x00}
	want := append([]byte{0, 0, 0, 0, byte(len(body))}, body...)
	if !bytes.Equal(m, want) {
		t.Errorf("channel map\n got % x\nwant % x", m, want)
	}
	many := make([]bsxChannel, 120)
	if _, err := bsxChannelMap(many); err == nil {
		t.Error("map over 1485 bytes accepted")
	}
}

// SaveChannelFile: 32768 bytes per packet, header size = data + 5.
func TestBsxPackets(t *testing.T) {
	data := make([]byte, 40000)
	for i := range data {
		data[i] = byte(i)
	}
	f := bsxPackets(0x0122, data)
	if len(f) != 2 {
		t.Fatalf("%d packets", len(f))
	}
	h0 := []byte{0, 0, 0x00, 0x80, 0x05, 1, 2, 0, 0, 0}
	h1 := []byte{0, 1, 0x00, 0x1C, 0x45, 1, 2, 0x00, 0x80, 0x00} // 40000-32768 = 7232, +5 = 0x1C45
	if !bytes.Equal(f[0].Data[:10], h0) || !bytes.Equal(f[1].Data[:10], h1) {
		t.Errorf("headers % x / % x", f[0].Data[:10], f[1].Data[:10])
	}
	if f[0].N != 0 || f[1].N != 1 || len(f[0].Data) != 10+32768 || len(f[1].Data) != 10+7232 {
		t.Errorf("sizes %d %d", len(f[0].Data), len(f[1].Data))
	}
	if !bytes.Equal(f[1].Data[10:], data[32768:]) {
		t.Error("second packet's data")
	}
}

func TestBsxBuild(t *testing.T) {
	files, err := bsxBuild(defaultTownDoc("Hello").expand(townFill{}))
	if err != nil {
		t.Fatal(err)
	}
	var lcis []uint16
	for _, f := range files {
		lcis = append(lcis, f.LCI)
	}
	if len(files) != 4 || lcis[0] != 0x0121 || lcis[1] != 0x0122 || lcis[2] != 0x0123 || lcis[3] != 0x0124 {
		t.Fatalf("files %x", lcis)
	}
	if !bytes.Equal(files[0].Data[10:], []byte("Hello\x00")) {
		t.Errorf("message packet % x", files[0].Data)
	}
	if files[3].Data[5] != 'S' || files[3].Data[11] != 1 {
		t.Errorf("map % x", files[3].Data[:16])
	}
}

func bsxDecode(t *testing.T, b []byte) (uint32, []bsxFile) {
	t.Helper()
	if len(b) < 10 || string(b[:4]) != "BSX1" {
		t.Fatalf("body % x", b)
	}
	v := binary.LittleEndian.Uint32(b[4:])
	n := int(binary.LittleEndian.Uint16(b[8:]))
	p := 10
	var files []bsxFile
	for i := 0; i < n; i++ {
		lci := binary.LittleEndian.Uint16(b[p:])
		num := binary.LittleEndian.Uint16(b[p+2:])
		l := int(binary.LittleEndian.Uint32(b[p+4:]))
		files = append(files, bsxFile{lci, int(num), b[p+8 : p+8+l]})
		p += 8 + l
	}
	if p != len(b) {
		t.Fatalf("%d bytes left over", len(b)-p)
	}
	return v, files
}

func bsxGet(t *testing.T, h http.Handler, query string) (*http.Response, []byte) {
	t.Helper()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/bsx?"+query, nil))
	res := w.Result()
	body, _ := io.ReadAll(res.Body)
	return res, body
}

func TestBsxHTTP(t *testing.T) {
	dir := t.TempDir()
	lib := &library{dir: dir, cache: map[string]romInfo{}}
	h := lib.serve("k1", filepath.Join(dir, "catalog.txt"), true, nil, bsxConfig{On: true, Welcome: "Hi there", Dir: dir}, nil)

	if res, _ := bsxGet(t, h, "key=wrong"); res.StatusCode != http.StatusForbidden {
		t.Errorf("wrong key: %d", res.StatusCode)
	}
	res, body := bsxGet(t, h, "key=k1")
	if res.StatusCode != 200 {
		t.Fatalf("status %d", res.StatusCode)
	}
	v, files := bsxDecode(t, body)
	if strconv.FormatUint(uint64(v), 10) != res.Header.Get("X-BSX-Version") || v == 0 {
		t.Errorf("version %d, header %s", v, res.Header.Get("X-BSX-Version"))
	}
	if len(files) != 4 || !bytes.Equal(files[0].Data[10:], []byte("Hi there\x00")) {
		t.Errorf("made town: %d files", len(files))
	}
	if res, body := bsxGet(t, h, "key=k1&v="+strconv.FormatUint(uint64(v), 10)); res.StatusCode != http.StatusNotModified || len(body) != 0 {
		t.Errorf("same version: %d, %d bytes", res.StatusCode, len(body))
	}
	if res, _ := bsxGet(t, h, "key=k1&v=12345"); res.StatusCode != 200 {
		t.Errorf("old version: %d", res.StatusCode)
	}

	// another welcome text: another version and another town/directory id
	h2 := lib.serve("k1", "", true, nil, bsxConfig{On: true, Welcome: "Changed", Dir: dir}, nil)
	_, body2 := bsxGet(t, h2, "key=k1")
	v2, files2 := bsxDecode(t, body2)
	if v2 == v || files2[2].Data[10+1] == files[2].Data[10+1] {
		t.Errorf("change: version %d -> %d, town id %d -> %d", v, v2, files[2].Data[11], files2[2].Data[11])
	}

	off := lib.serve("k1", "", true, nil, bsxConfig{On: false, Dir: dir}, nil)
	if res, _ := bsxGet(t, off, "key=k1"); res.StatusCode != http.StatusNotFound {
		t.Errorf("bsx=off: %d", res.StatusCode)
	}
}

// <bsx_dir>/SatData with a channel map is handed out as it is.
func TestBsxFolder(t *testing.T) {
	dir := t.TempDir()
	sat := filepath.Join(dir, "SatData")
	os.MkdirAll(sat, 0o755)
	write := func(name string, data []byte) { os.WriteFile(filepath.Join(sat, name), data, 0o644) }
	write("BSX0124-0.bin", []byte{1, 2, 3})
	write("BSX0130-1.bin", []byte{7})
	write("BSX0130-0.bin", []byte{5, 6})
	write("bsx0131-0.bin", []byte{9}) // lower case: not Snes9x's name
	write("notes.txt", []byte("x"))
	lib := &library{dir: dir, cache: map[string]romInfo{}}
	h := lib.serve("k", "", true, nil, bsxConfig{On: true, Welcome: "unused", Dir: dir}, nil)
	res, body := bsxGet(t, h, "key=k")
	if res.StatusCode != 200 {
		t.Fatalf("status %d", res.StatusCode)
	}
	_, files := bsxDecode(t, body)
	want := []bsxFile{{0x0124, 0, []byte{1, 2, 3}}, {0x0130, 0, []byte{5, 6}}, {0x0130, 1, []byte{7}}}
	if len(files) != len(want) {
		t.Fatalf("%d files", len(files))
	}
	for i := range want {
		if files[i].LCI != want[i].LCI || files[i].N != want[i].N || !bytes.Equal(files[i].Data, want[i].Data) {
			t.Errorf("file %d: %x-%d % x", i, files[i].LCI, files[i].N, files[i].Data)
		}
	}
	write("BSX0125-0.bin", make([]byte, bsxFileMax+1))
	if res, _ := bsxGet(t, h, "key=k"); res.StatusCode != http.StatusInternalServerError {
		t.Errorf("too large a file: %d", res.StatusCode)
	}
}

func TestBsxExport(t *testing.T) {
	out := t.TempDir()
	if err := bsxExport(bsxConfig{Welcome: "Exported", Dir: t.TempDir()}, out); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(out, "BSX0121-0.bin"))
	if err != nil || !bytes.Equal(b[10:], []byte("Exported\x00")) {
		t.Errorf("BSX0121-0.bin: %v % x", err, b)
	}
	if _, err := os.Stat(filepath.Join(out, "BSX0124-0.bin")); err != nil {
		t.Error("no channel map")
	}
}

// Files and items in a folder, as SatellaWave's ExportBSX writes them.
func TestBsxFolderFiles(t *testing.T) {
	file := bsxFolderFile{ID: 3, Name: "News", Desc: "Hello", Program: 0x0100, LCI: 0x0130, Data: []byte{1, 2, 3},
		Dest: 1, Autostart: 0, Month: 11, Day: 21, HourStart: 8, MinStart: 30, HourEnd: 23, MinEnd: 59}
	item := bsxFolderFile{Item: true, ID: 9, Name: "Cap", Desc: "A cap", Usage: "Worn.", Price: 500, OneUse: true}
	dir, err := bsxDirectory(1, []bsxFolder{{Name: "Shop", Message: "Hi", Purpose: 1, ID: 6, Files: []bsxFolderFile{file, item}}})
	if err != nil {
		t.Fatal(err)
	}
	p := 5 + 2 + 21 + 1 + 3 + 8 // header, flags+count, name, message length + "Hi\0", type..unknown
	if dir[6] != 2 {
		t.Fatalf("file count %d", dir[6])
	}
	want := append([]byte{3, 0}, padText([]byte("News"), 20)...)
	want = append(want, 0, 6, 'H', 'e', 'l', 'l', 'o', 0, 0x01, 0x01, 0x01, 0x00, 0, 0, 3, 0, 0, 0, 0x04, 0, 0x04, 0, 0,
		11<<4, 21<<3, 8<<3|30>>3, byte((30<<5|23)&0xFF), 59<<2, 0, 0, 0, 0, 0, 0)
	if got := dir[p : p+len(want)]; !bytes.Equal(got, want) {
		t.Errorf("file entry\n got % x\nwant % x", got, want)
	}
	p += len(want)
	wi := append([]byte{9, 0}, padText([]byte("Cap"), 20)...)
	wi = append(wi, 0, 0x79)
	wi = append(wi, padText([]byte("A cap"), 36)...)
	wi = append(wi, 0)
	wi = append(wi, padText([]byte("Worn."), 70)...)
	wi = append(wi, 0)
	wi = append(wi, []byte("000000000500")...)
	wi = append(wi, 0) // one use: SatellaWave writes !oneuse
	wi = append(wi, make([]byte, 26)...)
	if got := dir[p : p+len(wi)]; !bytes.Equal(got, wi) {
		t.Errorf("item entry\n got % x\nwant % x", got, wi)
	}
	if dir[len(dir)-1] != 0 || len(dir) != p+len(wi)+1 {
		t.Errorf("end: %d bytes, expected %d", len(dir), p+len(wi)+1)
	}
	town := bsxTown{ID: 2, Folders: []bsxFolder{{Name: "Shop", Files: []bsxFolderFile{file, item}}}}
	ts := bsxTownStatus(town)
	if ts[len(ts)-2] != 1 || ts[len(ts)-1] != 3 {
		t.Errorf("town status file ids: % x", ts[len(ts)-3:])
	}
	files, err := bsxBuild(town)
	if err != nil {
		t.Fatal(err)
	}
	var m []byte
	gotFile := false
	for _, f := range files {
		if f.LCI == bsxLCIMap {
			m = f.Data
		}
		if f.LCI == 0x0130 && bytes.Equal(f.Data[10:], []byte{1, 2, 3}) {
			gotFile = true
		}
	}
	if !gotFile {
		t.Error("no packet on the file's channel")
	}
	// the first channel of the BS-X service is the file: type 5, program 0x0100, autostart|dest, LCI 0x0130
	ch := m[5+8+3 : 5+8+3+13]
	if !bytes.Equal(ch, []byte{5, 0x01, 0x00, 0, 0, 0, 0, 0, 0, 10, 0x04, 0x30, 0x01}) {
		t.Errorf("file channel % x", ch)
	}
}
