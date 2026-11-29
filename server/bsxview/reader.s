; reader.s: the magazine reader the BS-X BIOS downloads to PSRAM and runs when
; a player picks a magazine on the shelf (ROADMAP 5f, SPEC.md 16.9,
; research/tidningar-i-staden.md). The server (bsx_mags.go readerFile) sends
; the code at $80:8000, the magazine's document at $80:B000 and the header
; (the first fragment ends at $C000: one longer did not start in Mesen);
; each page is one packet on a fast channel of its own (stream 2), received
; into PSRAM $81:8000-$8F:FFFF: "NPMP", where the reading level starts, the
; overview (an NPI2 picture, the whole page on one screen), then the reading
; level (an NPS1 block: about 800 pixels wide, one palette set, its tiles in
; the order they are first used from the top, none across a 32 KB bank).
;
; The overview shows first, with a red frame where the reading level would
; look; the direction keys move the frame, A reads there. Reading: the page
; scrolls with the direction keys (faster when held), B goes back to the
; overview. L and R turn the page (to its overview), Start or B on the
; overview go back to the town. The reading level is a window of 33 x 29
; tiles on BG1's 64 x 32 map: as it scrolls a column or a row comes in and one
; goes; each tile of the page takes a place in VRAM (1023 of them) for as long
; as the window shows it (the same tile shown twice takes one), copied there
; from PSRAM by the CPU (a DMA straight from PSRAM fails on the MiSTer) into
; WRAM and from there by DMA in the next vblank. A tile not received yet shows
; as paper until it is.
;
; Build: build_reader.sh (ca65/ld65) -> ../bsx_reader.bin (32 KiB, LoROM).

.p816
.smart -

DOC       = $B000
D_PAGES   = DOC + 4
D_BASE    = DOC + 6
D_MARKS   = DOC + 8
D_TEXTCH  = DOC + 10
D_TITLE   = DOC + 16
D_SUB     = DOC + 44
D_MARK0   = DOC + 72
MARKLEN   = 32              ; a mark: page (u16), its centre's x and y (256ths of
                            ; the page), its text's channel (u16, 0: none), title (26)

CNTOP     = 6               ; the list (Select): the marks' first row, how many
CNROWS    = 20
TXTOP     = 2               ; a mark's text (Y): its first row, how many
TXROWS    = 24
TEXTB     = $7F9000         ; the text received ("NPMT", lines, 28 each)
TEXTMAX   = $7000

COLS      = 28
BAND      = 191             ; the font again on a band (colour 2, letters 3)
PKB       = $81             ; the packet from $81:8000
PKBANKS   = 15
WCOLS     = 33              ; the reading window: tile columns and rows loaded
WROWS     = 29
SHOWH     = 216             ; lines of the page under the top band

; VRAM (words)
VBG3MAP   = $0C00
VBG1MAP   = $1000           ; 64 x 32: two 32 x 32 screens
VBG1T     = $2000           ; BG1's tiles 0-1023 (tile 0 empty: paper)
VOBJT     = $6000           ; the frame's sprites

; WRAM
MAP3      = $7E2000         ; BG3's map (32 x 28 words)
MAP3B     = 32 * 28 * 2
OAMB      = $7E2800         ; 544 bytes
STAGE     = $7E3000         ; tiles for the next vblank: 64 x 32 bytes
STAGEV    = $7E3800         ; their VRAM addresses (64 words)
MCOL      = $7E3880         ; a map column for the next vblank (32 words)
MAP1      = $7E4000         ; BG1's map as in VRAM (2 x 1024 words)
OVBUF     = $7E8000         ; the overview picture, for its DMA
SLOTOF    = $7F0000         ; per tile id: its VRAM place (0: none)
REFS      = $7F7000         ; per place: the window's tiles on it
OWNER     = $7F7800         ; per place: its tile id
FREEST    = $7F8000         ; the free places (a stack of words)

; direct page (WRAM $0000), 16-bit words unless noted
held    = $00
newb    = $02
nmiflag = $04
bright  = $06
mode    = $08               ; 0 the overview, 1 reading
page    = $0A               ; 1.. pages
pages   = $0C
base    = $0E               ; page 1's channel
rxch    = $10               ; the channel received (0: none)
rxbank  = $12               ; the bank written ($81..)
rxy     = $14               ; where in it ($0000-$7FFF from $8000)
rxtot   = $16               ; 4 bytes: the packet's bytes received
rxon    = $1A               ; its first frame came
rxleft  = $1C
st      = $1E
rxdone  = $20               ; all of it came
ovok    = $22               ; the overview is on the screen
npso    = $24               ; 4 bytes: where the reading level starts
rw      = $28               ; its width and height in tiles
rh      = $2A
ntil    = $2C
mapo    = $2E               ; 4 bytes: where its map starts (in the packet)
palo    = $32               ; 4 bytes: its tiles' palettes
tilo    = $36               ; 4 bytes: its tiles
pxx     = $3A               ; reading: the window's left and top pixel
pyy     = $3C
wc0     = $3E               ; the loaded window's first column and row
wr0     = $40
maxx    = $42
maxy    = $44
speed   = $46
spdt    = $48
nfree   = $4A
stagen  = $4C               ; tiles staged for the vblank
colreq  = $4E               ; the vblank uploads a map column (colx)
colx    = $50
rowreq  = $52               ; ... a map row (rowy)
rowy    = $54
dirty3  = $56               ; ... BG3's map
pending = $58               ; window places shown blank, their tile not here yet
pendr   = $5A               ; the window row looked at again next
tmp     = $5C
tmp2    = $5E
ptr     = $60               ; 4 bytes
cx      = $64               ; the overview's frame (picture pixels)
cy      = $66
fw      = $68
fh      = $6A
ovx0    = $6C               ; the overview on the screen (pixels)
ovy0    = $6E
picw    = $70               ; the overview's size in tiles
pich    = $72
src     = $74               ; 4 bytes: a DMA's source
dmab    = $78
zw      = $7A               ; always 0
tid     = $7C
slot    = $7E
mx      = $80
my      = $82
oamreq  = $84
bg1h    = $86
bg1v    = $88
direct  = $8A               ; loadplace writes VRAM at once (forced blank)
ent     = $8C
npal    = $8E
ntl2    = $90
lastpct = $92
pktlen  = $94               ; 4 bytes: the packet's length (from its header)
toff    = $98
putpal  = $9A
back    = $9C               ; the backdrop: paper (reading) or grey
backreq = $9E
oamn    = $A0
tmp3    = $A2
tmp4    = $A4
haveh   = $A6               ; the reading level's header is read
lcol    = $A8               ; loops that call loadplace (it uses tmp..tmp4, mx, my)
lrow    = $AA
lpage   = $AC
mot     = $AE               ; mapoff's own
ready   = $B0               ; a frame's work is done: the NMI takes it (and clears this)
pubh    = $B2               ; BG1's scroll and the brightness as published with it
pubv    = $B4
pubb    = $B6
curb    = $B8               ; the brightness the NMI sets (fadeout16 sets it at once)
tm      = $BA               ; the layers shown ($212C), and as published
pubtm   = $BC
cur     = $BE               ; the list: the line picked (0 the page, 1.. the marks)
ctop    = $C0               ; ... its first mark shown
gopage  = $C2               ; ... the page on its first line
jmpk    = $C4               ; a mark to go to once its page's reading level is
jx      = $C6               ; here, at its centre (256ths)
jy      = $C8
t1ch    = $CA               ; stream 1: a mark's text (0: none)
t1on    = $CC
t1done  = $CE
t1y     = $D0               ; its bytes received
t1st    = $D2
t1left  = $D4
tline   = $D6               ; the text: its first line shown, the lines here
tlines  = $D8
tdirty  = $DA
prevmode = $DC              ; the page's view under the list or a text
txfrom  = $DE               ; where a text was opened (2: the list)
rpt     = $E0               ; a direction held: frames to its repeat
tmp5    = $E2
tmark   = $EC               ; the text's mark: its title in the document
pendn   = $EE               ; places missed in refresh's round so far
vx      = $E4               ; the view's centre (reading pixels)
vy      = $E6
best    = $E8
bestd   = $EA

.segment "CODE"

reset:
        sei
        clc
        xce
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
        plb                     ; DB = $80
        lda #$8F
        sta $2100
        stz $4200
        stz $420B
        stz $420C
        ldx #$0000
@dp:    stz $00,x
        inx
        cpx #$0100
        bne @dp
        ldx #$2101
@clr1:  stz $00,x
        inx
        cpx #$210D
        bne @clr1
@clr2:  stz $00,x
        stz $00,x
        inx
        cpx #$2115
        bne @clr2
        ldx #$2123
@clr3:  stz $00,x
        inx
        cpx #$2134
        bne @clr3
        lda #$FF                ; BG3 vertical scroll -1: tile row 0 on line 0
        sta $2112
        lda #$03
        sta $2112
        lda #$09
        sta $2105               ; mode 1, BG3 over everything
        lda #$11
        sta $2107               ; BG1 map at $1000, 64 x 32
        lda #$0C
        sta $2109               ; BG3 map at $0C00, 32 x 32
        lda #$02
        sta $210B               ; BG1 tiles at $2000, BG3's at 0
        lda #$03
        sta $2101               ; sprites 8x8, their tiles at $6000
        lda #$15
        sta $212C               ; BG1, BG3, sprites
        lda #$30
        sta $2130
        lda #$80
        sta $2115

        ; the font: tiles 0-190, again on a band 191-381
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
        ; BG1's tile 0 empty (paper), the frame's sprite tiles
        ldx #VBG1T
        stx $2116
        ldx #16
@t0:    stz $2118
        stz $2119
        dex
        bne @t0
        ldx #VOBJT + 16         ; sprite tile 1: a line along the top, 2 pixels
        stx $2116
        ldx #$0000
@ob:    lda objtiles,x
        sta $2118
        inx
        lda objtiles,x
        sta $2119
        inx
        cpx #64
        bne @ob
        ; the colours: BG3 palette 0 (backdrop, text, band, its letters),
        ; the sprites' palette 0 (the frame)
        stz $2121
        ldx #$0000
@c3:    lda bandpal,x
        sta $2122
        inx
        cpx #8
        bne @c3
        lda #128
        sta $2121
        ldx #$0000
@co:    lda objpal,x
        sta $2122
        inx
        cpx #8
        bne @co

        rep #$30
        .a16
        lda D_PAGES
        sta pages
        lda D_BASE
        sta base
        lda #$1042              ; grey around the overview
        sta back
        lda #$0015
        sta tm
        lda #$0001
        sta page
        lda #$FFFF
        sta held
        ; BG3's map all clear (the BIOS's leftovers are in WRAM)
        ldx #$0000
        lda #$0000
@m3:    sta f:MAP3,x
        inx
        inx
        cpx #MAP3B
        bne @m3
        ; SLOTOF (14336 tiles at most) and OWNER clear: the BIOS's leftovers
        ldx #$0000
@so:    sta f:SLOTOF,x
        inx
        inx
        cpx #REFS & $FFFF
        bne @so
        ldx #$0000
@ow:    sta f:OWNER,x
        inx
        inx
        cpx #2048
        bne @ow
        jsr oamclear
        jsr bandtop
        jsr bandhelp
        jsr loadpage
        lda #$000F
        sta bright
        lda #$0001
        sta dirty3
        sta oamreq
        sta backreq
        sep #$20
        .a8
        lda #$81
        sta $4200

; the main loop: a frame's work once the NMI has taken the last one's (a
; frame's work may take longer than a frame: what it changes goes up only
; whole, with the scroll that goes with it)
main:   lda ready
        bne main
        stz nmiflag
        jsr rxpoll
        jsr rx1poll
        jsr frame
        rep #$20
        .a16
        lda tm
        sta pubtm
        lda bg1h
        sta pubh
        lda bg1v
        sta pubv
        lda bright
        sta pubb
        sep #$20
        .a8
        lda #$01
        sta ready
        bra main

; frame: once a frame (A 8 in, A 8 out)
.a8
frame:
        rep #$30
        .a16
        .i16
        lda $4218               ; buttons
        tax
        eor held
        and $4218
        sta newb
        stx held
        lda newb
        bit #$1000              ; Start: the town
        beq @ns
        jmp leave
@ns:    lda mode
        bne @m1
        jsr ovframe
        bra @out
@m1:    cmp #$0001
        bne @m2
        jsr rdframe
        bra @out
@m2:    cmp #$0002
        bne @m3
        jsr cnframe
        bra @out
@m3:    jsr txframe
@out:   lda mode                ; (the text's band has no room for it)
        cmp #$0003
        beq :+
        jsr bandload
:       sep #$20
        .a8
        rts

; loadpage: page's packet asked for; the overview until it comes (A 16)
.a16
loadpage:
        stz ovok
        stz haveh
        stz mode
        lda #$1042
        sta back
        lda #$0001
        sta backreq
        lda page
        dec a
        clc
        adc base
        jsr tune
        jsr bandtop
        jsr bandhelp
        lda #$FFFF
        sta lastpct
        ; BG1 empty while it comes (the map: all tile 0), in forced blank
        sep #$20
        .a8
        lda #$80
        sta $2100
        stz $4200
        rep #$20
        .a16
        jsr map1clear
        jsr map1up
        sep #$20
        .a8
        lda #$81
        sta $4200
        rep #$20
        .a16
        rts

; tune: stream 2 to channel A, the packet received from its start (A 16)
.a16
tune:   sta rxch
        stz rxon
        stz rxdone
        stz rxtot
        stz rxtot + 2
        lda #PKB
        sta rxbank
        stz rxy
        sep #$20
        .a8
        lda rxch
        sta $218E
        lda rxch + 1
        sta $218F
        lda #$01
        sta $2191
        sta $2192
        rep #$20
        .a16
        rts

; rxpoll: the frames waiting on stream 2 into PSRAM ($81:8000 on, across the
; banks); the count read once a frame (A 8)
.a8
.i16
rxpoll:
        lda rxch
        ora rxch + 1
        bne @go
        rts
@go:    lda $2190
        bne @f0
        rts
@f0:    sta rxleft
        stz rxleft + 1
        phb
@frame: lda $2191
        sta st
        and #$10
        beq @mid
        lda rxdone              ; (all of it here: its repeats left out)
        bne @mid
        lda #$01                ; a packet's first frame
        sta rxon
        stz rxdone
        lda #PKB
        sta rxbank
        rep #$20
        .a16
        stz rxy
        stz rxtot
        stz rxtot + 2
        sep #$20
        .a8
@mid:   lda rxon
        bne :+
        jmp @skip
:
        lda rxdone
        beq :+
        jmp @skip
:
        lda rxbank
        cmp #PKB + PKBANKS
        bcc :+
        jmp @skip
:
        pha
        plb                     ; DB = the bank written
        rep #$20
        .a16
        lda rxy
        cmp #$8000 - 21
        sep #$20
        .a8
        bcc :+
        jmp @slow
:
        ldy rxy
        .repeat 22
        lda $2192
        sta $8000,y
        iny
        .endrepeat
        sty rxy
        bra @count
@slow:  ldx #22
        ldy rxy
@sl:    cpy #$8000
        bcc @sw
        ldy #$0000              ; the next bank
        inc rxbank
        lda rxbank
        cmp #PKB + PKBANKS
        bcs @sdrop
        pha
        plb
@sw:    lda $2192
        sta $8000,y
        iny
        dex
        bne @sl
        sty rxy
        bra @count
@sdrop: lda $2192               ; the rest of the frame read and left out
        dex
        bne @sdrop
        sty rxy
@count: rep #$20
        .a16
        lda rxtot
        clc
        adc #22
        sta rxtot
        lda rxtot + 2
        adc #$0000
        sta rxtot + 2
        sep #$20
        .a8
        bra @end
@skip:  ldx #22
@s1:    lda $2192
        dex
        bne @s1
@end:   lda #$80
        pha
        plb
        lda st
        bpl @nl
        lda rxon                ; the packet's last frame
        beq @nl
        sta rxdone
@nl:    dec rxleft
        beq @out
        jmp @frame
@out:   plb
        rts

; ovframe: the overview: shown when it has come, its frame moved, A reads
; (A 16)
.a16
.i16
ovframe:
        lda newb
        bit #$2000              ; Select: the list (also while it comes)
        beq @nsel
        jmp cnopen
@nsel:  lda ovok
        bne @shown
        jsr ovcheck
        rts
@shown: jsr pagekeys
        bcc @nk
        rts
@nk:    lda newb
        bit #$8000              ; B: the town
        beq @nb
        jmp leave
@nb:    bit #$4000              ; Y: the nearest mark's text
        beq @ny
        jmp ynear
@ny:    jsr hdrcheck
        lda jmpk                 ; a mark to go to: once the level is here
        beq @nj
        lda haveh
        beq @nj
        jmp dojump
@nj:    lda haveh
        beq @nf
        jsr movespeed
        lda held
        bit #$0100
        beq @nr
        lda cx
        clc
        adc tmp
        sta cx
@nr:    lda held
        bit #$0200
        beq @nl
        lda cx
        sec
        sbc tmp
        sta cx
@nl:    lda held
        bit #$0400
        beq @nd
        lda cy
        clc
        adc tmp
        sta cy
@nd:    lda held
        bit #$0800
        beq @nu
        lda cy
        sec
        sbc tmp
        sta cy
@nu:    jsr clampframe
        jsr frameoam
        lda newb
        bit #$0080              ; A: read there
        beq @nf
        jsr zoomin
@nf:    rts

; pagekeys: L and R turn the page; carry set when it did (A 16)
.a16
pagekeys:
        lda newb
        bit #$0010              ; R: on
        beq @nr
        lda page
        cmp pages
        bcs @no
        inc page
        bra @go
@nr:    bit #$0020              ; L: back
        beq @no
        lda page
        cmp #$0002
        bcc @no
        dec page
@go:    stz jmpk
        jsr fadeout16
        jsr oamclear
        lda #$0001
        sta oamreq
        jsr loadpage
        lda #$000F
        sta bright
        sec
        rts
@no:    clc
        rts

; movespeed: tmp = pixels a frame for the direction held: 2, then faster
; the longer it is held, 8 at most (A 16)
.a16
movespeed:
        lda held
        and #$0F00
        bne @h
        lda #$0002
        sta speed
        stz spdt
        sta tmp
        rts
@h:     inc spdt
        lda spdt
        cmp #12
        bcc @s
        stz spdt
        lda speed
        cmp #$0008
        bcs @s
        inc speed
@s:     lda speed
        sta tmp
        rts

; ovcheck: the overview on the screen once the packet has it (A 16)
.a16
ovcheck:
        ; its end: the reading level's start (header word at 4)
        lda rxtot + 2
        bne @h
        lda rxtot
        cmp #$0010
        bcs @h
        rts
@h:     lda f:$818000
        cmp #$504E              ; "NP"
        bne @no
        lda f:$818002
        cmp #$504D              ; "MP"
        bne @no
        lda f:$818004
        sta npso
        lda f:$818006
        sta npso + 2
        ; all of the overview here (npso <= rxtot)
        lda rxtot + 2
        cmp npso + 2
        bcc @no
        bne @ok
        lda rxtot
        cmp npso
        bcc @no
@ok:    jsr showov
        lda #$0001
        sta ovok
@no:    rts

; showov: the overview (an NPI2 picture at $81:8008) onto BG1, centred
; under the top band, its colours into palettes 1.. (A 16)
.a16
showov:
        sep #$20
        .a8
        lda f:$81800C           ; width, height in tiles
        sta picw
        stz picw + 1
        lda f:$81800D
        sta pich
        stz pich + 1
        lda f:$818010
        sta npal
        stz npal + 1
        rep #$20
        .a16
        lda f:$81800E
        sta ntl2
        ; copied into WRAM (from $81:8008, its length: npso - 8)
        lda npso
        sec
        sbc #$0009
        phb
        ldx #$8008
        ldy #$8000
        mvn #$81, #$7E          ; (ca65: source, destination)
        plb
        sep #$20
        .a8
        lda #$80
        sta $2100
        stz $4200
        rep #$20
        .a16
        ; the colours: palettes 1.. (npal x 32 bytes from 72)
        sep #$20
        .a8
        lda #16
        sta $2121
        lda #$22
        sta dmab
        rep #$20
        .a16
        lda #$8000 + 72
        sta src
        lda #$007E
        sta src + 2
        lda npal
        asl a
        asl a
        asl a
        asl a
        asl a
        tax
        jsr dmagox
        ; the map: BG1's cleared, the picture's rows placed
        jsr map1clear
        lda #32
        sec
        sbc picw
        lsr a
        sta ovx0
        lda #26
        sec
        sbc pich
        lsr a
        inc a
        sta ovy0
        ; the picture's map from OVBUF + 72 + npal*32
        lda npal
        asl a
        asl a
        asl a
        asl a
        asl a
        clc
        adc #$8000 + 72
        sta tmp                 ; the map in OVBUF
        stz my
@row:   lda my
        cmp pich
        bcs @rdone
        clc
        adc ovy0
        asl a
        asl a
        asl a
        asl a
        asl a
        clc
        adc ovx0
        asl a
        tax                     ; MAP1 offset (screen 0)
        stz mx
@col:   lda mx
        cmp picw
        bcs @cdone
        phx
        ldx tmp
        lda f:OVBUF & $FF0000,x
        plx
        sta f:MAP1,x
        inx
        inx
        inc tmp
        inc tmp
        inc mx
        bra @col
@cdone: inc my
        bra @row
@rdone: ; its tiles at 1.. (after the map)
        lda tmp
        sta src
        lda ntl2
        asl a
        asl a
        asl a
        asl a
        asl a
        tax
        lda #VBG1T + 16
        sta f:$002116
        sep #$20
        .a8
        lda #$18
        sta dmab
        rep #$20
        .a16
        lda #$01
        jsr dmago16
        ; the map whole, no scroll
        jsr map1up
        stz bg1h
        lda #$03FF
        sta bg1v
        ; the frame: its size (the reading window scaled), placed as before
        ; when it was (the start: the top left)
        jsr framesize
        jsr clampframe
        jsr frameoam
        sep #$20
        .a8
        lda #$81
        sta $4200
        rep #$20
        .a16
        rts

; hdrcheck: the reading level's header read once it has come (A 16)
.a16
hdrcheck:
        lda haveh
        beq @n
        rts
@n:     ; npso + 256 received?
        lda npso
        clc
        adc #256
        sta tmp
        lda npso + 2
        adc #$0000
        cmp rxtot + 2
        bcc @ok
        bne @no
        lda tmp
        cmp rxtot
        bcc @ok
@no:    rts
@ok:    lda npso
        ldx npso + 2
        jsr pkaddr
        ldy #$0000
        lda [ptr],y
        cmp #$504E              ; "NP"
        bne @no
        ldy #$0002
        lda [ptr],y
        cmp #$3153              ; "S1"
        bne @no
        ldy #$000A
        lda [ptr],y
        and #$00FF
        sta rw
        ldy #$000B
        lda [ptr],y
        and #$00FF
        sta rh
        ldy #$000C
        lda [ptr],y
        sta ntil
        ldy #$0010              ; the map, palettes, tiles: from npso
        lda [ptr],y
        clc
        adc npso
        sta mapo
        lda npso + 2
        adc #$0000
        sta mapo + 2
        ldy #$0014
        lda [ptr],y
        clc
        adc npso
        sta palo
        lda npso + 2
        adc #$0000
        sta palo + 2
        ldy #$0018
        lda [ptr],y
        clc
        adc npso
        sta tilo
        ldy #$001A
        lda [ptr],y
        adc npso + 2
        sta tilo + 2
        ; the packet's length: tilo + ntil * 32
        lda ntil
        sta tmp
        stz tmp2
        ldx #5
@sh:    asl tmp
        rol tmp2
        dex
        bne @sh
        lda tilo
        clc
        adc tmp
        sta pktlen
        lda tilo + 2
        adc tmp2
        sta pktlen + 2
        ; its colours: palettes 1-7 (from npso + 32) kept for reading
        lda #$0001
        sta haveh
        jsr framesize
        rts

; pkaddr: ptr = PSRAM address of packet offset A (low 16) | X (high) (A 16)
.a16
pkaddr: sta tmp3
        txa
        asl a
        sta tmp4
        lda tmp3
        asl a                   ; carry: bit 15
        lda tmp4
        adc #PKB
        sta ptr + 2
        lda tmp3
        ora #$8000
        sta ptr
        rts

; framesize: the frame on the overview as the reading window scaled: 256 x
; SHOWH reading pixels in picture pixels (picw / rw) (A 16)
.a16
framesize:
        lda haveh
        bne @h
        lda #$0040
        sta fw
        sta fh
        rts
@h:     lda picw
        xba                     ; * 256
        jsr divrw
        sta fw
        lda picw
        sta tmp
        lda #SHOWH
        jsr mul8                ; SHOWH * picw
        jsr divrw
        sta fh
        rts

; divrw: A / rw (A 16, 16-bit by 8-bit)
.a16
divrw:  sta f:$004204
        sep #$20
        .a8
        lda rw
        sta f:$004206
        nop
        nop
        nop
        nop
        nop
        nop
        nop
        nop
        rep #$20
        .a16
        lda f:$004214
        rts

; mul8: A (16 bits) * tmp (8 bits) -> A (A 16)
.a16
mul8:   sta tmp4
        lda tmp4
        and #$00FF
        sep #$20
        .a8
        sta f:$004202
        lda tmp
        sta f:$004203
        nop
        nop
        nop
        nop
        rep #$20
        .a16
        lda f:$004216
        sta tmp3
        lda tmp4
        xba
        and #$00FF
        sep #$20
        .a8
        sta f:$004202
        lda tmp
        sta f:$004203
        nop
        nop
        nop
        nop
        rep #$20
        .a16
        lda f:$004216
        xba
        and #$FF00
        clc
        adc tmp3
        rts

; clampframe: the frame within the picture (A 16)
.a16
clampframe:
        lda picw
        asl a
        asl a
        asl a
        sec
        sbc fw
        bpl @x
        lda #$0000
@x:     sta tmp
        lda cx
        bpl @x0
        lda #$0000
@x0:    cmp tmp
        bcc @x1
        lda tmp
@x1:    sta cx
        lda pich
        asl a
        asl a
        asl a
        sec
        sbc fh
        bpl @y
        lda #$0000
@y:     sta tmp
        lda cy
        bpl @y0
        lda #$0000
@y0:    cmp tmp
        bcc @y1
        lda tmp
@y1:    sta cy
        rts

; frameoam: the frame's sprites: lines along its four sides (A 16)
.a16
frameoam:
        jsr oamclear
        stz oamn
        lda ovx0
        asl a
        asl a
        asl a
        clc
        adc cx
        sta mx                  ; the frame's left on the screen
        lda ovy0
        asl a
        asl a
        asl a
        clc
        adc cy
        sta my                  ; its top
        ; top and bottom: tile 1 (a line at the top), the bottom flipped
        lda #$0000
        sta tmp
@hz:    lda tmp
        cmp fw
        bcs @hzd
        lda mx
        clc
        adc tmp
        tax
        lda my
        tay
        lda #$3001              ; tile 1, priority 3
        jsr oamput
        lda mx
        clc
        adc tmp
        tax
        lda my
        clc
        adc fh
        sec
        sbc #$0008
        tay
        lda #$B001              ; flipped vertically
        jsr oamput
        lda tmp
        clc
        adc #$0008
        sta tmp
        bra @hz
@hzd:   ; left and right: tile 2 (a line at the left), the right flipped
        lda #$0000
        sta tmp
@vt:    lda tmp
        cmp fh
        bcs @vtd
        ldx mx
        lda my
        clc
        adc tmp
        tay
        lda #$3002
        jsr oamput
        lda mx
        clc
        adc fw
        sec
        sbc #$0008
        tax
        lda my
        clc
        adc tmp
        tay
        lda #$7002              ; flipped horizontally
        jsr oamput
        lda tmp
        clc
        adc #$0008
        sta tmp
        bra @vt
@vtd:   lda #$0001
        sta oamreq
        rts

; oamput: a sprite at X, Y with A (tile | attributes << 8) (A 16)
.a16
oamput: pha
        lda oamn
        cmp #120
        bcs @full
        asl a
        asl a
        phx
        tax
        pla
        sep #$20
        .a8
        sta f:OAMB,x            ; x
        tya
        sta f:OAMB + 1,x        ; y
        rep #$20
        .a16
        pla
        sta f:OAMB + 2,x        ; tile, attributes
        inc oamn
        rts
@full:  pla
        rts

; oamclear: all sprites off the screen (A 16)
.a16
oamclear:
        ldx #$0000
@o:     lda #$F000              ; y 240
        sta f:OAMB,x
        lda #$0000
        sta f:OAMB + 2,x
        inx
        inx
        inx
        inx
        cpx #512
        bne @o
@h:     sta f:OAMB,x            ; the high table: x < 256, small
        inx
        inx
        cpx #544
        bne @h
        rts

; zoomin: reading where the frame is (A 16)
.a16
zoomin:
        lda haveh
        bne @h
        rts
@h:     ; pxx = cx * rw / picw, pyy = cy * rw / picw
        lda rw
        sta tmp
        lda cx
        jsr mul8
        jsr divpicw
        sta pxx
        lda rw
        sta tmp
        lda cy
        jsr mul8
        jsr divpicw
        sta pyy
        jsr fadeout16
        jsr oamclear
        lda #$0001
        sta oamreq
        lda #$0001
        sta mode
        lda #$7FFF              ; the paper's white behind the page
        sta back
        sta backreq
        jsr bandhelp
        jsr readlimits
        jsr fullbuild
        lda #$000F
        sta bright
        rts

; divpicw: A / picw (A 16)
.a16
divpicw:
        sta f:$004204
        sep #$20
        .a8
        lda picw
        sta f:$004206
        nop
        nop
        nop
        nop
        nop
        nop
        nop
        nop
        rep #$20
        .a16
        lda f:$004214
        rts

; readlimits: maxx, maxy, the position kept within them (A 16)
.a16
readlimits:
        lda rw
        asl a
        asl a
        asl a
        sec
        sbc #256
        bpl @x
        lda #$0000
@x:     sta maxx
        lda rh
        asl a
        asl a
        asl a
        sec
        sbc #224
        bpl @y
        lda #$0000
@y:     sta maxy
        lda pxx
        bpl @x0
        lda #$0000
@x0:    cmp maxx
        bcc @x1
        lda maxx
@x1:    sta pxx
        lda pyy
        bpl @y0
        lda #$0000
@y0:    cmp maxy
        bcc @y1
        lda maxy
@y1:    sta pyy
        rts

; rdframe: reading: B to the overview, L/R the page, the direction keys
; scroll (A 16)
.a16
rdframe:
        jsr pagekeys
        bcc @nk
        rts
@nk:    lda newb
        bit #$8000
        beq @nb
        jmp zoomout
@nb:    bit #$2000              ; Select: the list
        beq @ns
        jmp cnopen
@ns:    bit #$4000              ; Y: the nearest mark's text
        beq @ny
        jmp ynear
@ny:    jsr movespeed
        lda held
        bit #$0100
        beq @nr
        lda pxx
        clc
        adc tmp
        sta pxx
@nr:    lda held
        bit #$0200
        beq @nl
        lda pxx
        sec
        sbc tmp
        sta pxx
@nl:    lda held
        bit #$0400
        beq @nd
        lda pyy
        clc
        adc tmp
        sta pyy
@nd:    lda held
        bit #$0800
        beq @nu
        lda pyy
        sec
        sbc tmp
        sta pyy
@nu:    jsr readlimits
        jsr scrollwin
        jsr refresh
        lda pxx
        and #$01FF
        sta bg1h
        lda pyy
        dec a
        and #$03FF
        sta bg1v
        rts

; zoomout: back to the overview with the frame where reading was (A 16)
.a16
zoomout:
        jsr fadeout16
        stz mode
        lda #$1042
        sta back
        lda #$0001
        sta backreq
        ; cx = pxx * picw / rw
        lda picw
        sta tmp
        lda pxx
        jsr mul8
        jsr divrw
        sta cx
        lda picw
        sta tmp
        lda pyy
        jsr mul8
        jsr divrw
        sta cy
        jsr bandhelp
        jsr showov
        lda #$000F
        sta bright
        rts

; fullbuild: the reading window built whole at pxx, pyy in forced blank (A 16)
.a16
fullbuild:
        sep #$20
        .a8
        lda #$80
        sta $2100
        stz $4200
        rep #$20
        .a16
        jsr slotsinit
        jsr map1clear
        lda pxx
        lsr a
        lsr a
        lsr a
        sta wc0
        lda pyy
        lsr a
        lsr a
        lsr a
        sta wr0
        stz pending
        stz pendn
        jsr readpal
        lda #$0001
        sta direct
        stz lrow
@row:   lda lrow
        cmp #WROWS
        bcs @done
        stz lcol
@col:   lda lcol
        cmp #WCOLS
        bcs @rn
        clc
        adc wc0
        tax
        lda lrow
        clc
        adc wr0
        tay
        jsr loadplace
        inc lcol
        bra @col
@rn:    inc lrow
        sep #$20                ; (it takes frames: the stream received meanwhile)
        .a8
        jsr rxpoll
        rep #$20
        .a16
        bra @row
@done:  stz direct
        stz pendn               ; (refresh's first round counts its own)
        jsr map1up
        lda pxx
        and #$01FF
        sta bg1h
        lda pyy
        dec a
        and #$03FF
        sta bg1v
        stz pendr
        sep #$20
        .a8
        lda #$81
        sta $4200
        rep #$20
        .a16
        rts

; readpal: the reading level's colours (npso + 32: 7 x 16) into palettes
; 1-7 (forced blank) (A 16)
.a16
readpal:
        lda npso
        clc
        adc #32
        pha
        lda npso + 2
        adc #$0000
        tax
        pla
        jsr pkaddr
        sep #$20
        .a8
        lda #16
        sta $2121
        rep #$20
        .a16
        ldy #$0000
@p:     lda [ptr],y
        sep #$20
        .a8
        sta $2122
        xba
        sta $2122
        rep #$20
        .a16
        iny
        iny
        cpy #224
        bne @p
        rts

; slotsinit: no tile has a place in VRAM; all places but 0 free (A 16).
; SLOTOF is all 0 but for the tiles that own a place (OWNER): those cleared.
; (Not by a DMA through the WRAM port: one from WRAM to WRAM writes nothing.)
.a16
slotsinit:
        ldx #2
@o:     lda f:OWNER,x
        beq @on
        asl a
        phx
        tax
        lda #$0000
        sta f:SLOTOF,x
        plx
@on:    inx
        inx
        cpx #2048
        bne @o
        ; REFS and OWNER: 0
        ldx #$0000
        lda #$0000
@r:     sta f:REFS,x
        sta f:OWNER,x
        inx
        inx
        cpx #2048
        bne @r
        ; the free places: 1023 down to 1 (popped from the top: 1 first)
        ldx #$0000
        lda #1023
@f:     sta f:FREEST,x
        inx
        inx
        dec a
        bne @f
        lda #1023
        sta nfree
        stz stagen
        rts

; map1clear: BG1's map in WRAM all paper (A 16)
.a16
map1clear:
        ldx #$0000
        lda #$0000
@c:     sta f:MAP1,x
        inx
        inx
        cpx #4096
        bne @c
        rts

; map1up: BG1's map whole into VRAM (forced blank) (A 16)
.a16
map1up: lda #VBG1MAP
        sta f:$002116
        lda #.loword(MAP1)
        sta src
        lda #^MAP1
        sta src + 2
        sep #$20
        .a8
        lda #$18
        sta dmab
        rep #$20
        .a16
        ldx #4096
        lda #$01
        jsr dmago16
        rts

; mapoff: X = MAP1's offset for tile column mx, row my (wrapped) (A 16)
.a16
mapoff: lda my
        and #$001F
        asl a
        asl a
        asl a
        asl a
        asl a
        sta mot
        lda mx
        and #$003F
        cmp #32
        bcc @s0
        and #$001F
        clc
        adc #1024
@s0:    clc
        adc mot
        asl a
        tax
        rts

; loadplace: tile column X, row Y of the page into the window's map: its
; tile given a VRAM place (or the one it has) (A 16)
.a16
loadplace:
        stx mx
        sty my
        jsr mapoff
        phx
        stz ent
        lda mx
        cmp rw
        bcc :+
        jmp @put
:
        lda my
        cmp rh
        bcc :+
        jmp @put
:
        ; the map entry: mapo + (my * rw + mx) * 2
        lda rw
        sta tmp
        lda my
        jsr mul8
        clc
        adc mx
        asl a
        clc
        adc mapo
        sta tmp2
        lda mapo + 2
        adc #$0000
        tax
        ; received?
        cpx rxtot + 2
        bcc @mok
        bne @miss0
        lda tmp2
        inc a
        cmp rxtot
        bcc @mok
@miss0: jmp @miss
@mok:   lda tmp2
        jsr pkaddr
        lda [ptr]
        beq @put                ; paper
        sta tid
        ; its place
        asl a
        tax
        lda f:SLOTOF,x
        beq @new
        sta slot
        asl a
        tax
        lda f:REFS,x
        inc a
        sta f:REFS,x
        bra @ent
@new:   lda direct
        bne @nd
        lda stagen
        cmp #64
        bcs @miss
@nd:    jsr tilehere
        bcs @miss
        lda nfree
        beq @miss
        dec a
        sta nfree
        asl a
        tax
        lda f:FREEST,x
        sta slot
        asl a
        tax
        lda #$0001
        sta f:REFS,x
        lda tid
        sta f:OWNER,x
        asl a
        tax
        lda slot
        sta f:SLOTOF,x
        jsr tilecopy
@ent:   ; the entry: place | palette << 10
        lda tid
        dec a
        clc
        adc palo
        sta tmp2
        lda palo + 2
        adc #$0000
        tax
        lda tmp2
        jsr pkaddr
        lda [ptr]
        and #$0007
        xba
        asl a
        asl a
        ora slot
        sta ent
        bra @put
@miss:  inc pending
        inc pendn
@put:   plx
        lda ent
        sta f:MAP1,x
        rts

; tilehere: carry clear when tile tid's 32 bytes have come; ptr points at
; them (A 16)
.a16
tilehere:
        lda tid
        dec a
        sta tmp2
        stz tmp4
        ldx #5
@s:     asl tmp2
        rol tmp4
        dex
        bne @s
        lda tmp2
        clc
        adc tilo
        sta tmp2
        lda tmp4
        adc tilo + 2
        tax
        lda tmp2
        clc
        adc #32
        sta tmp4
        txa
        adc #$0000
        cmp rxtot + 2
        bcc @ok
        bne @no
        lda tmp4
        cmp rxtot
        beq @ok
        bcs @no
@ok:    lda tmp2
        jsr pkaddr
        clc
        rts
@no:    sec
        rts

; tilecopy: the tile at ptr to VRAM place slot: at once (forced blank) or
; staged for the vblank (A 16)
.a16
tilecopy:
        lda direct
        beq @stage
        lda slot
        asl a
        asl a
        asl a
        asl a
        clc
        adc #VBG1T
        sta f:$002116
        ldy #$0000
@d:     lda [ptr],y
        sta f:$002118
        iny
        iny
        cpy #32
        bne @d
        rts
@stage: lda stagen
        asl a
        tax
        lda slot
        asl a
        asl a
        asl a
        asl a
        clc
        adc #VBG1T
        sta f:STAGEV,x
        lda stagen
        asl a
        asl a
        asl a
        asl a
        asl a
        tax
        ldy #$0000
@s:     lda [ptr],y
        sta f:STAGE,x
        inx
        inx
        iny
        iny
        cpy #32
        bne @s
        inc stagen
        rts

; release: the window's map entry at tile column X, row Y let go: its
; place freed when nothing else shows it (A 16)
.a16
release:
        stx mx
        sty my
        jsr mapoff
        lda f:MAP1,x
        and #$03FF
        beq @z
        sta slot
        lda #$0000
        sta f:MAP1,x
        lda slot
        asl a
        tax
        lda f:REFS,x
        dec a
        sta f:REFS,x
        bne @z
        lda f:OWNER,x           ; nothing shows it: free
        asl a
        tax
        lda #$0000
        sta f:SLOTOF,x
        lda nfree
        asl a
        tax
        lda slot
        sta f:FREEST,x
        inc nfree
@z:     rts

; scrollwin: the window follows pxx, pyy: a column or a row in, one out
; (A 16)
.a16
scrollwin:
        lda pxx
        lsr a
        lsr a
        lsr a
        cmp wc0
        beq @cy
        bcc @left
        ; right: column wc0 out, wc0 + WCOLS in
        lda wc0
        jsr colout
        lda wc0
        clc
        adc #WCOLS
        jsr colin
        inc wc0
        bra @cy
@left:  lda wc0
        clc
        adc #WCOLS - 1
        jsr colout
        lda wc0
        dec a
        jsr colin
        dec wc0
@cy:    lda pyy
        lsr a
        lsr a
        lsr a
        cmp wr0
        beq @done
        bcc @up
        lda wr0
        jsr rowout
        lda wr0
        clc
        adc #WROWS
        jsr rowin
        inc wr0
        bra @done
@up:    lda wr0
        clc
        adc #WROWS - 1
        jsr rowout
        lda wr0
        dec a
        jsr rowin
        dec wr0
@done:  rts

; colout, colin: page column A out of the window, into it (the window's
; rows) (A 16)
.a16
colout: sta lcol
        stz lrow
@r:     lda lrow
        cmp #WROWS
        bcs @d
        clc
        adc wr0
        tay
        ldx lcol
        jsr release
        inc lrow
        bra @r
@d:     rts

colin:  sta colx
        sta lcol
        stz lrow
@r:     lda lrow
        cmp #WROWS
        bcs @d
        clc
        adc wr0
        tay
        ldx lcol
        jsr loadplace
        inc lrow
        bra @r
@d:     ; the column for the vblank: its 32 map rows
        lda colx
        sta mx
        stz my
        ldy #$0000
@g:     jsr mapoff
        lda f:MAP1,x
        tyx
        sta f:MCOL,x
        iny
        iny
        inc my
        lda my
        cmp #32
        bne @g
        lda colx
        and #$003F
        sta colx
        lda #$0001
        sta colreq
        rts

; rowout, rowin: page row A out of the window, into it (the window's columns)
.a16
rowout: sta lrow
        stz lcol
@c:     lda lcol
        cmp #WCOLS
        bcs @d
        clc
        adc wc0
        tax
        ldy lrow
        jsr release
        inc lcol
        bra @c
@d:     rts

rowin:  sta rowy
        sta lrow
        stz lcol
@c:     lda lcol
        cmp #WCOLS
        bcs @d
        clc
        adc wc0
        tax
        ldy lrow
        jsr loadplace
        inc lcol
        bra @c
@d:     lda rowy
        and #$001F
        sta rowy
        lda #$0001
        sta rowreq
        rts

; refresh: while places show paper for tiles not here yet, a row of the
; window looked at again each frame (once nothing else is going up) (A 16)
.a16
refresh:
        lda pending
        bne @p
        rts
@p:     lda rowreq
        ora colreq
        bne @out
        lda pendr
        cmp #WROWS
        bcc @r
        stz pendr               ; a round over: another while it missed any
        lda pendn
        stz pendn
        sta pending
        bne :+
        rts
:       lda #$0000
@r:     clc
        adc wr0
        sta lrow
        stz lcol
@c:     lda lcol
        cmp #WCOLS
        bcs @d
        clc
        adc wc0
        sta mx
        lda lrow
        sta my
        jsr mapoff
        lda f:MAP1,x
        bne @nx                 ; (shown: as it is)
        lda lcol
        clc
        adc wc0
        tax
        ldy lrow
        jsr loadplace
@nx:    inc lcol
        bra @c
@d:     lda lrow
        and #$001F
        sta rowy
        lda #$0001
        sta rowreq
        inc pendr
@out:   rts

; rx1poll: the frames waiting on stream 1 (a mark's text) into WRAM TEXTB:
; from its first frame to its last (A 8)
.a8
.i16
rx1poll:
        lda t1ch
        ora t1ch + 1
        bne @go
        rts
@go:    lda $218A
        bne @f0
        rts
@f0:    sta t1left
        stz t1left + 1
@frame: lda $218B
        sta t1st
        and #$10
        beq @mid
        lda t1done              ; (all of it here: its repeats left out)
        bne @mid
        lda #$01                ; its first frame
        sta t1on
        stz t1done
        stz t1y
        stz t1y + 1
@mid:   lda t1on
        beq @skip
        lda t1done
        bne @skip
        rep #$20
        .a16
        lda t1y
        cmp #TEXTMAX - 22 + 1
        sep #$20
        .a8
        bcs @skip
        ldx t1y
        ldy #22
@c:     lda $218C
        sta f:TEXTB,x
        inx
        dey
        bne @c
        stx t1y
        bra @end
@skip:  ldy #22
@s:     lda $218C
        dey
        bne @s
@end:   lda t1st
        bpl @nl
        lda t1on
        beq @nl
        sta t1done
@nl:    dec t1left
        bne @frame
        rts

; tune1: stream 1 to channel t1ch, the text received from its start (A 16)
.a16
tune1:  stz t1on
        stz t1done
        stz t1y
        sep #$20
        .a8
        lda t1ch
        sta $2188
        lda t1ch + 1
        sta $2189
        lda #$01
        sta $218B
        sta $218C
        rep #$20
        .a16
        rts

; keyrep: the direction keys pressed now, or held (again after 16 frames,
; then every 4) (A 16)
.a16
keyrep: lda held
        and #$0F00
        bne @h
        stz rpt
        rts
@h:     lda newb
        and #$0F00
        beq @r
        pha
        lda #16
        sta rpt
        pla
        rts
@r:     dec rpt
        bne @n
        lda #4
        sta rpt
        lda held
        and #$0F00
        rts
@n:     lda #$0000
        rts

; mkent: Y = mark A's entry in the document (bank $80) (A 16)
.a16
mkent:  asl a
        asl a
        asl a
        asl a
        asl a
        clc
        adc #D_MARK0
        tay
        rts

; pgtext: carry set when a mark on this page has a text (A 16)
.a16
pgtext: ldx #$0000
@k:     cpx D_MARKS
        bcs @no
        txa
        jsr mkent
        lda $0000,y
        cmp page
        bne @n
        lda $0004,y
        bne @yes
@n:     inx
        bra @k
@no:    clc
        rts
@yes:   sec
        rts

; scrin: the list's and a text's screen: BG3 alone on the paper (A 16)
.a16
scrin:  lda #$0004
        sta tm
        lda #$7FFF
        sta back
        lda #$0001
        sta backreq
        rts

; clr3: BG3's rows 1-26 clear (A 16)
.a16
clr3:   ldx #64
        lda #$0000
@c:     sta f:MAP3,x
        inx
        inx
        cpx #27 * 64
        bne @c
        lda #$0001
        sta dirty3
        rts

; selbar: the line picked: columns 1-30 of the row at X (its column 1) a
; band, its letters on it (toff) (A 16)
.a16
selbar: ldy #30
        lda #BAND | $2000
@b:     sta f:MAP3,x
        inx
        inx
        dey
        bne @b
        lda #BAND
        sta toff
        rts

; cnopen: the list (Select): the page to go to, then the marks (A 16)
.a16
cnopen: lda mode
        sta prevmode
        lda #$0002
        sta mode
        stz cur
        stz ctop
        lda page
        sta gopage
        jsr scrin
        jmp cndraw

; cnback: from the list or a text back to the page's view (prevmode) (A 16)
.a16
cnback: lda prevmode
        sta mode
        lda #$0015
        sta tm
        lda #$1042
        ldx mode
        beq :+
        lda #$7FFF
:       sta back
        lda #$0001
        sta backreq
        jsr clr3
        jsr bandtop
        jsr bandhelp
        lda #$FFFF
        sta lastpct
        rts

; cndraw: the list on BG3 (A 16)
.a16
cndraw: jsr clr3
        jsr bandtop
        lda #$FFFF              ; (the share received drawn again)
        sta lastpct
        stz toff
        ldx #2 * 64 + 4         ; the issue and the pages
        ldy #.loword(D_SUB)
        lda #COLS
        jsr putstr
        lda cur                 ; the page to go to
        bne @pn
        ldx #4 * 64 + 2
        jsr selbar
@pn:    ldx #4 * 64 + 4
        ldy #.loword(s_page)
        lda #COLS
        jsr putstr
        lda gopage
        jsr putnum3l
        ldy #.loword(s_of)
        lda #8
        jsr putstr
        lda pages
        jsr putnum3l
        stz toff
        lda D_MARKS
        bne @mk
        ldx #CNTOP * 64 + 4
        ldy #.loword(s_nomarks)
        lda #COLS
        jsr putstr
        jmp @end
@mk:    stz lrow
@r:     lda lrow
        cmp #CNROWS
        bcs @end
        clc
        adc ctop
        cmp D_MARKS
        bcs @end
        sta tmp5                ; the mark
        lda lrow
        clc
        adc #CNTOP
        asl a
        asl a
        asl a
        asl a
        asl a
        asl a
        sta lcol                ; its row in MAP3
        lda cur
        dec a
        cmp tmp5
        bne @ns
        ldx lcol
        inx
        inx
        jsr selbar
@ns:    lda tmp5
        jsr mkent
        phy
        lda $0000,y             ; "  3 The review"
        ldx lcol
        inx
        inx
        inx
        inx
        jsr putnum3
        lda #' '
        jsr putcx
        ply
        tya
        clc
        adc #6
        tay
        lda #25
        jsr putstr
        stz toff
        inc lrow
        bra @r
@end:   lda ctop                ; more above, more below
        beq :+
        ldx #CNTOP * 64 + 62
        lda #'^'
        jsr putcx
:       lda ctop
        clc
        adc #CNROWS
        cmp D_MARKS
        bcs :+
        ldx #(CNTOP + CNROWS - 1) * 64 + 62
        lda #'v'
        jsr putcx
:       jsr bandhelp
        lda #$0001
        sta dirty3
        rts

; cnframe: the list: up and down pick a line, left and right (L and R: by
; 10) the page, A goes, Y a mark's text, B or Select back (A 16)
.a16
cnframe:
        lda newb
        bit #$A000
        beq @nb
        jmp cnback
@nb:    bit #$0080              ; A
        beq @na
        lda cur
        bne :+
        jmp gotopage
:       dec a
        jmp gotomark
@na:    bit #$4000              ; Y: the mark's text
        beq @ny
        lda cur
        beq @ny
        dec a
        pha
        jsr mkent
        pla
        ldx $0004,y
        beq @ny
        jmp txopen
@ny:    jsr keyrep
        sta tmp5
        stz tdirty
        bit #$0800              ; up
        beq @nu
        lda cur
        beq @nu
        dec cur
        inc tdirty
@nu:    lda tmp5
        bit #$0400              ; down
        beq @nd
        lda cur
        cmp D_MARKS
        bcs @nd
        inc cur
        inc tdirty
@nd:    lda cur                 ; the page line: left, right, L, R
        bne @scr
        lda tmp5
        bit #$0200
        beq :+
        lda #$FFFF
        jsr gopadd
:       lda tmp5
        bit #$0100
        beq :+
        lda #$0001
        jsr gopadd
:       lda newb
        bit #$0020
        beq :+
        lda #$FFF6             ; -10
        jsr gopadd
:       lda newb
        bit #$0010
        beq @scr
        lda #10
        jsr gopadd
@scr:   lda cur                 ; the picked mark within the rows shown
        beq @drw
        dec a
        cmp ctop
        bcs :+
        sta ctop
        inc tdirty
:       lda cur
        sec
        sbc #CNROWS
        bmi @drw
        cmp ctop
        bcc @drw
        beq @drw
        sta ctop
        inc tdirty
@drw:   lda tdirty
        beq :+
        jsr cndraw
:       rts

; gopadd: the list's page on by A, within 1..pages (A 16)
.a16
gopadd: clc
        adc gopage
        bmi @lo
        beq @lo
        cmp pages
        bcc @ok
        lda pages
        bra @ok
@lo:    lda #$0001
@ok:    sta gopage
        inc tdirty
        rts

; gotopage: the list's page: its overview (the same page: back to it) (A 16)
.a16
gotopage:
        lda gopage
        cmp page
        bne @new
        jmp cnback
@new:   sta page
        stz jmpk
        jsr newpage
        rts

; newpage: the screen of the page's views again and page's packet asked for
; (its overview first) (A 16)
.a16
newpage:
        lda #$0015
        sta tm
        jsr clr3
        jsr oamclear
        lda #$0001
        sta oamreq
        jsr loadpage
        lda #$000F
        sta bright
        rts

; gotomark: mark A: its page, read at its centre (once its level is here)
; (A 16)
.a16
gotomark:
        jsr mkent
        lda $0002,y
        and #$00FF
        sta jx
        lda $0003,y
        and #$00FF
        sta jy
        lda #$0001
        sta jmpk
        lda $0000,y
        cmp page
        beq @same
        sta page
        jmp newpage
@same:  jsr cnback
        lda ovok
        beq @w
        lda haveh
        beq @w
        jmp dojump
@w:     stz mode                ; (the overview goes on to it)
        rts

; dojump: reading at the mark (jx, jy) with the frame centred on it (A 16)
.a16
dojump: stz jmpk
        lda jx                  ; cx = jx * picw * 8 / 256 - fw / 2
        sta tmp
        lda picw
        asl a
        asl a
        asl a
        jsr mul8
        xba
        and #$00FF
        sta cx
        lda fw
        lsr a
        sta tmp5
        lda cx
        sec
        sbc tmp5
        bpl :+
        lda #$0000
:       sta cx
        lda jy                  ; cy likewise
        sta tmp
        lda pich
        asl a
        asl a
        asl a
        jsr mul8
        xba
        and #$00FF
        sta cy
        lda fh
        lsr a
        sta tmp5
        lda cy
        sec
        sbc tmp5
        bpl :+
        lda #$0000
:       sta cy
        jsr clampframe
        jmp zoomin

; ynear: the text of the mark on this page nearest the view's centre (the
; frame's on the overview), none when no mark there has a text (A 16)
.a16
ynear:  stz vx
        stz vy
        lda haveh
        beq @c
        lda mode
        bne @rd
        lda rw                  ; the frame's place as reading would have it
        sta tmp
        lda cx
        jsr mul8
        jsr divpicw
        sta vx
        lda rw
        sta tmp
        lda cy
        jsr mul8
        jsr divpicw
        sta vy
        bra @c
@rd:    lda pxx
        sta vx
        lda pyy
        sta vy
@c:     lda vx
        clc
        adc #128
        sta vx
        lda vy
        clc
        adc #SHOWH / 2
        sta vy
        lda #$FFFF
        sta bestd
        sta best
        ldx #$0000
@k:     cpx D_MARKS
        bcs @done
        txa
        jsr mkent
        lda $0000,y
        cmp page
        bne @n
        lda $0004,y
        beq @n
        lda $0002,y             ; its centre: jx * rw / 32, jy * rh / 32
        and #$00FF
        sta tmp
        lda rw
        jsr mul8
        lsr a
        lsr a
        lsr a
        lsr a
        lsr a
        sec
        sbc vx
        bpl :+
        eor #$FFFF
        inc a
:       sta tmp5
        lda $0003,y
        and #$00FF
        sta tmp
        lda rh
        jsr mul8
        lsr a
        lsr a
        lsr a
        lsr a
        lsr a
        sec
        sbc vy
        bpl :+
        eor #$FFFF
        inc a
:       clc
        adc tmp5
        cmp bestd
        bcs @n
        sta bestd
        stx best
@n:     inx
        bra @k
@done:  lda best
        cmp #$FFFF
        beq @none
        jmp txopen
@none:  rts

; txopen: mark A's text (Y): received on stream 1 and shown as it comes
; (A 16)
.a16
txopen: pha
        jsr mkent
        lda $0004,y
        sta t1ch
        pla
        jsr mkent
        tya
        clc
        adc #6
        sta tmark               ; its title
        lda mode
        sta txfrom
        cmp #$0002
        beq :+
        sta prevmode
:       lda #$0003
        sta mode
        stz tline
        stz tlines
        jsr scrin
        jsr tune1
        jsr txdraw
        jmp bandhelp

; txclose: stream 1 off, back to the list or the page (A 16)
.a16
txclose:
        stz t1ch
        sep #$20
        .a8
        stz $2188
        stz $2189
        rep #$20
        .a16
        lda txfrom
        cmp #$0002
        bne @pg
        sta mode
        jmp cndraw
@pg:    jmp cnback

; txavail: A = the text's lines here (A 16)
.a16
txavail:
        lda t1y
        cmp #6
        bcc @none
        lda f:TEXTB
        cmp #$504E              ; "NPMT"
        bne @none
        lda f:TEXTB + 2
        cmp #$544D
        bne @none
        lda t1done
        bne @all
        lda t1y
        sec
        sbc #6
        sta f:$004204
        sep #$20
        .a8
        lda #28
        sta f:$004206
        nop
        nop
        nop
        nop
        nop
        nop
        nop
        nop
        rep #$20
        .a16
        lda f:$004214
        cmp f:TEXTB + 4
        bcc @r
@all:   lda f:TEXTB + 4
@r:     rts
@none:  lda #$0000
        rts

; txframe: a text: up and down a line (held: on), L and R a screen, B back
; (A 16)
.a16
txframe:
        lda newb
        bit #$8000
        beq @nb
        jmp txclose
@nb:    stz tdirty
        jsr txavail
        cmp tlines
        beq @same
        sta tlines
        inc tdirty
@same:  jsr keyrep
        sta tmp5
        bit #$0800
        beq @nu
        lda tline
        beq @nu
        dec tline
        inc tdirty
@nu:    lda newb
        bit #$0020              ; L: a screen up
        beq @nl
        lda tline
        sec
        sbc #TXROWS - 2
        bpl :+
        lda #$0000
:       sta tline
        inc tdirty
@nl:    jsr txmax               ; A = the last first line
        sta tmp4
        lda tmp5
        bit #$0400
        beq @nd
        lda tline
        cmp tmp4
        bcs @nd
        inc tline
        inc tdirty
@nd:    lda newb
        bit #$0010              ; R: a screen down
        beq @nr
        lda tline
        clc
        adc #TXROWS - 2
        cmp tmp4
        bcc :+
        lda tmp4
:       sta tline
        inc tdirty
@nr:    lda tdirty
        beq :+
        jsr txdraw
:       rts

; txmax: A = the last line the text can start the screen with (A 16)
.a16
txmax:  lda tlines
        sec
        sbc #TXROWS
        bpl :+
        lda #$0000
:       rts

; txdraw: the text on BG3: its title on the band, its lines from tline
; (A 16)
.a16
txdraw: jsr clr3
        ldx #$0000              ; the band: the mark's title
        lda #BAND | $2000
@b:     sta f:MAP3,x
        inx
        inx
        cpx #64
        bne @b
        lda #BAND
        sta toff
        ldx #4
        ldy tmark
        lda #26
        jsr putstr
        stz toff
        lda tlines
        bne @lines
        ldx #TXTOP * 64 + 4
        ldy #.loword(s_load)
        lda t1done
        beq :+
        ldy #.loword(s_notext)
:       lda #COLS
        jsr putstr
        jmp @done
@lines: stz lrow
@row:   lda lrow
        cmp #TXROWS
        bcs @arr
        clc
        adc tline
        cmp tlines
        bcs @arr
        sta tmp5                ; TEXTB + 6 + line * 28
        asl a
        asl a
        asl a
        asl a
        asl a
        sta tmp
        lda tmp5
        asl a
        asl a
        sta tmp2
        lda tmp
        sec
        sbc tmp2
        clc
        adc #.loword(TEXTB) + 6
        sta ptr
        lda #^TEXTB
        sta ptr + 2
        lda lrow
        clc
        adc #TXTOP
        asl a
        asl a
        asl a
        asl a
        asl a
        asl a
        clc
        adc #4
        tax
        ldy #$0000
@ch:    lda [ptr],y
        jsr putcx
        iny
        cpy #28
        bne @ch
        inc lrow
        bra @row
@arr:   lda tline               ; more above, more below
        beq :+
        ldx #TXTOP * 64 + 62
        lda #'^'
        jsr putcx
:       jsr txmax
        cmp tline
        beq @done
        bcc @done
        ldx #(TXTOP + TXROWS - 1) * 64 + 62
        lda #'v'
        jsr putcx
@done:  lda #$0001
        sta dirty3
        rts

; bandtop: the top band: the magazine's name and the page (A 16)
.a16
bandtop:
        ldx #$0000
        lda #BAND | $2000
@b:     sta f:MAP3,x
        inx
        inx
        cpx #64
        bne @b
        lda #BAND
        sta toff
        ldx #2
        ldy #.loword(D_TITLE)
        lda #20
        jsr putstr
        ; the page: "nn/nn" at the right
        lda page
        ldx #50
        jsr putnum3
        lda #'/'
        jsr putcx
        lda pages
        jsr putnum3l
        lda #$0001
        sta dirty3
        rts

; bandhelp: the bottom band's keys for the mode (A 16)
.a16
bandhelp:
        ldx #27 * 64
        lda #BAND | $2000
@b:     sta f:MAP3,x
        inx
        inx
        cpx #28 * 64
        bne @b
        ldy #.loword(s_ovhelp)
        lda mode
        beq @o
        cmp #$0001
        bne @n1
        ldy #.loword(s_rdhelp)  ; reading: Y when the page has a text
        jsr pgtext
        bcc @o
        ldy #.loword(s_rdhelpy)
        bra @o
@n1:    cmp #$0003
        bne @n3
        ldy #.loword(s_txhelp)
        bra @o
@n3:    ldy #.loword(s_cnpage)  ; the list: by its line
        lda cur
        beq @o
        dec a
        jsr mkent
        lda $0004,y
        ldy #.loword(s_cnmark)
        cmp #$0000
        beq @o
        ldy #.loword(s_cnmarky)
@o:     lda #BAND
        sta toff
        ldx #27 * 64 + 4
        lda #COLS
        jsr putstr
        lda #$0001
        sta dirty3
        rts

; bandload: "nn%" on the top band while the page comes (A 16)
.a16
bandload:
        lda haveh
        bne :+
        jmp @no
:
        lda rxdone
        bne @full
        ; (rxtot >> 12) * 100 / (pktlen >> 12), both below 256
        lda pktlen + 2
        ldx pktlen
        jsr shr12
        beq @no
        sta tmp2
        lda rxtot + 2
        ldx rxtot
        jsr shr12
        sep #$20
        .a8
        sta f:$004202
        lda #100
        sta f:$004203
        nop
        nop
        nop
        nop
        rep #$20
        .a16
        lda f:$004216
        sta f:$004204
        sep #$20
        .a8
        lda tmp2
        sta f:$004206
        nop
        nop
        nop
        nop
        nop
        nop
        nop
        nop
        rep #$20
        .a16
        lda f:$004214
        cmp #100
        bcc @show
        lda #99
        bra @show
@full:  lda #100
@show:  cmp lastpct
        beq @no
        sta lastpct
        cmp #100
        bcs @clr
        ldx #38
        jsr putnum3
        lda #'%'
        jsr putcx
        bra @d
@clr:   ldx #38
        lda #' '
        jsr putcx
        lda #' '
        jsr putcx
        lda #' '
        jsr putcx
        lda #' '
        jsr putcx
@d:     lda #$0001
        sta dirty3
@no:    rts

; shr12: (A << 16 | X) >> 12, at most 255 (A 16)
.a16
shr12:  asl a
        asl a
        asl a
        asl a
        sta tmp
        txa
        xba
        lsr a
        lsr a
        lsr a
        lsr a
        and #$000F
        ora tmp
        cmp #256
        bcc @k
        lda #255
@k:     rts

; putstr: up to A characters of the string at Y (bank $80, 0 or the count
; ends it) at MAP3 offset X, on the band (A 16)
.a16
putstr: sta tmp
@c:     lda tmp
        beq @d
        lda $0000,y
        and #$00FF
        beq @d
        jsr putcx
        iny
        dec tmp
        bra @c
@d:     rts

; putcx: character A at MAP3 offset X on the band, X on (A 16)
.a16
putcx:  jsr glyph
        ora #$2000              ; priority
        sta f:MAP3,x
        inx
        inx
        rts

; putnum3: A (0-999) right-aligned in three places at X; putnum3l: left-
; aligned, as wide as it is (A 16)
.a16
putnum3:
        jsr digits
        lda tmp4
        bne @h
        lda #' '
        jsr putcx
        lda tmp3
        bne @t
        lda #' '
        jsr putcx
        bra @o
@h:     clc
        adc #'0'
        jsr putcx
@t:     lda tmp3
        clc
        adc #'0'
        jsr putcx
@o:     lda tmp2
        clc
        adc #'0'
        jmp putcx

putnum3l:
        jsr digits
        lda tmp4
        beq @t
        clc
        adc #'0'
        jsr putcx
        bra @t1
@t:     lda tmp3
        beq @o
@t1:    lda tmp3
        clc
        adc #'0'
        jsr putcx
@o:     lda tmp2
        clc
        adc #'0'
        jmp putcx

; digits: A (0-999) as hundreds tmp4, tens tmp3, ones tmp2 (A 16)
.a16
digits: phx
        sta f:$004204
        sep #$20
        .a8
        lda #10
        sta f:$004206
        nop
        nop
        nop
        nop
        nop
        nop
        nop
        nop
        rep #$20
        .a16
        lda f:$004216
        sta tmp2
        lda f:$004214
        sta f:$004204
        sep #$20
        .a8
        lda #10
        sta f:$004206
        nop
        nop
        nop
        nop
        nop
        nop
        nop
        nop
        rep #$20
        .a16
        lda f:$004216
        sta tmp3
        lda f:$004214
        sta tmp4
        plx
        rts

; glyph: the font's tile for character A (with toff) (A 16)
.a16
glyph:  and #$00FF
        cmp #$20
        bcc @sp
        cmp #$7F
        bcc @asc
        cmp #$A0
        bcc @sp
        sbc #$41
        bra @t
@asc:   sec
        sbc #$20
        bra @t
@sp:    lda #$0000
@t:     clc
        adc toff
        rts

; fadeout16: the screen faded to black (A 16)
.a16
fadeout16:
        sep #$20
        .a8
@f:     lda bright
        beq @d
        dec bright
        lda bright
        sta curb
        jsr waitnmi
        bra @f
@d:     rep #$20
        .a16
        rts

.a8
waitnmi:
@w:     lda nmiflag
        beq @w
        stz nmiflag
        jmp rxpoll

; dmagox: DMA channel 0 mode 0 to register dmab, from src (3 bytes), X bytes
; (A 16 in and out)
.a16
dmagox: lda #$0000
dmago16:
        sep #$20
        .a8
        sta $4300
        lda dmab
        sta $4301
        rep #$20
        .a16
        lda src
        sta $4302
        sep #$20
        .a8
        lda src + 2
        sta $4304
        rep #$20
        .a16
        txa
        sta $4305
        sep #$20
        .a8
        lda #$01
        sta $420B
        rep #$20
        .a16
        rts

; leave: back to the town (the BIOS's warm reboot hook), the memory pack
; reading again (as viewer.s leave)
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
        stz $218E
        stz $218F
        stz $2188
        stz $2189
        lda #$FF
        sta f:$C00000
        jml $105C3C

; nmi: the registers, what the frame staged into VRAM, OAM, BG3's map
nmi:
        rep #$30
        .a16
        .i16
        pha
        phx
        phy
        phb
        phd
        lda #$0000
        tcd
        sep #$20
        .a8
        lda #$80
        pha
        plb
        lda $4210
        lda #$80
        sta $2100
        lda ready
        bne @rdy
        jmp @n3
@rdy:   ; the backdrop
        lda backreq
        beq @nb
        stz $2121
        lda back
        sta $2122
        lda back + 1
        sta $2122
        stz backreq
@nb:    ; the reading level's palettes when reading starts (requested by
        ; fullbuild through palreq: done there in forced blank)
        lda #$80
        sta $2115
        ; staged tiles
        rep #$20
        .a16
        ldy #$0000
@st:    cpy stagen
        bcs @std
        tya
        asl a
        tax
        lda f:STAGEV,x
        sta $2116
        lda #$1801
        sta $4300
        tya
        asl a
        asl a
        asl a
        asl a
        asl a
        clc
        adc #.loword(STAGE)
        sta $4302
        sep #$20
        .a8
        lda #^STAGE
        sta $4304
        rep #$20
        .a16
        lda #32
        sta $4305
        sep #$20
        .a8
        lda #$01
        sta $420B
        rep #$20
        .a16
        iny
        bra @st
@std:   stz stagen
        ; a map column (32 words down: VRAM steps 32)
        lda colreq
        beq @nc
        sep #$20
        .a8
        lda #$81
        sta $2115
        rep #$20
        .a16
        lda colx
        cmp #32
        bcc @c0
        and #$001F
        clc
        adc #$0400
@c0:    clc
        adc #VBG1MAP
        sta $2116
        lda #$1801
        sta $4300
        lda #.loword(MCOL)
        sta $4302
        sep #$20
        .a8
        lda #^MCOL
        sta $4304
        rep #$20
        .a16
        lda #64
        sta $4305
        sep #$20
        .a8
        lda #$01
        sta $420B
        lda #$80
        sta $2115
        rep #$20
        .a16
        stz colreq
@nc:    ; a map row (rowy) in both screens, or the whole map (rowy $FFFF)
        lda rowreq
        beq @nr
        lda rowy
        asl a
        asl a
        asl a
        asl a
        asl a
        pha
        clc
        adc #VBG1MAP
        sta $2116
        lda #$1801
        sta $4300
        pla
        pha
        asl a
        clc
        adc #.loword(MAP1)
        sta $4302
        sep #$20
        .a8
        lda #^MAP1
        sta $4304
        rep #$20
        .a16
        lda #64
        sta $4305
        sep #$20
        .a8
        lda #$01
        sta $420B
        rep #$20
        .a16
        pla
        pha
        clc
        adc #VBG1MAP + $0400
        sta $2116
        pla
        asl a
        clc
        adc #.loword(MAP1) + 2048
        sta $4302
        sep #$20
        .a8
        lda #^MAP1
        sta $4304
        rep #$20
        .a16
        lda #64
        sta $4305
        sep #$20
        .a8
        lda #$01
        sta $420B
        rep #$20
        .a16
        stz rowreq
@nr:    ; OAM
        lda oamreq
        beq @no
        sep #$20
        .a8
        stz $2102
        stz $2103
        rep #$20
        .a16
        lda #$0400              ; $2104, bytes
        sta $4300
        lda #.loword(OAMB)
        sta $4302
        sep #$20
        .a8
        lda #^OAMB
        sta $4304
        rep #$20
        .a16
        lda #544
        sta $4305
        sep #$20
        .a8
        lda #$01
        sta $420B
        rep #$20
        .a16
        stz oamreq
@no:    ; BG3's map
        lda dirty3
        beq @pub
        lda #VBG3MAP
        sta $2116
        lda #$1801
        sta $4300
        lda #.loword(MAP3)
        sta $4302
        sep #$20
        .a8
        lda #^MAP3
        sta $4304
        rep #$20
        .a16
        lda #MAP3B
        sta $4305
        sep #$20
        .a8
        lda #$01
        sta $420B
        rep #$20
        .a16
        stz dirty3
@pub:   sep #$20
        .a8
        lda pubh
        sta $210D
        lda pubh + 1
        sta $210D
        lda pubv
        sta $210E
        lda pubv + 1
        sta $210E
        lda pubtm
        sta $212C
        lda pubb
        sta curb
        stz ready
@n3:    sep #$20
        .a8
        lda curb
        sta $2100
        lda #$01
        sta nmiflag
        rep #$30
        .a16
        pld
        plb
        ply
        plx
        pla
        rti

irq:    rti

; the colours: BG3 palette 0 (backdrop grey, the text's ink, the band red,
; its letters)
bandpal: .word $1042, $0C63, $1074, $7FFF
; the frame's sprites: palette 0 (clear, red, dark)
objpal:  .word $0000, $1C9F, $0000, $0000
; sprite tile 1: a line of two pixels along the top; tile 2: along the left
; (4bpp, colour 1)
objtiles:
        .byte $FF, $00, $FF, $00, $00, $00, $00, $00, $00, $00, $00, $00, $00, $00, $00, $00
        .byte $00, $00, $00, $00, $00, $00, $00, $00, $00, $00, $00, $00, $00, $00, $00, $00
        .byte $C0, $00, $C0, $00, $C0, $00, $C0, $00, $C0, $00, $C0, $00, $C0, $00, $C0, $00
        .byte $00, $00, $00, $00, $00, $00, $00, $00, $00, $00, $00, $00, $00, $00, $00, $00

s_ovhelp: .byte "A:Read  L/R:Page  SEL:List", 0
s_rdhelp: .byte "B:Whole page  L/R:Page", 0
s_rdhelpy: .byte "B:Whole page L/R:Page Y:Text", 0
s_cnpage: .byte "A:Go Left/Right:Page B:Back", 0
s_cnmark: .byte "A:Go  B:Back", 0
s_cnmarky: .byte "A:Go  Y:Text  B:Back", 0
s_txhelp: .byte "B:Back Up/Dn:Line L/R:Screen", 0
s_page:   .byte "Go to page ", 0
s_of:     .byte " of ", 0
s_nomarks: .byte "No marks in this magazine.", 0
s_load:   .byte "The text is on its way.", 0
s_notext: .byte "No text came.", 0

font:   .incbin "font.bin"

.segment "DOC"
        .byte "NPM1"
        .res 12, 0

.segment "HEADER"
        .byte "NP"              ; $FFB0 maker
        .dword 0                ; $FFB2 program type: 65816 code
        .res 10, 0              ; $FFB6
        .byte "NETPLAY READER  "; $FFC0 title, 16 bytes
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
