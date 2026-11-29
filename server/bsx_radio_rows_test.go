package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// modWith: tinyMOD with its first pattern's cells set ((row, channel) ->
// period, sample, command, parameter) and more patterns and orders.
func modWith(orders []int, cells map[[3]int][4]int) []byte {
	b := tinyMOD("rows")
	npat := 0
	for _, o := range orders {
		if o+1 > npat {
			npat = o + 1
		}
	}
	b[950] = byte(len(orders))
	for i := 0; i < 128; i++ {
		b[952+i] = 0
	}
	for i, o := range orders {
		b[952+i] = byte(o)
	}
	samples := b[1084+1024:]
	pats := make([]byte, npat*1024)
	copy(pats, b[1084:1084+1024]) // pattern 0 as tinyMOD has it
	for k, v := range cells {
		o := k[0]*1024 + (k[1]*4+k[2])*4
		pats[o] = byte(v[1]&0xF0) | byte(v[0]>>8)
		pats[o+1] = byte(v[0])
		pats[o+2] = byte(v[1]&0x0F)<<4 | byte(v[2])
		pats[o+3] = byte(v[3])
	}
	out := append([]byte(nil), b[:1084]...)
	out = append(out, pats...)
	return append(out, samples...)
}

// The rows of a MOD: tinyMOD's 64 rows at speed 6 and 125 BPM (7.68 s, as
// openmpt123 renders it); the cells (note, sample, command); speed and tempo;
// a pattern break (BCD) and a jump back (the end); a pattern loop and a row
// delay; the rows file.
func TestModuleRows(t *testing.T) {
	s, err := readModule(tinyMOD("tiny tune"), ".mod")
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Rows) != 64 || s.EndMs != 7680 || s.Channels != 4 || s.Rows[1].Ms != 120 {
		t.Fatalf("tinyMOD: %d rows, %d ms, %d channels, row 1 at %d", len(s.Rows), s.EndMs, s.Channels, s.Rows[1].Ms)
	}
	if c := s.Cells[8][0]; c.Note != 25 || c.Inst != 1 || c.Fx != 0 || s.Cells[1][0].Note != 0 {
		t.Errorf("row 8: %+v", c) // period 428: ProTracker's C-2, note 25 (C-0 = 1)
	}

	// F03 on row 0: 3 ticks a row; F96 on row 1: 150 BPM (a tick 16.67 ms)
	s, _ = readModule(modWith([]int{0}, map[[3]int][4]int{{0, 0, 1}: {0, 0, 0xF, 0x03}, {0, 1, 1}: {0, 0, 0xF, 0x96}}), ".mod")
	if s.Rows[1].Ms != 60 || s.Rows[2].Ms != 110 || s.EndMs != 60+63*50 {
		t.Errorf("speed and tempo: row 1 %d, row 2 %d, end %d", s.Rows[1].Ms, s.Rows[2].Ms, s.EndMs)
	}

	// order 0 breaks at row 15 to row 10 of order 1 (D10 is decimal 10);
	// order 1 jumps back to order 0 at its row 20 (B00): the song ends there
	s, _ = readModule(modWith([]int{0, 1}, map[[3]int][4]int{
		{0, 15, 2}: {0, 0, 0xD, 0x10}, {1, 20, 3}: {0, 0, 0xB, 0x00}}), ".mod")
	if len(s.Rows) != 16+11 || s.Rows[16].Order != 1 || s.Rows[16].Row != 10 || s.Rows[26].Row != 20 || s.EndMs != 27*120 {
		t.Errorf("break and jump: %d rows, row 16 %+v, end %d", len(s.Rows), s.Rows[16], s.EndMs)
	}

	// E60 at row 4, E62 at row 7: rows 4-7 three times; EE2 at row 10: three
	// rows long
	s, _ = readModule(modWith([]int{0}, map[[3]int][4]int{
		{0, 4, 1}: {0, 0, 0xE, 0x60}, {0, 7, 1}: {0, 0, 0xE, 0x62}, {0, 10, 2}: {0, 0, 0xE, 0xE2}}), ".mod")
	if len(s.Rows) != 64+8 || s.Rows[8].Row != 4 || s.Rows[12].Row != 4 || s.Rows[16].Row != 8 {
		t.Errorf("loop: %d rows, %+v %+v %+v", len(s.Rows), s.Rows[8], s.Rows[12], s.Rows[16])
	}
	if s.EndMs != int64(64+8+2)*120 {
		t.Errorf("loop and delay: end %d", s.EndMs)
	}

	// the rows file: "NPMR", the channels, the rows; a row's time and cells
	f := s.rowsFile()
	if string(f[:4]) != "NPMR" || f[4] != 4 || binary.LittleEndian.Uint32(f[8:]) != uint32(len(s.Rows)) || len(f) != 12+len(s.Rows)*(8+20) {
		t.Fatalf("rows file: % x", f[:12])
	}
	if r := f[12+1*28:]; binary.LittleEndian.Uint32(r) != 120 || r[6] != 1 {
		t.Errorf("row 1 in the file: % x", r[:8])
	}

	// not a module
	if _, err := readModule([]byte("hello"), ".mod"); err == nil {
		t.Error("a text as a MOD")
	}
	if _, err := readModule(tinyMOD("x"), ".669"); err == nil {
		t.Error("a format the tracker does not read")
	}
}

// The other formats' readers, with modules made here: an XM with a speed
// command and a break; an S3M with Axx/Txx and its channel list; an IT with
// packed rows (the mask kept per channel) and a tempo slide.
func TestModuleFormats(t *testing.T) {
	// XM: 2 channels, patterns of 16 rows, speed 4, 125 BPM; F02 on row 0,
	// D04 on row 3 of order 0 (to row 4 of order 1)
	xm := make([]byte, 60+276)
	copy(xm, "Extended Module: rows")
	le := binary.LittleEndian
	le.PutUint32(xm[60:], 276)
	le.PutUint16(xm[64:], 2) // orders
	le.PutUint16(xm[68:], 2) // channels
	le.PutUint16(xm[70:], 1) // patterns
	le.PutUint16(xm[76:], 4)
	le.PutUint16(xm[78:], 125)
	xm[80], xm[81] = 0, 0
	var pd []byte
	for r := 0; r < 16; r++ {
		switch r {
		case 0:
			pd = append(pd, 49, 1, 0x50, 0xF, 0x02) // C-4, instrument 1, volume 64, F02
		case 3:
			pd = append(pd, 0x80|8|16, 0xD, 0x04) // only D04
		default:
			pd = append(pd, 0x80)
		}
		pd = append(pd, 0x80) // channel 2 empty
	}
	ph := make([]byte, 9)
	le.PutUint32(ph, 9)
	le.PutUint16(ph[5:], 16)
	le.PutUint16(ph[7:], uint16(len(pd)))
	xm = append(append(xm, ph...), pd...)
	s, err := readModule(xm, ".xm")
	if err != nil {
		t.Fatal(err)
	}
	if s.Channels != 2 || len(s.Rows) != 4+12 || s.Rows[4].Row != 4 || s.Rows[4].Order != 1 || s.Rows[1].Ms != 40 {
		t.Errorf("xm: %d channels, %d rows, row 4 %+v, row 1 at %d", s.Channels, len(s.Rows), s.Rows[4], s.Rows[1].Ms)
	}
	if c := s.Cells[0][0]; c.Note != 49 || c.Inst != 1 || c.Vol != 64 || c.Fx != 'F' || c.Param != 2 {
		t.Errorf("xm cell: %+v", c)
	}

	// S3M: channels 0 and 2 in use (shown as 2), speed 3, tempo 150; A02 on
	// row 1; 64 rows
	s3m := make([]byte, 0x60+1+2)
	copy(s3m, "rows")
	s3m[0x1C] = 0x1A
	le.PutUint16(s3m[0x20:], 1)
	le.PutUint16(s3m[0x24:], 1)
	copy(s3m[0x2C:], "SCRM")
	s3m[0x31], s3m[0x32] = 3, 150
	for i := 0; i < 32; i++ {
		s3m[0x40+i] = 255
	}
	s3m[0x40], s3m[0x42] = 0, 8
	s3m[0x60] = 0
	for len(s3m)%16 != 0 {
		s3m = append(s3m, 0)
	}
	le.PutUint16(s3m[0x61:], uint16(len(s3m)/16))
	pat := []byte{0, 0}
	pat = append(pat, 32|2, 0x49, 3, 0) // channel 2: A-4, instrument 3
	pat = append(pat, 128|0, 1, 2, 0)   // row 1, channel 0: A02
	for r := 2; r < 64; r++ {
		pat = append(pat, 0)
	}
	le.PutUint16(pat, uint16(len(pat)))
	s3m = append(s3m, pat...)
	s, err = readModule(s3m, ".s3m")
	if err != nil {
		t.Fatal(err)
	}
	if s.Channels != 2 || len(s.Rows) != 64 || s.Cells[0][1].Note != 4*12+9+1 || s.Cells[0][1].Inst != 3 || s.Rows[2].Ms-s.Rows[1].Ms != 33 {
		t.Errorf("s3m: %d channels, %d rows, cell %+v, row 1-2 %d ms", s.Channels, len(s.Rows), s.Cells[0][1], s.Rows[2].Ms-s.Rows[1].Ms)
	}

	// IT: 32 rows, speed 2, tempo 100; channel 1 C-5 on row 0 with T12
	// (the tempo up 2 a tick); the mask kept: row 1 repeats the note
	it := make([]byte, 0xC0+1+4)
	copy(it, "IMPM")
	le.PutUint16(it[0x20:], 1)
	le.PutUint16(it[0x26:], 1)
	it[0x32], it[0x33] = 2, 100
	it[0xC0] = 0
	le.PutUint32(it[0xC1:], uint32(len(it)))
	// row 0: channel 1 with a mask (note and command): C-5, T12; row 1:
	// channel 1, mask "the last note"
	ip := []byte{0x81, 1 | 8, 60, 20, 0x12, 0, 0x81, 16, 0}
	for r := 2; r < 32; r++ {
		ip = append(ip, 0)
	}
	hdr := make([]byte, 8)
	le.PutUint16(hdr, uint16(len(ip)))
	le.PutUint16(hdr[2:], 32)
	it = append(append(it, hdr...), ip...)
	s, err = readModule(it, ".it")
	if err != nil {
		t.Fatal(err)
	}
	if s.Channels != 1 || len(s.Rows) != 32 || s.Cells[0][0].Note != 61 || s.Cells[0][0].Fx != 'T' || s.Cells[1][0].Note != 61 {
		t.Errorf("it: %d channels, %d rows, cells %+v %+v", s.Channels, len(s.Rows), s.Cells[0][0], s.Cells[1][0])
	}
	// row 0: two ticks, the first at 100 BPM (25 ms), the second at 102
	if d := s.Rows[1].Ms; d != 50 { // (25 + 24.51)
		t.Errorf("it tempo slide: row 1 at %d", d)
	}
}

// With openmpt123: the rows' end against the rendered length of the
// modules above (within 1%).
func TestModuleRowsReal(t *testing.T) {
	tools := findRadioTools()
	if tools.openmpt == "" {
		t.Skip("openmpt123 is not on this computer")
	}
	dir := t.TempDir()
	for name, b := range map[string][]byte{
		"tiny.mod": tinyMOD("tiny"),
		"loop.mod": modWith([]int{0, 1}, map[[3]int][4]int{
			{0, 0, 1}: {0, 0, 0xF, 0x03}, {0, 4, 1}: {0, 0, 0xE, 0x60}, {0, 7, 1}: {0, 0, 0xE, 0x62},
			{0, 15, 2}: {0, 0, 0xD, 0x10}, {1, 2, 3}: {0, 0, 0xF, 0x96}, {1, 30, 0}: {0, 0, 0xE, 0xE3}}),
	} {
		s, err := readModule(b, ".mod")
		if err != nil {
			t.Fatal(name, err)
		}
		in := filepath.Join(dir, name)
		os.WriteFile(in, b, 0o644)
		out, err := exec.Command(tools.openmpt, "--info", in).CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v %s", name, err, out)
		}
		ms := infoDuration(string(out))
		if ms <= 0 || abs64(ms-s.EndMs)*100 > ms {
			t.Errorf("%s: rows end at %d ms, openmpt123 says %d ms", name, s.EndMs, ms)
		}
	}
}

// infoDuration: "Duration...: 00:07.680" of openmpt123 --info, in ms.
func infoDuration(s string) int64 {
	for _, line := range strings.Split(s, "\n") {
		var mm, ss, ms int64
		if n, _ := fmt.Sscanf(strings.TrimSpace(line), "Duration...: %d:%d.%d", &mm, &ss, &ms); n == 3 {
			return (mm*60+ss)*1000 + ms
		}
	}
	return -1
}
