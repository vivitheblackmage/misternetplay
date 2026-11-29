package main

import (
	"encoding/binary"
	"errors"
	"strings"
)

// A module's rows for the music player's tracker (ROADMAP 6K I9,
// research/musikspelaren.md): when each row plays and what each channel has
// on it, read from the original (bsx/radio/src/) when the song is added. The
// server makes the MP3 with openmpt123, which tells no row times, so the
// times come from following the module here: its orders and patterns, its
// speed and tempo and the commands that change them or jump (MOD and XM: Fxx,
// Bxx, Dxx, E6x, EEx; S3M and IT: Axx, Txx, Bxx, Cxx, SBx, SEx, IT's S6x and
// tempo slides). The song ends where it would start again (a jump back to a
// row already played, outside a pattern loop) or after radioModuleMax.

// modCell: a channel on a row.
type modCell struct {
	Note  byte // 0 none, 1-120 (C-0 is 1, so C-4 is 49), 254 cut (^^^), 255 off (===)
	Inst  byte // 0 none
	Vol   byte // the volume column 0-64, 255 none
	Fx    byte // the command as the tracker shows it ('0'-'9', 'A'-'Z'), 0 none
	Param byte
}

const (
	modNoteFade = 253
	modNoteCut  = 254
	modNoteOff  = 255
	modNoVol    = 255
)

// modRow: a row as it plays.
type modRow struct {
	Ms      int64 // when it starts, from the song's start
	Order   int
	Pattern int
	Row     int
}

// modSong: a module's rows in the order they play.
type modSong struct {
	Format   string // "mod", "s3m", "xm", "it"
	Channels int
	Rows     []modRow
	Cells    [][]modCell // per played row, Channels cells
	EndMs    int64       // when the last row ends
}

// modPattern: a pattern as read, rows of cells.
type modPattern [][]modCell

// modModule: what the timing needs from any of the four formats.
type modModule struct {
	format     string
	channels   int
	orders     []int // pattern numbers; -1 the end ("---"), -2 a marker to skip ("+++")
	patterns   []modPattern
	speed      int // ticks a row at the start
	tempo      int // BPM at the start
	restart    int // the order a MOD starts again at (unused: the song ends there)
	bcdBreak   bool
	modTempo   bool // Fxx is the speed below $20, the tempo from it (MOD, XM)
	itTempo    bool // Txx below $20 slides the tempo (IT, and S3M with ST3's T0x/T1x ignored)
	maxPattern int
}

var errNotModule = errors.New("not a module the tracker reads")

// readModule: the rows of a module file (ext: ".mod", ".s3m", ".xm", ".it").
func readModule(b []byte, ext string) (*modSong, error) {
	var m *modModule
	var err error
	switch strings.ToLower(ext) {
	case ".mod":
		m, err = readMOD(b)
	case ".s3m":
		m, err = readS3M(b)
	case ".xm":
		m, err = readXM(b)
	case ".it", ".mptm":
		m, err = readIT(b)
	default:
		return nil, errNotModule
	}
	if err != nil {
		return nil, err
	}
	return m.play(int64(radioModuleMax) * 1000)
}

// ---------------------------------------------------------------- MOD

// modPeriods: ProTracker's periods for C-1..B-3 (finetune 0); a period
// becomes the nearest of these, notes C-1..B-3 numbered as in the other
// formats (C-1 = 13 + 12 = 25 with C-0 = 1: ProTracker's C-1 is 'C-1').
var modPeriods = []int{
	856, 808, 762, 720, 678, 640, 604, 570, 538, 508, 480, 453,
	428, 404, 381, 360, 339, 320, 302, 285, 269, 254, 240, 226,
	214, 202, 190, 180, 170, 160, 151, 143, 135, 127, 120, 113,
}

func modNote(period int) byte {
	if period == 0 {
		return 0
	}
	best, bi := 1<<30, 0
	for i, p := range modPeriods {
		d := p - period
		if d < 0 {
			d = -d
		}
		if d < best {
			best, bi = d, i
		}
	}
	return byte(13 + bi) // C-1 is note 13 (C-0 = 1)
}

// readMOD: a ProTracker module (M.K. and the other 31-sample signatures).
func readMOD(b []byte) (*modModule, error) {
	if len(b) < 1084 {
		return nil, errNotModule
	}
	sig := string(b[1080:1084])
	ch := 0
	switch {
	case sig == "M.K." || sig == "M!K!" || sig == "4CHN" || sig == "FLT4" || sig == "M&K!" || sig == "N.T.":
		ch = 4
	case sig == "6CHN":
		ch = 6
	case sig == "8CHN" || sig == "OKTA" || sig == "CD81" || sig == "FLT8":
		ch = 8
	case sig[2:] == "CH" && sig[0] >= '1' && sig[0] <= '9' && sig[1] >= '0' && sig[1] <= '9':
		ch = int(sig[0]-'0')*10 + int(sig[1]-'0')
	case sig[:3] == "TDZ" && sig[3] >= '1' && sig[3] <= '9':
		ch = int(sig[3] - '0')
	case sig[1:] == "CHN" && sig[0] >= '1' && sig[0] <= '9':
		ch = int(sig[0] - '0')
	}
	if ch < 1 || ch > 32 {
		return nil, errNotModule
	}
	n := int(b[950])
	if n < 1 || n > 128 {
		return nil, errNotModule
	}
	m := &modModule{format: "mod", channels: ch, speed: 6, tempo: 125, bcdBreak: true, modTempo: true}
	npat := 0
	for i := 0; i < n; i++ {
		o := int(b[952+i])
		m.orders = append(m.orders, o)
		if o+1 > npat {
			npat = o + 1
		}
	}
	for i := n; i < 128; i++ { // (patterns only in the unused orders are stored too)
		if o := int(b[952+i]); o+1 > npat && o < 128 {
			npat = o + 1
		}
	}
	size := 64 * ch * 4
	if len(b) < 1084+npat*size {
		// a short file: only the patterns the orders play must be whole
		npat = 0
		for _, o := range m.orders {
			if o+1 > npat {
				npat = o + 1
			}
		}
		if len(b) < 1084+npat*size {
			return nil, errors.New("the MOD is cut short")
		}
	}
	for p := 0; p < npat; p++ {
		pat := make(modPattern, 64)
		for r := 0; r < 64; r++ {
			pat[r] = make([]modCell, ch)
			for c := 0; c < ch; c++ {
				o := 1084 + p*size + (r*ch+c)*4
				period := int(b[o]&0x0F)<<8 | int(b[o+1])
				c0 := modCell{Note: modNote(period), Inst: b[o]&0xF0 | b[o+2]>>4, Vol: modNoVol}
				if fx, prm := b[o+2]&0x0F, b[o+3]; fx != 0 || prm != 0 {
					c0.Fx, c0.Param = hexDigit(fx), prm
				}
				pat[r][c] = c0
			}
		}
		m.patterns = append(m.patterns, pat)
	}
	return m, nil
}

func hexDigit(v byte) byte {
	if v < 10 {
		return '0' + v
	}
	return 'A' + v - 10
}

// ---------------------------------------------------------------- S3M

// readS3M: a ScreamTracker 3 module.
func readS3M(b []byte) (*modModule, error) {
	if len(b) < 0x60 || string(b[0x2C:0x30]) != "SCRM" {
		return nil, errNotModule
	}
	le := binary.LittleEndian
	nord, nins, npat := int(le.Uint16(b[0x20:])), int(le.Uint16(b[0x22:])), int(le.Uint16(b[0x24:]))
	if nord > 256 || nins > 256 || npat > 256 || len(b) < 0x60+nord+2*nins+2*npat {
		return nil, errNotModule
	}
	// the channels in use (settings below 16), shown in their order
	col := make([]int, 32)
	ch := 0
	for i := 0; i < 32; i++ {
		col[i] = -1
		if v := b[0x40+i]; v < 16 {
			col[i] = ch
			ch++
		}
	}
	if ch == 0 {
		return nil, errNotModule
	}
	m := &modModule{format: "s3m", channels: ch, speed: int(b[0x31]), tempo: int(b[0x32]), bcdBreak: true}
	for i := 0; i < nord; i++ {
		m.orders = append(m.orders, s3mOrder(b[0x60+i]))
	}
	pp := 0x60 + nord + 2*nins
	for p := 0; p < npat; p++ {
		pat := emptyPattern(64, ch)
		off := int(le.Uint16(b[pp+2*p:])) * 16
		if off != 0 && off+2 <= len(b) {
			end := off + int(le.Uint16(b[off:]))
			if end > len(b) || end < off+2 {
				end = len(b)
			}
			i, row := off+2, 0
			for i < end && row < 64 {
				w := b[i]
				i++
				if w == 0 {
					row++
					continue
				}
				var c modCell
				c.Vol = modNoVol
				if w&32 != 0 && i+2 <= end {
					switch n := b[i]; {
					case n == 254:
						c.Note = modNoteCut
					case n < 0x80 && n&0x0F < 12:
						c.Note = byte(int(n>>4)*12 + int(n&0x0F) + 1)
					}
					c.Inst = b[i+1]
					i += 2
				}
				if w&64 != 0 && i+1 <= end {
					if b[i] <= 64 {
						c.Vol = b[i]
					}
					i++
				}
				if w&128 != 0 && i+2 <= end {
					if b[i] >= 1 && b[i] <= 26 {
						c.Fx, c.Param = 'A'+b[i]-1, b[i+1]
					}
					i += 2
				}
				if k := col[w&31]; k >= 0 {
					pat[row][k] = c
				}
			}
		}
		m.patterns = append(m.patterns, pat)
	}
	return m, nil
}

// s3mOrder: an S3M or IT order: 255 the end, 254 a marker to skip.
func s3mOrder(v byte) int {
	switch v {
	case 255:
		return -1
	case 254:
		return -2
	}
	return int(v)
}

func emptyPattern(rows, ch int) modPattern {
	pat := make(modPattern, rows)
	for r := range pat {
		pat[r] = make([]modCell, ch)
		for c := range pat[r] {
			pat[r][c].Vol = modNoVol
		}
	}
	return pat
}

// ---------------------------------------------------------------- XM

// readXM: a FastTracker 2 module.
func readXM(b []byte) (*modModule, error) {
	if len(b) < 80+256 || string(b[:17]) != "Extended Module: " {
		return nil, errNotModule
	}
	le := binary.LittleEndian
	hsize := int(le.Uint32(b[60:]))
	n, ch, npat := int(le.Uint16(b[64:])), int(le.Uint16(b[68:])), int(le.Uint16(b[70:]))
	if n < 1 || n > 256 || ch < 1 || ch > 64 || npat > 256 || hsize < 20 {
		return nil, errNotModule
	}
	m := &modModule{format: "xm", channels: ch, speed: int(le.Uint16(b[76:])), tempo: int(le.Uint16(b[78:])),
		bcdBreak: true, modTempo: true}
	for i := 0; i < n; i++ {
		m.orders = append(m.orders, int(b[80+i]))
	}
	o := 60 + hsize
	for p := 0; p < npat; p++ {
		if o+9 > len(b) {
			return nil, errors.New("the XM is cut short")
		}
		hl := int(le.Uint32(b[o:]))
		rows := int(le.Uint16(b[o+5:]))
		size := int(le.Uint16(b[o+7:]))
		if rows < 1 || rows > 256 || hl < 9 {
			return nil, errNotModule
		}
		pat := emptyPattern(rows, ch)
		i, end := o+hl, o+hl+size
		if end > len(b) {
			return nil, errors.New("the XM is cut short")
		}
		for r := 0; r < rows && i < end; r++ {
			for c := 0; c < ch && i < end; c++ {
				var note, inst, vol, fx, prm byte
				w := b[i]
				if w&0x80 != 0 {
					i++
					get := func(bit byte) byte {
						if w&bit != 0 && i < end {
							v := b[i]
							i++
							return v
						}
						return 0
					}
					note, inst, vol, fx, prm = get(1), get(2), get(4), get(8), get(16)
				} else {
					if i+5 > end {
						i = end
						break
					}
					note, inst, vol, fx, prm = b[i], b[i+1], b[i+2], b[i+3], b[i+4]
					i += 5
				}
				x := modCell{Inst: inst, Vol: modNoVol}
				switch {
				case note == 97:
					x.Note = modNoteOff
				case note >= 1 && note <= 96:
					x.Note = note
				}
				if vol >= 0x10 && vol <= 0x50 {
					x.Vol = vol - 0x10
				}
				if (fx != 0 || prm != 0) && fx < 36 {
					if fx < 10 {
						x.Fx = '0' + fx
					} else {
						x.Fx = 'A' + fx - 10
					}
					x.Param = prm
				}
				pat[r][c] = x
			}
		}
		m.patterns = append(m.patterns, pat)
		o = end
	}
	m.emptyMissing(ch)
	return m, nil
}

// emptyMissing: an order of a pattern the file does not have plays an empty
// one of 64 rows (as FastTracker 2 and Impulse Tracker do).
func (m *modModule) emptyMissing(ch int) {
	empty := -1
	for i, ord := range m.orders {
		if ord >= len(m.patterns) {
			if empty < 0 {
				m.patterns = append(m.patterns, emptyPattern(64, ch))
				empty = len(m.patterns) - 1
			}
			m.orders[i] = empty
		}
	}
}

// ---------------------------------------------------------------- IT

// readIT: an Impulse Tracker module (OpenMPT's MPTM too: its IT part).
func readIT(b []byte) (*modModule, error) {
	if len(b) < 0xC0 || string(b[:4]) != "IMPM" {
		return nil, errNotModule
	}
	le := binary.LittleEndian
	nord, nins, nsmp, npat := int(le.Uint16(b[0x20:])), int(le.Uint16(b[0x22:])), int(le.Uint16(b[0x24:])), int(le.Uint16(b[0x26:]))
	if nord > 256 || nins > 256 || nsmp > 256 || npat > 256 || len(b) < 0xC0+nord+4*(nins+nsmp+npat) {
		return nil, errNotModule
	}
	m := &modModule{format: "it", speed: int(b[0x32]), tempo: int(b[0x33]), itTempo: true}
	for i := 0; i < nord; i++ {
		m.orders = append(m.orders, s3mOrder(b[0xC0+i]))
	}
	pp := 0xC0 + nord + 4*(nins+nsmp)
	type raw struct {
		rows  int
		cells map[[2]int]modCell
	}
	var pats []raw
	maxCh := 0
	for p := 0; p < npat; p++ {
		off := int(le.Uint32(b[pp+4*p:]))
		r := raw{rows: 64, cells: map[[2]int]modCell{}}
		if off != 0 && off+8 <= len(b) {
			size, rows := int(le.Uint16(b[off:])), int(le.Uint16(b[off+2:]))
			if rows >= 1 && rows <= 200 {
				r.rows = rows
			}
			i, end := off+8, off+8+size
			if end > len(b) {
				end = len(b)
			}
			var mask [64]byte
			var last [64]modCell
			row := 0
			for i < end && row < r.rows {
				cv := b[i]
				i++
				if cv == 0 {
					row++
					continue
				}
				c := int(cv-1) & 63
				if cv&128 != 0 && i < end {
					mask[c] = b[i]
					i++
				}
				x := modCell{Vol: modNoVol}
				mk := mask[c]
				if mk&1 != 0 && i < end {
					switch n := b[i]; {
					case n <= 119:
						last[c].Note = n + 1
					case n == 255:
						last[c].Note = modNoteOff
					case n == 254:
						last[c].Note = modNoteCut
					default:
						last[c].Note = modNoteFade
					}
					i++
				}
				if mk&2 != 0 && i < end {
					last[c].Inst = b[i]
					i++
				}
				if mk&4 != 0 && i < end {
					last[c].Vol = modNoVol
					if b[i] <= 64 {
						last[c].Vol = b[i]
					}
					i++
				}
				if mk&8 != 0 && i+2 <= end {
					last[c].Fx, last[c].Param = 0, 0
					if b[i] >= 1 && b[i] <= 26 {
						last[c].Fx, last[c].Param = 'A'+b[i]-1, b[i+1]
					}
					i += 2
				}
				if mk&(1|16) != 0 {
					x.Note = last[c].Note
				}
				if mk&(2|32) != 0 {
					x.Inst = last[c].Inst
				}
				if mk&(4|64) != 0 {
					x.Vol = last[c].Vol
				}
				if mk&(8|128) != 0 {
					x.Fx, x.Param = last[c].Fx, last[c].Param
				}
				r.cells[[2]int{row, c}] = x
				if c+1 > maxCh {
					maxCh = c + 1
				}
			}
		}
		pats = append(pats, r)
	}
	if maxCh == 0 {
		maxCh = 1
	}
	m.channels = maxCh
	for _, r := range pats {
		pat := emptyPattern(r.rows, maxCh)
		for k, x := range r.cells {
			pat[k[0]][k[1]] = x
		}
		m.patterns = append(m.patterns, pat)
	}
	m.emptyMissing(maxCh)
	return m, nil
}

// ---------------------------------------------------------------- timing

// play: the rows in the order they play, with their times, until the song
// would start again or maxMs.
func (m *modModule) play(maxMs int64) (*modSong, error) {
	if len(m.orders) == 0 || len(m.patterns) == 0 {
		return nil, errNotModule
	}
	s := &modSong{Format: m.format, Channels: m.channels}
	speed, tempo := m.speed, m.tempo
	if speed < 1 {
		speed = 6
	}
	if tempo < 32 {
		tempo = 125
	}
	type place struct{ order, row int }
	seen := map[place]bool{}
	var ms float64 // (float: a tick at 125 BPM is 20 ms, at 150 BPM 16.67 ms)
	order, row := 0, 0
	loopRow := make([]int, m.channels)  // E6x/SBx: where a channel's loop starts
	loopLeft := make([]int, m.channels) // and the times it still goes back
	looping := false                    // inside a pattern loop: rows play again
	next := func(o int) int {           // the next order that plays (skipping +++), -1 the end
		for ; o < len(m.orders); o++ {
			if m.orders[o] >= 0 && m.orders[o] < len(m.patterns) {
				return o
			}
			if m.orders[o] == -1 {
				return -1
			}
		}
		return -1
	}
	if order = next(0); order < 0 {
		return nil, errNotModule
	}
	for int64(ms) < maxMs {
		pi := m.orders[order]
		pat := m.patterns[pi]
		if row >= len(pat) {
			row = 0
			if order = next(order + 1); order < 0 {
				break
			}
			continue
		}
		at := place{order, row}
		if seen[at] && !looping {
			break // the song starts again
		}
		seen[at] = true
		cells := pat[row]
		s.Rows = append(s.Rows, modRow{Ms: int64(ms + 0.5), Order: order, Pattern: pi, Row: row})
		s.Cells = append(s.Cells, cells)

		// this row's commands (the last of each kind wins, as the trackers do)
		jump, brk := -1, -1
		delayRows, fineTicks := 0, 0
		loopTo := -1
		slide := 0
		for c, x := range cells {
			p := int(x.Param)
			switch {
			case m.modTempo && x.Fx == 'F':
				if p == 0 {
					continue // F00: ProTracker stops; the rows go on (openmpt plays on)
				}
				if p < 0x20 {
					speed = p
				} else {
					tempo = p
				}
			case !m.modTempo && x.Fx == 'A':
				if p > 0 {
					speed = p
				}
			case !m.modTempo && x.Fx == 'T':
				if p >= 0x20 {
					tempo = p
				} else if m.itTempo && p != 0 {
					slide = p // T0x down, T1x up: x a tick
				}
			case x.Fx == 'B':
				jump = p
			case (m.modTempo && x.Fx == 'D') || (!m.modTempo && x.Fx == 'C'):
				if m.bcdBreak {
					brk = (p>>4)*10 + p&0x0F
				} else {
					brk = p
				}
			case (m.modTempo && x.Fx == 'E' && p>>4 == 0x6) || (!m.modTempo && x.Fx == 'S' && p>>4 == 0xB):
				if p&0x0F == 0 {
					loopRow[c] = row
				} else if loopLeft[c] == 0 {
					loopLeft[c] = p & 0x0F
					loopTo = loopRow[c]
				} else if loopLeft[c]--; loopLeft[c] > 0 {
					loopTo = loopRow[c]
				}
			case (m.modTempo && x.Fx == 'E' && p>>4 == 0xE) || (!m.modTempo && x.Fx == 'S' && p>>4 == 0xE):
				if p&0x0F > delayRows {
					delayRows = p & 0x0F
				}
			case !m.modTempo && x.Fx == 'S' && p>>4 == 0x6:
				fineTicks += p & 0x0F
			}
		}
		ticks := speed*(1+delayRows) + fineTicks
		tick := 2500.0 / float64(tempo)
		if slide != 0 {
			// IT's tempo slide: on every tick but the first
			for t := 0; t < ticks; t++ {
				ms += 2500.0 / float64(tempo)
				if t+1 < ticks {
					if slide>>4 == 1 {
						tempo += slide & 0x0F
					} else {
						tempo -= slide & 0x0F
					}
					if tempo < 32 {
						tempo = 32
					}
					if tempo > 255 {
						tempo = 255
					}
				}
			}
		} else {
			ms += float64(ticks) * tick
		}

		switch {
		case loopTo >= 0:
			row, looping = loopTo, true
		case jump >= 0 || brk >= 0:
			looping = false
			o := order + 1
			if jump >= 0 {
				o = jump
			}
			r := 0
			if brk >= 0 {
				r = brk
			}
			if order = next(o); order < 0 {
				s.EndMs = int64(ms + 0.5)
				return s, nil
			}
			if r >= len(m.patterns[m.orders[order]]) {
				r = 0
			}
			row = r
		default:
			if looping {
				// the loop's rows play again; it ends at its E6x/SBx row
				done := true
				for c := range loopLeft {
					if loopLeft[c] > 0 {
						done = false
					}
				}
				if done {
					looping = false
				}
			}
			row++
		}
	}
	s.EndMs = int64(ms + 0.5)
	if len(s.Rows) == 0 {
		return nil, errNotModule
	}
	return s, nil
}

// rowsFile: the rows as the music player gets them ("NPMR"): channels (u8),
// 3 bytes, the rows (u32), then per row its time in ms (u32), order, pattern,
// row (u8 each), 1 byte, and per channel 5 bytes: note, instrument, volume,
// command, parameter.
func (s *modSong) rowsFile() []byte {
	per := 8 + 5*s.Channels
	out := make([]byte, 12, 12+len(s.Rows)*per)
	copy(out, "NPMR")
	out[4] = byte(s.Channels)
	binary.LittleEndian.PutUint32(out[8:], uint32(len(s.Rows)))
	for i, r := range s.Rows {
		var h [8]byte
		binary.LittleEndian.PutUint32(h[:], uint32(r.Ms))
		h[4], h[5], h[6] = byte(r.Order), byte(r.Pattern), byte(r.Row)
		out = append(out, h[:]...)
		for _, c := range s.Cells[i] {
			out = append(out, c.Note, c.Inst, c.Vol, c.Fx, c.Param)
		}
	}
	return out
}

func abs64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}
