// The radio's built-in converter: modules to PCM with libopenmpt and PCM to
// MP3 with LAME, compiled to WebAssembly and run by the server with wazero
// (server/bsx_radio_builtin.go). Each conversion gets a new instance, so the state
// here is one module and one encoder at a time.
//
// A C++ exception in libopenmpt aborts (Emscripten without exception
// catching): the server gets a trap and reports the file as unreadable.
#include <stddef.h>
#include <stdint.h>
#include <stdlib.h>
#include <string.h>
#include <libopenmpt/libopenmpt.h>
#include <lame.h>
#include <xmp.h>

#define EXPORT(name) __attribute__((export_name(name)))
#define FRAMES 4096

static openmpt_module *mod;
static lame_global_flags *gf;
static int channels;
static int16_t pcm[FRAMES * 2];
static unsigned char out[FRAMES * 5 / 4 + 7200];   // (LAME's worst case for FRAMES)

EXPORT("np_alloc") void *np_alloc(size_t n) { return malloc(n); }
EXPORT("np_free") void np_free(void *p) { free(p); }
EXPORT("np_pcm") int16_t *np_pcm(void) { return pcm; }
EXPORT("np_out") unsigned char *np_out(void) { return out; }
EXPORT("np_frames") int np_frames(void) { return FRAMES; }

// np_mod_open: a module (data, len) to render: 0 ok, 1 not one libopenmpt
// reads. It plays once (no repeat).
EXPORT("np_mod_open") int np_mod_open(const void *data, size_t len)
{
	mod = openmpt_module_create_from_memory2(data, len, NULL, NULL, NULL, NULL, NULL, NULL, NULL);
	if (!mod) return 1;
	openmpt_module_set_repeat_count(mod, 0);
	return 0;
}

// np_mod_read: the next frames (at most FRAMES) into np_pcm, 44100 Hz
// stereo: how many, 0 at the song's end.
EXPORT("np_mod_read") int np_mod_read(int frames)
{
	if (!mod || frames <= 0) return 0;
	if (frames > FRAMES) frames = FRAMES;
	return (int)openmpt_module_read_interleaved_stereo(mod, 44100, (size_t)frames, pcm);
}

// np_enc_open: an MP3 encoder for PCM at rate Hz with ch channels (1 or 2),
// CBR kbps, out at 44100 Hz: 0 ok.
EXPORT("np_enc_open") int np_enc_open(int rate, int ch, int kbps)
{
	if (ch != 1 && ch != 2) return 1;
	gf = lame_init();
	if (!gf) return 1;
	channels = ch;
	lame_set_in_samplerate(gf, rate);
	lame_set_out_samplerate(gf, 44100);
	lame_set_num_channels(gf, ch);
	lame_set_mode(gf, ch == 2 ? JOINT_STEREO : MONO);
	lame_set_brate(gf, kbps);
	lame_set_VBR(gf, vbr_off);
	lame_set_quality(gf, 5);
	lame_set_bWriteVbrTag(gf, 0);
	return lame_init_params(gf) < 0 ? 2 : 0;
}

// np_enc: frames of np_pcm (interleaved when stereo) to MP3 in np_out: how
// many bytes (it may hold some back), below 0 an error.
EXPORT("np_enc") int np_enc(int frames)
{
	if (!gf || frames <= 0 || frames > FRAMES) return -1;
	if (channels == 2) return lame_encode_buffer_interleaved(gf, pcm, frames, out, sizeof(out));
	return lame_encode_buffer(gf, pcm, pcm, frames, out, sizeof(out));
}

// np_xmp_info: a module as libxmp reads it (the MiSTer plays it with the same
// libxmp, Main_MiSTer/lib/libxmp): its length in ms as libxmp plays it once,
// below 0 when libxmp does not read it; then np_xmp_channels and np_xmp_title.
static char xmp_title[XMP_NAME_SIZE + 1];
static int xmp_channels;

EXPORT("np_xmp_info") int np_xmp_info(const void *data, size_t len)
{
	xmp_context c = xmp_create_context();
	if (!c) return -1;
	if (xmp_load_module_from_memory(c, data, (long)len) != 0)
	{
		xmp_free_context(c);
		return -1;
	}
	struct xmp_module_info mi;
	xmp_get_module_info(c, &mi);
	int ms = mi.seq_data[0].duration;
	xmp_channels = mi.mod->chn;
	strncpy(xmp_title, mi.mod->name, XMP_NAME_SIZE);
	xmp_title[XMP_NAME_SIZE] = 0;
	xmp_release_module(c);
	xmp_free_context(c);
	return ms;
}

EXPORT("np_xmp_title") const char *np_xmp_title(void) { return xmp_title; }
EXPORT("np_xmp_channels") int np_xmp_channels(void) { return xmp_channels; }

// np_enc_end: the last bytes in np_out.
EXPORT("np_enc_end") int np_enc_end(void)
{
	if (!gf) return -1;
	return lame_encode_flush(gf, out, sizeof(out));
}
