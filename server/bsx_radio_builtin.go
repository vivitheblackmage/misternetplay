package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"runtime"
	"sync"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

// The radio's built-in converter (SPEC.md 16.5, the radio): radio_conv.wasm is
// libopenmpt and LAME compiled to WebAssembly (radiowasm/build.sh), run with
// wazero (pure Go: every build of the server has it, nothing to install). It
// makes an MP3 (CBR 128 kbit/s, 44100 Hz) of a module or of a WAV when the
// computer has no openmpt123 or lame. The module is compiled once, on first
// use; each conversion gets an instance of its own (its own memory), so one
// file cannot touch another, and a file libopenmpt cannot read stops only
// that instance (its C++ exceptions abort: a trap, an error here).

//go:embed radio_conv.wasm
var radioConvWasm []byte

var radioWasm struct {
	once sync.Once
	rt   wazero.Runtime
	cm   wazero.CompiledModule
	err  error
}

const (
	radioWasmFrames  = 4096 // the module's np_frames: its PCM buffer, stereo frames
	radioWasmMemPage = 8192 // memory at most, in 64 KB pages (512 MB)
)

// radioWasmFast: wazero compiles it on amd64 and arm64; on 32-bit ARM it
// interprets it, some 50 times slower (a song then takes minutes).
func radioWasmFast() bool { return runtime.GOARCH == "amd64" || runtime.GOARCH == "arm64" }

// radioWasmConv: one conversion's instance.
type radioWasmConv struct {
	ctx context.Context
	mod api.Module
}

func newRadioWasmConv(ctx context.Context) (*radioWasmConv, error) {
	radioWasm.once.Do(func() {
		bg := context.Background()
		// (no WithCloseOnContextDone: it puts a check into every loop, and the
		// mixing loops ran some 4 times slower; the time limit is checked
		// between calls instead, each a block of 4096 frames)
		rt := wazero.NewRuntimeWithConfig(bg, wazero.NewRuntimeConfig().WithMemoryLimitPages(radioWasmMemPage))
		if _, err := wasi_snapshot_preview1.Instantiate(bg, rt); err != nil {
			radioWasm.err = err
			return
		}
		// (Emscripten tells the host when the memory grew: nothing to do here)
		if _, err := rt.NewHostModuleBuilder("env").NewFunctionBuilder().WithFunc(func(uint32) {}).
			Export("emscripten_notify_memory_growth").Instantiate(bg); err != nil {
			radioWasm.err = err
			return
		}
		radioWasm.rt = rt
		radioWasm.cm, radioWasm.err = rt.CompileModule(bg, radioConvWasm)
	})
	if radioWasm.err != nil {
		return nil, fmt.Errorf("the built-in converter: %v", radioWasm.err)
	}
	// (no name: several conversions at once; no files, no environment, no output)
	mod, err := radioWasm.rt.InstantiateModule(ctx, radioWasm.cm,
		wazero.NewModuleConfig().WithName("").WithStartFunctions("_initialize"))
	if err != nil {
		return nil, fmt.Errorf("the built-in converter: %v", err)
	}
	return &radioWasmConv{ctx: ctx, mod: mod}, nil
}

func (c *radioWasmConv) close() { c.mod.Close(context.Background()) }

// call: one of conv.c's functions; an error when it traps (a C++ exception,
// memory) or the time is up.
func (c *radioWasmConv) call(name string, args ...uint64) (int32, error) {
	f := c.mod.ExportedFunction(name)
	if f == nil {
		return 0, fmt.Errorf("the built-in converter has no %s", name)
	}
	if c.ctx.Err() == context.DeadlineExceeded {
		return 0, fmt.Errorf("the built-in converter took more than %v", radioConvertTimeFor(true))
	}
	if c.ctx.Err() != nil {
		return 0, c.ctx.Err()
	}
	res, err := f.Call(c.ctx, args...)
	if err != nil {
		if c.ctx.Err() == context.DeadlineExceeded {
			return 0, fmt.Errorf("the built-in converter took more than %v", radioConvertTimeFor(true))
		}
		return 0, err
	}
	if len(res) == 0 {
		return 0, nil
	}
	return int32(uint32(res[0])), nil
}

// mp3: the encoder's output after each block, kept below radioFileMax.
type radioWasmMP3 struct {
	c   *radioWasmConv
	out uint32 // np_out
	buf bytes.Buffer
}

func (m *radioWasmMP3) take(n int32, err error) error {
	if err != nil {
		return err
	}
	if n < 0 {
		return errors.New("the MP3 encoder failed")
	}
	b, ok := m.c.mod.Memory().Read(m.out, uint32(n))
	if !ok {
		return errors.New("the MP3 encoder wrote outside its memory")
	}
	m.buf.Write(b)
	if m.buf.Len() > radioFileMax {
		return fmt.Errorf("its MP3 is larger than %d MB", radioFileMax>>20)
	}
	return nil
}

// begin: the encoder for PCM at rate Hz with ch channels.
func (c *radioWasmConv) begin(rate, ch int) (*radioWasmMP3, error) {
	if rc, err := c.call("np_enc_open", uint64(rate), uint64(ch), 128); err != nil || rc != 0 {
		return nil, fmt.Errorf("the MP3 encoder does not take %d Hz with %d channels", rate, ch)
	}
	out, err := c.call("np_out")
	if err != nil {
		return nil, err
	}
	return &radioWasmMP3{c: c, out: uint32(out)}, nil
}

func (m *radioWasmMP3) end() ([]byte, error) {
	if err := m.take(m.c.call("np_enc_end")); err != nil {
		return nil, err
	}
	return m.buf.Bytes(), nil
}

// radioWasmModule: an MP3 of a module, at most maxSec seconds of it (one
// that never ends stops there); progress (nil: none) gets the seconds made
// so far after each block.
func radioWasmModule(ctx context.Context, data []byte, maxSec int, progress func(sec float64)) ([]byte, error) {
	c, err := newRadioWasmConv(ctx)
	if err != nil {
		return nil, err
	}
	defer c.close()
	p, err := c.call("np_alloc", uint64(len(data)))
	if err != nil || p == 0 || !c.mod.Memory().Write(uint32(p), data) {
		return nil, errors.New("the built-in converter has no room for the file")
	}
	if rc, err := c.call("np_mod_open", uint64(uint32(p)), uint64(len(data))); err != nil || rc != 0 {
		if ctx.Err() != nil {
			return nil, err
		}
		return nil, errors.New("libopenmpt could not read it (not a module, or a damaged one)")
	}
	m, err := c.begin(44100, 2)
	if err != nil {
		return nil, err
	}
	frames, max := 0, maxSec*44100
	for frames < max {
		n, err := c.call("np_mod_read", uint64(min(radioWasmFrames, max-frames)))
		if err != nil {
			return nil, fmt.Errorf("libopenmpt stopped in it: %v", err)
		}
		if n <= 0 {
			break
		}
		frames += int(n)
		if err := m.take(c.call("np_enc", uint64(n))); err != nil {
			return nil, err
		}
		if progress != nil {
			progress(float64(frames) / 44100)
		}
	}
	if frames == 0 {
		return nil, errors.New("the module plays nothing")
	}
	return m.end()
}

// radioWasmWAV: an MP3 of a WAV: PCM of 8, 16, 24 or 32 bits or 32-bit float,
// mono or stereo, any rate LAME takes (out at 44100 Hz).
func radioWasmWAV(ctx context.Context, data []byte, progress func(sec float64)) ([]byte, error) {
	w, err := readWAV(data)
	if err != nil {
		return nil, err
	}
	c, err := newRadioWasmConv(ctx)
	if err != nil {
		return nil, err
	}
	defer c.close()
	m, err := c.begin(w.rate, w.channels)
	if err != nil {
		return nil, err
	}
	pcm, err := c.call("np_pcm")
	if err != nil {
		return nil, err
	}
	frameBytes := w.channels * w.bits / 8
	total := len(w.data) / frameBytes
	block := make([]byte, radioWasmFrames*2*2)
	for at := 0; at < total; at += radioWasmFrames {
		n := min(radioWasmFrames, total-at)
		b := block[:n*w.channels*2]
		for i := 0; i < n*w.channels; i++ {
			binary.LittleEndian.PutUint16(b[2*i:], uint16(w.sample(w.data[(at*w.channels+i)*w.bits/8:])))
		}
		if !c.mod.Memory().Write(uint32(pcm), b) {
			return nil, errors.New("the built-in converter wrote outside its memory")
		}
		if err := m.take(c.call("np_enc", uint64(n))); err != nil {
			return nil, err
		}
		if progress != nil {
			progress(float64(at+n) / float64(w.rate))
		}
	}
	if total == 0 {
		return nil, errors.New("the WAV has no sound")
	}
	return m.end()
}

// wavFile: a WAV's PCM and how to read one sample of it as 16 bits.
type wavFile struct {
	rate, channels, bits int
	float                bool
	data                 []byte
}

func (w wavFile) sample(b []byte) int16 {
	switch {
	case w.float:
		f := math.Float32frombits(binary.LittleEndian.Uint32(b))
		if f != f { // NaN
			return 0
		}
		return int16(math.Max(-32768, math.Min(32767, float64(f)*32767)))
	case w.bits == 8:
		return int16(int(b[0])-128) << 8
	case w.bits == 16:
		return int16(binary.LittleEndian.Uint16(b))
	case w.bits == 24:
		return int16(uint16(b[1]) | uint16(b[2])<<8)
	default: // 32
		return int16(binary.LittleEndian.Uint16(b[2:]))
	}
}

// readWAV: the format and data chunks of a RIFF WAVE file.
func readWAV(b []byte) (wavFile, error) {
	var w wavFile
	if len(b) < 12 || string(b[0:4]) != "RIFF" || string(b[8:12]) != "WAVE" {
		return w, errors.New("not a WAV file")
	}
	haveFmt := false
	for p := 12; p+8 <= len(b); {
		id, n := string(b[p:p+4]), int(binary.LittleEndian.Uint32(b[p+4:p+8]))
		body := b[p+8:]
		if n < 0 || n > len(body) {
			n = len(body) // (a cut file, or a size the writer never filled in: what is there)
		}
		body = body[:n]
		switch id {
		case "fmt ":
			if n < 16 {
				return w, errors.New("the WAV's format is cut short")
			}
			tag := binary.LittleEndian.Uint16(body[0:2])
			if tag == 0xFFFE && n >= 26 { // WAVE_FORMAT_EXTENSIBLE: the subformat's tag
				tag = binary.LittleEndian.Uint16(body[24:26])
			}
			w.channels = int(binary.LittleEndian.Uint16(body[2:4]))
			w.rate = int(binary.LittleEndian.Uint32(body[4:8]))
			w.bits = int(binary.LittleEndian.Uint16(body[14:16]))
			w.float = tag == 3
			if (tag != 1 && tag != 3) || (w.float && w.bits != 32) {
				return w, errors.New("the WAV is not plain PCM (compressed)")
			}
			if w.bits != 8 && w.bits != 16 && w.bits != 24 && w.bits != 32 {
				return w, fmt.Errorf("the WAV has %d-bit samples", w.bits)
			}
			if w.channels != 1 && w.channels != 2 {
				return w, fmt.Errorf("the WAV has %d channels (1 or 2 here)", w.channels)
			}
			if w.rate < 8000 || w.rate > 48000 {
				return w, fmt.Errorf("the WAV's rate is %d Hz (8000 to 48000 here)", w.rate)
			}
			haveFmt = true
		case "data":
			if !haveFmt {
				return w, errors.New("the WAV's data comes before its format")
			}
			w.data = body
			return w, nil
		}
		p += 8 + n + n&1
	}
	return w, errors.New("the WAV has no data")
}
