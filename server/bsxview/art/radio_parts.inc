; radio_parts.inc: written by radio_art.py (do not edit)

rt_pal2:
        .word $0000, $0421, $3F8A, $0441, $20E6, $3DAC, $0C62, $2D28, $779C, $44E4, $5672, $18A5, $0421, $32A8, $62F6, $0000
rt_pal3:
        .word $0000, $0421, $3347, $2F4A, $2F4E, $2B51, $2B54, $2757, $275A, $233C, $22BC, $1E3C, $1DBD, $1D3D, $6F7A, $0000
rt_text:         ; BG3 colour 1 of palettes 0-3: strip, LCD, selected, help; the backdrop
        .word $77BD, $3F8A, $7FFF, $5672, $0421
; the clock's digits 0-9, blank, minus: 4 tiles each (top left, top right, bottom left, bottom right)
rt_digits:
        .word $0945, $0946, $0947, $0948, $0949, $094A, $094B, $094C
        .word $094D, $094E, $094F, $0950, $094D, $094E, $0951, $0952
        .word $0953, $0954, $0955, $0956, $0957, $0958, $0951, $0952
        .word $0957, $0958, $094F, $0952, $0959, $0946, $094B, $094C
        .word $0957, $094E, $094F, $0952, $0957, $094E, $0951, $0952
        .word $0949, $095A, $094B, $095B, $095C, $095D, $0955, $095E
; the colon lit, dark: 2 tiles each (top, bottom)
rt_colon:
        .word $095F, $0960, $0961, $0962
; the play state none, play, stop: 2 tiles each
rt_state:
        .word $0921, $0921, $0963, $0964, $0965, $0966
; the spectrum per cell row (0 the bottom): the fill 0-8 (9 words), the peak at 1-8 (8 words)
rt_bar:
        .word $0D21, $0D67, $0D68, $0D69, $0D6A, $0D6B, $0D6C, $0D6D
        .word $0D6E, $0D21, $0D77, $0D78, $0D79, $0D7A, $0D7B, $0D7C
        .word $0D7D, $0D7E, $0D21, $0D7F, $0D80, $0D81, $0D82, $0D83
        .word $0D84, $0D85, $0D86, $0D21, $0D87, $0D88, $0D89, $0D8A
        .word $0D8B, $0D8C, $0D8D, $0D8E, $0D21, $0D8F, $0D90, $0D91
        .word $0D92, $0D93, $0D94, $0D95, $0D96
rt_peak:
        .word $0D6F, $0D70, $0D71, $0D72, $0D73, $0D74, $0D75, $0D76
        .word $0D6F, $0D70, $0D71, $0D72, $0D73, $0D74, $0D75, $0D76
        .word $0D6F, $0D70, $0D71, $0D72, $0D73, $0D74, $0D75, $0D76
        .word $0D6F, $0D70, $0D71, $0D72, $0D73, $0D74, $0D75, $0D76
        .word $0D6F, $0D70, $0D71, $0D72, $0D73, $0D74, $0D75, $0D76
; the position: a cell filled 0-8 pixels; one with the knob at 0-7
rt_posfill:
        .word $0930, $0997, $0998, $0999, $099A, $099B, $099C, $099D
        .word $099E
rt_posknob:
        .word $099F, $09A0, $09A1, $09A2, $09A3, $09A4, $09A5, $09A6
; a volume block dark, lit: 1 tile each
rt_vol:
        .word $09A7, $09A8
; the buttons previous, play, stop, next; each up, pressed; 4 tiles each
rt_buttons:
        .word $09A9, $09AA, $09AB, $09AC, $09AD, $09AE, $09AF, $09B0
        .word $09B1, $09B2, $09B3, $09B4, $09B5, $09B6, $09B7, $09B8
        .word $09B9, $09BA, $09BB, $09BC, $09BD, $09BE, $09BF, $09C0
        .word $09C1, $09C2, $09C3, $09C4, $09C5, $09C6, $09C7, $09C8
; the info row (its 32 cells) with the small labels dark, lit
rt_labels:
        .word $0921, $0925, $092A, $0921, $0921, $0921, $0921, $0921
        .word $0921, $0921, $0921, $0921, $0921, $0921, $0921, $0921
        .word $0921, $0921, $09C9, $09CA, $0921, $0921, $0921, $09CB
        .word $09CC, $0921, $09CD, $09CE, $09CF, $092B, $0929, $0921
        .word $0921, $0925, $092A, $0921, $0921, $0921, $0921, $0921
        .word $0921, $0921, $0921, $0921, $0921, $0921, $0921, $0921
        .word $0921, $0921, $09D0, $09D1, $0921, $0921, $0921, $09D2
        .word $09D3, $0921, $09D4, $09D5, $09D6, $092B, $0929, $0921
; a playlist line's 32 cells selected
rt_sel:
        .word $0921, $0925, $09D7, $09D8, $09D8, $09D8, $09D8, $09D8
        .word $09D8, $09D8, $09D8, $09D8, $09D8, $09D8, $09D8, $09D8
        .word $09D8, $09D8, $09D8, $09D8, $09D8, $09D8, $09D8, $09D8
        .word $09D8, $09D8, $09D8, $09D8, $09D8, $09D9, $0929, $0921
