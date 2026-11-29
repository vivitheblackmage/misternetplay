package main

import (
	"os"
	"testing"
)

// TestZZCave (CAVE_SRC=picture CAVE_OUT=dir): a picture as a battlefield
// part the way the admin page makes one (sceneFrom), and its look as a PNG.
func TestZZCave(t *testing.T) {
	src, out := os.Getenv("CAVE_SRC"), os.Getenv("CAVE_OUT")
	if src == "" || out == "" {
		t.Skip()
	}
	raw, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	s := raw // a part already ("NPS1"), else a picture made one as the admin page does
	if !sceneValid(raw) {
		if s, err = sceneFrom(raw, artFile("scene.bin")); err != nil {
			t.Fatal(err)
		}
	}
	os.WriteFile(out+"/scene.bin", s, 0o644)
	p, err := scenePNG(s)
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(out+"/scene.png", p, 0o644)
	h, _ := sceneParse(s)
	t.Logf("%d tiles", h.tiles)
}
