package main

import (
	"context"
	"encoding/binary"
	"math"
	"strings"
	"sync"
	"testing"
	"time"
)

// mp3Length: the MP3's length in ms by its frames, and its bit rate, or a
// failure when it is not one.
func mp3Length(t *testing.T, what string, mp3 []byte) int64 {
	t.Helper()
	x, err := mp3Scan(mp3)
	if err != nil {
		t.Fatalf("%s: not an MP3: %v", what, err)
	}
	if n, rate, _, _ := mp3Header(mp3); n == 0 || rate != 44100 {
		t.Errorf("%s: first frame %d bytes at %d Hz (44100 wanted)", what, n, rate)
	}
	return x.ms()
}

// The built-in converter (SPEC.md 16.5, the radio): a module and WAVs to MP3 with no
// programs on the computer; what it cannot read is an error, never a crash.
func TestRadioBuiltin(t *testing.T) {
	ctx := context.Background()
	if !radioWasmFast() {
		// interpreted (32-bit ARM): one second of a module and a short WAV
		mp3, err := radioWasmModule(ctx, tinyMOD("slow"), 1, nil)
		if err != nil {
			t.Fatalf("a module, interpreted: %v", err)
		}
		mp3Length(t, "interpreted", mp3)
		if _, err := radioWasmWAV(ctx, sineWAV(22050, 1, 16, 1, 300), nil); err != nil {
			t.Errorf("a WAV, interpreted: %v", err)
		}
		if _, err := radioWasmModule(ctx, []byte("not a module"), 1, nil); err == nil {
			t.Errorf("not a module, interpreted: no error")
		}
		return
	}

	// tinyMOD: 64 rows at speed 6, 125 BPM = 7.68 s
	mp3, err := radioWasmModule(ctx, tinyMOD("square tune"), radioModuleMax, nil)
	if err != nil {
		t.Fatalf("a module: %v", err)
	}
	if ms := mp3Length(t, "module", mp3); ms < 7400 || ms > 8200 {
		t.Errorf("module: %d ms (7680 wanted)", ms)
	}
	if kbps := len(mp3) * 8 / int(mp3Length(t, "module", mp3)); kbps < 120 || kbps > 136 {
		t.Errorf("module: %d kbit/s (128 wanted)", kbps)
	}

	// at most maxSec of it
	mp3, err = radioWasmModule(ctx, tinyMOD("cut"), 2, nil)
	if err != nil {
		t.Fatalf("a module cut at 2 s: %v", err)
	}
	if ms := mp3Length(t, "2 s", mp3); ms < 1900 || ms > 2300 {
		t.Errorf("cut at 2 s: %d ms", ms)
	}

	// not a module, a cut one: an error; the converter works on afterwards
	for name, b := range map[string][]byte{"text": []byte("hello, not a module at all"), "cut": tinyMOD("x")[:300], "empty": nil} {
		if _, err := radioWasmModule(ctx, b, radioModuleMax, nil); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if _, err := radioWasmModule(ctx, tinyMOD("after"), 1, nil); err != nil {
		t.Errorf("after the errors: %v", err)
	}

	// several at once
	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := range errs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, errs[i] = radioWasmModule(ctx, tinyMOD("together"), 3, nil)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Errorf("together %d: %v", i, err)
		}
	}

	// the time limit stops it
	short, cancel := context.WithTimeout(ctx, time.Millisecond)
	defer cancel()
	time.Sleep(5 * time.Millisecond)
	if _, err := radioWasmModule(short, tinyMOD("late"), radioModuleMax, nil); err == nil {
		t.Errorf("past its time: no error")
	}

	// WAVs: 16-bit stereo at 22050 Hz, 8-bit mono, 24-bit, float
	for _, w := range []struct {
		name               string
		rate, ch, bits, tg int
	}{{"16-bit stereo 22050", 22050, 2, 16, 1}, {"8-bit mono 11025", 11025, 1, 8, 1}, {"24-bit stereo 48000", 48000, 2, 24, 1},
		{"float mono 44100", 44100, 1, 32, 3}, {"32-bit stereo 32000", 32000, 2, 32, 1}} {
		mp3, err := radioWasmWAV(ctx, sineWAV(w.rate, w.ch, w.bits, w.tg, 1500), nil)
		if err != nil {
			t.Errorf("WAV %s: %v", w.name, err)
			continue
		}
		if ms := mp3Length(t, w.name, mp3); ms < 1400 || ms > 1700 {
			t.Errorf("WAV %s: %d ms (1500 wanted)", w.name, ms)
		}
	}
	bad := map[string][]byte{
		"not RIFF":   []byte("hello there, this is text"),
		"5 channels": sineWAV(44100, 5, 16, 1, 100),
		"ADPCM":      sineWAV(44100, 2, 16, 2, 100),
		"12-bit":     sineWAV(44100, 2, 12, 1, 100),
		"no data":    sineWAV(44100, 2, 16, 1, 100)[:36],
	}
	for name, b := range bad {
		if _, err := radioWasmWAV(ctx, b, nil); err == nil {
			t.Errorf("WAV %s: no error", name)
		}
	}

	// the radio with no programs: modules and WAV through it, with the title
	tools := radioTools{builtin: true}
	if !tools.takes(".xm") || !tools.takes(".wav") || tools.takes(".sid") || tools.takes(".ogg") {
		t.Errorf("takes: xm %v wav %v sid %v ogg %v", tools.takes(".xm"), tools.takes(".wav"), tools.takes(".sid"), tools.takes(".ogg"))
	}
	if have, missing := tools.formats(); !strings.Contains(have, "modules") || !strings.Contains(have, "WAV") || strings.Contains(missing, "openmpt123") {
		t.Errorf("formats: %q, missing %q", have, missing)
	}
	if a := tools.accept(); !strings.Contains(a, ".it") || !strings.Contains(a, ".wav") {
		t.Errorf("accept: %q", a)
	}
	mp3, title, _, err := tools.convert(tinyMOD("Built In"), "song.MOD")
	if err != nil || title != "Built In" {
		t.Fatalf("convert: %q %v", title, err)
	}
	mp3Length(t, "convert", mp3)
	if _, _, _, err := tools.convert(sineWAV(44100, 2, 16, 1, 500), "a.wav"); err != nil {
		t.Errorf("convert a WAV: %v", err)
	}
	if s := tools.slow(); (s != "") == radioWasmFast() {
		t.Errorf("slow note %q on a computer where fast is %v", s, radioWasmFast())
	}
}

// sineWAV: ms of a 440 Hz tone as a WAV (tag 1 PCM, 3 float, 2 ADPCM).
func sineWAV(rate, ch, bits, tag, ms int) []byte {
	frames := rate * ms / 1000
	var data []byte
	for i := 0; i < frames; i++ {
		v := math.Sin(2 * math.Pi * 440 * float64(i) / float64(rate))
		for c := 0; c < ch; c++ {
			switch {
			case tag == 3:
				data = binary.LittleEndian.AppendUint32(data, math.Float32bits(float32(v*0.5)))
			case bits == 8:
				data = append(data, byte(128+int(v*100)))
			case bits == 24:
				s := int32(v * 4000000)
				data = append(data, byte(s), byte(s>>8), byte(s>>16))
			case bits == 32:
				data = binary.LittleEndian.AppendUint32(data, uint32(int32(v*1e9)))
			default:
				data = binary.LittleEndian.AppendUint16(data, uint16(int16(v*16000)))
			}
		}
	}
	f := []byte("RIFF\x00\x00\x00\x00WAVEfmt ")
	f = binary.LittleEndian.AppendUint32(f, 16)
	f = binary.LittleEndian.AppendUint16(f, uint16(tag))
	f = binary.LittleEndian.AppendUint16(f, uint16(ch))
	f = binary.LittleEndian.AppendUint32(f, uint32(rate))
	f = binary.LittleEndian.AppendUint32(f, uint32(rate*ch*bits/8))
	f = binary.LittleEndian.AppendUint16(f, uint16(ch*bits/8))
	f = binary.LittleEndian.AppendUint16(f, uint16(bits))
	f = append(f, "data"...)
	f = binary.LittleEndian.AppendUint32(f, uint32(len(data)))
	f = append(f, data...)
	binary.LittleEndian.PutUint32(f[4:], uint32(len(f)-8))
	return f
}

// The radio's background conversions (bsx_radio_queue.go): enqueue answers at
// once, the song comes on its station when it is made, an unreadable one is a
// result line, and a format with no program is refused at once.
func TestRadioQueue(t *testing.T) {
	r := newRadio(t.TempDir())
	r.tools = radioTools{builtin: true}
	r.addStation("Mods")
	start := time.Now()
	if err := r.enqueue(1, tinyMOD("Queued Tune"), "q.mod"); err != nil {
		t.Fatal(err)
	}
	if err := r.enqueue(1, []byte("not a module"), "bad.xm"); err != nil {
		t.Fatal(err)
	}
	if time.Since(start) > time.Second {
		t.Errorf("enqueue waited %v", time.Since(start))
	}
	if err := r.enqueue(1, []byte("x"), "a.sid"); err == nil || !strings.Contains(err.Error(), "sidplayfp") {
		t.Errorf("a SID with no program: %v", err)
	}
	sawPct := false
	deadline := time.Now().Add(2 * time.Minute)
	for {
		st := r.queueStatus()
		now, waiting, recent := st.Now, st.Waiting, st.Recent
		if st.Now == "q.mod" && st.Pct >= 0 && strings.HasSuffix(st.Progress, " of 0:07") {
			sawPct = true // (tinyMOD: 7.68 s, its rows say)
		}
		if now == "" && waiting == 0 && len(recent) == 2 {
			if !strings.Contains(recent[1], "q.mod: on the radio as \"Queued Tune\"") || !strings.Contains(recent[0], "bad.xm") {
				t.Errorf("results: %q", recent)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("not done: %q %d %q", now, waiting, recent)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !sawPct {
		t.Log("the song was made before its progress was seen (a fast computer)")
	}
	if e := radioExpect(tinyMOD("x"), ".mod"); e < 7.6 || e > 7.8 {
		t.Errorf("expect: %v", e)
	}
	if e := radioExpect(sineWAV(22050, 2, 16, 1, 2000), ".wav"); e < 1.99 || e > 2.01 {
		t.Errorf("expect a WAV: %v", e)
	}
	r.mu.Lock()
	n := len(r.Stations[0].Tracks)
	r.mu.Unlock()
	if n != 1 {
		t.Errorf("%d songs on the station", n)
	}
	r.queue.mu.Lock()
	running := r.queue.running
	r.queue.mu.Unlock()
	if running {
		t.Error("the worker still runs")
	}
}
