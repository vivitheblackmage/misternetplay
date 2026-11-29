package main

// Satellaview (BS-X) broadcast formats, SPEC 16.4: the channel map, the
// welcome message, the town status and the directory, as SatellaWave exports
// them for Snes9x and bsnes-plus (github.com/LuigiBlood/sat_wave, MIT,
// Copyright (c) 2017 LuigiBlood; Program.cs ExportBSX and SaveChannelFile,
// rewritten in Go). Each channel's data becomes packets, the files
// BSXhhhh-N.bin (hhhh = logical channel, N = the packet's number), of at most
// 32768 bytes after a 10-byte header; the channel map is BSX0124-0.bin. The
// MiSTer cuts each packet into 22-byte frames (Main's bsx_feed.cpp).

import (
	"bytes"
	"errors"
	"fmt"
	"sort"
	"strings"
)

const (
	bsxServiceBSX = 0x0101 // ServiceType.BSX

	// program numbers of the BS-X service (SatellaWave's defaults; the core's
	// built-in broadcast uses the same)
	bsxProgMessage   = 0x0004
	bsxProgTown      = 0x0005
	bsxProgDirectory = 0x0006
	bsxProgTime      = 0x0008

	// ChannelType
	bsxTypeNone      = 0
	bsxTypeMessage   = 1
	bsxTypeTown      = 2
	bsxTypeDirectory = 3
	bsxTypeDownload  = 5

	// logical channels, as the core's built-in broadcast
	bsxLCIMessage   = 0x0121
	bsxLCIDirectory = 0x0122
	bsxLCITown      = 0x0123
	bsxLCIMap       = 0x0124

	bsxPacketMax    = 32768 // data bytes per packet file
	bsxMapMax       = 1485  // channel map without its 5-byte prefix
	bsxDirectoryMax = 0x4000
	bsxTownMax      = 256
	bsxMessageMax   = 99 // characters of the welcome message
	bsxNameLen      = 20 // folder names
)

// bsxFile is one packet file of a broadcast: BSX<LCI>-<N>.bin.
type bsxFile struct {
	LCI  uint16
	N    int
	Data []byte
}

type bsxChannel struct {
	Service   uint16
	Program   uint16
	Type      byte
	Timeout   uint16
	Autostart byte
	LCI       uint16
}

// bsxFolder is a building (or a person) in the town's directory.
type bsxFolder struct {
	Name    string
	Message string
	Purpose byte // 0 files, 1 shop with items
	Type    byte // 0 building, 1 person
	ID      byte // which building or person
	Mugshot byte // the face shown inside
	Files   []bsxFolderFile
}

// bsxFolderFile is a file to download or an item in a shop, listed inside a
// building (SatellaWave's DownloadFile): a 20-byte name in the list and a
// description. A file has its own logical channel and program number in the
// channel map; an item has a price and a message for when it is used.
type bsxFolderFile struct {
	Item   bool
	ID     byte   // the file's id (the town status lists the files' ids)
	Name   string // 20 bytes
	Desc   string // a file: up to 254 bytes; an item: 36
	Usage  string // an item: up to 70 bytes
	Price  uint64 // an item
	OneUse bool   // an item

	Program   uint16    // a file: program number in the BS-X service
	LCI       uint16    // a file: its logical channel
	Data      []byte    // a file: what is sent on its channel
	Parts     []bsxPart // a file in fragments at their places in it (instead of Data)
	Size      int       // with Parts: the file's size in the directory
	Autostart byte      // 0 no, 1 optional, 2 yes
	Dest      byte      // 0 WRAM, 1 PSRAM, 2 flash (all), 3 flash (free space)
	AtHome    bool      // also at home
	Streamed  bool
	Month     byte // the day it is offered (SatellaWave's default 1/1)
	Day       byte
	HourStart byte // and the hours (SatellaWave's default 00:00-23:59)
	MinStart  byte
	HourEnd   byte
	MinEnd    byte

	Room *bsxRoomRef // a room of the matchmaker (ROADMAP 6G): picking the file joins it
}

// bsxRoomRef: the room a file of the "rooms" list stands for. Main reads the
// broadcast's room index (bsxLCIRooms) to know which room a channel is.
type bsxRoomRef struct {
	ID, Core, MD5, Game string
}

// bsxLCIRooms: the room index's place in the /bsx body. Above the 14 bits of
// a hardware channel, so the BIOS never tunes it; Main reads it.
const bsxLCIRooms = 0xFFFF

func padText(b []byte, n int) []byte {
	out := make([]byte, n)
	copy(out, b)
	return out
}

// bsxTown is what the generated broadcast shows.
type bsxTown struct {
	ID       byte // the directory's id (town status byte 2, the directory's first byte)
	StatusID byte // the town status's own id (byte 1; 0: ID): see bsxIDs
	Welcome  string
	Folders  []bsxFolder
	Radio    byte // town status byte 7, bits 7-6
	APU      byte // bits 5-4 (SatellaWave's default 3)
	NPC      [64]bool
	Extra    []bsxFile // more packet files in the broadcast (the receiver test's channels)
	Fountain byte      // 0 none, else 1 << (Fountain-1)
	Season   byte      // 0 none, else 1 << (Season-1) << 12
}

// bsxText makes text the BS-X can show: CP932, which is ASCII for the
// characters kept here. Line breaks become \r (or a space when lines is
// false), letters with accents lose them (å, ä -> a, ö -> o), and anything
// else that is not printable ASCII is dropped.
func bsxText(s string, lines bool) []byte {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	var out []byte
	for _, r := range s {
		switch {
		case r == '\n' || r == '\r':
			if lines {
				out = append(out, '\r')
			} else {
				out = append(out, ' ')
			}
		case r >= 0x20 && r < 0x7F:
			out = append(out, byte(r))
		default:
			if a, ok := bsxFold[r]; ok {
				out = append(out, a...)
			}
		}
	}
	return out
}

var bsxFold = func() map[rune]string {
	m := map[rune]string{}
	for _, g := range []struct{ from, to string }{
		{"ÀÁÂÃÄÅĀĂĄ", "A"}, {"àáâãäåāăą", "a"}, {"ÇĆČ", "C"}, {"çćč", "c"},
		{"ÈÉÊËĒĘĚ", "E"}, {"èéêëēęě", "e"}, {"ÌÍÎÏ", "I"}, {"ìíîï", "i"},
		{"ÑŃŇ", "N"}, {"ñńň", "n"}, {"ÒÓÔÕÖØŌ", "O"}, {"òóôõöøō", "o"},
		{"ÙÚÛÜŮŪ", "U"}, {"ùúûüůū", "u"}, {"ÝŸ", "Y"}, {"ýÿ", "y"},
		{"ŠŚ", "S"}, {"šś", "s"}, {"ŽŹŻ", "Z"}, {"žźż", "z"}, {"Ł", "L"}, {"ł", "l"},
		{"‘’´`", "'"}, {"“”«»", "\""}, {"–—", "-"}, {" ", " "},
	} {
		for _, r := range g.from {
			m[r] = g.to
		}
	}
	m['ß'], m['Æ'], m['æ'], m['Œ'], m['œ'], m['…'] = "ss", "AE", "ae", "OE", "oe", "..."
	return m
}()

// bsxMessage is the welcome message channel: the text and a 0.
func bsxMessage(text string) []byte {
	b := bsxText(text, true)
	if len(b) > bsxMessageMax {
		b = b[:bsxMessageMax]
	}
	return append(b, 0)
}

// bsxTownStatus is the town status channel; the ids of the files to
// download (not the items) come last.
func bsxTownStatus(t bsxTown) []byte {
	sid := t.StatusID
	if sid == 0 {
		sid = t.ID
	}
	b := []byte{0, sid, t.ID, 0, 0, 0, 0, t.Radio<<6 | (t.APU&3)<<4, 0}
	for x := 0; x < 8; x++ {
		var f byte
		for y := 0; y < 8; y++ {
			if t.NPC[x*8+y] {
				f |= 1 << y
			}
		}
		b = append(b, f)
	}
	var setup uint16
	if t.Fountain > 0 {
		setup |= 1 << (t.Fountain - 1)
	}
	if t.Season > 0 {
		setup |= 1 << (t.Season - 1) << 12
	}
	b = append(b, byte(setup), byte(setup>>8), 0, 0, 0, 0)
	var ids []byte
	for _, f := range t.Folders {
		for _, e := range f.Files {
			if !e.Item {
				ids = append(ids, e.ID)
			}
		}
	}
	b = append(b, byte(len(ids)))
	return append(b, ids...)
}

// bsxDescMax: a file's description at most: when one file's description is
// longer, the BIOS halts after a download from its folder, even of another
// file (a BRA to itself at $81:C1CE, the program never starts; tried in Mesen
// 2026-11-25: 150 bytes go and 151 halt, whatever the letters), though the
// format and SatellaWave allow 254.
const bsxDescMax = 150

// bsxFolderMessageMax: a building's message at most. The BIOS halts the same
// way when the message is wider than about 510 pixels, line breaks or not:
// tried in Mesen 2026-11-25, 63 "m" go and 64 halt (8 pixels each), 73 "W"
// at most (7), 85 "x" (6), 87 of ordinary words. 60 bytes fit with the widest.
const bsxFolderMessageMax = 60

// bsxClip cuts BIOS text to at most max bytes; at a space or a line break in
// its last 20 bytes, if there is one, rather than in a word.
func bsxClip(b []byte, max int) []byte {
	if len(b) <= max {
		return b
	}
	cut := b[:max]
	if b[max] != ' ' && b[max] != '\r' {
		for i := max - 1; i > 0 && i >= max-20; i-- {
			if cut[i] == ' ' || cut[i] == '\r' {
				cut = cut[:i]
				break
			}
		}
	}
	return bytes.TrimRight(cut, " \r")
}

// bsxDirectory is the directory channel: folders without files, no expansions.
func bsxDirectory(id byte, folders []bsxFolder) ([]byte, error) {
	if len(folders) > 255 {
		return nil, errors.New("more than 255 folders")
	}
	b := []byte{id, byte(len(folders)), 0, 0, 0}
	for _, f := range folders {
		if len(f.Files) > 255 {
			return nil, errors.New("more than 255 files in a folder")
		}
		b = append(b, 0, byte(len(f.Files))) // flags, files
		name := bsxText(f.Name, true)
		for i := 0; i < bsxNameLen; i++ {
			if i < len(name) {
				b = append(b, name[i])
			} else {
				b = append(b, 0)
			}
		}
		b = append(b, 0)
		msg := bsxClip(bsxText(f.Message, true), bsxFolderMessageMax)
		b = append(b, byte(len(msg)+1))
		b = append(b, msg...)
		b = append(b, 0, f.Purpose|f.Type<<1, f.ID, 0, 0, f.Mugshot, 0, 0, 0)
		for _, e := range f.Files {
			b = append(b, e.ID, 0)
			b = append(b, padText(bsxText(e.Name, true), bsxNameLen)...)
			b = append(b, 0)
			if e.Item {
				oneuse := byte(1)
				if e.OneUse {
					oneuse = 0
				}
				b = append(b, 0x79)
				b = append(b, padText(bsxText(e.Desc, false), 36)...)
				b = append(b, 0)
				b = append(b, padText(bsxText(e.Usage, true), 70)...)
				b = append(b, 0)
				b = append(b, []byte(fmt.Sprintf("%012d", e.Price%1000000000000))...)
				b = append(b, oneuse)
				b = append(b, make([]byte, 26)...)
				continue
			}
			desc := bsxClip(bsxText(e.Desc, true), bsxDescMax)
			size := len(e.Data)
			if e.Parts != nil {
				size = e.Size
			}
			var flags byte
			if !e.AtHome {
				flags |= 1 << 2
			}
			if e.Streamed {
				flags |= 1 << 3
			}
			b = append(b, byte(len(desc)+1))
			b = append(b, desc...)
			b = append(b, 0, byte(bsxServiceBSX>>8), byte(bsxServiceBSX&0xFF), byte(e.Program>>8), byte(e.Program),
				byte(size>>16), byte(size>>8), byte(size), 0, 0, 0, flags, 0, e.Autostart|e.Dest<<2, 0, 0,
				e.Month<<4, e.Day<<3, e.HourStart<<3|e.MinStart>>3, e.MinStart<<5|e.HourEnd, e.MinEnd<<2,
				0, 0, 0, 0, 0, 0)
		}
	}
	b = append(b, 0) // no expansion entries
	if len(b) > bsxDirectoryMax {
		return nil, errors.New("directory larger than 16 KiB")
	}
	return b, nil
}

// bsxChannelMap is BSX0124-0.bin: the services in the order they first
// appear, each with its channels.
func bsxChannelMap(chans []bsxChannel) ([]byte, error) {
	var services []uint16
	seen := map[uint16]bool{}
	for _, c := range chans {
		if !seen[c.Service] {
			seen[c.Service] = true
			services = append(services, c.Service)
		}
	}
	m := []byte{'S', 'F', 0, 0, 0, 0, byte(len(services))}
	var sum byte
	for _, v := range m {
		sum += v
	}
	m = append(m, sum)
	for _, s := range services {
		var list []bsxChannel
		for _, c := range chans {
			if c.Service == s {
				list = append(list, c)
			}
		}
		m = append(m, byte(s>>8), byte(s), byte(len(list)))
		for _, c := range list {
			m = append(m, c.Type, byte(c.Program>>8), byte(c.Program), 0, 0, 0, 0, 0,
				byte(c.Timeout>>8), byte(c.Timeout), c.Autostart, byte(c.LCI), byte(c.LCI>>8))
		}
	}
	if len(m) > bsxMapMax {
		return nil, errors.New("channel map larger than 1485 bytes")
	}
	n := len(m)
	return append([]byte{0, 0, byte(n >> 16), byte(n >> 8), byte(n)}, m...), nil
}

// bsxPackets cuts a channel's data into packet files (SaveChannelFile): a
// 10-byte header (data group 0, the packet's number, size = data + 5, 1, the
// number of packets, the offset) and at most 32768 bytes.
func bsxPackets(lci uint16, data []byte) []bsxFile {
	count := (len(data) + bsxPacketMax - 1) / bsxPacketMax
	var files []bsxFile
	for i := 0; i < count; i++ {
		part := data[i*bsxPacketMax:]
		if len(part) > bsxPacketMax {
			part = part[:bsxPacketMax]
		}
		size, off := len(part)+5, i*bsxPacketMax
		f := []byte{0, byte(i), byte(size >> 16), byte(size >> 8), byte(size), 1, byte(count),
			byte(off >> 16), byte(off >> 8), byte(off)}
		files = append(files, bsxFile{LCI: lci, N: i, Data: append(f, part...)})
	}
	return files
}

// bsxPart is a fragment of a file and where in the file it goes (fullsnes:
// the fragment header's target offset, "the location of the fragment within
// the whole file"), so a file can leave a gap: the text viewer sends its code
// and text at 0 and its header at $7FB0, not the 32 KiB between.
type bsxPart struct {
	Off  int
	Data []byte
}

// bsxFragments: one packet file per part (each at most bsxPacketMax bytes),
// numbered in order, all with the same total.
func bsxFragments(lci uint16, parts []bsxPart) []bsxFile {
	var files []bsxFile
	for i, p := range parts {
		size := len(p.Data) + 5
		f := []byte{0, byte(i), byte(size >> 16), byte(size >> 8), byte(size), 1, byte(len(parts)),
			byte(p.Off >> 16), byte(p.Off >> 8), byte(p.Off)}
		files = append(files, bsxFile{LCI: lci, N: i, Data: append(f, p.Data...)})
	}
	return files
}

// bsxBuild is the whole broadcast for a town: the message, the directory,
// the town status and the channel map (with the time channel, LCI 0, which
// the core serves itself).
func bsxBuild(t bsxTown) ([]bsxFile, error) {
	dir, err := bsxDirectory(t.ID, t.Folders)
	if err != nil {
		return nil, err
	}
	// the files' channels come first, as SatellaWave lists a directory's files
	// before the directory itself
	var chans []bsxChannel
	var fileData []bsxFile
	for _, f := range t.Folders {
		for _, e := range f.Files {
			if e.Item {
				continue
			}
			chans = append(chans, bsxChannel{bsxServiceBSX, e.Program, bsxTypeDownload, 10, e.Autostart | e.Dest<<2, e.LCI})
			if e.Parts != nil {
				fileData = append(fileData, bsxFragments(e.LCI, e.Parts)...)
			} else if len(e.Data) > 0 {
				fileData = append(fileData, bsxPackets(e.LCI, e.Data)...)
			}
		}
	}
	chans = append(chans,
		bsxChannel{bsxServiceBSX, bsxProgMessage, bsxTypeMessage, 10, 0, bsxLCIMessage},
		bsxChannel{bsxServiceBSX, bsxProgTown, bsxTypeTown, 10, 0, bsxLCITown},
		bsxChannel{bsxServiceBSX, bsxProgDirectory, bsxTypeDirectory, 10, 0, bsxLCIDirectory},
		bsxChannel{bsxServiceBSX, bsxProgTime, bsxTypeNone, 10, 0, 0x0000})
	m, err := bsxChannelMap(chans)
	if err != nil {
		return nil, err
	}
	files := append(fileData, bsxPackets(bsxLCIMessage, bsxMessage(t.Welcome))...)
	// the matchmaker's room index: "LCI id core md5 game" per line (hex LCI)
	var index strings.Builder
	for _, f := range t.Folders {
		for _, e := range f.Files {
			if e.Room != nil && !e.Item {
				fmt.Fprintf(&index, "%04X %s %s %s %s\n", e.LCI, e.Room.ID, e.Room.Core, e.Room.MD5, e.Room.Game)
			}
		}
	}
	if index.Len() > 0 {
		files = append(files, bsxFile{LCI: bsxLCIRooms, N: 0, Data: []byte(index.String())})
	}
	files = append(files, bsxPackets(bsxLCIDirectory, dir)...)
	files = append(files, bsxPackets(bsxLCITown, bsxTownStatus(t))...)
	files = append(files, bsxFile{LCI: bsxLCIMap, N: 0, Data: m})
	files = append(files, t.Extra...)
	bsxSort(files)
	return files, nil
}

func bsxSort(files []bsxFile) {
	sort.Slice(files, func(i, j int) bool {
		if files[i].LCI != files[j].LCI {
			return files[i].LCI < files[j].LCI
		}
		return files[i].N < files[j].N
	})
}
