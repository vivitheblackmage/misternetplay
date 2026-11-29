package main

import _ "embed"

// The server's own heading font, "Netplay Display" (fonts/display.py draws
// it; GPL-3.0 as the server), for the pages when the owner gives none.
//
//go:embed np_display.ttf
var npDisplayTTF []byte

func init() { lookDefaultFont = npDisplayTTF }
