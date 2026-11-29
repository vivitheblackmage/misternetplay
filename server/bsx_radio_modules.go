package main

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Music modules on the radio as modules (SPEC.md 16.5, the radio;
// research/moddar-utan-mp3.md): a MOD, XM, S3M, IT ... that libxmp reads is a
// song of its own, the file as it came (bsx/radio/<hash>.xmp), never made into
// an MP3. The MiSTer plays it with the same libxmp (Main_MiSTer/lib/libxmp);
// the server only needs its length, from libxmp in radio_conv.wasm, so both
// agree on the station's clock.
//
// The stream to a Main that asks for it (/bsx/radio?v=2) is records: "NPA2",
// then per record 4 bytes of kind, its length (LE 32) and the bytes: "MP3 "
// MP3 frames as before, "MOD " a module: where in it to begin and how long to
// play (ms, LE 32 each), its file's name (LE 16 and the name) and the module.
// The sound stays one line on the clock: Main plays exactly that long (silence
// after an end that comes early, cut at one that comes late). An older Main
// (no v=2) gets silent MP3 frames for a module's time: it keeps the clock and
// hears nothing.

const radioModuleFile = ".xmp" // a module song's file in bsx/radio

// radioXmp: a module as libxmp reads it: its length (ms) as it plays once,
// its channels and its name.
type radioXmp struct {
	Ms       int64
	Channels int
	Title    string
}

// radioXmpInfo: libxmp's view of a file (false: libxmp does not read it).
func radioXmpInfo(ctx context.Context, data []byte) (radioXmp, bool) {
	c, err := newRadioWasmConv(ctx)
	if err != nil || len(data) == 0 {
		return radioXmp{}, false
	}
	defer c.close()
	p, err := c.call("np_alloc", uint64(len(data)))
	if err != nil || p == 0 || !c.mod.Memory().Write(uint32(p), data) {
		return radioXmp{}, false
	}
	ms, err := c.call("np_xmp_info", uint64(uint32(p)), uint64(len(data)))
	if err != nil || ms <= 0 {
		return radioXmp{}, false
	}
	x := radioXmp{Ms: int64(ms)}
	if ch, err := c.call("np_xmp_channels"); err == nil {
		x.Channels = int(ch)
	}
	if tp, err := c.call("np_xmp_title"); err == nil {
		if b, ok := c.mod.Memory().Read(uint32(tp), 65); ok {
			if i := bytes.IndexByte(b, 0); i >= 0 {
				b = b[:i]
			}
			x.Title = cleanTitle(b)
		}
	}
	return x, true
}

// radioSilentFrame: one MPEG-1 layer III frame of silence, 128 kbit/s, 44.1
// kHz, mono: the header and nothing in it (no main data: every decoder makes
// zeros of it), 1152 samples (26.1 ms).
var radioSilentFrame = func() []byte {
	b := make([]byte, 417) // 144 * 128000 / 44100
	copy(b, []byte{0xFF, 0xFB, 0x90, 0xC4})
	return b
}()

// radioRecord: one record of a v=2 stream.
func radioRecord(w io.Writer, kind string, parts ...[]byte) error {
	n := 0
	for _, p := range parts {
		n += len(p)
	}
	head := make([]byte, 8)
	copy(head, kind)
	binary.LittleEndian.PutUint32(head[4:], uint32(n))
	if _, err := w.Write(head); err != nil {
		return err
	}
	for _, p := range parts {
		if _, err := w.Write(p); err != nil {
			return err
		}
	}
	return nil
}

// radioModuleRecord: a "MOD " record: from where (ms into the module), how
// long, the file's name and the module.
func radioModuleRecord(w io.Writer, from, play time.Duration, file string, data []byte) error {
	head := make([]byte, 10)
	binary.LittleEndian.PutUint32(head[0:], uint32(from.Milliseconds()))
	binary.LittleEndian.PutUint32(head[4:], uint32(play.Milliseconds()))
	binary.LittleEndian.PutUint16(head[8:], uint16(len(file)))
	return radioRecord(w, "MOD ", head, []byte(file), data)
}

// errRadioOff: a stream reached the end of the station's time on the air.
var errRadioOff = errors.New("off the air")

// streamModule: a module song in a stream from off into it, at most to the
// end of the station's time on the air: v2 one "MOD " record, else silent MP3
// frames for its time; sent goes on by what was written.
func (r *radio) streamModule(ctx context.Context, w io.Writer, fl http.Flusher, t radioTrack, off time.Duration,
	sent *time.Duration, start, end time.Time, v2 bool) error {
	play := time.Duration(t.Ms)*time.Millisecond - off
	if !end.IsZero() {
		if left := end.Sub(start.Add(*sent)); left < play {
			play = left
		}
	}
	if play <= 0 {
		return errRadioOff
	}
	wait := func() error {
		for *sent-r.now().Sub(start) > radioLead {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(50 * time.Millisecond):
			}
		}
		return nil
	}
	if v2 {
		if err := wait(); err != nil {
			return err
		}
		data, err := os.ReadFile(filepath.Join(r.fileDir(), t.File))
		if err != nil {
			log.Printf("radio: %s: %v", t.File, err)
			return err
		}
		if err := radioModuleRecord(w, off, play, t.File, data); err != nil {
			return err
		}
		if fl != nil {
			fl.Flush()
		}
		*sent += play
		return nil
	}
	per := 1152 * time.Second / 44100
	for n, d := 0, time.Duration(0); d < play; n, d = n+1, d+per {
		if err := wait(); err != nil {
			return err
		}
		if _, err := w.Write(radioSilentFrame); err != nil {
			return err
		}
		*sent += per
		if fl != nil && n%8 == 0 {
			fl.Flush()
		}
	}
	return nil
}

// addModule: a module libxmp reads, as a song of its own: its file kept as it
// came, its length libxmp's, its title its own name (else the file's).
func (r *radio) addModule(station int, data []byte, name, ext string, x radioXmp) (radioTrack, error) {
	title := x.Title
	if title == "" {
		title = moduleTitle(data, ext)
	}
	if title == "" {
		title = clip(strings.TrimSuffix(filepath.Base(name), filepath.Ext(name)), 60)
	}
	sum := sha1.Sum(data)
	t := radioTrack{File: hex.EncodeToString(sum[:8]) + radioModuleFile, Title: title, Ms: x.Ms, Module: true}
	r.mu.Lock()
	defer r.mu.Unlock()
	var st *radioStation
	if station != 0 {
		if st = r.station(station); st == nil {
			return radioTrack{}, errors.New("That station is gone.")
		}
		if len(st.Tracks) >= radioTracks {
			return radioTrack{}, fmt.Errorf("At most %d songs on a station.", radioTracks)
		}
	}
	if i := r.song(t.File); i >= 0 {
		t = r.Library[i] // had it: its title as it was edited
	} else {
		if len(r.Library) >= radioTracks*radioStations {
			return radioTrack{}, errors.New("The library is full.")
		}
		os.MkdirAll(r.fileDir(), dirPerm)
		if err := writeAtomic(filepath.Join(r.fileDir(), t.File), data, 0o644); err != nil {
			return radioTrack{}, err
		}
		r.Library = append(r.Library, t)
	}
	if st != nil {
		st.Tracks = append(st.Tracks, t)
	}
	r.rev++
	log.Printf("radio: %s: a module of %d channels, %s, played on the MiSTers as it is", name, x.Channels, mss(time.Duration(x.Ms)*time.Millisecond))
	return t, r.save()
}
