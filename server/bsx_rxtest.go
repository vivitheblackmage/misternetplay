package main

import (
	_ "embed"
	"time"
)

// The receiver test (bsxview/rxtest.s, ROADMAP 6K I0): a program in a
// building's list ("rxtest") that reads the receiver's stream 2 on two
// channels the server sends test packets on, and shows how fast it read:
// rxtestLCIPaced at Main's pace, rxtestLCIFast in Main's fast range
// ($3F00-$3FFE: no pace).
//
//go:embed bsx_rxtest.bin
var bsxRxtest []byte

const (
	rxtestLCIPaced = 0x01F0
	rxtestLCIFast  = 0x3F01
	rxtestPackets  = 8
	rxtestData     = 4104 // + the 10-byte header = 187 frames of 22, no filler
)

// rxtestFile: the program as two parts (its code at 0, the header and the
// vectors at $7FB0) and the file's size for the directory.
func rxtestFile(now time.Time) ([]bsxPart, int) {
	img := make([]byte, len(bsxRxtest))
	copy(img, bsxRxtest)
	bsxProgramHeader(img, "Receiver test", now)
	code := viewDocOff
	for code > 0 && img[code-1] == 0 {
		code--
	}
	return []bsxPart{{0, img[:code]}, {viewHeader, img[viewHeader:]}}, len(img)
}

// rxtestData: the test packets on both channels: data byte j of a packet is
// j & 0xFF (from 0 again in each packet).
func rxtestFiles() []bsxFile {
	var files []bsxFile
	for _, lci := range []uint16{rxtestLCIPaced, rxtestLCIFast} {
		for i := 0; i < rxtestPackets; i++ {
			size, off := rxtestData+5, i*rxtestData
			b := []byte{0, byte(i), byte(size >> 16), byte(size >> 8), byte(size), 1, rxtestPackets,
				byte(off >> 16), byte(off >> 8), byte(off)}
			for j := 0; j < rxtestData; j++ {
				b = append(b, byte(j))
			}
			files = append(files, bsxFile{LCI: lci, N: i, Data: b})
		}
	}
	return files
}
