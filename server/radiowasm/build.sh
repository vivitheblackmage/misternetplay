#!/usr/bin/env bash
# Builds server/radio_conv.wasm, the radio's built-in converter (SPEC.md 16.5, the radio):
# libopenmpt (modules to PCM) and LAME (PCM to MP3) with conv.c, and libxmp (a
# module's length as the MiSTer plays it, with the same libxmp and the same
# change as Main_MiSTer/lib/libxmp), compiled to
# WebAssembly with Emscripten in Docker (no install needed). The server embeds
# the file and runs it with wazero, so modules become MP3 on any computer
# without openmpt123 or lame.
#
# The sources are fetched once into server/radiowasm/src (not in git) and
# checked against the hashes below; the licences go along in
# server/THIRD-PARTY.txt.
#
#   server/radiowasm/build.sh
set -euo pipefail
cd "$(dirname "$0")"
EMSDK=emscripten/emsdk:4.0.10
OPENMPT=libopenmpt-0.8.10+release
OPENMPT_URL="https://lib.openmpt.org/files/libopenmpt/src/$OPENMPT.makefile.tar.gz"
OPENMPT_SHA=95073a10d33d0ed4352f41b68edccb9636002d2626f9fd2e00b191fcaabdd876
LAME=lame-3.100
LAME_URL="https://downloads.sourceforge.net/project/lame/lame/3.100/$LAME.tar.gz"
LAME_SHA=ddfe36cab873794038ae2c1210557ad34857a4b6bdc515785d1da9e175b1da1e
XMP=libxmp-4.7.4
XMP_URL="https://github.com/libxmp/libxmp/releases/download/$XMP/$XMP.tar.gz"
XMP_SHA=a25583aa3b031c78ba0b4e83387fa596fb05742622e60f60d1540ee2af79b8d9

mkdir -p src
fetch() {   # url sha file
	[ -f "src/$3" ] || curl -sSfL -o "src/$3.part" "$1" && { [ -f "src/$3" ] || mv "src/$3.part" "src/$3"; }
	echo "$2  src/$3" | sha256sum -c --quiet - || { echo "src/$3: wrong sha256 (delete it to fetch again)"; exit 1; }
}
fetch "$OPENMPT_URL" "$OPENMPT_SHA" "$OPENMPT.tar.gz"
fetch "$LAME_URL" "$LAME_SHA" "$LAME.tar.gz"
fetch "$XMP_URL" "$XMP_SHA" "$XMP.tar.gz"

# a clean tree every time (no state from an earlier build)
rm -rf work && mkdir work
tar -xzf "src/$OPENMPT.tar.gz" -C work
tar -xzf "src/$LAME.tar.gz" -C work
tar -xzf "src/$XMP.tar.gz" -C work
# the same change as Main_MiSTer/lib/libxmp (README.txt): a real M.K. file
sed -i 's|^\tif (count > 2) {$|\tif (count > 2 \&\& start + 1084 + num_pat * 1024 + smp_size != size) {|' "work/$XMP/src/loaders/mod_load.c"
grep -q "count > 2 && start + 1084" "work/$XMP/src/loaders/mod_load.c" || { echo "libxmp: the change did not apply"; exit 1; }
# its core files, as Main has them (no depackers, no ProWizard)
sed -n '/^set(LIBXMP_SRC_LIST $/,/^)/p' "work/$XMP/cmake/libxmp-sources.cmake" | grep -o "src/[a-z0-9_/]*\.c" > work/xmp-files

docker run --rm -v "$PWD":/w -w /w -e OPENMPT="$OPENMPT" -e LAME="$LAME" -e XMP="$XMP" "$EMSDK" bash -euc '
	# (no build paths in the module: the sources as ./, Emscripten as emsdk/)
	MAP="-ffile-prefix-map=/w/work=. -ffile-prefix-map=/emsdk=emsdk"
	cd "work/$OPENMPT"
	# (the flags from the environment: on the command line they would take the
	# place of -Oz -flto -std= from the makefile)
	CXXFLAGS="$MAP" CFLAGS="$MAP" make -j8 CONFIG=emscripten EMSCRIPTEN_TARGET=wasm SHARED_LIB=0 STATIC_LIB=1 \
		EXAMPLES=0 OPENMPT123=0 TEST=0 NO_ZLIB=1 NO_MPG123=1 NO_OGG=1 NO_VORBIS=1 NO_VORBISFILE=1 NO_PORTAUDIO=1 \
		NO_PORTAUDIOCPP=1 NO_PULSEAUDIO=1 NO_SDL2=1 NO_SNDFILE=1 NO_FLAC=1 bin/libopenmpt.a > ../openmpt.log 2>&1 \
		|| { tail -20 ../openmpt.log; exit 1; }
	cd "/w/work/$LAME"
	emconfigure ./configure --disable-shared --enable-static --disable-frontend --disable-gtktest --disable-decoder \
		--disable-analyzer-hooks CFLAGS="-O2 -flto $MAP" > ../lame.log 2>&1 || { tail -20 ../lame.log; exit 1; }
	emmake make -j8 -C libmp3lame >> ../lame.log 2>&1 || { tail -20 ../lame.log; exit 1; }
	cd "/w/work/$XMP"
	XDEF="-DLIBXMP_STATIC -DLIBXMP_NO_DEPACKERS -DLIBXMP_NO_PROWIZARD -D_REENTRANT -DHAVE_POWF"
	for f in $(cat /w/work/xmp-files); do emcc -O2 -flto $MAP $XDEF -Iinclude -Isrc -c "$f" -o "${f%.c}.o"; done
	emar rcs libxmp.a $(sed "s/\.c\$/.o/" /w/work/xmp-files)
	cd /w
	emcc -O2 -flto $MAP -DLIBXMP_STATIC -c conv.c -I"work/$OPENMPT" -I"work/$LAME/include" -I"work/$XMP/include" -o work/conv.o
	em++ -O2 -flto work/conv.o "work/$OPENMPT/bin/libopenmpt.a" "work/$LAME/libmp3lame/.libs/libmp3lame.a" "work/$XMP/libxmp.a" \
		-sSTANDALONE_WASM=1 --no-entry -sALLOW_MEMORY_GROWTH=1 -sINITIAL_MEMORY=16MB -sMAXIMUM_MEMORY=1GB \
		-sSTACK_SIZE=4MB -sFILESYSTEM=0 -o work/radio_conv.wasm
	chown -R '"$(id -u):$(id -g)"' /w/work /w/src
'
cp work/radio_conv.wasm ../radio_conv.wasm
rm -rf work
ls -l ../radio_conv.wasm
sha256sum ../radio_conv.wasm
