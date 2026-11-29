package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// TestBsxG1Export writes the G1 test broadcast (ROADMAP 6G) as SatData when
// BSX_G1_OUT names a folder: "Netplay Center" (Convenience Center) with three
// files that differ in their day (none, 11/21, 1/1), and the Beach House
// selling two items. snes_sim --satdata runs the BIOS with it.
func TestBsxG1Export(t *testing.T) {
	out := os.Getenv("BSX_G1_OUT")
	if out == "" {
		t.Skip("BSX_G1_OUT not set")
	}
	file := func(id byte, name, desc string, lci uint16, month, day byte) bsxFolderFile {
		return bsxFolderFile{ID: id, Name: name, Desc: desc, Program: 0x0100 + uint16(id), LCI: lci,
			Data: []byte("G1 file " + name), Month: month, Day: day, HourStart: 0, MinStart: 0, HourEnd: 23, MinEnd: 59}
	}
	town := bsxTown{ID: 7, Welcome: "G1: files and items test", APU: 3, Folders: []bsxFolder{
		{Name: "Netplay Center", Message: "Files: G1FILES", Purpose: 0, ID: 8, Mugshot: 16, Files: []bsxFolderFile{
			file(1, "G1ALWAYS", "Day 0/0, all day. The description can be long: G1DESCALWAYS", 0x0130, 0, 0),
			file(2, "G1TODAY", "Day 11/21, all day. G1DESCTODAY", 0x0131, 11, 21),
			file(3, "G1JANONE", "Day 1/1, all day. G1DESCJAN", 0x0132, 1, 1),
		}},
		{Name: "Beach House", Message: "Items: G1ITEMS", Purpose: 1, ID: 6, Mugshot: 3, Files: []bsxFolderFile{
			{Item: true, ID: 10, Name: "G1ITEMA", Desc: "Item A: G1DESCITEMA", Usage: "Used A: G1USEA", Price: 0},
			{Item: true, ID: 11, Name: "G1ITEMB", Desc: "Item B: G1DESCITEMB", Usage: "Used B: G1USEB", Price: 100},
		}},
	}}
	files, err := bsxBuild(town)
	if err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(out, 0o755)
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(out, fmt.Sprintf("BSX%04X-%d.bin", f.LCI, f.N)), f.Data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("%d files in %s", len(files), out)
}
