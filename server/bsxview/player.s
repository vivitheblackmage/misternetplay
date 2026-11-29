; player.s: the radio the BS-X BIOS downloads to PSRAM and runs when a player
; picks "Radio" in the radio's list (ROADMAP 6K I9). It looks like a small
; desktop music player of its own (radio_art.py draws it): a player window
; with an LCD (the play state and the time in seven segments, the station,
; the bit rate, the title running through its line, a 26-band analyzer), the
; position, four buttons and the volume; a playlist window with the station's
; songs, the one playing marked.
;
; The data: the stations on the server's live channel $3F42 ("NPRA"), a
; station's songs on $3F44 + its place ("NPRL"), and the song heard, its
; time, bit rate and the sound's 26 bands on Main's own $3F50 ("NPRP": Main
; sees the sound it gives the MSU-1). A station plays through the MSU-1 as
; track $F000 + its id (Main streams it). Left/Right: the station before or
; after (at once when the radio plays), A plays, X stops, L/R the volume,
; B or Start: back to the town, the radio playing on.
;
; Select shows the tracker instead (I9 step B): the song's pattern rows
; around the one playing, 4 channels at a time (Left/Right: the next 4), from
; Main's channels $3F51-$3F60 ("NPRW", Main fetches the rows from the server).
;
; Screen: mode 1. BG3: the text (map $1000, the viewer's font at 0, again on
; a band at 191). BG1 (map $1400, tiles at $2000): the player's windows
; (radio_art.py's tiles from RT_FIRST); in the tracker, the narrow text's
; even columns (a font 4 pixels wide drawn for this program, tiles 32-95).
; BG2 (map $1800): the title line (the 8 x 8 font in 4bpp, tiles 96-286),
; scrolled a pixel at a time and cut to its place by window 1; in the
; tracker, the narrow text's odd columns, 4 pixels to the right.
;
; Build: build_player.sh (ca65/ld65 from cc65) -> ../bsx_player.bin (32 KiB,
; LoROM in PSRAM, as the viewer).

.p816
.smart -

; direct page (WRAM $0000), 16-bit words unless noted
held    = $00
newb    = $02
reptim  = $04
tmp     = $06
tmp2    = $08
ptr     = $0A               ; 3 bytes: a long pointer
nmiflag = $0E
bright  = $10
dirty   = $12               ; BG3's map goes to VRAM in the NMI
bdirty  = $14               ; BG1's bar rows go to VRAM in the NMI
rxch    = $16               ; the channel being received, 0: none
rxpos   = $18
rxgot   = $1A               ; its packet's first frame has come
rxp     = $1C               ; 3 bytes: its buffer
st      = $20
rxleft  = $22
done    = $24               ; the channel whose packet came whole, 0: none
sched   = $26               ; frames since the stations were asked for
bsel    = $28               ; the station picked (its place in the list)
gsel    = $2A               ; the one playing, $FFFF none, $FFFE on from before
bstate  = $2C               ; 0 off, 1 tuning, 2 on air, 3 no such track, 4 no MSU-1, 5 off the air
tsel    = $2E               ; the volume, 0-8
nst     = $30               ; stations in the list
mapo    = $32               ; text: where in MAP
pal     = $34               ; text: its palette bits
cnt     = $36
bar     = $38               ; the bars: this one * 2
base    = $3A               ; the bars: this cell's bottom, in pixels
haveS   = $3C               ; the stations have come
haveN   = $3E               ; Main's channel has answered
toff    = $40               ; the glyphs: 0 the font, BAND the font on a band
nowst   = $42               ; Main's state (0 off, 1 tuning, 2 playing)
rxwait  = $44               ; frames a packet has been waited for
tile    = $46
nleft   = $48               ; putsb: characters to go
look    = $4A               ; 0 the player, 1 the tracker
cgrp    = $4C               ; the tracker's channels asked for: 4 * cgrp + 1 on
haveR   = $4E               ; Main's rows have come since the tracker was shown
tdirty  = $50               ; the narrow maps go to VRAM in the NMI
ncol    = $52               ; nput: the narrow column (0-63)
nline   = $54               ; nput: the line's offset in NMAP (line * 64)
npal    = $56               ; nput: the palette bits
rrec    = $58               ; tlines: the line's record (from RBUF + 48)
cell    = $5A               ; tcell: the cell (from RBUF + 48)
rch     = $5C               ; the rows' song's channels
rgrp    = $5E               ; the group the rows are of
plshow  = $60               ; the station (its place) whose playlist came
haveP   = $62               ; a playlist has come
wantpl  = $64               ; the playlist is asked for next
plsched = $66               ; frames since the playlist was asked for
mqlen   = $68               ; the title line: its text's length ($FFFF: build it again)
mqo     = $6A               ; its first character shown
mqf     = $6C               ; its fine scroll (0-7 pixels)
mqt     = $6E               ; frames to its next pixel
mqdirty = $70               ; BG2's title row goes to VRAM in the NMI
lastsec = $72               ; the clock shown ($FFFF: draw it again)
lastst  = $74               ; the play state shown
lastvol = $76               ; the volume shown
lastlit = $78               ; the small labels lit or not
lastsel = $7A               ; the playlist's marked line (its map offset), $FFFF none
lastser = $7C               ; Main's song number seen last
plfirst = $7E               ; the playlist's first line shown (its place in PBUF)
kbps    = $80               ; the bit rate Main says
rowoff9 = $82               ; pv_bars: the cell row * 9 words
rowoff8 = $84               ; pv_bars: the cell row * 8 words
lastpx  = $86               ; the position shown
lastbtn = $88               ; the buttons shown pressed (bits)
ptdirty = $8A               ; the player's text to draw again
rxdst   = $8C               ; where the packet being received goes once it is checked
DISP    = $0400             ; 26 words: each bar's height in pixels (0-40)
PEAK    = $0440             ; 26 words: its peak (as the viewer: $0100-$03FF
PHOLD   = $0480             ; 26 words: frames its peak stays   are the BIOS's)
LVL     = $04C0             ; 26 words: the levels Main sent (0-32)
BTIM    = $0500             ; 4 words: frames each button shows pressed
MQBUF   = $0600             ; the title line's text
MQTMP   = $0680             ; a new one built here first

MAP     = $7E2000           ; BG3's map built in WRAM (32 x 28)
MAPBYTES = 32 * 28 * 2
BMAP    = $7E2800           ; BG1's map: the player's windows (32 x 28)
BMAPBYTES = 32 * 28 * 2
MQMAP   = $7E2F00           ; BG2's title row (32 words)
BMAP0   = $7EC000           ; the windows' map as radio_art.py made it (unpacked)
SBUF    = $7E8000           ; $3F42: the stations
NBUF    = $7E9000           ; $3F50: Main's (the song, its time, the bands)
RBUF    = $7EA000           ; $3F51 + the group: Main's rows around the one playing
PBUF    = $7EB000           ; $3F44 + a station's place: its playlist
RXBUF   = $7ED000           ; every packet comes here first: a late frame of the
                            ; channel before must not land in another's buffer
NMAP1   = $7E3000           ; BG1's rows 9-24: the narrow text's even columns
NMAP2   = $7E3400           ; BG2's rows 9-24: its odd columns
NMAPBYTES = 32 * 16 * 2
CH_ST   = $3F42
CH_NOW  = $3F50
CH_ROWS = $3F51             ; to $3F60: channels 1-4, 5-8, ...
CH_LIST = $3F44             ; to $3F4B: the stations' playlists
NFONT   = 32                ; the narrow font's first tile
MAXST   = 8

; BG3 map bits: priority (13) and palette (10-12)
P_TEXT  = $2000             ; 0: the windows' titles (light)
P_HEAD  = $2400             ; 1: LCD green
P_LCD   = $2400
P_BAND  = $2800             ; 2: white; the band (the font on a band) grey
P_SELT  = $2800
P_GREY  = $2C00             ; 3: grey
P_HELP  = $2C00
P_HI    = $1000             ; 4 without priority: the playing row's band, behind the rows
P_VG    = $3400             ; 5-7: the tracker's levels, green, yellow, red
P_VY    = $3800
P_VR    = $3C00
BAND    = 191
; BG1 and BG2 map bits for the narrow text: priority and 4bpp palettes 5-7
N_GREY  = $3400
N_WHITE = $3800
N_YEL   = $3C00

.include "art/radio_layout.inc"

.segment "CODE"

reset:
        sei
        clc
        xce                     ; native mode
        rep #$38
        .a16
        .i16
        ldx #$1FFF
        txs
        lda #$0000
        tcd
        sep #$20
        .a8
        lda #$80
        pha
        plb                     ; DB = $80 (this program, LoROM in PSRAM)

        lda #$8F
        sta $2100               ; forced blank
        stz $4200               ; no NMI, IRQ or joypad reading yet
        stz $420B
        stz $420C               ; HDMA off (a download may leave it on)
        ldx #$0000
@dp:    stz $00,x               ; the direct page
        inx
        cpx #$0100
        bne @dp
        ldx #$0000
@dw:    stz DISP,x              ; the bars', the buttons' and the title's words
        inx
        cpx #$0300
        bne @dw

        ; the PPU registers the BIOS may have set
        ldx #$2101
@clr1:  stz $00,x
        inx
        cpx #$210D
        bne @clr1
@clr2:  stz $00,x               ; scroll registers: written twice
        stz $00,x
        inx
        cpx #$2115
        bne @clr2
        ldx #$2123
@clr3:  stz $00,x
        inx
        cpx #$2134
        bne @clr3
        lda #$FF                ; BG1 and BG3 vertical scroll -1: tile row 0 on line 0
        sta $210E
        lda #$03
        sta $210E
        lda #$FF
        sta $2112
        lda #$03
        sta $2112
        lda #$FF                ; BG2: the same rows, 4 pixels to the right
        sta $2110
        lda #$03
        sta $2110
        lda #$FC
        sta $210F
        lda #$03
        sta $210F
        lda #$30
        sta $2123               ; BG2: window 1, shown only inside it (the title's line)
        lda #RT_MARQ_COL0 * 8
        sta $2126
        lda #RT_MARQ_COL1 * 8 + 7
        sta $2127
        lda #$02
        sta $212E               ; the window cuts BG2 on the main screen
        lda #$09
        sta $2105               ; mode 1: BG1 4bpp (the bars), BG3 2bpp (text) on top
        lda #$14
        sta $2107               ; BG1 map at VRAM word $1400, 32x32
        lda #$18
        sta $2108               ; BG2 map at VRAM word $1800, 32x32
        lda #$10
        sta $2109               ; BG3 map at VRAM word $1000, 32x32
        lda #$22
        sta $210B               ; BG1 and BG2 tiles at word $2000
        stz $210C               ; BG3 tiles at word 0
        lda #$07
        sta $212C               ; BG1, BG2 and BG3
        lda #$30
        sta $2130               ; no colour maths
        lda #$E0
        sta $2132
        lda #$80
        sta $2115               ; VRAM: word steps after $2119

        ; the font: 1 bit per pixel into 2bpp tiles 0-190 (plane 1 empty),
        ; again as 191-381 on a band (plane 1 full: the band colour 2, the
        ; letters 3)
        ldx #$0000
        stx $2116
@font:  lda font,x
        sta $2118
        stz $2119
        inx
        cpx #191 * 8
        bne @font
        ldx #$0000
@fontb: lda font,x
        sta $2118
        lda #$FF
        sta $2119
        inx
        cpx #191 * 8
        bne @fontb

        ; BG1/BG2's tiles 0-31 empty (tile 0: nothing)
        ldx #$2000
        stx $2116
        ldx #32 * 16
@bt:    stz $2118
        stz $2119
        dex
        bne @bt

        ; the narrow font after them (tile 32 on, word $2200)
        ldx #$2200
        stx $2116
        ldx #$0000              ; X: the glyph * 2
@nf:    stz $2118               ; row 0 empty
        stz $2119
        rep #$20
        .a16
        lda font4,x
        asl a                   ; the top row in bits 15-13
        sta tmp
        ldy #$0005
@nr:    lda tmp
        xba
        and #$00E0              ; this row in bits 7-5: plane 0
        sep #$20
        .a8
        sta $2118
        stz $2119
        rep #$20
        .a16
        lda tmp
        asl a
        asl a
        asl a
        sta tmp
        dey
        bne @nr
        sep #$20
        .a8
        ldy #10                 ; rows 6-7, then planes 2 and 3
@nz:    stz $2118
        stz $2119
        dey
        bne @nz
        inx
        inx
        cpx #64 * 2
        bne @nf

        ; the 8 x 8 font again in 4bpp for the title line: tiles 96-286 (word
        ; $2600), colour 2 (plane 1) of palette 2
        ldx #$2600
        stx $2116
        ldx #$0000
@tf:    ldy #$0008
@tr:    stz $2118
        lda font,x
        sta $2119
        inx
        dey
        bne @tr
        ldy #$0008
@tz:    stz $2118
        stz $2119
        dey
        bne @tz
        cpx #191 * 8
        bne @tf

        ; the radio's tiles (radio_art.py) from tile RT_FIRST
        ldx #$2000 + RT_FIRST * 16
        stx $2116
        ldx #$1801
        stx $4300
        ldx #.loword(radio_tiles)
        stx $4302
        lda #^radio_tiles
        sta $4304
        ldx #RT_TILES * 32
        stx $4305
        lda #$01
        sta $420B

        ; BG1's and BG2's maps empty
        ldx #$1400
        stx $2116
        ldx #32 * 32 * 2
@z1:    stz $2118
        stz $2119
        dex
        bne @z1

        ; the colours: BG3's (0-31), the radio's palettes 2 and 3 (32-63),
        ; then 64-127 (the tracker's narrow text at 80-127)
        stz $2121
        ldx #$0000
@cg:    lda colours,x
        sta $2122
        inx
        cpx #32 * 2
        bne @cg
        ldx #$0000
@cg2:   lda rt_pal2,x
        sta $2122
        inx
        cpx #32 * 2             ; (rt_pal3 follows rt_pal2)
        bne @cg2
        ldx #$0000
@cg3:   lda colours2,x
        sta $2122
        inx
        cpx #64 * 2
        bne @cg3

        rep #$20
        .a16
        ; the maps in WRAM: BG3 empty, BG1's bar rows empty
        ldx #$0000
        lda #P_TEXT
@m3:    sta f:MAP,x
        inx
        inx
        cpx #MAPBYTES
        bne @m3
        jsr unmap               ; BG1: the player's windows
        ldx #$0000
@mb:    lda f:BMAP0,x
        sta f:BMAP,x
        inx
        inx
        cpx #BMAPBYTES
        bne @mb
        lda #$0001
        sta bdirty

        lda #$FFFF              ; buttons held when it starts (A or B from the
        sta held                ; download) count only once let go
        sta gsel
        lda #$0006
        sta tsel
        jsr msucheck
        bcc @m
        lda #$0004              ; no MSU-1
        sta bstate
        bra @t
@m:     sep #$20
        .a8
        lda $2000
        and #$10                ; playing: left on from before
        rep #$20
        .a16
        beq @t
        lda #$0002
        sta bstate
        lda #$FFFE
        sta gsel
@t:     jsr pv_init
        lda #CH_ST              ; the stations first
        ldx #.loword(SBUF)
        jsr tune
        lda #$000F
        sta bright
        sep #$20
        .a8
        lda #$81
        sta $4200               ; NMI and the joypad's reading on

main:   lda nmiflag
        beq main
        stz nmiflag
        jsr rxpoll
        jsr frame
        bra main

; frame: once a frame, after the NMI (A 8)
.a8
.i16
frame:
@j:     lda $4212
        and #$01
        bne @j                  ; until the joypad has been read
        rep #$20
        .a16
        lda $4218
        tax
        eor held
        sta tmp
        txa
        and tmp
        sta newb                ; pressed this frame
        stx held
        lda newb
        and #$9000              ; B or Start: the town (the radio plays on)
        beq @p
        jmp leave
@p:     lda newb
        and #$2000              ; Select: the other look
        beq @q
        jsr toggle
@q:     jsr packets
        jsr radiokeys
        lda look
        bne @nb
        jsr pv_frame            ; the player's clock, bars, title line
@nb:    sep #$20
        .a8
        rts

; leave: back to the town (the BIOS's warm boot), as the viewer leaves
.a16
leave:
        sep #$30
        .a8
        .i8
        sei
        lda #$8F
        sta $2100
        stz $4200
        stz $420C
        stz $420B
        stz $218E               ; stream 2 off (channel 0)
        stz $218F
        lda #$FF
        sta f:$C00000
        jml $105C3C

; packets: a packet come whole drawn, the next one asked for. The player:
; Main's channel again and again, the stations every 2 s (and until they
; have come), the playlist when it is wanted (a new song, another station)
; and every 5 s. The tracker: its rows. One that does not come in 1.5 s is
; given up (an older Main or server has no such channel).
.a16
.i16
packets:
        lda done
        beq @sch
        jsr rxtake
        bcc @t
        jmp @d                  ; not the channel's: dropped
@t:     lda done
        cmp #CH_ST
        bne @n
        jsr gotstations
        bra @d
@n:     cmp #CH_NOW
        bne @r
        jsr gotnow
        bra @d
@r:     cmp #CH_ROWS            ; $3F51-$3F60: Main's rows
        bcc @l
        cmp #CH_ROWS + 16
        bcs @d
        jsr gotrows
        bra @d
@l:     cmp #CH_LIST            ; $3F44-$3F4B: a playlist
        bcc @d
        cmp #CH_LIST + MAXST
        bcs @d
        jsr gotlist
@d:     stz done
@sch:   inc sched
        inc plsched
        lda rxch
        beq @next
        inc rxwait
        lda rxwait
        cmp #90
        bcs @next
        rts
@next:  stz rxwait
        lda look
        beq @pl
        lda cgrp                ; the tracker: its rows, again and again
        clc
        adc #CH_ROWS
        ldx #.loword(RBUF)
        jmp tune
@pl:    lda haveS
        beq @s
        lda sched
        cmp #120
        bcc @pp
@s:     stz sched
        lda #CH_ST
        ldx #.loword(SBUF)
        jmp tune
@pp:    lda wantpl
        bne @pq
        lda plsched
        cmp #300
        bcc @nw
@pq:    jsr plplace
        cmp nst
        bcs @nw
        stz wantpl
        stz plsched
        clc
        adc #CH_LIST
        ldx #.loword(PBUF)
        jmp tune
@nw:    lda #CH_NOW
        ldx #.loword(NBUF)
        jmp tune

; rxtake: the packet received (RXBUF) to its buffer when it is the
; channel's ("NP" and the channel's two letters); carry set: not (A 16)
rxtake: lda f:RXBUF
        cmp #$504E              ; "NP"
        bne @no
        lda done
        ldy #$4152              ; "RA": the stations
        cmp #CH_ST
        beq @k
        ldy #$5052              ; "RP": Main's
        cmp #CH_NOW
        beq @k
        ldy #$4C52              ; "RL": a playlist ($3F44-$3F4B)
        cmp #CH_ROWS
        bcc @k
        ldy #$5752              ; "RW": the tracker's rows
@k:     tya
        cmp f:RXBUF + 2
        bne @no
        lda rxdst
        sta ptr
        sep #$20
        .a8
        lda #$7E
        sta ptr + 2
        rep #$20
        .a16
        ldy #$0000
@c:     tyx
        lda f:RXBUF,x
        sta [ptr],y
        iny
        iny
        cpy rxpos
        bcc @c
        clc
        rts
@no:    sec
        rts

; tune: receive channel A, for the buffer at X (bank $7E) (A 16)
.a16
tune:   sta rxch
        stx rxdst
        ldx #.loword(RXBUF)
        stx rxp
        stz rxpos
        stz rxgot
        sep #$20
        .a8
        lda #$7E
        sta rxp + 2
        lda rxch
        sta $218E
        lda rxch + 1
        sta $218F               ; the channel (the queue starts empty)
        lda #$01
        sta $2191               ; status and data on
        sta $2192
        rep #$20
        .a16
        rts

; rxpoll: the frames waiting on stream 2 into the buffer; the packet whole:
; done = its channel (A 8; keeps X and Y)
.a8
.i16
rxpoll:
        lda rxch
        ora rxch + 1
        bne @go
        rts
@go:    lda $2190               ; frames waiting
        bne @f0
        rts
@f0:    sta rxleft
        stz rxleft + 1
        phx
        phy
@frame: lda $2191               ; this frame's status
        sta st
        and #$10
        beq @mid
        ldy #$0000              ; a packet's first frame
        sty rxpos
        lda #$01
        sta rxgot
@mid:   lda rxgot
        bne @g1
        jmp @skip
@g1:    ldy rxpos
        cpy #$0FE0              ; (the buffers are 4 KB apart)
        bcc @g2
        jmp @skip
@g2:    .repeat 22
        lda $2192
        sta [rxp],y
        iny
        .endrepeat
        sty rxpos
        jmp @end
@skip:  ldx #22
@s1:    lda $2192
        dex
        bne @s1
@end:   lda st
        bmi @whole              ; bit 7: the packet's last frame
        dec rxleft
        beq @out
        jmp @frame
@out:   ply
        plx
        rts
@whole: lda rxgot
        beq @out
        rep #$20
        .a16
        lda rxch
        sta done
        stz rxch
        sep #$20
        .a8
        bra @out

; gotstations: the stations' packet ("NPRA") (A 16)
.a16
.i16
gotstations:
        lda f:SBUF
        cmp #$504E              ; "NP"
        bne @x
        lda f:SBUF + 2
        cmp #$4152              ; "RA"
        bne @x
        lda f:SBUF + 4
        and #$00FF
        cmp #MAXST + 1
        bcc @n
        lda #MAXST
@n:     sta nst
        lda haveS
        bne @h
        lda #$0001              ; the first time: the playlist too
        sta wantpl
@h:     lda #$0001
        sta haveS
        lda bsel                ; the one picked stays in the list
        cmp nst
        bcc @r
        stz bsel
@r:     jsr fromkey
        lda #$0001
        sta ptdirty
        jsr mqupdate
@x:     rts

; gotnow: Main's packet ("NPRP"): the levels (26 bands, or an older Main's
; 16 spread over them), the bit rate, a new song (A 16)
.a16
.i16
gotnow:
        lda f:NBUF
        cmp #$504E              ; "NP"
        bne @x
        lda f:NBUF + 2
        cmp #$5052              ; "RP"
        bne @x
        lda #$0001
        sta haveN
        lda f:NBUF + 5
        and #$00FF
        sta nowst
        lda f:NBUF + 16
        and #$0002              ; bit 1: the fields after byte 94
        beq @old
        ldy #$0000
@l:     tyx
        lda f:NBUF + 98,x
        jsr lvset
        iny
        cpy #26
        bne @l
        lda f:NBUF + 94
        bra @kb
@old:   ldy #$0000
@l2:    lda map16,y
        and #$00FF
        tax
        lda f:NBUF + 18,x
        jsr lvset
        iny
        cpy #26
        bne @l2
        lda #$0000
@kb:    cmp kbps
        beq @s
        sta kbps
        lda #$0001
        sta ptdirty
@s:     lda f:NBUF + 6          ; a new song: its playlist again (the one playing moved)
        cmp lastser
        beq @st
        sta lastser
        lda #$0001
        sta wantpl
@st:    jsr fromkey
        jsr mqupdate
@x:     rts

; lvset: the level A (a byte, 0-32) of bar Y (A 16)
lvset:  and #$00FF
        cmp #33
        bcc @a
        lda #32
@a:     pha
        tya
        asl a
        tax
        pla
        sta LVL,x
        rts

; gotlist: a station's playlist ("NPRL") (A 16)
gotlist:
        lda f:PBUF
        cmp #$504E              ; "NP"
        bne @x
        lda f:PBUF + 2
        cmp #$4C52              ; "RL"
        bne @x
        lda done
        sec
        sbc #CH_LIST
        sta plshow              ; whose it is
        lda #$0001
        sta haveP
        sta ptdirty
@x:     rts

; fromkey: the radio was on from before: the station Main plays, by its id,
; is the one playing and picked (A 16)
fromkey:
        lda gsel
        cmp #$FFFE
        bne @x
        lda haveS
        beq @x
        lda haveN
        beq @x
        lda f:NBUF + 4
        and #$00FF
        sta tmp
        stz cnt
@f:     lda cnt
        cmp nst
        bcs @x
        xba
        lsr a                   ; * 128
        clc
        adc #16
        tax
        lda f:SBUF,x
        and #$00FF
        cmp tmp
        beq @y
        inc cnt
        bra @f
@y:     lda cnt
        sta gsel
        sta bsel
        lda #$0001
        sta wantpl
        sta ptdirty
@x:     rts

; msucheck: carry clear when the MSU-1 answers "S-MSU1" (A 16)
.a16
msucheck:
        sep #$20
        .a8
        ldx #$0000
@c:     lda $2002,x
        cmp s_msu,x
        bne @no
        inx
        cpx #6
        bne @c
        rep #$21
        .a16
        rts
@no:    rep #$20
        .a16
        sec
        rts

; srec: X = the picked station's record in SBUF, carry set: none (A 16)
srec:   lda bsel
        cmp nst
        bcs @no
        xba                     ; * 256
        lsr a                   ; * 128
        clc
        adc #16
        tax
        clc
        rts
@no:    sec
        rts

; grec: X = the playing station's record, carry set: none or not known (A 16)
grec:   lda gsel
        cmp nst
        bcs @no
        xba
        lsr a
        clc
        adc #16
        tax
        clc
        rts
@no:    sec
        rts

; repkeys: the direction and shoulder buttons with a repeat (A 16): pressed
; now, or held (the first repeat after 18 frames, then every 4)
.a16
repkeys:
        lda newb
        and #$0F30              ; Up, Down, Left, Right, L, R
        bne @fresh
        lda held
        and #$0F30
        bne @rep
        lda #$0000
        rts
@rep:   dec reptim
        beq @again
        lda #$0000
        rts
@again: lda #4
        sta reptim
        lda held
        and #$0F30
        rts
@fresh: lda #18
        sta reptim
        lda newb
        and #$0F30
        rts

; radiokeys: the MSU-1 and the buttons (A 16). The player: A plays the
; station picked, X stops, Left/Right the station before or after (on the
; air at once when the radio plays), L/R the volume. The tracker:
; Left/Right its channels, L/R the volume.
.a16
.i16
radiokeys:
        lda bstate              ; tuning: until the MSU-1 has the track
        cmp #$0001
        bne @k
        sep #$20
        .a8
        lda $2000
        bit #$40
        bne @k8                 ; still mounting
        bit #$08
        beq @ok
        rep #$20
        .a16
        lda #$0003              ; no such track
        sta bstate
        jmp @draw
@ok:    .a8
        ldx tsel
        lda volt,x
        sta $2006
        lda #$03                ; play, repeat
        sta $2007
        rep #$20
        .a16
        lda #$0002
        sta bstate
        jmp @draw
@k8:    rep #$20
        .a16
@k:     lda bstate
        cmp #$0004
        bne @k1
        jmp @b2                 ; no MSU-1: no A or X, the stations and the volume still
@k1:    lda newb
        and #$0080              ; A: the station picked
        beq @b1
        lda #1
        jsr press
        jsr playsel
        jmp @draw
@b1:    lda newb
        and #$0040              ; X: stop
        beq @b2
        lda #2
        jsr press
        sep #$20
        .a8
        stz $2007
        rep #$20
        .a16
        stz bstate
        lda #$FFFF
        sta gsel
        jmp @draw
@b2:    jsr repkeys
        bne @b3
        rts
@b3:    sta tmp
        lda look
        beq @b4
        lda tmp                 ; the tracker: Left/Right the channels, L/R the volume
        and #$0200
        beq @tr
        lda cgrp
        beq @tr
        dec cgrp
@tr:    lda tmp
        and #$0100
        beq @tl
        lda cgrp
        inc a
        asl a
        asl a
        cmp rch
        bcs @tl
        inc cgrp
@tl:    lda tmp
        and #$0030
        sta tmp
        bra @d
@b4:    lda tmp                 ; the player: Left/Right the station before, after
        and #$0200
        beq @r1
        lda #0
        jsr press
        jsr stprev
@r1:    lda tmp
        and #$0100
        beq @r2
        lda #3
        jsr press
        jsr stnext
@r2:    lda tmp
        and #$0030              ; L and R: the volume
        sta tmp
@d:     lda tmp
        and #$0220              ; Left, L: softer
        beq @v1
        lda tsel
        beq @v1
        dec tsel
@v1:    lda tmp
        and #$0110              ; Right, R: louder
        beq @v2
        lda tsel
        cmp #$0008
        beq @v2
        inc tsel
@v2:    lda tmp
        and #$0330
        beq @draw
        lda bstate
        cmp #$0002
        bne @draw
        sep #$20
        .a8
        ldx tsel
        lda volt,x
        sta $2006
        rep #$20
        .a16
@draw:  jmp redraw

; playsel: the station picked on the air (A 16)
playsel:
        jsr srec
        bcc @a1
        rts
@a1:    lda f:SBUF + 1,x
        and #$00FF
        cmp #$0002
        bne @a2
        lda #$0005              ; off the air now
        sta bstate
        rts
@a2:    lda f:SBUF,x            ; its id
        sep #$20
        .a8
        sta $2004
        lda #$F0
        sta $2005               ; track $F0xx: Main streams the station
        rep #$20
        .a16
        lda bsel
        sta gsel
        lda #$0001
        sta bstate
        sta wantpl
        rts

; stprev, stnext: the station before or after the one picked (round), on
; the air at once when the radio plays (A 16)
stprev: lda nst
        beq @x
        lda bsel
        bne @d
        lda nst
@d:     dec a
        sta bsel
        jmp stgo
@x:     rts
stnext: lda nst
        beq @x
        lda bsel
        inc a
        cmp nst
        bcc @s
        lda #$0000
@s:     sta bsel
        jmp stgo
@x:     rts
stgo:   lda #$0001
        sta wantpl
        sta ptdirty
        lda bstate
        cmp #$0001
        beq @p
        cmp #$0002
        bne @x
@p:     jmp playsel
@x:     rts

; press: button A (0 previous, 1 play, 2 stop, 3 next) shows pressed a moment
press:  asl a
        tax
        lda #10
        sta BTIM,x
        rts

volt:   .byte 0, 32, 64, 96, 128, 160, 192, 224, 255

;;;; the player (its windows: radio_art.py)

; unmap: the windows' map (radio_map: runs of a count byte and a word, a 0
; count ends them) into BMAP0 (A 16)
.a16
.i16
unmap:  ldx #$0000              ; X: in radio_map
        ldy #$0000              ; Y: in BMAP0
@r:     lda radio_map,x
        and #$00FF
        beq @x
        sta cnt
        lda radio_map + 1,x
        sta tmp
        inx
        inx
        inx
        phx
        tyx
@w:     lda tmp
        sta f:BMAP0,x
        inx
        inx
        dec cnt
        bne @w
        txy
        plx
        bra @r
@x:     rts

; pv_init: the player drawn whole again (A 16)
.a16
.i16
pv_init:
        lda #$FFFF
        sta lastsec
        sta lastst
        sta lastvol
        sta lastlit
        sta lastsel
        sta lastpx
        sta lastbtn
        sta mqlen
        lda #$0001
        sta ptdirty
        jmp mqupdate

; pv_frame: the player's parts that change, into BG1's map; its text when
; asked for and the last one has gone to VRAM (A 16)
pv_frame:
        jsr pv_bars
        jsr pv_clock
        jsr pv_pos
        jsr pv_vol
        jsr pv_buttons
        jsr pv_labels
        jsr pv_sel
        jsr pv_marquee
        lda #$0001
        sta bdirty
        lda ptdirty
        beq @x
        lda dirty
        and #$00FF
        bne @x
        stz ptdirty
        jsr render_p
@x:     rts

; onair: carry set when a station plays and Main knows its song (A 16)
onair:  lda bstate
        cmp #$0002
        bne @no
        lda haveN
        beq @no
        lda nowst
        cmp #$0002
        bne @no
        sec
        rts
@no:    clc
        rts

; pv_bars: the analyzer's 26 bars (up at once, down 2 pixels a frame; the
; peaks hold 24 frames and then fall a pixel a frame), into BG1's map
pv_bars:
        ldx #$0000              ; X = the bar * 2
@b:     lda LVL,x
        sta tmp
        asl a
        asl a
        clc
        adc tmp                 ; * 5
        lsr a
        lsr a                   ; / 4: 0-40 pixels
        cmp DISP,x
        bcc @fall
        sta DISP,x              ; up at once
        bra @pk
@fall:  lda DISP,x
        sec
        sbc #$0002
        bcs @f1
        lda #$0000
@f1:    sta DISP,x
@pk:    lda DISP,x
        cmp PEAK,x
        bcc @pf
        sta PEAK,x              ; a new peak: held
        lda #24
        sta PHOLD,x
        bra @nx
@pf:    lda PHOLD,x
        beq @pd
        dec a
        sta PHOLD,x
        bra @nx
@pd:    lda PEAK,x
        beq @nx
        dec a
        sta PEAK,x
@nx:    inx
        inx
        cpx #RT_SPEC_BARS * 2
        bne @b

        stz bar                 ; the cells: bar b in column RT_SPEC_COL + b, from the bottom
@m:     ldx bar
        lda DISP,x
        sta cnt
        lda PEAK,x
        sta tmp
        lda bar
        clc
        adc #((RT_SPEC_ROW + RT_SPEC_ROWS - 1) * 32 + RT_SPEC_COL) * 2
        sta mapo
        stz base
        stz rowoff9
        stz rowoff8
@c:     lda cnt
        sec
        sbc base                ; the bar's pixels in this cell
        beq @e
        bcc @e
        cmp #9
        bcc @f
        lda #8
@f:     asl a
        clc
        adc rowoff9
        tax
        lda rt_bar,x
        bra @put
@e:     lda tmp                 ; empty: the peak's line when it lies here
        sec
        sbc base
        beq @z
        bcc @z
        cmp #9
        bcs @z
        dec a
        asl a
        clc
        adc rowoff8
        tax
        lda rt_peak,x
        bra @put
@z:     ldx rowoff9
        lda rt_bar,x
@put:   ldx mapo
        sta f:BMAP,x
        lda mapo
        sec
        sbc #64
        sta mapo
        lda rowoff9
        clc
        adc #18
        sta rowoff9
        lda rowoff8
        clc
        adc #16
        sta rowoff8
        lda base
        clc
        adc #8
        sta base
        cmp #RT_SPEC_ROWS * 8
        bne @c
        lda bar
        clc
        adc #2
        sta bar
        cmp #RT_SPEC_BARS * 2
        beq @done
        jmp @m
@done:  rts

; pv_clock: the play state and the time (seconds into the song) when they
; change; "--:--" when nothing plays
pv_clock:
        jsr onair
        bcc @np
        lda #$0001              ; the play icon, the time
        sta tmp2
        lda f:NBUF + 90
        bra @s
@np:    lda #$0002              ; stopped: the stop icon
        sta tmp2
        lda bstate
        cmp #$0001
        bne @d
        stz tmp2                ; tuning: none
@d:     lda #$FFFE              ; dashes
@s:     cmp lastsec
        bne @draw
        lda tmp2
        cmp lastst
        bne @draw2
        rts
@draw:  sta lastsec
@draw2: lda tmp2
        sta lastst
        asl a
        asl a                   ; its 2 tiles
        tax
        lda rt_state,x
        sta f:BMAP + (RT_TIME_ROW * 32 + RT_TIME_ICON_COL) * 2
        lda rt_state + 2,x
        sta f:BMAP + ((RT_TIME_ROW + 1) * 32 + RT_TIME_ICON_COL) * 2
        lda lastsec
        cmp #$FFFE
        bne @num
        lda #11
        ldx #RT_TIME_M1 * 2
        jsr pvdig
        lda #11
        ldx #RT_TIME_M2 * 2
        jsr pvdig
        lda #11
        ldx #RT_TIME_S1 * 2
        jsr pvdig
        lda #11
        ldx #RT_TIME_S2 * 2
        jsr pvdig
        ldx #4                  ; the colon dark
        bra @col
@num:   jsr div60               ; A minutes, Y seconds
        phy
        jsr split10
        phy
        ldx #RT_TIME_M1 * 2
        jsr pvdig
        pla
        ldx #RT_TIME_M2 * 2
        jsr pvdig
        pla
        jsr split10
        phy
        ldx #RT_TIME_S1 * 2
        jsr pvdig
        pla
        ldx #RT_TIME_S2 * 2
        jsr pvdig
        ldx #0                  ; the colon lit
@col:   lda rt_colon,x
        sta f:BMAP + (RT_TIME_ROW * 32 + RT_TIME_COLON) * 2
        lda rt_colon + 2,x
        sta f:BMAP + ((RT_TIME_ROW + 1) * 32 + RT_TIME_COLON) * 2
        rts

; pvdig: the clock's digit A (0-9, 10 blank, 11 minus) at column X / 2
pvdig:  stx tile
        asl a
        asl a
        asl a                   ; 4 tiles: 8 bytes
        tax
        lda rt_digits,x
        pha
        lda rt_digits + 2,x
        pha
        lda rt_digits + 4,x
        pha
        lda rt_digits + 6,x
        pha
        lda tile
        clc
        adc #(RT_TIME_ROW + 1) * 64 + 2
        tax
        pla
        sta f:BMAP,x            ; bottom right
        pla
        sta f:BMAP - 2,x        ; bottom left
        txa
        sec
        sbc #64
        tax
        pla
        sta f:BMAP,x            ; top right
        pla
        sta f:BMAP - 2,x        ; top left
        rts

; div60: the seconds A as minutes (A, at most 99) and seconds (Y)
div60:  sep #$20
        .a8
        sta $4204
        xba
        sta $4205
        lda #60
        sta $4206
        rep #$20
        .a16
        nop
        nop
        nop
        nop
        nop
        nop
        nop
        nop
        ldy $4216
        lda $4214
        cmp #100
        bcc @x
        lda #99
@x:     rts

; split10: A (0-99) as tens (A) and ones (Y)
split10:
        sep #$20
        .a8
        sta $4204
        stz $4205
        lda #10
        sta $4206
        rep #$20
        .a16
        nop
        nop
        nop
        nop
        nop
        nop
        nop
        nop
        ldy $4216
        lda $4214
        rts

; pv_pos: the position: the groove filled to where the song is, the knob
; there (Main's place 0-255 as 0-223 pixels)
pv_pos: stz tmp
        jsr onair
        bcc @p
        lda f:NBUF + 16
        and #$0002
        beq @p
        lda f:NBUF + 96
        and #$00FF
        sta tmp
        lsr a
        lsr a
        lsr a
        eor #$FFFF
        sec
        adc tmp                 ; - / 8: * 7 / 8
        sta tmp
@p:     lda tmp
        cmp lastpx
        bne @d
        rts
@d:     sta lastpx
        ldx #(RT_POS_ROW * 32 + RT_POS_COL) * 2
        stz cnt                 ; the cell's first pixel
@c:     lda lastpx
        sec
        sbc cnt
        bcc @empty              ; before this cell
        cmp #8
        bcs @full               ; past it
        asl a
        phx
        tax
        lda rt_posknob,x
        plx
        bra @put
@empty: lda rt_posfill
        bra @put
@full:  lda rt_posfill + 16
@put:   sta f:BMAP,x
        inx
        inx
        lda cnt
        clc
        adc #8
        sta cnt
        cmp #RT_POS_CELLS * 8
        bne @c
        rts

; pv_vol: the volume's blocks
pv_vol: lda tsel
        cmp lastvol
        bne @d
        rts
@d:     sta lastvol
        ldx #(RT_VOL_ROW * 32 + RT_VOL_COL) * 2
        ldy #$0000
@b:     lda rt_vol              ; dark
        cpy tsel
        bcs @p
        lda rt_vol + 2          ; lit
@p:     sta f:BMAP,x
        inx
        inx
        iny
        cpy #RT_VOL_BLOCKS
        bne @b
        rts

; pv_buttons: a button pressed shows so for 10 frames
pv_buttons:
        stz tmp
        ldx #$0006              ; X = the button * 2, from the last
@t:     asl tmp
        lda BTIM,x
        beq @n
        dec a
        sta BTIM,x
        beq @n
        inc tmp
@n:     dex
        dex
        bpl @t
        lda tmp
        cmp lastbtn
        bne @d
        rts
@d:     sta lastbtn
        stz cnt                 ; the button * 2
@b:     lda cnt
        lsr a
        tay
        lda lastbtn
@sh:    cpy #$0000
        beq @g
        lsr a
        dey
        bra @sh
@g:     and #$0001
        sta tmp2                ; 1: pressed
        lda cnt
        clc
        adc tmp2
        asl a
        asl a
        asl a                   ; (button * 2 + pressed) * 4 tiles
        tay
        ldx cnt
        lda btncol,x
        tax
        lda rt_buttons,y
        sta f:BMAP,x
        lda rt_buttons + 2,y
        sta f:BMAP + 2,x
        lda rt_buttons + 4,y
        sta f:BMAP + 64,x
        lda rt_buttons + 6,y
        sta f:BMAP + 66,x
        lda cnt
        clc
        adc #2
        sta cnt
        cmp #8
        bne @b
        rts
btncol: .word (RT_BTN_ROW * 32 + RT_BTN_PREV) * 2, (RT_BTN_ROW * 32 + RT_BTN_PLAY) * 2
        .word (RT_BTN_ROW * 32 + RT_BTN_STOP) * 2, (RT_BTN_ROW * 32 + RT_BTN_NEXT) * 2

; pv_labels: the small labels (kbps, kHz, stereo) lit while a song plays
pv_labels:
        jsr onair
        lda #$0000
        rol a
        cmp lastlit
        bne @d
        rts
@d:     sta lastlit
        pha
        lda #$0001              ; the numbers beside them too
        sta ptdirty
        pla
        xba
        lsr a
        lsr a                   ; * 64 bytes: the lit row
        clc
        adc #RT_INFO_COL * 2
        tay
        ldx #(RT_INFO_ROW * 32 + RT_INFO_COL) * 2
@c:     lda rt_labels,y
        sta f:BMAP,x
        inx
        inx
        iny
        iny
        cpx #(RT_INFO_ROW * 32 + 32) * 2
        bne @c
        rts

; pv_sel: the playlist's line playing marked (BG1), the one before as the
; window's map again
pv_sel: lda #$FFFF
        sta tmp
        lda haveP
        beq @c
        jsr plplace
        cmp plshow
        bne @c
        lda f:PBUF + 6
        and #$00FF
        cmp #$00FF
        beq @c
        sec
        sbc plfirst
        bcc @c
        cmp #RT_LIST_LINES
        bcs @c
        clc
        adc #RT_LIST_ROW
        xba
        lsr a
        lsr a                   ; its row * 64
        sta tmp
@c:     lda tmp
        cmp lastsel
        bne @d
        rts
@d:     lda lastsel
        cmp #$FFFF
        beq @n
        tax
        ldy #32
@o:     lda f:BMAP0,x
        sta f:BMAP,x
        inx
        inx
        dey
        bne @o
@n:     lda tmp
        sta lastsel
        cmp #$FFFF
        beq @x
        tax
        ldy #$0000
@s:     lda rt_sel,y
        sta f:BMAP,x
        inx
        inx
        iny
        iny
        cpy #64
        bne @s
@x:     rts

; pv_marquee: the title line a pixel on every other frame when it is longer
; than its place (a character on: its row again)
pv_marquee:
        lda mqlen
        cmp #RT_MARQ_COL1 - RT_MARQ_COL0 + 2
        bcc @x
        dec mqt
        bne @x
        lda #2
        sta mqt
        inc mqf
        lda mqf
        cmp #8
        bne @x
        stz mqf
        inc mqo
        lda mqo
        cmp mqlen
        bcc @r
        stz mqo
@r:     jmp mqrow
@x:     rts

; mqrow: BG2's title row from MQBUF: the text from mqo round and round when
; it runs, else the text and spaces
MQCELLS = RT_MARQ_COL1 - RT_MARQ_COL0 + 2
mqrow:  ldy #$0000              ; Y: the cell
        ldx mqo                 ; X: the character
@c:     lda mqlen
        cmp #MQCELLS
        bcs @sc
        cpy mqlen
        bcs @sp
        lda MQBUF,y
        bra @g
@sp:    lda #$0020
        bra @g
@sc:    lda MQBUF,x
        inx
        cpx mqlen
        bcc @g
        ldx #$0000
@g:     jsr mqglyph
        phx
        pha
        tya
        clc
        adc #RT_MARQ_COL0
        asl a
        tax
        pla
        sta f:MQMAP,x
        plx
        iny
        cpy #MQCELLS
        bne @c
        lda #$0001
        sta mqdirty
        rts

; mqglyph: the character A as a tile of the title font (96 on) on BG2:
; palette 2, priority
mqglyph:
        and #$00FF
        cmp #$20
        bcc @sp
        cmp #$7F
        bcc @asc
        cmp #$A0
        bcc @sp
        sec
        sbc #$41
        bra @t
@asc:   sec
        sbc #$20
        bra @t
@sp:    lda #$0000
@t:     clc
        adc #96 | $2800
        rts

; mqupdate: the title line's text for now (Main's title and artist while a
; song plays, the station's from $3F42 without Main's clock, else what goes
; on); a new text starts from its beginning (A 16)
mqupdate:
        lda look
        beq @go
        rts
@go:    stz nleft               ; the length built in MQTMP
        lda haveS
        bne @s
        lda #.loword(s_waitst)
        jmp @msg
@s:     lda bstate
        cmp #$0004
        bne @s1
        lda #.loword(s_nomsu2)
        jmp @msg
@s1:    cmp #$0003
        bne @s2
        lda #.loword(s_miss2)
        jmp @msg
@s2:    cmp #$0005
        bne @s3
        lda #.loword(s_offair2)
        jmp @msg
@s3:    cmp #$0001
        bne @s4
        lda #.loword(s_tuning)
        jmp @msg
@s4:    cmp #$0002
        beq @play
        lda #.loword(s_stopped)
        jmp @msg
@play:  jsr onair
        bcc @live
        lda #.loword(NBUF + 34) ; Main's title and artist
        ldx #28
        jsr mqadd7e
        lda #.loword(NBUF + 62)
        jsr mqartist
        jmp @done
@live:  jsr grec
        bcs @tun
        txa
        clc
        adc #.loword(SBUF) + 32 ; the station's title and artist
        pha
        ldx #28
        jsr mqadd7e
        pla
        clc
        adc #28
        jsr mqartist
        jmp @done
@tun:   lda #.loword(s_tuning)
@msg:   jsr mqaddrom
@done:  lda nleft
        cmp #MQCELLS
        bcc @cmp
        lda #.loword(s_gap)     ; a gap before it starts again
        jsr mqaddrom
@cmp:   lda nleft
        cmp mqlen
        bne @new
        ldx #$0000
@k:     cpx nleft
        beq @same
        lda MQTMP,x
        eor MQBUF,x
        and #$00FF
        bne @new
        inx
        bra @k
@same:  rts
@new:   ldx #$0000
@cp:    lda MQTMP,x
        sta MQBUF,x
        inx
        inx
        cpx #$0080
        bcc @cp
        lda nleft
        sta mqlen
        stz mqo
        stz mqf
        lda #2
        sta mqt
        jmp mqrow

; mqadd7e: X characters at A (bank $7E) to MQTMP, the spaces at their end
; left out (A 16)
mqadd7e:
        sta ptr
        stx tile
        sep #$20
        .a8
        lda #$7E
        sta ptr + 2
        rep #$20
        .a16
@trim:  ldy tile
        beq @x
        dey
        lda [ptr],y
        and #$00FF
        cmp #$0020
        bne @copy
        dec tile
        bra @trim
@copy:  ldy #$0000
@c:     cpy tile
        beq @x
        lda [ptr],y
        ldx nleft
        sep #$20
        .a8
        sta MQTMP,x
        rep #$20
        .a16
        inc nleft
        iny
        bra @c
@x:     rts

; mqartist: " - " and the artist (28 characters at A, bank $7E) when there
; is one (A 16)
mqartist:
        pha
        sta ptr
        sep #$20
        .a8
        lda #$7E
        sta ptr + 2
        rep #$20
        .a16
        ldy #$0000
@a:     lda [ptr],y
        and #$00FF
        cmp #$0020
        bne @some
        iny
        cpy #28
        bne @a
        pla
        rts
@some:  lda #.loword(s_dash)
        jsr mqaddrom
        pla
        ldx #28
        jmp mqadd7e

; mqaddrom: the 0-terminated string at A (bank $80) to MQTMP (A 16)
mqaddrom:
        sta ptr
        sep #$20
        .a8
        lda #$80
        sta ptr + 2
        rep #$20
        .a16
        ldy #$0000
@c:     lda [ptr],y
        and #$00FF
        beq @x
        ldx nleft
        sep #$20
        .a8
        sta MQTMP,x
        rep #$20
        .a16
        inc nleft
        iny
        bra @c
@x:     rts

; plplace: the place of the station whose playlist shows: the one playing,
; else the one picked (A 16)
plplace:
        lda gsel
        cmp nst
        bcc @x
        lda bsel
@x:     rts

; shown: X = the record of the station shown (the one playing, else the one
; picked), carry set: none (A 16)
shown:  jsr grec
        bcc @x
        jmp srec
@x:     rts

; render_p: the player's text into MAP: the windows' titles, the station,
; the bit rate, the playlist, the help (A 16, X 16)
render_p:
        ldx #$0000
        lda #P_TEXT
@e:     sta f:MAP,x
        inx
        inx
        cpx #MAPBYTES
        bne @e
        lda #P_TEXT
        sta pal
        ldx #1 * 64 + 2 * 2
        lda #.loword(s_title)
        jsr puts
        ldx #RT_LIST_TITLE_ROW * 64 + 2 * 2
        lda #.loword(s_plist)
        jsr puts
        lda #P_LCD
        sta pal
        jsr shown
        bcs @nost
        txa
        clc
        adc #.loword(SBUF) + 8  ; its name
        ldx #RT_STATION_ROW * 64 + RT_INFO_COL * 2
        ldy #RT_MARQ_COL1 - RT_INFO_COL + 1
        jsr putsb
@nost:  jsr onair               ; the bit rate and the rate while a song plays
        bcc @nk
        ldx #RT_INFO_ROW * 64 + RT_INFO_COL * 2
        lda kbps
        beq @nk
        jsr put3
        ldx #RT_INFO_ROW * 64 + (RT_INFO_COL + 6) * 2
        lda #.loword(s_44)
        jsr puts
@nk:    jsr pl_text
        lda #P_HELP
        sta pal
        ldx #RT_HELP_ROW * 64 + 2 * 2
        lda #.loword(s_phelp)
        jsr puts
        lda #$0001
        sta dirty
        rts

; pl_text: the playlist's lines (RT_LIST_LINES of them, the song playing
; second) and "n/m" in its title (A 16)
pl_text:
        lda haveP
        beq @wait
        jsr plplace
        cmp plshow
        beq @ok
@wait:  lda #P_LCD
        sta pal
        ldx #(RT_LIST_ROW + 2) * 64 + 4 * 2
        lda #.loword(s_plwait)
        jmp puts
@ok:    lda f:PBUF + 5
        and #$00FF
        sta cnt                 ; the songs here
        lda f:PBUF + 6
        and #$00FF
        cmp #$00FF
        bne @c
        lda #$0000
        bra @f
@c:     dec a                   ; the one before the one playing first
        bpl @f
        lda #$0000
@f:     sta plfirst
        lda cnt
        sec
        sbc #RT_LIST_LINES
        bcc @z                  ; fewer songs than lines: from the top
        cmp plfirst
        bcs @nm
        sta plfirst
        bra @nm
@z:     stz plfirst
@nm:    lda #P_TEXT             ; "n/m" in the window's title
        sta pal
        ldx #RT_LIST_TITLE_ROW * 64 + 21 * 2
        lda f:PBUF + 6
        and #$00FF
        cmp #$00FF
        beq @tot
        clc
        adc f:PBUF + 10
        inc a
        jsr put3
        lda #'/'
        jsr putc
@tot:   lda f:PBUF + 8
        jsr putn
        stz tile                ; the line
@l:     lda plfirst
        clc
        adc tile
        cmp cnt
        bcc @has
        jmp @nx
@has:   sta tmp2                ; its place in PBUF
        lda f:PBUF + 6
        and #$00FF
        cmp tmp2
        bne @g
        lda #P_SELT
        bra @p
@g:     lda #P_LCD
@p:     sta pal
        lda tile
        clc
        adc #RT_LIST_ROW
        xba
        lsr a
        lsr a
        clc
        adc #3 * 2
        tax
        lda f:PBUF + 10         ; its number: the first's + its place + 1
        clc
        adc tmp2
        inc a
        jsr put2n
        lda #'.'
        jsr putc
        inx
        inx
        lda tmp2                ; its record: PBUF + 16 + place * 40
        asl a
        asl a
        asl a
        sta tmp
        asl a
        asl a
        clc
        adc tmp
        sta nline               ; (a spare word: the record's offset)
        clc
        adc #.loword(PBUF) + 16
        ldy #RT_LIST_TEXT
        jsr putsb
        ldx nline               ; its length, m:ss ending at column 28
        lda f:PBUF + 16 + 36,x
        jsr div60
        sta tmp
        phy
        lda tile
        clc
        adc #RT_LIST_ROW
        xba
        lsr a
        lsr a
        clc
        adc #24 * 2
        tax
        lda tmp
        cmp #10
        bcs @mm
        inx
        inx
        clc
        adc #'0'
        jsr putc
        bra @cl
@mm:    jsr put2
@cl:    lda #':'
        jsr putc
        pla
        jsr put2
@nx:    inc tile
        lda tile
        cmp #RT_LIST_LINES
        beq @x
        jmp @l
@x:     rts
RT_LIST_TEXT = 16               ; a song's characters on its line

; put2n: A (1-999) right-aligned in 2 characters (3 from 100) at X
put2n:  cmp #100
        bcc @two
        jmp put3
@two:   cmp #10
        bcs @t
        pha
        lda #' '
        jsr putc
        pla
        clc
        adc #'0'
        jmp putc
@t:     jmp put2

; putn: A (0-999) left-aligned at X
putn:   cmp #100
        bcs @3
        cmp #10
        bcs @2
        clc
        adc #'0'
        jmp putc
@2:     jmp put2
@3:     jmp put3

; put3: A (0-999) as three characters, spaces before (A 16, X 16)
put3:   cmp #1000
        bcc @a
        lda #999
@a:     sep #$20
        .a8
        sta $4204
        xba
        sta $4205
        lda #100
        sta $4206
        rep #$20
        .a16
        nop
        nop
        nop
        nop
        nop
        nop
        nop
        nop
        lda $4216               ; the rest (0-99)
        pha
        lda $4214               ; the hundreds
        beq @s1
        clc
        adc #'0'
        jsr putc
        pla
        jmp put2
@s1:    lda #' '
        jsr putc
        pla
        cmp #10
        bcs @two
        pha
        lda #' '
        jsr putc
        pla
        clc
        adc #'0'
        jmp putc
@two:   jmp put2

; puts: the 0-terminated string at A (bank $80) at MAP offset X, with pal and
; toff; X after it (A 16, X 16)
.a16
.i16
puts:   sta ptr
        sep #$20
        .a8
        lda #$80
        sta ptr + 2
        rep #$20
        .a16
        ldy #$0000
@c:     lda [ptr],y
        and #$00FF
        beq @x
        phy
        jsr putc
        ply
        iny
        bra @c
@x:     rts

; putsb: Y characters from SBUF or NBUF's bank ($7E) at A, at MAP offset X
; (A 16, X 16)
putsb:  sta ptr
        sty nleft
        sep #$20
        .a8
        lda #$7E
        sta ptr + 2
        rep #$20
        .a16
        ldy #$0000
@c:     cpy nleft
        beq @x
        lda [ptr],y
        and #$00FF
        phy
        jsr putc
        ply
        iny
        bra @c
@x:     rts

; putc: the character A at MAP offset X, then X on (A 16, X 16; keeps Y)
putc:   jsr glyph
        ora pal
        sta f:MAP,x
        inx
        inx
        rts

; glyph: a character as a tile: ASCII $20-$7E and Latin-1 $A0-$FF, others a
; space; on the band with toff (A 16)
glyph:  and #$00FF
        cmp #$20
        bcc @sp
        cmp #$7F
        bcc @asc
        cmp #$A0
        bcc @sp
        sbc #$41                ; (carry set)
        bra @t
@asc:   sec
        sbc #$20
        bra @t
@sp:    lda #$0000
@t:     clc
        adc toff
        rts

; putmmss: the seconds A as "mm:ss" at MAP offset X (A 16, X 16)
putmmss:
        sep #$20
        .a8
        sta $4204
        xba
        sta $4205
        lda #60
        sta $4206               ; (16 cycles)
        rep #$20
        .a16
        nop
        nop
        nop
        nop
        nop
        nop
        nop
        nop
        lda $4216               ; the seconds
        pha
        lda $4214               ; the minutes
        cmp #100
        bcc @m
        lda #99
@m:     jsr put2
        lda #':'
        jsr putc
        pla
        jmp put2

; put2: A (0-99) as two digits at MAP offset X (A 16, X 16)
put2:   sep #$20
        .a8
        sta $4204
        stz $4205
        lda #10
        sta $4206
        rep #$20
        .a16
        nop
        nop
        nop
        nop
        nop
        nop
        nop
        nop
        lda $4216
        pha
        lda $4214
        clc
        adc #'0'
        jsr putc
        pla
        clc
        adc #'0'
        jmp putc

;;;; the tracker (Select)

; redraw: the look's text again (A 16, X 16)
.a16
.i16
redraw: lda look
        bne @t
        lda #$0001
        sta ptdirty
        jmp mqupdate
@t:     jmp render_t

; toggle: Select: the other look (A 16)
toggle: lda look
        eor #$0001
        sta look
        beq @pl
        ldx #$0000              ; the tracker: BG1's map and the title row empty
@zb:    lda #$0000
        sta f:BMAP,x
        inx
        inx
        cpx #BMAPBYTES
        bne @zb
        ldx #$0000
@zq:    sta f:MQMAP,x
        inx
        inx
        cpx #64
        bne @zq
        lda #$0001
        sta bdirty
        sta mqdirty
        stz haveR
        stz rxch                ; its rows asked for now
        stz rxwait
        jsr tclear
        jmp render_t
@pl:    stz rxch                ; the player: the narrow text off, its windows again
        stz rxwait
        jsr tclear
        ldx #$0000
@mb:    lda f:BMAP0,x
        sta f:BMAP,x
        inx
        inx
        cpx #BMAPBYTES
        bne @mb
        lda #$0001
        sta bdirty
        jmp pv_init

; gotrows: Main's rows ("NPRW") (A 16)
gotrows:
        lda f:RBUF
        cmp #$504E              ; "NP"
        bne @x
        lda f:RBUF + 2
        cmp #$5752              ; "RW"
        bne @x
        lda f:RBUF + 7
        and #$00FF
        sta rch
        lda f:RBUF + 8
        and #$00FF
        sta rgrp
        lda rch                 ; a song with fewer channels: the last group of them
        beq @h
        lda cgrp
        asl a
        asl a
        cmp rch
        bcc @h
        lda rch
        dec a
        lsr a
        lsr a
        sta cgrp
@h:     lda #$0001
        sta haveR
        lda look
        beq @x
        jsr render_t
@x:     rts

; waitdma: until the NMI has taken the maps drawn last (A 16)
waitdma:
        lda dirty
        ora tdirty
        ora bdirty
        and #$00FF
        bne waitdma
        rts

; render_t: the tracker's text into MAP and its rows into the narrow maps
; (A 16, X 16)
render_t:
        jsr waitdma
        ldx #$0000              ; all empty
        lda #P_TEXT
@e:     sta f:MAP,x
        inx
        inx
        cpx #MAPBYTES
        bne @e
        ldx #1 * 64             ; the band, "NETPLAY TRACKER" on it
        lda #BAND | P_BAND
@bd:    sta f:MAP,x
        inx
        inx
        cpx #2 * 64
        bne @bd
        lda #BAND
        sta toff
        lda #P_BAND
        sta pal
        ldx #1 * 64 + 2 * 2
        lda #.loword(s_ttitle)
        jsr puts
        stz toff
        lda bstate              ; what there is to show
        cmp #$0002
        beq @play
        lda #.loword(s_tplay)
        jmp @msg
@play:  lda haveR
        bne @hr
        lda #.loword(s_tload)
        jmp @msg
@hr:    lda f:RBUF + 6
        and #$00FF
        cmp #$0002
        beq @rows
        cmp #$0001
        bne @nr
        lda #.loword(s_tload)
        jmp @msg
@nr:    lda #.loword(s_norows)
@msg:   pha
        lda #P_GREY
        sta pal
        ldx #12 * 64 + 2 * 2
        pla
        jsr puts
        jsr tclear
        jmp @help

@rows:  lda #P_TEXT             ; the title, the time, the order and pattern
        sta pal
        lda #.loword(RBUF + 20)
        ldx #3 * 64 + 2 * 2
        ldy #28
        jsr putsb
        ldx #4 * 64 + 2 * 2
        lda f:RBUF + 12
        jsr putmmss
        lda #.loword(s_of)
        jsr puts
        lda f:RBUF + 14
        jsr putmmss
        lda #P_HEAD
        sta pal
        ldx #4 * 64 + 18 * 2
        lda #.loword(s_pos)
        jsr puts
        lda f:RBUF + 9
        jsr whex
        lda #.loword(s_pat)
        jsr puts
        lda f:RBUF + 10
        jsr whex

        stz cnt                 ; the channels' numbers (row 6) and levels (row 7)
@ch:    lda rgrp
        asl a
        asl a
        clc
        adc cnt
        cmp rch
        bcc @c1
        jmp @chx
@c1:    inc a
        pha                     ; its number, 1 on
        lda cnt                 ; its column: 3 + 7c
        asl a
        asl a
        asl a
        sec
        sbc cnt
        clc
        adc #3
        asl a
        sta tmp2
        clc
        adc #6 * 64
        tax
        lda #P_HEAD
        sta pal
        lda #'C'
        jsr putc
        lda #'H'
        jsr putc
        pla
        jsr put2
        ldx cnt                 ; its level: up to 6 cells (a gap to the next
        lda f:RBUF + 16,x       ; channel's), green 4, yellow 1, red 1
        and #$00FF
        sta tmp
        asl a
        clc
        adc tmp
        asl a                   ; * 6
        clc
        adc #16
        lsr a
        lsr a
        lsr a
        lsr a
        lsr a
        sta tmp                 ; 0-6
        lda tmp2
        clc
        adc #7 * 64
        tax
        ldy #$0000
@lv:    cpy tmp
        bcs @chn
        lda #BAND | P_VG
        cpy #4
        bcc @lp
        lda #BAND | P_VY
        cpy #5
        bcc @lp
        lda #BAND | P_VR
@lp:    sta f:MAP,x
        inx
        inx
        iny
        bra @lv
@chn:   inc cnt
        lda cnt
        cmp #4
        beq @chx
        jmp @ch
@chx:   ldx #17 * 64            ; the playing row's band, behind the rows
        lda #BAND | P_HI
@hi:    sta f:MAP,x
        inx
        inx
        cpx #18 * 64
        bne @hi
        lda rch                 ; more than 4 channels: which are shown
        cmp #5
        bcc @t
        lda #P_GREY
        sta pal
        ldx #26 * 64 + 2 * 2
        lda #.loword(s_chs)
        jsr puts
        lda rgrp
        asl a
        asl a
        inc a
        jsr put2
        lda #'-'
        jsr putc
        lda rgrp
        asl a
        asl a
        clc
        adc #4
        cmp rch
        bcc @c4
        lda rch
@c4:    jsr put2
        lda #.loword(s_of2)
        jsr puts
        lda rch
        jsr put2
@t:     jsr tlines

@help:  lda #P_GREY
        sta pal
        ldx #27 * 64 + 2 * 2
        lda #.loword(s_thelp)
        jsr puts
        lda #$0001
        sta dirty
        rts

; tclear: the narrow maps empty (A 16)
tclear: ldx #$0000
        lda #NFONT | N_GREY
@c:     sta f:NMAP1,x
        sta f:NMAP2,x
        inx
        inx
        cpx #NMAPBYTES
        bne @c
        lda #$0001
        sta tdirty
        rts

; tlines: RBUF's 16 rows into the narrow maps: the row (hex) at column 2,
; channel c at 6 + 14c as "C-4 01 64 F06"; the playing one (the ninth) white
; (A 16, X 16)
tlines:
        stz nline
        stz rrec
@line:  lda nline               ; the line's palette
        cmp #8 * 64
        bne @g
        lda #N_WHITE
        bra @p
@g:     lda #N_GREY
@p:     sta npal
        ldx nline               ; spaces first
        ldy #32
        lda #NFONT
        ora npal
@clr:   sta f:NMAP1,x
        sta f:NMAP2,x
        inx
        inx
        dey
        bne @clr
        ldx rrec
        lda f:RBUF + 48,x       ; its row in the pattern, 255: none
        and #$00FF
        cmp #$00FF
        bne @row
        jmp @next
@row:   pha
        lda #2
        sta ncol
        lda nline
        cmp #8 * 64
        beq @rw
        lda #N_YEL
        sta npal
@rw:    pla
        jsr nhex
        lda nline
        cmp #8 * 64
        bne @g2
        lda #N_WHITE
        bra @p2
@g2:    lda #N_GREY
@p2:    sta npal
        stz cnt
@cell:  lda rgrp                ; a channel the song has
        asl a
        asl a
        clc
        adc cnt
        cmp rch
        bcs @next
        lda cnt                 ; its cell: the record + 1 + 5c
        asl a
        asl a
        clc
        adc cnt
        sec                     ; (+ 1)
        adc rrec
        sta cell
        lda cnt                 ; its column: 6 + 14c
        asl a
        sta tmp
        asl a
        asl a
        asl a
        sec
        sbc tmp
        clc
        adc #6
        sta ncol
        jsr tcell
        inc cnt
        lda cnt
        cmp #4
        bne @cell
@next:  lda rrec
        clc
        adc #21
        sta rrec
        lda nline
        clc
        adc #64
        sta nline
        cmp #16 * 64
        beq @done
        jmp @line
@done:  lda #$0001
        sta tdirty
        rts

; tcell: the cell at RBUF + 48 + cell at ncol (A 16)
tcell:  ldx cell
        lda f:RBUF + 48,x       ; the note: 0 none, 1-120 (1 = C-0), 253-255
        and #$00FF
        bne @n1
        jsr dots3
        bra @ins
@n1:    cmp #121
        bcs @spec
        dec a
        ldy #$0000              ; the octave
@oct:   cmp #12
        bcc @nm
        sbc #12                 ; (carry set)
        iny
        bra @oct
@nm:    asl a
        tax
        lda notes,x
        pha
        jsr nput
        pla
        xba
        jsr nput
        tya
        clc
        adc #'0'
        jsr nput
        bra @ins
@spec:  sec                     ; 253 fade (the tilde), 254 cut, 255 off
        sbc #253
        tax
        lda spec,x
        and #$00FF
        sta tmp2
        jsr nput
        lda tmp2
        jsr nput
        lda tmp2
        jsr nput
@ins:   inc ncol
        ldx cell
        lda f:RBUF + 48 + 1,x   ; the instrument, 0: none
        and #$00FF
        bne @i1
        jsr dots2
        bra @vol
@i1:    jsr nhex
@vol:   inc ncol
        ldx cell
        lda f:RBUF + 48 + 2,x   ; the volume 0-64, 255: none
        and #$00FF
        cmp #$00FF
        bne @v1
        jsr dots2
        bra @fx
@v1:    cmp #65
        bcc @v2
        lda #64
@v2:    asl a
        tax
        lda vols,x
        pha
        jsr nput
        pla
        xba
        jsr nput
@fx:    inc ncol
        ldx cell
        lda f:RBUF + 48 + 3,x   ; the command (its letter or digit), 0: none
        and #$00FF
        bne @f1
        jmp dots3
@f1:    jsr nput
        ldx cell
        lda f:RBUF + 48 + 4,x   ; its parameter
        jmp nhex

dots3:  lda #'.'
        jsr nput
dots2:  lda #'.'
        jsr nput
        lda #'.'
        jmp nput

; nput: the character A at narrow column ncol of the line at nline: BG1's map
; for an even column, BG2's for an odd one; with npal; ncol on (A 16; keeps Y)
nput:   and #$00FF
        cmp #$60
        bcc @u
        sbc #$20                ; lower case as upper (carry set)
@u:     sec
        sbc #$20
        bcs @in
        lda #$0000
@in:    cmp #$40
        bcc @ok
        lda #$0000
@ok:    clc
        adc #NFONT
        ora npal
        sta tmp
        lda ncol
        lsr a                   ; the map's column; carry: an odd one
        php
        asl a
        clc
        adc nline
        tax
        lda tmp
        plp
        bcs @odd
        sta f:NMAP1,x
        inc ncol
        rts
@odd:   sta f:NMAP2,x
        inc ncol
        rts

; nhex: A's low byte as two hex digits, narrow (A 16; keeps Y)
nhex:   and #$00FF
        pha
        lsr a
        lsr a
        lsr a
        lsr a
        tax
        lda hexd,x
        jsr nput
        pla
        and #$000F
        tax
        lda hexd,x
        jmp nput

; whex: A's low byte as two hex digits at MAP offset X (A 16)
whex:   and #$00FF
        pha
        lsr a
        lsr a
        lsr a
        lsr a
        tay
        lda hexd,y
        jsr putc
        pla
        and #$000F
        tay
        lda hexd,y
        jmp putc

hexd:   .byte "0123456789ABCDEF", 0
notes:  .byte "C-C#D-D#E-F-F#G-G#A-A#B-"
spec:   .byte $5C, "^="         ; fade (the narrow font's \ is a tilde), cut, off
vols:   .repeat 65, V
        .byte '0' + V / 10, '0' + V .mod 10
        .endrepeat

; nmi: the brightness, BG3's map and BG1's bar rows when they changed
nmi:
        rep #$30
        .a16
        .i16
        pha
        phx
        phy
        phb
        sep #$20
        .a8
        lda #$80
        pha
        plb
        lda $4210
        lda bright
        sta $2100
        lda dirty
        beq @nd
        ldx #$1000
        stx $2116
        ldx #$1801              ; $2118/$2119, words
        stx $4300
        ldx #.loword(MAP)
        stx $4302
        lda #^MAP
        sta $4304
        ldx #MAPBYTES
        stx $4305
        lda #$01
        sta $420B
        stz dirty
@nd:    lda look                ; BG1's rows: the look's own last (the other's cleared first)
        bne @tk
        jsr nmi_n
        jsr nmi_b
        jsr nmi_q
        lda mqf                 ; the title line's fine scroll
        sta $210F
        stz $210F
        lda #$02
        sta $212E               ; BG2 only inside the title line's window
        bra @nb
@tk:    jsr nmi_b
        jsr nmi_n
        jsr nmi_q               ; (the title row emptied)
        lda #$FC                ; the narrow text's odd columns, 4 pixels on
        sta $210F
        lda #$03
        sta $210F
        stz $212E
@nb:    lda #$01
        sta nmiflag
        rep #$30
        .a16
        plb
        ply
        plx
        pla
        rti

irq:    rti

; nmi_b: BG1's map (A 8)
.a8
nmi_b:  lda bdirty
        beq @x
        ldx #$1400
        stx $2116
        ldx #$1801
        stx $4300
        ldx #.loword(BMAP)
        stx $4302
        lda #^BMAP
        sta $4304
        ldx #BMAPBYTES
        stx $4305
        lda #$01
        sta $420B
        stz bdirty
@x:     rts

; nmi_q: BG2's title row (A 8)
nmi_q:  lda mqdirty
        beq @x
        ldx #$1800 + RT_MARQ_ROW * 32
        stx $2116
        ldx #$1801
        stx $4300
        ldx #.loword(MQMAP)
        stx $4302
        lda #^MQMAP
        sta $4304
        ldx #64
        stx $4305
        lda #$01
        sta $420B
        stz mqdirty
@x:     rts

; nmi_n: the narrow text's rows of BG1 and BG2 (9-24) (A 8)
nmi_n:  lda tdirty
        beq @x
        ldx #$1400 + 9 * 32
        stx $2116
        ldx #$1801
        stx $4300
        ldx #.loword(NMAP1)
        stx $4302
        lda #^NMAP1
        sta $4304
        ldx #NMAPBYTES
        stx $4305
        lda #$01
        sta $420B
        ldx #$1800 + 9 * 32
        stx $2116
        ldx #.loword(NMAP2)
        stx $4302
        lda #^NMAP2
        sta $4304
        ldx #NMAPBYTES
        stx $4305
        lda #$01
        sta $420B
        stz tdirty
@x:     rts

s_msu:   .byte "S-MSU1"
s_title: .byte "NETPLAY RADIO", 0
s_plist: .byte "PLAYLIST", 0
s_of:    .byte " / ", 0
s_44:    .byte "44", 0
s_phelp: .byte "SELECT tracker     B town", 0
s_plwait: .byte "Fetching the playlist...", 0
s_waitst: .byte "Waiting for the stations...", 0
s_nomsu2: .byte "No MSU-1 here: the radio plays through it", 0
s_miss2: .byte "This station is not on the server now", 0
s_offair2: .byte "Off the air", 0
s_tuning: .byte "Tuning in...", 0
s_stopped: .byte "Stopped. A plays, < and > pick the station", 0
s_dash:  .byte " - ", 0
s_gap:   .byte "      ", 0
s_ttitle: .byte "NETPLAY TRACKER", 0
s_tplay: .byte "No station playing", 0
s_tload: .byte "Fetching the notes...", 0
s_norows: .byte "No patterns for this song", 0
s_pos:   .byte "POS ", 0
s_pat:   .byte " PAT ", 0
s_chs:   .byte "Channels ", 0
s_of2:   .byte " of ", 0
s_thelp: .byte "Sel Back <>Ch L/R Vol B Town", 0

; an older Main's 16 bands spread over the 26 bars
map16:  .byte 0, 0, 1, 1, 2, 3, 3, 4, 4, 5, 6, 6, 7, 8, 8, 9, 9, 10, 11, 11, 12, 12, 13, 14, 14, 15

; the colours (BGR555). CGRAM 0-31, BG3's palettes: 0 the backdrop (LCD
; black) and the windows' titles; 1 LCD green; 2 white, and the band grey
; with white letters; 3 grey (the help); 4 the tracker's playing row
; (behind the rows: the selection's blue); 5-7 the tracker's levels.
colours:
        .word $0421, $77BD, $0000, $0000
        .word $0000, $3F8A, $0000, $0000
        .word $0000, $7FFF, $2D28, $7FFF
        .word $0000, $5672, $0000, $0000
        .word $0000, $0000, $44E4, $0000
        .word $0000, $0000, $3347, $0000
        .word $0000, $0000, $275A, $0000
        .word $0000, $0000, $1D3D, $0000
; CGRAM 64-127: 64-79 unused; 4bpp palettes 5-7, the tracker's narrow text:
; LCD green, white (the row playing), grey (the rows' numbers)
colours2:
        .res 32, 0
        .word $0000, $3F8A, $0000, $0000, $0000, $0000, $0000, $0000
        .word $0000, $0000, $0000, $0000, $0000, $0000, $0000, $0000
        .word $0000, $7FFF, $0000, $0000, $0000, $0000, $0000, $0000
        .word $0000, $0000, $0000, $0000, $0000, $0000, $0000, $0000
        .word $0000, $5672, $0000, $0000, $0000, $0000, $0000, $0000
        .word $0000, $0000, $0000, $0000, $0000, $0000, $0000, $0000

; the radio's look (radio_art.py)
.include "art/radio_parts.inc"
radio_tiles: .incbin "art/radio_tiles.bin"
radio_map:   .incbin "art/radio_map.bin"

font:   .incbin "font.bin"

; the narrow font: $20-$5F, 3 x 5 pixels each in a word (the rows from the
; top in bits 14-12, 11-9, 8-6, 5-3, 2-0; in a row 4 is the left pixel),
; made 4bpp tiles at the start (colour 1 in the left 4 pixels of rows 1-5)
.macro n4 r0, r1, r2, r3, r4
        .word (r0) << 12 | (r1) << 9 | (r2) << 6 | (r3) << 3 | (r4)
.endmacro
font4:
        n4 0,0,0,0,0            ; space
        n4 2,2,2,0,2            ; !
        n4 5,5,0,0,0            ; "
        n4 2,7,2,7,2            ; # (not 5,7,5,7,5: that reads as H)
        n4 3,6,2,3,6            ; $
        n4 5,1,2,4,5            ; %
        n4 2,5,2,5,3            ; &
        n4 2,2,0,0,0            ; '
        n4 1,2,2,2,1            ; (
        n4 4,2,2,2,4            ; )
        n4 0,5,2,5,0            ; *
        n4 0,2,7,2,0            ; +
        n4 0,0,0,2,4            ; ,
        n4 0,0,7,0,0            ; -
        n4 0,0,0,0,2            ; .
        n4 1,1,2,4,4            ; /
        n4 7,5,5,5,7            ; 0
        n4 2,6,2,2,7            ; 1
        n4 7,1,7,4,7            ; 2
        n4 7,1,3,1,7            ; 3
        n4 5,5,7,1,1            ; 4
        n4 7,4,7,1,7            ; 5
        n4 7,4,7,5,7            ; 6
        n4 7,1,1,2,2            ; 7
        n4 7,5,7,5,7            ; 8
        n4 7,5,7,1,7            ; 9
        n4 0,2,0,2,0            ; :
        n4 0,2,0,2,4            ; ;
        n4 1,2,4,2,1            ; <
        n4 0,7,0,7,0            ; =
        n4 4,2,1,2,4            ; >
        n4 7,1,3,0,2            ; ?
        n4 2,5,7,4,3            ; @
        n4 2,5,7,5,5            ; A
        n4 6,5,6,5,6            ; B
        n4 3,4,4,4,3            ; C
        n4 6,5,5,5,6            ; D
        n4 7,4,6,4,7            ; E
        n4 7,4,6,4,4            ; F
        n4 3,4,5,5,3            ; G
        n4 5,5,7,5,5            ; H
        n4 7,2,2,2,7            ; I
        n4 1,1,1,5,2            ; J
        n4 5,5,6,5,5            ; K
        n4 4,4,4,4,7            ; L
        n4 5,7,7,5,5            ; M
        n4 6,5,5,5,5            ; N
        n4 2,5,5,5,2            ; O
        n4 6,5,6,4,4            ; P
        n4 2,5,5,6,3            ; Q
        n4 6,5,6,5,5            ; R
        n4 3,4,2,1,6            ; S
        n4 7,2,2,2,2            ; T
        n4 5,5,5,5,7            ; U
        n4 5,5,5,5,2            ; V
        n4 5,5,7,7,5            ; W
        n4 5,5,2,5,5            ; X
        n4 5,5,2,2,2            ; Y
        n4 7,1,2,4,7            ; Z
        n4 6,4,4,4,6            ; [
        n4 0,3,6,0,0            ; \ drawn as a tilde (a note's fade)
        n4 3,1,1,1,3            ; ]
        n4 2,5,0,0,0            ; ^
        n4 0,0,0,0,7            ; _

.segment "HEADER"
        .byte "NP"              ; $FFB0 maker
        .dword 0                ; $FFB2 program type: 65816 code
        .res 10, 0              ; $FFB6
        .byte "NETPLAY RADIO   "; $FFC0 title, 16 bytes
        .dword 0                ; $FFD0 blocks (PSRAM: none)
        .word 0                 ; $FFD4 starts: unlimited
        .byte $00, $00          ; $FFD6 month << 4, day << 3
        .byte $20               ; $FFD8 LoROM
        .byte $80               ; $FFD9 skip the intro, receiver stays on
        .byte $33               ; $FFDA
        .byte $02               ; $FFDB
        .word $FFFF, $0000      ; $FFDC complement, checksum

.segment "VECTORS"
        .word 0, 0              ; $FFE0
        .word .loword(irq), .loword(irq), .loword(irq), .loword(nmi), 0, .loword(irq) ; native COP BRK ABORT NMI - IRQ
        .word 0, 0              ; $FFF0
        .word .loword(irq), 0, .loword(irq), .loword(irq) ; emulation COP - ABORT NMI
        .word .loword(reset), .loword(irq) ; RESET IRQ/BRK
