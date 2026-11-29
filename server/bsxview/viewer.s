; viewer.s: the viewer the BS-X BIOS downloads to PSRAM and runs when a player
; picks a line in a building's list ("download"): a text with a picture above
; it (an article, a news item) and a slideshow of pictures (ROADMAP 6K I1-I3).
; B or Start goes back to the town (the BIOS's warm reboot hook).
;
; The server (bsx_view.go) sends the code at $8000, the document at $B000, the
; text at $B200 and the header and vectors at $FFB0, at the BIOS's pace. The
; pictures are not in this file: each is a packet on a channel of its own on
; the receiver's stream 2 (the BIOS uses stream 1), which Main fills as fast as
; this program reads ($3000-$3FFE, about 75 KB/s) and fetches from the server
; when the channel is tuned (bsx_fast.go).
;
; Document at $B000: "NPD3", pages, the mode (0 text, 1 slideshow first),
; seconds a slide (0: by hand), the transition (0 fade, 1 mosaic, 2 cut), 8
; bytes (a text or a slideshow: byte 8 set, the text's 16 colours at DOC +
; $1E0, an article's own, bsx_colours.go), then per page 12 bytes: its first line, its lines, the picture above
; the text's channel (0: none), the first slide's channel (slide n is on that
; + n), the number of slides, the rows the picture takes, 2 bytes. Two pages
; or more: a magazine, the contents first (lines 0 and 1 of the text, then
; each page's first line to pick); B goes back to it, X to the next page.
; A poll or quiz (mode 2 or 3, bsx_polls.go pollFile): the number of
; questions, the first answer channel at +8, the line after the questions and
; their count at +10 and +12; per question 20 bytes: its first line and lines,
; the answers, each answer's line, the right answer, each answer's share in
; percent. The answers are on the buttons A, B, X, Y; the answer goes back as
; the channel stream 2 is tuned to (Main sends it to the server).
; Text at $B200: "NPTV", the number of lines (16 bits), then per line one
; attribute byte (0 text, 1 heading, 2 grey, 3 a rule, 4 the headline's top
; half 8x16, 5 its bottom half) and 28 characters (ASCII $20-$7E and
; Latin-1 $A0-$FF); a page's first lines are empty for its picture.
; A picture (bsx_pic.go): "NPI2", width and height in tiles, tiles (16 bits),
; palettes, its number, the count, 5 bytes, the caption (2 x 28 characters) at
; 16, the palettes (16 colours each, for BG palettes 1..) at 72, the map
; (tile 1.. | palette << 10), the tiles (4bpp).
;
; Screen: mode 1, the picture on BG1 (map $1400 32x64, tiles $2000, tile 0
; empty), the text on BG3 (map $1000, font at 0). Pictures arrive into WRAM
; ($7E:8000 the one above the text, $7F:0000 and $7F:8000 the slides, the
; next one while the current shows) and go to VRAM by DMA from there (a DMA
; straight from PSRAM failed on the MiSTer).
;
; Build: build.sh (ca65/ld65 from cc65) -> ../bsx_viewer.bin (32 KiB, LoROM).

.p816
.smart -

WINDOW    = 24              ; text rows on the screen
COLS      = 28
LINEBYTES = COLS + 1
MAXLINES  = 680             ; $B206 + 680 * 29 stays below the header at $FFB0
DOC       = $B000
PAGES     = DOC + 16
MAXPAGES  = 40
CROWS     = 10              ; pages on the contents screen (2 rows each)
BAND      = 191             ; the font again on a band (colour 2, letters 3)
RULE      = 382             ; a thin rule, a double rule
DRULE     = 383
MAST      = 384             ; the masthead: the magazine's name 8x16
BADGE     = 440             ; the buttons A, B, X, Y as round badges (polls)
HEAD      = 444             ; the page's headline 8x16 (56 tiles, to 499)
P_HEAD    = $0400           ; BG3 palettes: 0 text (band: the footer),
P_BAND    = $0800           ; 1 headings, 2 the red band, 3 grey
P_GREY    = $0C00
TEXT      = $B200
NLINES    = TEXT + 4
LINES     = TEXT + 6
MAP       = $7E2000         ; BG3's tilemap built in WRAM
MAPBYTES  = 32 * 28 * 2
MAXTILES  = 896             ; $2000 + 16 * 897 words stays in VRAM
DOWN      = 4               ; an article's text and picture this many lines
                            ; under the red band (a margin above the title)
HDMAT     = $7E2700         ; the HDMA table for it (after MAP)
BDOC      = $0400           ; the board: its document's first 32 bytes and its
BTEXT     = $0420           ; text, copied to WRAM: the live board writes there

; direct page (WRAM $0000), 16-bit words unless noted
top     = $00               ; first line on the screen
count   = $02               ; lines in the text
held    = $04               ; buttons last frame
newb    = $06               ; buttons pressed this frame
reptim  = $08               ; frames until the held direction repeats
ptr     = $0A               ; the line being drawn (bank $80)
lnum    = $0C
mapi    = $0E
rows    = $10
pal     = $12
tmp     = $14
dirty   = $16               ; the NMI uploads MAP
maxtop  = $18
imgrows = $1A               ; lines the picture above the text takes, 0: none
bg1v    = $1C               ; BG1 vertical scroll
tmval   = $1E               ; $212C: BG1 (pictures) and BG3 (text)
mode    = $20               ; 0 text, 1 slides
nmiflag = $22
bright  = $24               ; $2100 (the NMI writes it)
mosaic  = $26               ; $2106
rxch    = $28               ; the channel being received, 0: none
rxbuf   = $2A               ; into buffer 0-2
rxpos   = $2C
rxgot   = $2E               ; its first frame has come
rxp     = $30               ; 3 bytes: the buffer
st      = $34
bufch   = $36               ; 3 words: the channel each buffer holds whole, 0: none
dispbuf = $3C               ; the slide buffer on BG1, $FF: none
shownch = $3E               ; the slide on BG1
cur     = $40               ; the slide wanted
nsl     = $42               ; slides
slbase  = $44               ; slide 0's channel
leadch  = $46               ; the picture above the text's channel
dmode   = $48
secs    = $4A
trans   = $4C
auto    = $4E               ; slides move on by themselves
timer   = $50
autofr  = $52               ; frames a slide
leadsh  = $54               ; the picture above the text is on BG1
loading = $56               ; "Loading..." is on the screen
picw    = $58
pich    = $5A
npal    = $5C
ntiles  = $5E
mapoff  = $60
tileoff = $62
x0      = $64
y0      = $66
bp      = $68               ; 3 bytes: the picture's buffer
pbuf    = $6C
place   = $6E               ; 0 above the text, 1 a slide
wch     = $70
wbuf    = $72
zw      = $74               ; always 0 (DMA source)
rxleft  = $76
row     = $7A
src     = $7C
vaddr   = $7E
bank    = $80
capok   = $82               ; the slide on BG1 has its caption on the screen
goslide = $84
goback  = $86
redraw  = $88
putpal  = $8A
dmab    = $8C
cnt     = $8E
npages  = $90
page    = $92               ; the page shown
sel     = $94               ; the contents' cursor
ctop    = $96               ; the contents' first title on the screen
tbase   = $98               ; the page's first line (bank $80)
gopage  = $9A
goindex = $9C
tlines  = $9E               ; lines in the whole text
toff    = $A0               ; 0, or BAND: the letters on a band
palreq  = $A2               ; the NMI sets the colours: 1 the text's (tpal), 2 dark (slides)
mlen    = $A4               ; the masthead's letters
pq      = $A6               ; a poll's or quiz's question
pstate  = $A8               ; 0 asking, 1 answered, 2 the quiz's end
chosen  = $AA               ; the answer given (0 A, 1 B, 2 X, 3 Y)
score   = $AC               ; a quiz's right answers
vbase   = $AE               ; the first answer channel
xline   = $B0               ; the line after the questions (votes, best scores)
xcount  = $B2
nq      = $B4               ; questions
prec    = $B6               ; the question's record (offset from PAGES)
pj      = $B8
prow    = $BA
ptmp    = $BC
ptmp2   = $BE
ppct    = $C0
hlen    = $C2               ; the headline's letters
lch     = $C4               ; the live quiz's channel
retune  = $C6               ; frames until stream 2 goes back to it after an answer
lseq    = $C8               ; the state (counter) answered, and the answer
lans    = $CA
tpal    = $CC               ; the text's colours: paper, or the document's own
lhdr    = $D0               ; the live state's first 20 bytes (20 bytes)
lprev   = $E4               ; the ones shown (20 bytes)
LBUF    = $7E8000           ; the live state (buffer 2)
RADIO   = $0400             ; the radio's state, copied from LBUF (bank $80 for (ptr),y)
RADIOBYTES = 16 + 8 * 128
radioChannel = $3F42        ; the radio's live channel (bsx_radio.go)
bstate  = $F8               ; the board: 0 the list, 1 a new challenge, 2 say
bsel    = $FA               ; the challenge picked
gsel    = $FC               ; the game picked
tsel    = $FE               ; the time picked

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
@dp:    stz $00,x
        inx
        cpx #$0100
        bne @dp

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
        lda #$FF                ; BG3 vertical scroll -1: tile row 0 on line 0
        sta $2112
        lda #$03
        sta $2112
        ldx #$0000              ; an article's page: HDMA channel 6 on BG3's
@ht:    lda hdmasrc,x           ; vertical scroll (hdmasrc), on in the NMI
        sta f:HDMAT,x
        inx
        cpx #HDMALEN
        bne @ht
        lda #$02                ; one register, written twice
        sta $4360
        lda #$12
        sta $4361
        ldx #.loword(HDMAT)
        stx $4362
        lda #^HDMAT
        sta $4364
        lda #$09
        sta $2105               ; mode 1: BG1 4bpp (pictures), BG3 2bpp (text);
                                ; BG3's tiles with priority over everything
        lda #$16
        sta $2107               ; BG1 map at VRAM word $1400, 32x64
        lda #$10
        sta $2109               ; BG3 map at VRAM word $1000, 32x32
        lda #$02
        sta $210B               ; BG1 tiles at word $2000
        stz $210C               ; BG3 tiles at word 0
        lda #$04
        sta $212C
        lda #$30
        sta $2130               ; no colour maths
        lda #$E0
        sta $2132
        lda #$80
        sta $2115               ; VRAM: word steps after $2119

        ; the font: 1 bit per pixel into 2bpp tiles 0-190 (plane 1 empty),
        ; again as 191-381 on a band (plane 1 full: the band colour 2, the
        ; letters 3), then a thin rule and a double rule (colour 1)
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
        ldx #$0000
@rule:  lda rules,x
        sta $2118
        stz $2119
        inx
        cpx #16
        bne @rule

        ; the colours: paper, or the document's own (a text or a slideshow
        ; with byte 8 set: an article's, bsx_colours.go); the slides: dark
        ldx #.loword(paper)
        lda DOC + 5
        cmp #2
        bcs @ownpal
        lda DOC + 8
        beq @ownpal
        ldx #.loword(DOC + $1E0)
@ownpal:
        stx tpal
        jsr cgset

        ; BG1's map empty
        ldx #$1400
        stx $2116
        lda #$18
        sta dmab
        ldx #zw
        stx src
        stz bank
        ldx #32 * 64 * 2
        lda #$09
        jsr dmago

        rep #$30
        .a16
        .i16
        ; the document
        lda DOC
        cmp #$504E              ; "NP"
        bne @nodoc
        lda DOC + 2
        cmp #$3344              ; "D3"
        bne @nodoc
        lda DOC + 4
        and #$00FF
        cmp #MAXPAGES + 1
        bcc @np
        lda #MAXPAGES
@np:    sta npages
        lda DOC + 5
        and #$00FF
        sta dmode
        lda DOC + 6
        and #$00FF
        sta secs
        lda DOC + 7
        and #$00FF
        sta trans
@nodoc: lda #$00FF
        sta dispbuf
        lda #$FFFF              ; buttons held when it starts (A or B from the
        sta held                ; download) count only once let go
        sep #$20
        .a8
        lda secs                ; frames a slide: seconds * 60
        sta $4202
        lda #60
        sta $4203
        nop
        nop
        nop
        nop
        rep #$20
        .a16
        lda $4216
        sta autofr
        beq @na
        lda #$0001
        sta auto
@na:
        ; the text
        lda NLINES
        ldx TEXT
        cpx #$504E              ; "NP"
        bne @empty
        ldx TEXT + 2
        cpx #$5654              ; "TV"
        beq @have
@empty: lda #$0000
@have:  cmp #MAXLINES + 1
        bcc @cnt
        lda #MAXLINES
@cnt:   sta tlines
        lda dmode               ; a poll or a quiz, the live quiz
        cmp #$0002
        bcc @np2
        cmp #$0004
        bne @pb
        jsr liveinit
        jmp @go
@pb:    cmp #$0005
        bne @pr
        jsr boardinit
        jmp @go
@pr:    cmp #$0006
        bne @pl
        jsr radioinit
        jmp @go
@pl:    jsr pollinit
        jmp @go
@np2:   lda npages
        cmp #$0002
        bcc @one
        ; a magazine: the contents first, its name 8x16 for the masthead
        jsr mkmast
        stz dmode
        lda #$0002
        sta mode
        lda #$0004
        sta tmval
        jsr rendercontents
        lda #$000F
        sta bright
        jmp @go
@one:   lda npages
        beq @whole
        lda #$0000
        jsr setpage
        jsr mkhead
        bra @pg
@whole: lda #LINES              ; no document: the whole text, no pictures
        sta tbase
        lda tlines
        sta count
        jsr setmax
@pg:
        lda dmode
        beq @article
        lda nsl
        beq @article
        ; a slideshow: on the pictures from the start, dark until the first
        sep #$20
        .a8
        ldx #.loword(dark)
        jsr cgset
        rep #$20
        .a16
        lda #$0001
        sta mode
        sta loading
        lda #$03FF
        sta bg1v
        lda #$0004
        sta tmval
        jsr renderslide
        bra @go
@article:
        stz dmode
        jsr scrollimg
        jsr render
        lda #$000F
        sta bright
@go:    lda #$0001
        sta dirty
        sep #$20
        .a8
        lda #$81
        sta $4200               ; NMI and joypad reading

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
        lda mode
        cmp #$0007
        bne @nr
        jsr radioframe
        sep #$20
        .a8
        rts
@nr:    .a16
        cmp #$0006
        bne @nb
        jsr boardinput
        sep #$20
        .a8
        rts
@nb:    .a16
        cmp #$0005
        bne @nl
        jsr liveframe
        sep #$20
        .a8
        rts
@nl:    .a16
        cmp #$0004
        bne @np
        jsr pollinput
        sep #$20
        .a8
        rts
@np:    .a16
        cmp #$0002
        beq @cont
        cmp #$0001
        beq @slide
        jsr textinput
        sep #$20
        .a8
        lda goslide
        beq @t1
        stz goslide
        jmp enterslides
@t1:    lda goindex
        beq @t2
        stz goindex
        jmp toindex
@t2:    lda gopage
        beq @t
        stz gopage
        jmp openpage
@t:     jmp textstate
@slide: .a16
        jsr slideinput
        sep #$20
        .a8
        jmp slidestate
@cont:  .a16
        jsr contentsinput
        sep #$20
        .a8
        lda gopage
        beq @c
        stz gopage
        jmp openpage
@c:     rts

; textinput: the buttons while the text shows (A 16)
.a16
textinput:
        lda newb
        and #$1000              ; Start: the town
        bne @town
        lda newb
        and #$8000              ; B: the contents in a magazine, else the town
        beq @x
        lda npages
        cmp #$0002
        bcc @town
        lda #$0001
        sta goindex
        rts
@town:  jmp leave
@x:     lda newb
        and #$0040              ; X: the next page of a magazine
        beq @y
        lda npages
        cmp #$0002
        bcc @y
        lda page
        inc a
        cmp npages
        bcc @x1
        lda #$0000
@x1:    sta sel
        lda #$0001
        sta gopage
        rts
@y:     lda newb
        and #$4000              ; Y: the pictures
        beq @dir
        lda nsl
        beq @dir
        lda #$0001
        sta goslide
        rts
@dir:   jsr repkeys
        bne @act
        rts
@act:   sta tmp
        and #$0800              ; Up: one line
        beq @dn
        lda top
        beq @dn
        dec a
        sta top
@dn:    lda tmp
        and #$0400              ; Down
        beq @pu
        lda top
        cmp maxtop
        bcs @pu
        inc a
        sta top
@pu:    lda tmp
        and #$0220              ; Left, L: a page up
        beq @pd
        lda top
        sec
        sbc #WINDOW - 1
        bcs @pu1
        lda #$0000
@pu1:   sta top
@pd:    lda tmp
        and #$0110              ; Right, R: a page down
        beq @draw
        lda top
        clc
        adc #WINDOW - 1
        cmp maxtop
        bcc @pd1
        lda maxtop
@pd1:   sta top
@draw:  jsr scrollimg
        jsr render
        lda #$0001
        sta dirty
        rts

; repkeys: the direction keys to act on this frame: pressed now, or held
; (again every 4 frames after 18) (A 16; Z set: none)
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

; contentsinput: the buttons on the contents (A 16)
.a16
contentsinput:
        lda newb
        and #$9000              ; B, Start: the town
        beq @a
        jmp leave
@a:     lda newb
        and #$0080              ; A: read the page picked
        beq @dir
        lda #$0001
        sta gopage
        rts
@dir:   jsr repkeys
        bne @act
        rts
@act:   sta tmp
        and #$0800              ; Up
        beq @dn
        lda sel
        beq @dn
        dec sel
@dn:    lda tmp
        and #$0400              ; Down
        beq @pu
        lda sel
        inc a
        cmp npages
        bcs @pu
        sta sel
@pu:    lda tmp
        and #$0220              ; Left, L: a screen up
        beq @pd
        lda sel
        sec
        sbc #CROWS - 1
        bcs @pu1
        lda #$0000
@pu1:   sta sel
@pd:    lda tmp
        and #$0110              ; Right, R: a screen down
        beq @draw
        lda sel
        clc
        adc #CROWS - 1
        cmp npages
        bcc @pd1
        lda npages
        dec a
@pd1:   sta sel
@draw:  jsr rendercontents
        lda #$0001
        sta dirty
        rts

; openpage: fade to page sel and show its text (A 8)
.a8
openpage:
        jsr fadeout
        rep #$20
        .a16
        lda sel
        jsr setpage
        sep #$20
        .a8
        lda #$01
        sta $4200               ; the headline's tiles in forced blank
        lda #$80
        sta $2100
        rep #$20
        .a16
        jsr mkhead
        sep #$20
        .a8
        lda bright
        sta $2100
        lda #$81
        sta $4200
        rep #$20
        .a16
        jsr scrollimg
        jsr render
        lda #$0001
        sta dirty
        sep #$20
        .a8
        jmp fadein

; toindex: fade back to the contents, the page shown picked (A 8)
.a8
toindex:
        jsr fadeout
        rep #$20
        .a16
        lda page
        sta sel
        lda #$0002
        sta mode
        stz leadsh
        lda #$0004
        sta tmval
        jsr rendercontents
        lda #$0001
        sta dirty
        sep #$20
        .a8
        jmp fadein

; setpage: page A from the document: its lines, pictures and slides (A 16)
.a16
.i16
setpage:
        sta page
        asl a
        asl a
        sta tmp
        asl a
        clc
        adc tmp                 ; * 12
        clc
        adc #PAGES
        tax
        lda $0000,x             ; first line: tbase = LINES + first * 29
        cmp tlines
        bcc @f
        lda #$0000
@f:     sta tmp
        asl a
        asl a
        asl a
        asl a
        asl a
        sec
        sbc tmp
        sec
        sbc tmp
        sec
        sbc tmp
        clc
        adc #LINES
        sta tbase
        lda tlines              ; lines: at most to the end of the text
        sec
        sbc tmp
        cmp $0002,x
        bcc @c
        lda $0002,x
@c:     sta count
        lda $0004,x
        sta leadch
        lda $0006,x
        sta slbase
        lda $0008,x
        and #$00FF
        sta nsl
        lda $0009,x
        and #$00FF
        inc a
        sta imgrows
        lda leadch
        bne @l1
        stz imgrows
@l1:    lda slbase
        bne @l2
        stz nsl
@l2:    stz top
        stz mode
        stz leadsh
        stz cur
        stz shownch
        stz loading
        lda #$00FF
        sta dispbuf
        jmp setmax

; setmax: maxtop from count (A 16)
setmax: lda count
        sec
        sbc #WINDOW
        bcs @m
        lda #$0000
@m:     sta maxtop
        rts

; textstate: the picture above the text, then the first slide ahead (A 8)
.a8
textstate:
        rep #$20
        .a16
        lda leadch
        beq @pre
        lda leadsh
        bne @pre
        lda bufch + 4
        cmp leadch
        bne @want
        lda #$0002              ; it has come: onto BG1
        sta pbuf
        stz place
        sep #$20
        .a8
        jsr showpic
        rep #$20
        .a16
        bcs @bad
        lda #$0001
        sta leadsh
        jsr scrollimg
        sep #$20
        .a8
        rts
@bad:   .a16
        stz leadch              ; not a picture: no more tries
        sep #$20
        .a8
        rts
@want:  .a16
        lda leadch
        sta wch
        lda #$0002
        sta wbuf
        sep #$20
        .a8
        jmp want
@pre:   .a16
        lda nsl
        beq @done
        lda slbase
        cmp bufch
        beq @done
        cmp bufch + 2
        beq @done
        sta wch
        stz wbuf
        sep #$20
        .a8
        jmp want
@done:  .a16
        sep #$20
        .a8
        rts

; slideinput: the buttons while the slides show (A 16)
.a16
slideinput:
        lda newb
        and #$1000              ; Start: the town
        beq @b
        jmp leave
@b:     lda newb
        and #$8000              ; B: the text, or the town when there is none
        beq @a
        lda dmode
        beq @back
        jmp leave
@back:  lda #$0001
        sta goback
        rts
@a:     lda newb
        and #$0080              ; A: on by themselves, or not
        beq @l
        lda autofr
        beq @l
        lda auto
        eor #$0001
        sta auto
        stz timer
        lda #$0001
        sta redraw
@l:     lda newb
        and #$0220              ; Left, L: the one before
        beq @r
        lda cur
        bne @l1
        lda nsl
@l1:    dec a
        sta cur
        stz timer
@r:     lda newb
        and #$0110              ; Right, R: the next
        beq @x
        jsr nextcur
        stz timer
@x:     rts

; nextcur: cur to the next slide, round (A 16)
nextcur:
        lda cur
        inc a
        cmp nsl
        bcc @n
        lda #$0000
@n:     sta cur
        rts

; otherbuf: the slide buffer not on BG1 (A 16)
otherbuf:
        lda dispbuf
        bne @z
        lda #$0001
        rts
@z:     lda #$0000
        rts

; slidestate: the slide wanted onto BG1 when it has come, the next one ahead,
; moving on by itself (A 8)
.a8
slidestate:
        lda goback
        beq @s
        stz goback
        jmp exitslides
@s:     rep #$20
        .a16
        lda cur
        clc
        adc slbase
        sta wch
        cmp shownch
        beq @shown
        ldx #$0000
        cmp bufch
        beq @ready
        ldx #$0001
        cmp bufch + 2
        beq @ready
        lda loading             ; not here yet
        bne @w
        lda #$0001
        sta loading
        stz capok
        jsr renderslide
        lda #$0001
        sta dirty
@w:     jsr otherbuf
        sta wbuf
        sep #$20
        .a8
        jsr want
        lda bright
        bne @r1
        jsr fadein              ; dark (just came): show "Loading..."
@r1:    rts
@ready: .a16
        stx pbuf
        sep #$20
        .a8
        jmp transit
@shown: .a16
        lda redraw
        beq @nr
        stz redraw
        jsr renderslide
        lda #$0001
        sta dirty
@nr:    lda nsl
        cmp #$0002
        bcc @done
        lda cur                 ; the next one ahead
        inc a
        cmp nsl
        bcc @n1
        lda #$0000
@n1:    clc
        adc slbase
        sta wch
        cmp bufch
        beq @have
        cmp bufch + 2
        beq @have
        jsr otherbuf
        sta wbuf
        sep #$20
        .a8
        jmp want                ; (not here: no moving on yet)
@have:  .a16
        lda auto
        beq @done
        lda autofr
        beq @done
        inc timer
        lda timer
        cmp autofr
        bcc @done
        stz timer
        jsr nextcur
@done:  sep #$20
        .a8
        rts

; transit: slide buffer pbuf onto BG1 with the transition (A 8)
.a8
transit:
        lda trans
        cmp #$01
        beq @mos
        cmp #$02
        beq @load
        jsr fadeout
        bra @load
@mos:   lda bright
        beq @load
        jsr mosaicup
@load:  lda #$01
        sta place
        jsr showpic             ; carry: not a picture
        rep #$20                ; (rep, lda, sta and stz keep the carry)
        .a16
        lda wch
        sta shownch
        stz loading
        stz timer
        lda #$03FF
        sta bg1v
        bcs @bad
        lda pbuf
        sta dispbuf
        lda #$0001
        sta capok
        lda #$0005              ; BG1 and BG3
        sta tmval
        bra @r
@bad:   lda #$00FF
        sta dispbuf
        stz capok
        lda #$0004
        sta tmval
@r:     jsr renderslide
        lda #$0001
        sta dirty
        sep #$20
        .a8
        lda mosaic
        beq @nm
        jsr mosaicdown
@nm:    jmp fadein

; enterslides: from the text to the slides (A 8)
.a8
enterslides:
        jsr fadeout
        rep #$20
        .a16
        lda #$0002              ; dark colours
        sta palreq
        lda #$0001
        sta mode
        sta loading
        stz shownch
        stz leadsh              ; BG1 gets the slides
        stz capok
        lda #$00FF
        sta dispbuf
        lda #$03FF
        sta bg1v
        lda #$0004
        sta tmval
        jsr renderslide
        lda #$0001
        sta dirty
        sep #$20
        .a8
        rts

; exitslides: from the slides back to the text (A 8)
.a8
exitslides:
        jsr fadeout
        rep #$20
        .a16
        lda #$0001              ; paper
        sta palreq
        stz mode
        stz mosaic
        stz shownch
        lda #$00FF
        sta dispbuf
        lda leadch
        beq @nolead
        cmp bufch + 4
        bne @nolead
        lda #$0002
        sta pbuf
        stz place
        sep #$20
        .a8
        jsr showpic
        rep #$20
        .a16
        bcs @nolead
        lda #$0001
        sta leadsh
@nolead:
        jsr scrollimg
        jsr render
        lda #$0001
        sta dirty
        sep #$20
        .a8
        jmp fadein

; fades and mosaic, a step a frame (A 8)
.a8
fadeout:
@l:     lda bright
        beq @x
        dec a
        sta bright
        jsr waitf
        bra @l
@x:     rts

fadein:
@l:     lda bright
        cmp #$0F
        bcs @x
        inc a
        sta bright
        jsr waitf
        bra @l
@x:     rts

mosaicup:
        lda #$01                ; BG1, size 1..16
@l:     sta mosaic
        jsr waitf
        lda mosaic
        clc
        adc #$10
        bcc @l
        rts

mosaicdown:
        lda mosaic
@l:     sec
        sbc #$10
        bcc @e
        sta mosaic
        jsr waitf
        lda mosaic
        bra @l
@e:     stz mosaic
        jmp waitf

; waitf: until the next NMI, then the receiver (A 8)
waitf:
@w:     lda nmiflag
        beq @w
        stz nmiflag
        jmp rxpoll

; want: receive channel wch into buffer wbuf, unless it is there or coming
; (A 8)
.a8
want:
        rep #$20
        .a16
        lda wbuf
        asl a
        tax
        lda bufch,x
        cmp wch
        beq @have
        lda rxch
        cmp wch
        bne @tune
        lda rxbuf
        cmp wbuf
        beq @have
@tune:  stz bufch,x             ; the buffer is written over
        lda wch
        sta rxch
        lda wbuf
        sta rxbuf
        stz rxpos
        stz rxgot
        lda bufaddr,x
        sta rxp
        lda bufbank,x
        sta rxp + 2
        sep #$20
        .a8
        lda wch
        sta $218E
        lda wch + 1
        sta $218F               ; the channel (the queue starts empty)
        lda #$01
        sta $2191               ; status and data on
        sta $2192
        rts
@have:  .a16
        sep #$20
        .a8
        rts

; rxpoll: the frames waiting on stream 2 into the buffer; a packet whole: its
; buffer holds the channel. Once a frame, and the count read once: Mesen
; starts the packet again when it is read with its queue empty (up to 128
; frames wait on the MiSTer, 3400 a second come) (A 8; keeps X and Y)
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
        cpy #$7FE0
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
        lda rxbuf
        asl a
        tax
        lda rxch
        sta bufch,x
        stz rxch
        sep #$20
        .a8
        bra @out

; showpic: picture buffer pbuf onto BG1 (place 0: centred from row 1, above
; the text; 1: centred in rows 0-23), colours into palettes 1..; carry set:
; not a picture (A 8)
.a8
.i16
showpic:
        rep #$20
        .a16
        lda pbuf
        jsr setbp
        ldy #$0000
        lda [bp],y
        cmp #$504E              ; "NP"
        bne @bad
        ldy #$0002
        lda [bp],y
        cmp #$3249              ; "I2"
        bne @bad
        ldy #$0006
        lda [bp],y
        cmp #MAXTILES
        bcs @bad
        sta ntiles
        sep #$20
        .a8
        ldy #$0004
        lda [bp],y
        beq @bad8
        cmp #33
        bcs @bad8
        sta picw
        stz picw + 1
        ldy #$0005
        lda [bp],y
        beq @bad8
        cmp #25
        bcs @bad8
        sta pich
        stz pich + 1
        ldy #$0008
        lda [bp],y
        beq @bad8
        cmp #8
        bcs @bad8
        sta npal
        stz npal + 1
        lda picw                ; the map: width * height words
        sta $4202
        lda pich
        sta $4203
        rep #$20
        .a16
        lda npal
        asl a
        asl a
        asl a
        asl a
        asl a
        clc
        adc #72
        sta mapoff
        lda $4216
        asl a
        clc
        adc mapoff
        sta tileoff
        lda #32
        sec
        sbc picw
        lsr a
        sta x0
        lda place
        beq @art
        lda #24
        sec
        sbc pich
        lsr a
        bra @y
@bad:   sep #$20
        .a8
@bad8:  sec
        rts
@art:   .a16
        lda #$0001
@y:     sta y0
        sep #$20
        .a8
        lda #$01
        sta $4200               ; no NMI while the PPU is written
        stz $420C               ; nor HDMA beside the DMAs (the NMI again)
        lda #$80
        sta $2100               ; forced blank
        sta $2115
        ; the colours
        lda #16
        sta $2121
        lda #$22
        sta dmab
        rep #$20
        .a16
        lda bp
        clc
        adc #72
        sta src
        lda npal
        asl a
        asl a
        asl a
        asl a
        asl a
        tax
        sep #$20
        .a8
        lda bp + 2
        sta bank
        lda #$00
        jsr dmago
        ; BG1's map empty, tile 0 empty
        lda #$18
        sta dmab
        ldx #$1400
        stx $2116
        ldx #zw
        stx src
        stz bank
        ldx #32 * 64 * 2
        lda #$09
        jsr dmago
        ldx #$2000
        stx $2116
        ldx #32
        lda #$09
        jsr dmago
        ; the tiles from $2010
        rep #$20
        .a16
        lda bp
        clc
        adc tileoff
        sta src
        lda ntiles
        asl a
        asl a
        asl a
        asl a
        asl a
        tax
        sep #$20
        .a8
        lda bp + 2
        sta bank
        cpx #$0000
        beq @nt
        lda #$01
        jsr dmago
@nt:    ; the map, row by row
        rep #$20
        .a16
        lda bp
        clc
        adc mapoff
        sta src
        lda y0
        asl a
        asl a
        asl a
        asl a
        asl a
        clc
        adc x0
        clc
        adc #$1400
        sta vaddr
        lda pich
        sta row
@row:   lda vaddr
        sta $2116
        lda picw
        asl a
        tax
        sep #$20
        .a8
        lda #$01
        jsr dmago
        rep #$20
        .a16
        lda picw
        asl a
        clc
        adc src
        sta src
        lda vaddr
        clc
        adc #32
        sta vaddr
        dec row
        bne @row
        sep #$20
        .a8
        lda bright
        sta $2100
        lda #$81
        sta $4200
        clc
        rts

; dmago: DMA channel 0, mode A, to B-bus register dmab, from bank:src, X
; bytes (A 8)
.a8
dmago:  sta $4300
        lda dmab
        sta $4301
        ldy src
        sty $4302
        lda bank
        sta $4304
        stx $4305
        lda #$01
        sta $420B
        rts

; setbp: bp = picture buffer A (0-2) (A 16)
.a16
setbp:  asl a
        tax
        lda bufaddr,x
        sta bp
        lda bufbank,x
        sta bp + 2
        rts

; leave: back to the town through the BIOS's warm reboot hook ($10:5C3C: to
; Home with the welcome message, no intro). Before that the memory pack goes
; back to reading, as a reset does: the BIOS's download leaves its flash in the
; vendor info mode ($75), which answers $7Fxx/$FFxx (the headers) with the
; vendor table; writes to it are on while a program runs (MCC $0C).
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
        stz $2106
        stz $218E               ; stream 2 off (channel 0)
        stz $218F
        lda #$FF
        sta f:$C00000
        jml $105C3C

; pollinit: a poll or a quiz: its numbers, the buttons' colours (BG3
; palettes 4-7: no picture shows), the badges, the first question (A 16;
; forced blank)
.a16
.i16
pollinit:
        lda npages
        sta nq
        stz npages
        lda DOC + 8
        sta vbase
        lda DOC + 10
        sta xline
        lda DOC + 12
        and #$00FF
        sta xcount
        lda #$0004
        sta mode
        sta tmval
        lda #LINES
        sta tbase
        sep #$20
        .a8
        lda #16
        sta $2121
        ldx #$0000
@c:     lda badgecols,x
        sta $2122
        inx
        cpx #32
        bne @c
        jsr mkbadges
        rep #$20
        .a16
        jsr renderpoll
        lda #$000F
        sta bright
        rts

; mkbadges: A, B, X, Y as round badges: a small letter (colour 3) in a
; circle (colour 2), tiles BADGE.. (A 8; forced blank)
.a8
mkbadges:
        ldx #BADGE * 8
        stx $2116
        ldx #$0000
@t:     ldy #$0000
@r:     lda badgeg,x
        sta $2118
        lda circ,y
        sta $2119
        inx
        iny
        cpy #8
        bne @r
        cpx #32
        bne @t
        rts

; tune: stream 2 to channel A: the answer goes back (A 16)
.a16
tune:   sep #$20
        .a8
        sta $218E
        xba
        sta $218F               ; Main sees the channel and sends it on
        rep #$20
        .a16
        rts

; precx: X = the question's record (pq * 20, from PAGES) (A 16)
precx:  lda pq
        asl a
        asl a
        sta ptmp
        asl a
        asl a
        clc
        adc ptmp
        tax
        rts

; pollinput: the buttons on a poll or quiz (A 16)
.a16
pollinput:
        lda newb
        and #$1000              ; Start: the town
        beq @s
        jmp leave
@s:     lda pstate
        beq @ask
        cmp #$0001
        beq @ans
        lda newb                ; the quiz's end: B to the town
        and #$8000
        beq @x
        jmp leave
@ans:   lda dmode
        cmp #$0003
        beq @qa
        lda newb                ; voted: B to the town
        and #$8000
        beq @x
        jmp leave
@qa:    lda newb                ; a quiz's answer shown: A for the next
        and #$0080
        beq @x
        inc pq
        lda pq
        cmp nq
        bcc @nq
        lda #$0002              ; the end: the score goes back
        sta pstate
        lda vbase
        clc
        adc score
        jsr tune
        jmp @draw
@nq:    stz pstate
        jmp @draw
@ask:   ldx #$0000              ; A, B, X, Y: answers 0-3
        lda newb
        bit #$0080
        bne @got
        inx
        bit #$8000
        bne @got
        inx
        bit #$0040
        bne @got
        inx
        bit #$4000
        bne @got
@x:     rts
@got:   stx chosen
        jsr precx
        stx prec
        lda PAGES + 3,x
        and #$00FF
        sta ptmp
        lda chosen
        cmp ptmp
        bcs @x                  ; no such answer
        lda dmode
        cmp #$0003
        beq @quiz
        lda vbase               ; a poll: the vote goes back
        clc
        adc chosen
        jsr tune
        bra @done
@quiz:  ldx prec
        lda PAGES + 12,x
        and #$00FF
        cmp chosen
        bne @done
        inc score
@done:  lda #$0001
        sta pstate
@draw:  jsr renderpoll
        lda #$0001
        sta dirty
        rts

; renderpoll: a poll's or quiz's screen: the title on the red band (a quiz:
; the question's number), the question in red, the answers by their
; buttons; answered: a poll's shares as bars, a quiz's right or wrong on a
; green or red band; the quiz's end: the score and the best on the server
; (A 16, X 16)
.a16
.i16
renderpoll:
        jsr clrmap
        lda #LINES
        sta tbase
        lda #P_BAND
        sta pal
        lda #$0000
        jsr bandrow
        lda #BAND
        sta toff
        lda #LINES
        sta ptr
        ldx #(0 * 32 + 1) * 2
        jsr drawln
        lda dmode
        cmp #$0003
        bne @nonum
        lda pstate
        cmp #$0002
        beq @nonum
        lda #P_BAND
        sta putpal
        ldx #(0 * 32 + 25) * 2
        lda #' '
        jsr putc
        lda pq
        inc a
        jsr put2
        lda #'/'
        jsr putc
        lda nq
        jsr put2
@nonum: stz toff
        lda pstate
        cmp #$0002
        bne @q
        jmp @end
@q:     jsr precx
        stx prec
        lda PAGES + 2,x         ; the question, red, from row 2
        and #$00FF
        sta rows
        lda PAGES,x
        sta lnum
        lda #(2 * 32 + 2) * 2
        sta mapi
        lda #P_HEAD
        sta pal
@ql:    lda rows
        beq @qd
        lda lnum
        jsr lineptr
        ldx mapi
        jsr drawln
        inc lnum
        lda mapi
        clc
        adc #64
        sta mapi
        dec rows
        bra @ql
@qd:    lda mapi                ; the answers: a row apart, from a row below
        clc
        adc #64
        sta prow
        stz pj
@al:    ldx prec
        lda PAGES + 3,x
        and #$00FF
        cmp pj
        bne @a1
        jmp @ad
@a1:    lda pj                  ; the button's badge, column 2
        clc
        adc #4
        xba
        asl a
        asl a
        sta ptmp2               ; its palette (4 + answer) << 10
        lda pj
        clc
        adc #BADGE
        ora ptmp2
        ldx prow
        sta f:MAP + 4,x
        stz pal                 ; the answer, column 4 (the one given: red)
        lda pstate
        beq @tx
        lda pj
        cmp chosen
        bne @tx
        lda #P_HEAD
        sta pal
@tx:    lda pj
        asl a
        clc
        adc prec
        tax
        lda PAGES + 4,x
        jsr lineptr
        lda prow
        clc
        adc #8
        tax
        jsr drawln
        lda pstate              ; a poll answered: the share as a bar
        beq @nb
        lda dmode
        cmp #$0002
        bne @nb
        lda pj
        clc
        adc prec
        tax
        lda PAGES + 13,x
        and #$00FF
        sta ppct
        ldy #$0000              ; a tile for each 5 percent
@dv:    cmp #5
        bcc @dd
        sbc #5
        iny
        bra @dv
@dd:    sty cnt
        lda ptmp2
        ora #BAND
        sta ptmp
        lda prow
        clc
        adc #64 + 8
        tax
        lda cnt
        beq @pc
@bt:    lda ptmp
        sta f:MAP,x
        inx
        inx
        dec cnt
        bne @bt
@pc:    inx
        inx
        stz putpal
        lda ppct
        cmp #10
        bcs @p9
        clc                     ; 0-9: one digit
        adc #'0'
        jsr putc
        bra @pp
@p9:    cmp #100
        bcc @p2
        lda #'1'
        jsr putc
        lda #$0000
@p2:    jsr put2
@pp:
        lda #'%'
        jsr putc
@nb:    lda prow
        clc
        adc #128
        sta prow
        inc pj
        jmp @al
@ad:    lda pstate              ; answered: thanks, or right or wrong
        bne @st
        jmp @foot
@st:    lda dmode
        cmp #$0002
        bne @qs
        lda #$1C00              ; a poll: on the green band; the votes so far
        sta pal
        sta putpal
        lda #22
        jsr bandrow
        lda #BAND
        sta toff
        ldx #(22 * 32 + 2) * 2
        ldy #.loword(s_thanks)
        jsr puts
        stz toff
        lda xline
        jsr lineptr
        lda #P_GREY
        sta pal
        ldx #(24 * 32 + 2) * 2
        jsr drawln
        jmp @foot
@qs:    ldx prec
        lda PAGES + 12,x
        and #$00FF
        sta ptmp
        cmp chosen
        bne @wr
        lda #$1C00              ; right: the green band
        sta pal
        sta putpal
        lda #22
        jsr bandrow
        lda #BAND
        sta toff
        ldx #(22 * 32 + 2) * 2
        ldy #.loword(s_right)
        jsr puts
        stz toff
        jmp @foot
@wr:    lda #$1000              ; wrong: the red band and the right answer
        sta pal
        sta putpal
        lda #22
        jsr bandrow
        lda #BAND
        sta toff
        ldx #(22 * 32 + 2) * 2
        ldy #.loword(s_wrong)
        jsr puts
        ldy ptmp
        lda badgel,y
        jsr putc
        stz toff
        jmp @foot
@end:   lda #P_BAND             ; the quiz's end: the score on the red band
        sta pal
        sta putpal
        lda #3
        jsr bandrow
        lda #4
        jsr bandrow
        lda #BAND
        sta toff
        ldx #(3 * 32 + 2) * 2
        ldy #.loword(s_got)
        jsr puts
        lda score
        jsr putn
        ldy #.loword(s_of)
        jsr puts
        lda nq
        jsr putn
        stz toff
        lda #P_HEAD             ; the best on the server
        sta putpal
        ldx #(7 * 32 + 2) * 2
        ldy #.loword(s_best)
        jsr puts
        lda xcount
        sta rows
        lda xline
        sta lnum
        lda #(9 * 32 + 2) * 2
        sta mapi
        stz pal
@el:    lda rows
        beq @foot
        lda lnum
        jsr lineptr
        ldx mapi
        jsr drawln
        inc lnum
        lda mapi
        clc
        adc #64
        sta mapi
        dec rows
        bra @el
@foot:  stz pal                 ; the buttons on the dark band
        stz putpal
        lda #26
        jsr bandrow
        lda #27
        jsr bandrow
        lda #BAND
        sta toff
        ldx #(26 * 32 + 2) * 2
        ldy #.loword(s_pask)
        lda pstate
        beq @h
        ldy #.loword(s_pdone)
        cmp #$0002
        beq @h
        lda dmode
        cmp #$0003
        bne @h
        ldy #.loword(s_qnext)
@h:     jsr puts
        stz toff
        jmp prio

; liveinit: the live quiz: its channels, the buttons' colours and badges,
; stream 2 to the live channel (A 16; forced blank)
.a16
.i16
liveinit:
        lda DOC + 8
        sta lch
        lda DOC + 10
        sta vbase
        lda #$0005
        sta mode
        lda #$0004
        sta tmval
        lda #LINES
        sta tbase
        lda #$FFFF
        sta lseq
        sep #$20
        .a8
        lda #16
        sta $2121
        ldx #$0000
@c:     lda badgecols,x
        sta $2122
        inx
        cpx #32
        bne @c
        jsr mkbadges
        lda #$FF                ; nothing shown yet
        sta lprev + 4
        rep #$20
        .a16
        lda lch
        sta wch
        lda #$0002
        sta wbuf
        sep #$20
        .a8
        jsr want
        rep #$20
        .a16
        lda #liveNone + 1       ; "Connecting..."
        sta lhdr + 4
        jsr liverender
        lda #$000F
        sta bright
        rts
liveNone = 4

; liverearm: wait for the next state on the live channel (the queue goes
; on: no new tune) (A 16)
liverearm:
        stz bufch + 4
        lda lch
        sta rxch
        lda #$0002
        sta rxbuf
        stz rxpos
        stz rxgot
        rts

; liveframe: once a frame in the live quiz: a new state shown, the answer
; buttons, back to the live channel after an answer (A 16)
.a16
.i16
liveframe:
        lda newb
        and #$1000              ; Start: the town
        beq @s
        jmp leave
@s:     lda bufch + 4           ; a state has come
        cmp lch
        bne @nopk
        lda f:LBUF
        cmp #$504E              ; "NP"
        bne @re
        lda f:LBUF + 2
        cmp #$514C              ; "LQ"
        bne @re
        sep #$20
        .a8
        ldx #$0000
@cp:    lda f:LBUF,x
        sta lhdr,x
        inx
        cpx #20
        bne @cp
        ldx #$0000              ; shown again only when it changed
@cmp:   lda lhdr,x
        cmp lprev,x
        bne @chg
        inx
        cpx #20
        bne @cmp
        rep #$20
        .a16
        bra @re
@chg:   .a8
        ldx #$0000
@cp2:   lda lhdr,x
        sta lprev,x
        inx
        cpx #20
        bne @cp2
        rep #$20
        .a16
        jsr liverender
        lda #$0001
        sta dirty
@re:    .a16
        jsr liverearm
@nopk:  lda retune              ; after an answer: back to the live channel
        beq @k
        dec retune
        bne @k
        lda lch
        jsr tune
        jsr liverearm
@k:     lda lhdr + 4            ; asking: A, B, X, Y answer (once)
        and #$00FF
        cmp #$0001
        bne @x
        lda lhdr + 15
        and #$00FF
        cmp #$00FF
        bne @x
        lda lhdr + 18
        cmp lseq
        beq @x
        ldx #$0000
        lda newb
        bit #$0080
        bne @got
        inx
        bit #$8000
        bne @got
        inx
        bit #$0040
        bne @got
        inx
        bit #$4000
        bne @got
@x:     rts
@got:   stx lans
        lda lhdr + 10
        and #$00FF
        cmp lans
        beq @x
        bcc @x                  ; no such answer
        lda lhdr + 18
        sta lseq
        lda vbase               ; the answer goes back, then the live channel again
        clc
        adc lans
        jsr tune
        lda #3
        sta retune
        jsr liverender
        lda #$0001
        sta dirty
        rts

; drawlw: 28 characters of the live state's line A (from LBUF + 20) to MAP
; offset X with pal (A 16, X 16)
drawlw: phx
        sta tmp                 ; ptr = 20 + A * 28
        asl a
        asl a
        sta ptmp
        asl a
        asl a
        asl a
        sec
        sbc ptmp
        clc
        adc #20
        tay
        plx
        lda #COLS
        sta cnt
@c:     phx
        tyx
        lda f:LBUF,x
        plx
        jsr glyph
        ora pal
        sta f:MAP,x
        inx
        inx
        iny
        dec cnt
        bne @c
        rts

; putnum: A (0-65535) without leading zeros at MAP offset X with putpal
; (A 16)
putnum: sta tmp
        stz ptmp2               ; a digit written yet
        ldy #$0000
@next:  lda #$0000
        sta ptmp
        lda tmp
@sub:   cmp pow10,y
        bcc @put
        sec
        sbc pow10,y
        inc ptmp
        bra @sub
@put:   sta tmp
        lda ptmp
        ora ptmp2
        bne @dig
        cpy #8                  ; the last digit always
        bne @skip
@dig:   lda ptmp
        clc
        adc #'0'
        jsr putc
        lda #$0001
        sta ptmp2
@skip:  iny
        iny
        cpy #10
        bne @next
        rts

; liverender: the live quiz's screen from the state in lhdr (A 16, X 16)
.a16
.i16
liverender:
        jsr clrmap
        lda #LINES
        sta tbase
        lda #P_BAND             ; the head: the title on the red band
        sta pal
        lda #$0000
        jsr bandrow
        lda #BAND
        sta toff
        lda #LINES
        sta ptr
        ldx #(0 * 32 + 1) * 2
        jsr drawln
        lda #P_BAND
        sta putpal
        lda lhdr + 4
        and #$00FF
        sta pstate
        cmp #$0001              ; asking or the answer: the question's number
        beq @num
        cmp #$0002
        bne @nonum
@num:   ldx #(0 * 32 + 25) * 2
        lda #' '
        jsr putc
        lda lhdr + 5
        and #$00FF
        inc a
        jsr put2
        lda #'/'
        jsr putc
        lda lhdr + 6
        and #$00FF
        jsr put2
@nonum: stz toff
        lda pstate
        bne @n0
        jmp @lobby
@n0:    cmp #$0003
        bne @n3
        jmp @end
@n3:    cmp #$0004
        bcc @q
        jmp @none
@q:     lda pstate              ; asking: the timer bar, yellow
        cmp #$0001
        bne @nobar
        lda lhdr + 8
        and #$00FF
        beq @nobar
        sta ptmp2
        lda lhdr + 7            ; tiles = left * 32 / length
        and #$00FF
        asl a
        asl a
        asl a
        asl a
        asl a
        ldy #$0000
@dv:    cmp ptmp2
        bcc @dd
        sbc ptmp2
        iny
        bra @dv
@dd:    tya
        beq @nobar
        sta cnt
        ldx #(1 * 32) * 2
        lda #BAND | $1400
@bt:    sta f:MAP,x
        inx
        inx
        dec cnt
        bne @bt
@nobar: lda #P_HEAD             ; the question: lines 0-2, red, from row 3
        sta pal
        lda #$0000
        ldx #(3 * 32 + 2) * 2
        jsr drawlw
        lda #$0001
        ldx #(4 * 32 + 2) * 2
        jsr drawlw
        lda #$0002
        ldx #(5 * 32 + 2) * 2
        jsr drawlw
        stz pj                  ; the answers, rows 7, 9, 11, 13
        lda #(7 * 32) * 2
        sta prow
@al:    lda lhdr + 10
        and #$00FF
        cmp pj
        bne @a1
        jmp @ad
@a1:    lda pj                  ; the badge
        clc
        adc #4
        xba
        asl a
        asl a
        sta ptmp2
        lda pj
        clc
        adc #BADGE
        ora ptmp2
        ldx prow
        sta f:MAP + 4,x
        stz pal                 ; the answer given: red; the right one: on green
        stz toff
        lda lseq
        cmp lhdr + 18
        bne @pk
        lda pj                  ; answered here, the server not told yet
        cmp lans
        beq @mine
        bra @nc
@pk:    lda lhdr + 15
        and #$00FF
        cmp pj
        bne @nc
@mine:  lda #P_HEAD
        sta pal
@nc:    lda pstate
        cmp #$0002
        bne @tx
        lda lhdr + 9
        and #$00FF
        cmp pj
        bne @tx
        lda #$1C00
        sta pal
        lda prow
        lsr a
        lsr a
        lsr a
        lsr a
        lsr a
        lsr a
        jsr bandrow
        lda pj                  ; the badge again, over the band
        clc
        adc #BADGE
        ora ptmp2
        ldx prow
        sta f:MAP + 4,x
        lda #BAND
        sta toff
@tx:    lda pj
        clc
        adc #3
        pha
        lda prow
        clc
        adc #8
        tax
        pla
        jsr drawlw
        stz toff
        lda prow
        clc
        adc #128
        sta prow
        inc pj
        jmp @al
@ad:    lda pstate
        cmp #$0002
        beq @rv
        lda lseq                ; asking, answered: locked
        cmp lhdr + 18
        beq @lk
        lda lhdr + 15
        and #$00FF
        cmp #$00FF
        bne @lk2
        jmp @foot
@lk2:   sta lans
@lk:    lda #$1800              ; the blue band
        sta pal
        sta putpal
        lda #22
        jsr bandrow
        lda #BAND
        sta toff
        ldx #(22 * 32 + 2) * 2
        ldy #.loword(s_locked)
        jsr puts
        ldy lans
        lda badgel,y
        jsr putc
        stz toff
        jmp @foot
@rv:    lda #(15 * 32 + 2) * 2  ; the answer shown: the ranking (6 lines)
        sta mapi
        lda #7
        sta lnum
        stz pal
@rl:    lda lnum
        ldx mapi
        jsr drawlw
        lda mapi
        clc
        adc #64
        sta mapi
        inc lnum
        lda lnum
        cmp #13
        bne @rl
        lda lhdr + 9            ; right, wrong or no answer
        and #$00FF
        sta ptmp
        lda lhdr + 15
        and #$00FF
        cmp #$00FF
        beq @noa
        cmp ptmp
        bne @wr
        lda #$1C00
        sta pal
        sta putpal
        lda #22
        jsr bandrow
        lda #BAND
        sta toff
        ldx #(22 * 32 + 2) * 2
        ldy #.loword(s_rightp)
        jsr puts
        lda lhdr + 16
        jsr putnum
        stz toff
        bra @you
@wr:    lda #$1000
        sta pal
        sta putpal
        lda #22
        jsr bandrow
        lda #BAND
        sta toff
        ldx #(22 * 32 + 2) * 2
        ldy #.loword(s_wrongl)
        jsr puts
        stz toff
        bra @you
@noa:   stz pal
        stz putpal
        lda #22
        jsr bandrow
        lda #BAND
        sta toff
        ldx #(22 * 32 + 2) * 2
        ldy #.loword(s_noans)
        jsr puts
        stz toff
@you:   jsr youline
        jmp @foot
@lobby: lda #P_BAND             ; waiting: get ready, the time, the players
        sta pal
        sta putpal
        lda #3
        jsr bandrow
        lda #4
        jsr bandrow
        lda #BAND
        sta toff
        ldx #(3 * 32 + 2) * 2
        ldy #.loword(s_ready)
        jsr puts
        stz toff
        lda #P_HEAD
        sta putpal
        ldx #(7 * 32 + 2) * 2
        ldy #.loword(s_starts)
        jsr puts
        lda lhdr + 8
        and #$00FF
        jsr putn
        lda #':'
        jsr putc
        lda lhdr + 7
        and #$00FF
        jsr put2
        stz putpal
        ldx #(9 * 32 + 2) * 2
        ldy #.loword(s_players)
        jsr puts
        lda lhdr + 11
        and #$00FF
        jsr putnum
        ldx #(12 * 32 + 2) * 2
        ldy #.loword(s_answith)
        jsr puts
        lda #BADGE | $1000
        sta f:MAP + (12 * 32 + 15) * 2
        lda #BADGE + 1 | $1400
        sta f:MAP + (12 * 32 + 17) * 2
        lda #BADGE + 2 | $1800
        sta f:MAP + (12 * 32 + 19) * 2
        lda #BADGE + 3 | $1C00
        sta f:MAP + (12 * 32 + 21) * 2
        lda #P_GREY
        sta putpal
        ldx #(14 * 32 + 2) * 2
        ldy #.loword(s_fast)
        jsr puts
        stz putpal
        jmp @foot
@end:   lda #P_BAND             ; the end: the final ranking
        sta pal
        sta putpal
        lda #3
        jsr bandrow
        lda #4
        jsr bandrow
        lda #BAND
        sta toff
        ldx #(3 * 32 + 2) * 2
        ldy #.loword(s_final)
        jsr puts
        stz toff
        lda #(7 * 32 + 2) * 2
        sta mapi
        lda #7
        sta lnum
        stz pal
@el:    lda lnum
        ldx mapi
        jsr drawlw
        lda mapi
        clc
        adc #64
        sta mapi
        inc lnum
        lda lnum
        cmp #15
        bne @el
        jsr youline
        jmp @foot
@none:  stz putpal              ; no live quiz, or still connecting
        ldx #(7 * 32 + 2) * 2
        ldy #.loword(s_nolive)
        lda pstate
        cmp #$0004
        beq @nl
        ldy #.loword(s_conn)
@nl:    jsr puts
@foot:  stz pal                 ; the buttons on the dark band
        stz putpal
        lda #26
        jsr bandrow
        lda #27
        jsr bandrow
        lda #BAND
        sta toff
        ldx #(26 * 32 + 2) * 2
        ldy #.loword(s_ltown)
        lda pstate
        cmp #$0001
        bne @h
        ldy #.loword(s_pask)
        lda lseq
        cmp lhdr + 18
        bne @h
        ldy #.loword(s_waitoth)
@h:     jsr puts
        stz toff
        jmp prio

; youline: "You: place N, NNNN points" (row 24) (A 16)
youline:
        lda lhdr + 14
        and #$00FF
        beq @x
        lda #P_HEAD
        sta putpal
        ldx #(24 * 32 + 2) * 2
        ldy #.loword(s_you)
        jsr puts
        lda lhdr + 14
        and #$00FF
        jsr putnum
        ldy #.loword(s_comma)
        jsr puts
        lda lhdr + 12
        jsr putnum
        ldy #.loword(s_points)
        jsr puts
        stz putpal
@x:     rts

; boardinit: the challenge board (document mode 5): its parts, the badges
; (A 16; forced blank)
.a16
.i16
boardinit:
        lda #$0006
        sta mode
        lda #$0004
        sta tmval
        sep #$20                ; the document's fields and the text to WRAM
        .a8                     ; (the live board changes them there)
        ldx #$0000
@d:     lda DOC,x
        sta BDOC,x
        inx
        cpx #32
        bne @d
        rep #$20
        .a16
        lda #LINES
        sta tbase
        lda NLINES
        jsr lineptr             ; A: the text's end
        sec
        sbc #TEXT
        sta tmp
        sep #$20
        .a8
        ldx #$0000
@t:     lda TEXT,x
        sta BTEXT,x
        inx
        cpx tmp
        bne @t
        rep #$20
        .a16
        lda #BTEXT + 6
        sta tbase
        lda #$FFFF              ; no live state shown yet
        sta lseq
        stz retune
        lda BDOC + 14           ; the live board's channel (an older server: none)
        sta lch
        beq @nl
        sta wch
        lda #$0002
        sta wbuf
        sep #$20
        .a8
        jsr want
        rep #$20
        .a16
@nl:    stz bstate
        stz bsel
        stz gsel
        stz tsel
        stz pq                  ; nothing sent yet
        sep #$20
        .a8
        lda #16
        sta $2121
        ldx #$0000
@c:     lda badgecols,x
        sta $2122
        inx
        cpx #32
        bne @c
        jsr mkbadges
        rep #$20
        .a16
        jsr renderboard
        lda #$000F
        sta bright
        rts

; bline: A = the document's byte at DOC + A, as the board has it (BDOC;
; the live board changes it) (A 16)
bbyte:  tax
        lda BDOC,x
        and #$00FF
        rts

; boardlive: once a frame on the board: a new state on its live channel
; ("NPBL": the challenges and the messages now) into BDOC and BTEXT, shown;
; back to the live channel a moment after an answer went (A 16)
boardlive:
        lda lch
        bne @on
        rts
@on:    lda bufch + 4
        cmp lch
        beq @pk
        jmp @rt
@pk:    lda f:LBUF
        cmp #$504E              ; "NP"
        beq @p1
        jmp @re
@p1:    lda f:LBUF + 2
        cmp #$4C42              ; "BL"
        beq @p2
        jmp @re
@p2:    lda f:LBUF + 4          ; the same as shown: nothing to do
        cmp lseq
        bne @p3
        jmp @re
@p3:    sta lseq
        sep #$20
        .a8
        lda f:LBUF + 6          ; the counts
        sta BDOC + 4
        lda f:LBUF + 7
        sta BDOC + 13
        rep #$20
        .a16
        stz ptmp                ; the challenges: number, line
@c:     lda ptmp
        asl a
        asl a
        asl a
        asl a
        asl a
        sec
        sbc ptmp
        sbc ptmp
        sbc ptmp                ; (carry stays set: * 29)
        clc
        adc #8
        tax                     ; LBUF offset of its record
        lda ptmp
        tay
        sep #$20
        .a8
        lda f:LBUF,x
        sta BDOC + 16,y
        rep #$20
        .a16
        lda BDOC + 8
        and #$00FF
        clc
        adc ptmp
        jsr lineptr             ; ptr: its line
        inx                     ; the line's 28 after its number
        jsr blcopy
        inc ptmp
        lda ptmp
        cmp #6
        bne @c
        stz ptmp                ; the messages: their lines
@m:     lda ptmp
        asl a
        asl a
        sta tmp
        asl a
        asl a
        asl a
        sec
        sbc tmp                 ; * 28
        clc
        adc #8 + 6 * 29
        tax
        lda BDOC + 12
        and #$00FF
        clc
        adc ptmp
        jsr lineptr
        jsr blcopy
        inc ptmp
        lda ptmp
        cmp #10
        bne @m
        lda bsel                ; the one picked: still one of them
        beq @rd
        lda #4
        jsr bbyte
        beq @b0
        dec a
        cmp bsel
        bcs @rd
        sta bsel
        bra @rd
@b0:    stz bsel
@rd:    lda bstate              ; the list shown again (not under a menu)
        bne @re
        jsr renderboard
        lda #$0001
        sta dirty
@re:    jsr liverearm
@rt:    lda retune              ; an answer went: back to the live channel
        beq @x
        dec retune
        bne @x
        lda lch
        jsr tune
        jsr liverearm
@x:     rts

; blcopy: 28 characters from LBUF + X to the line at ptr (after its
; attribute byte) (A 16, X 16)
blcopy: phy
        ldy #$0001
        sep #$20
        .a8
@l:     lda f:LBUF,x
        sta (ptr),y
        inx
        iny
        cpy #29
        bne @l
        rep #$20
        .a16
        ply
        rts

; boardinput: the buttons on the board (A 16)
.a16
boardinput:
        jsr boardlive
        lda bstate
        cmp #$0001
        bne @n1
        jmp @new
@n1:    cmp #$0002
        bne @list
        jmp @say
@list:  lda newb                ; the list: B or Start the town
        and #$9000
        beq @l1
        jmp leave
@l1:    lda newb
        and #$0040              ; X: a new challenge
        beq @l2
        lda #$0001
        sta bstate
        stz pq
        jmp @draw
@l2:    lda newb
        and #$4000              ; Y: say something
        beq @l3
        lda #$0002
        sta bstate
        stz pq
        jmp @draw
@l3:    lda newb
        and #$0080              ; A: I'm in
        beq @l4
        lda #4
        jsr bbyte
        beq @x
        lda bsel
        clc
        adc #16
        jsr bbyte               ; the challenge's number
        clc
        adc #$2C00
        jsr tune
        lda #3                  ; (then the live board again)
        sta retune
        lda #$0001
        sta pq
        jmp @draw
@l4:    jsr repkeys
        beq @x
        sta tmp
        and #$0800              ; Up
        beq @ld
        lda bsel
        beq @ld
        dec bsel
@ld:    lda tmp
        and #$0400              ; Down
        beq @dr
        lda #4
        jsr bbyte
        dec a
        bmi @dr
        cmp bsel
        beq @dr
        bcc @dr
        inc bsel
@dr:    jmp @draw
@x:     rts
@new:   lda newb                ; a new challenge: B back
        and #$8000
        beq @w1
        stz bstate
        jmp @draw
@w1:    lda newb
        and #$0080              ; A: post it
        beq @w2
        lda #6
        jsr bbyte
        beq @x
        lda gsel
        asl a
        asl a
        asl a
        clc
        adc tsel
        clc
        adc #$2800
        jsr tune
        lda #3                  ; (then the live board again)
        sta retune
        lda #$0001
        sta pq
        stz bstate
        jmp @draw
@w2:    jsr repkeys
        beq @x
        sta tmp
        and #$0800              ; Up, Down: the game
        beq @wd
        lda gsel
        beq @wd
        dec gsel
@wd:    lda tmp
        and #$0400
        beq @wl
        lda #6
        jsr bbyte
        dec a
        bmi @wl
        cmp gsel
        beq @wl
        bcc @wl
        inc gsel
@wl:    lda tmp
        and #$0200              ; Left, Right: the time
        beq @wr
        lda tsel
        beq @wr
        dec tsel
@wr:    lda tmp
        and #$0100
        beq @wx
        lda #7
        jsr bbyte
        dec a
        cmp tsel
        beq @wx
        bcc @wx
        inc tsel
@wx:    jmp @draw
@say:   lda newb                ; say: Start back
        and #$1000
        beq @s1
        stz bstate
        jmp @draw
@s1:    ldx #$0000              ; A, B, X, Y: the phrases
        lda newb
        bit #$0080
        bne @sg
        inx
        bit #$8000
        bne @sg
        inx
        bit #$0040
        bne @sg
        inx
        bit #$4000
        bne @sg
        rts
@sg:    txa
        clc
        adc #$2D00
        jsr tune
        lda #3                  ; (then the live board again)
        sta retune
        lda #$0001
        sta pq
        stz bstate
@draw:  jsr renderboard
        lda #$0001
        sta dirty
        rts

; bhead: a heading (string Y) in red at MAP offset X (A 16)
bhead:  lda #P_HEAD
        sta putpal
        jsr puts
        stz putpal
        rts

; renderboard: the board's screen (A 16, X 16)
.a16
.i16
renderboard:
        jsr clrmap
        lda #BTEXT + 6          ; the text as the board has it (WRAM)
        sta tbase
        lda #P_BAND
        sta pal
        lda #$0000
        jsr bandrow
        lda #BAND
        sta toff
        lda #BTEXT + 6
        sta ptr
        ldx #(0 * 32 + 1) * 2
        jsr drawln
        stz toff
        lda bstate
        cmp #$0001
        bne @r1
        jmp @new
@r1:    cmp #$0002
        bne @list
        jmp @say
@list:  ldx #(2 * 32 + 2) * 2   ; the open challenges
        ldy #.loword(s_bopen)
        jsr bhead
        lda #4
        jsr bbyte
        sta rows
        bne @hc
        lda #P_GREY
        sta putpal
        ldx #(4 * 32 + 2) * 2
        ldy #.loword(s_bnone)
        jsr puts
        stz putpal
        bra @msgs
@hc:    cmp #7
        bcc @h6
        lda #6
        sta rows
@h6:    lda #8
        jsr bbyte
        sta lnum
        stz pj
        lda #(4 * 32 + 2) * 2
        sta mapi
@cl:    stz pal
        lda pj
        cmp bsel
        bne @cn
        lda #P_HEAD             ; the one picked: red with ">"
        sta pal
        ldx mapi
        dex
        dex
        lda #('>' - $20) | P_HEAD
        sta f:MAP,x
@cn:    lda lnum
        jsr lineptr
        ldx mapi
        jsr drawln
        inc lnum
        inc pj
        lda mapi
        clc
        adc #128
        sta mapi
        dec rows
        bne @cl
@msgs:  ldx #(17 * 32 + 2) * 2  ; the latest messages, grey
        ldy #.loword(s_bmsgs)
        jsr bhead
        lda #13
        jsr bbyte               ; (its flags: none)
        beq @mn
        cmp #5
        bcc @m6
        lda #4
@m6:    sta rows
        lda #12
        jsr bbyte
        sta lnum
        lda #(18 * 32 + 2) * 2
        sta mapi
        lda #P_GREY
        sta pal
@ml:    lda lnum
        jsr lineptr
        ldx mapi
        jsr drawln
        inc lnum
        lda mapi
        clc
        adc #64
        sta mapi
        dec rows
        bne @ml
        bra @st
@mn:    lda #P_GREY
        sta putpal
        ldx #(18 * 32 + 2) * 2
        ldy #.loword(s_bnomsg)
        jsr puts
        stz putpal
@st:    lda pq                  ; sent: on the green band
        beq @lf
        lda #$1C00
        sta pal
        sta putpal
        lda #23
        jsr bandrow
        lda #BAND
        sta toff
        ldx #(23 * 32 + 2) * 2
        ldy #.loword(s_bsent)
        jsr puts
        stz toff
@lf:    ldy #.loword(s_blist)
        jmp @foot
@new:   ldx #(2 * 32 + 2) * 2   ; a new challenge: the games, the time
        ldy #.loword(s_bnew)
        jsr bhead
        lda #6
        jsr bbyte
        bne @ng
        lda #P_GREY
        sta putpal
        ldx #(4 * 32 + 2) * 2
        ldy #.loword(s_bnogame)
        jsr puts
        stz putpal
        bra @nf
@ng:    sta ptmp                ; 8 games shown, the picked one in them
        lda gsel
        sec
        sbc #4
        bcs @g1
        lda #$0000
@g1:    sta pj                  ; the first shown
        lda #8
        sta rows
        lda #(4 * 32 + 2) * 2
        sta mapi
@gl:    lda pj
        cmp ptmp
        bcs @gt
        stz pal
        cmp gsel
        bne @gn
        lda #P_HEAD
        sta pal
        ldx mapi
        dex
        dex
        lda #('>' - $20) | P_HEAD
        sta f:MAP,x
@gn:    lda #9
        jsr bbyte
        clc
        adc pj
        jsr lineptr
        ldx mapi
        jsr drawln
        inc pj
        lda mapi
        clc
        adc #128
        sta mapi
        dec rows
        bne @gl
@gt:    ldx #(21 * 32 + 2) * 2  ; the time (Left, Right)
        ldy #.loword(s_btime)
        jsr bhead
        lda #10
        jsr bbyte
        clc
        adc tsel
        jsr lineptr
        lda #P_HEAD
        sta pal
        ldx #(21 * 32 + 14) * 2
        jsr drawln
@nf:    ldy #.loword(s_bnewf)
        jmp @foot
@say:   ldx #(2 * 32 + 2) * 2   ; say: the phrases on the buttons
        ldy #.loword(s_bsay)
        jsr bhead
        stz pj
        lda #(4 * 32) * 2
        sta prow
@sl:    lda pj
        clc
        adc #4
        xba
        asl a
        asl a
        sta ptmp2
        lda pj
        clc
        adc #BADGE
        ora ptmp2
        ldx prow
        sta f:MAP + 4,x
        lda #11
        jsr bbyte
        clc
        adc pj
        jsr lineptr
        stz pal
        lda prow
        clc
        adc #8
        tax
        jsr drawln
        lda prow
        clc
        adc #128
        sta prow
        inc pj
        lda pj
        cmp #4
        bne @sl
        ldy #.loword(s_bsayf)
@foot:  phy                     ; the buttons on the dark band
        stz pal
        stz putpal
        lda #26
        jsr bandrow
        lda #27
        jsr bandrow
        lda #BAND
        sta toff
        ldx #(26 * 32 + 2) * 2
        ply
        jsr puts
        stz toff
        jmp prio

; radioinit: the radio (document mode 6): the live channel with what plays,
; the MSU-1 (Main streams the station as track $F000 + its id) (A 16; forced
; blank). bsel: the station picked, gsel: the one playing ($FFFF none, $FFFE
; on from before), tsel: the volume (0-8), bstate: 0 off, 1 tuning, 2 on air,
; 3 silent (no such track), 4 no MSU-1; pq: a state has come
.a16
.i16
radioinit:
        lda #$0007
        sta mode
        lda #$0004
        sta tmval
        lda #LINES
        sta tbase
        stz bsel
        stz bstate
        stz pq
        stz RADIO + 4
        lda #$0006
        sta tsel
        lda #$FFFF
        sta gsel
        sep #$20
        .a8
        lda #16                 ; the badges' colours (the green band)
        sta $2121
        ldx #$0000
@c:     lda badgecols,x
        sta $2122
        inx
        cpx #32
        bne @c
        rep #$20
        .a16
        jsr msucheck
        bcc @m
        lda #$0004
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
@t:     lda #radioChannel
        sta lch
        sta wch
        lda #$0002
        sta wbuf
        sep #$20
        .a8
        jsr want
        rep #$20
        .a16
        jsr renderradio
        lda #$000F
        sta bright
        rts

; msucheck: carry clear when the MSU-1 answers "S-MSU1" (A 16)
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

; rrec: X = the picked station's record in RADIO, carry set: none (A 16)
rrec:   lda RADIO + 4
        and #$00FF
        beq @no
        dec a
        cmp bsel
        bcc @no
        lda bsel
        xba
        lsr a
        clc
        adc #16
        tax
        clc
        rts
@no:    sec
        rts

; radioframe: once a frame on the radio (A 16)
.a16
radioframe:
        lda newb
        and #$9000              ; B or Start: the town (the radio plays on)
        beq @r0
        jmp leave
@r0:    lda bufch + 4           ; a state has come
        cmp lch
        bne @nopk
        lda f:LBUF
        cmp #$504E              ; "NP"
        bne @re
        lda f:LBUF + 2
        cmp #$4152              ; "RA"
        bne @re
        ldx #$0000
@cp:    lda f:LBUF,x
        sta RADIO,x
        inx
        inx
        cpx #RADIOBYTES
        bne @cp
        lda #$0001
        sta pq
        jsr renderradio
        lda #$0001
        sta dirty
@re:    jsr liverearm
@nopk:  lda bstate              ; tuning: until the MSU-1 has the track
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
        rts                     ; no MSU-1: B only
@k1:    lda newb
        and #$0080              ; A: listen to the one picked
        beq @b1
        jsr rrec
        bcc @a1
        rts
@a1:    lda RADIO + 1,x
        and #$00FF
        cmp #$0002
        bne @a2
        lda #$0005              ; off the air now
        sta bstate
        jmp @draw
@a2:    lda RADIO,x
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
        jmp @draw
@b1:    lda newb
        and #$0040              ; X: stop
        beq @b2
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
        beq @x
        sta tmp
        and #$0800              ; Up
        beq @u
        lda bsel
        beq @u
        dec bsel
@u:     lda tmp
        and #$0400              ; Down
        beq @d
        lda RADIO + 4
        and #$00FF
        dec a
        bmi @d
        cmp bsel
        beq @d
        bcc @d
        inc bsel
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
@draw:  jsr renderradio
        lda #$0001
        sta dirty
@x:     rts

volt:   .byte 0, 32, 64, 96, 128, 160, 192, 224, 255

; rdraw: cnt characters from (ptr) at MAP offset X with pal (A 16)
rdraw:  ldy #$0000
@c:     lda (ptr),y
        jsr glyph
        ora pal
        sta f:MAP,x
        inx
        inx
        iny
        cpy cnt
        bne @c
        rts

; udiv: tmp / A (1-255): the quotient in A, the remainder in tmp (A 16)
udiv:   sep #$20
        .a8
        pha
        rep #$20
        .a16
        lda tmp
        sta $4204
        sep #$20
        .a8
        pla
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
        lda $4216
        sta tmp
        lda $4214
        rts

; digit: the digit A at MAP offset X with pal (A 16)
digit:  clc
        adc #('0' - $20)
        ora pal
        sta f:MAP,x
        inx
        inx
        rts

; putmss: A seconds as "m:ss" (minutes right-aligned in two) at X (A 16)
putmss: sta tmp
        lda #60
        jsr udiv
        cmp #100
        bcc @m
        lda #99
@m:     pha
        lda tmp
        sta ptmp2
        pla
        sta tmp
        lda #10
        jsr udiv
        beq @sp
        jsr digit
        bra @o
@sp:    inx
        inx
@o:     lda tmp
        jsr digit
        lda #(':' - $20)
        ora pal
        sta f:MAP,x
        inx
        inx
        lda ptmp2
        sta tmp
        lda #10
        jsr udiv
        jsr digit
        lda tmp
        jsr digit
        rts

; renderradio: the radio's screen (A 16, X 16)
.a16
.i16
renderradio:
        jsr clrmap
        lda #P_BAND
        sta pal
        lda #$0000
        jsr bandrow
        lda #BAND
        sta toff
        lda #LINES
        sta ptr
        ldx #(0 * 32 + 1) * 2
        jsr drawln
        stz toff
        lda pq
        bne @have
        lda #P_GREY
        sta putpal
        ldx #(3 * 32 + 2) * 2
        ldy #.loword(s_rconn)
        jsr puts
        stz putpal
        jmp @status
@have:  ldx #(2 * 32 + 2) * 2   ; the stations
        ldy #.loword(s_rst)
        jsr bhead
        lda RADIO + 4
        and #$00FF
        cmp #9
        bcc @n8
        lda #8
@n8:    sta rows
        bne @hs
        lda #P_GREY
        sta putpal
        ldx #(3 * 32 + 2) * 2
        ldy #.loword(s_rnone)
        jsr puts
        stz putpal
        jmp @status
@hs:    stz pj
        lda #(3 * 32 + 2) * 2
        sta mapi
@sl:    stz pal
        lda pj
        cmp bsel
        bne @sn
        lda #P_HEAD             ; the one picked: red with ">"
        sta pal
        ldx mapi
        dex
        dex
        lda #('>' - $20) | P_HEAD
        sta f:MAP,x
@sn:    lda pj
        xba
        lsr a
        clc
        adc #.loword(RADIO) + 16 + 8
        sta ptr
        lda #22
        sta cnt
        ldx mapi
        jsr rdraw
        lda bstate              ; on air: a green tag
        cmp #$0002
        bne @sx
        lda pj
        cmp gsel
        bne @sx
        lda #$1C00
        sta putpal
        lda #BAND
        sta toff
        lda mapi
        clc
        adc #23 * 2
        tax
        ldy #.loword(s_rtag)
        jsr puts
        stz toff
        stz putpal
@sx:    inc pj
        lda mapi
        clc
        adc #64
        sta mapi
        dec rows
        bne @sl
        jsr rrec                ; what plays on the one picked
        bcc @np
        jmp @status
@np:    stx ptmp
        ldx #(13 * 32 + 2) * 2
        ldy #.loword(s_rnow)
        jsr bhead
        ldx ptmp
        lda RADIO + 1,x
        and #$00FF
        bne @on
        lda #P_GREY
        sta putpal
        ldx #(15 * 32 + 2) * 2
        ldy #.loword(s_roff)
        jsr puts
        stz putpal
        jmp @status
@on:    cmp #$0002              ; off the air: when it is back
        bne @on1
        lda #P_HEAD
        sta pal
        lda ptmp
        clc
        adc #.loword(RADIO) + 32
        sta ptr
        lda #28
        sta cnt
        ldx #(15 * 32 + 2) * 2
        jsr rdraw
        lda #P_GREY
        sta pal
        lda ptmp
        clc
        adc #.loword(RADIO) + 60
        sta ptr
        ldx #(16 * 32 + 2) * 2
        jsr rdraw
        jmp @status
@on1:   stz pal                 ; the title
        lda ptmp
        clc
        adc #.loword(RADIO) + 32
        sta ptr
        lda #28
        sta cnt
        ldx #(15 * 32 + 2) * 2
        jsr rdraw
        lda #P_GREY             ; the artist
        sta pal
        lda ptmp
        clc
        adc #.loword(RADIO) + 60
        sta ptr
        ldx #(16 * 32 + 2) * 2
        jsr rdraw
        stz pal                 ; the time, the bar, the length
        ldx ptmp
        lda RADIO + 4,x
        ldx #(18 * 32 + 2) * 2
        jsr putmss
        ldx ptmp
        lda RADIO + 6,x
        ldx #(18 * 32 + 25) * 2
        jsr putmss
        ldx ptmp                ; cells filled: elapsed / (length / 16)
        lda RADIO + 6,x
        sta tmp
        lda #16
        jsr udiv
        cmp #256
        bcc @s1
        lda #255
@s1:    cmp #0
        bne @s2
        lda #1
@s2:    sta ptmp2
        ldx ptmp
        lda RADIO + 4,x
        sta tmp
        lda ptmp2
        jsr udiv
        cmp #17
        bcc @s3
        lda #16
@s3:    sta rows
        ldx #(18 * 32 + 8) * 2
        lda #16
        sta cnt
@bar:   lda rows
        beq @be
        dec rows
        lda #BAND | P_BAND
        bra @bp
@be:    lda #RULE
@bp:    sta f:MAP,x
        inx
        inx
        dec cnt
        bne @bar
        lda #P_GREY             ; next
        sta putpal
        ldx #(20 * 32 + 2) * 2
        ldy #.loword(s_rnext)
        jsr puts
        stz putpal
        lda #P_GREY
        sta pal
        lda ptmp
        clc
        adc #.loword(RADIO) + 88
        sta ptr
        lda #22
        sta cnt
        ldx #(20 * 32 + 8) * 2
        jsr rdraw
@status:                        ; row 22: off, tuning, on air, silent, no MSU-1
        lda bstate
        asl a
        tax
        lda rsband,x
        beq @nob
        sta pal
        sta putpal
        lda #22
        jsr bandrow
        lda #BAND
        sta toff
        bra @st
@nob:   lda #P_GREY
        sta putpal
@st:    lda bstate
        asl a
        tax
        lda rstext,x
        tay
        ldx #(22 * 32 + 2) * 2
        jsr puts
        lda bstate              ; on air: the volume
        cmp #$0002
        bne @sf
        ldx #(22 * 32 + 17) * 2
        ldy #.loword(s_rvol)
        jsr puts
        lda tsel
        sta rows
        lda #8
        sta cnt
        ldx #(22 * 32 + 21) * 2
@vl:    lda #('=' - $20)
        ldy rows
        bne @vf
        lda #('.' - $20)
        bra @vp
@vf:    dec rows
@vp:    clc
        adc #BAND
        ora putpal
        sta f:MAP,x
        inx
        inx
        dec cnt
        bne @vl
@sf:    stz toff
        stz pal                 ; the buttons on the dark band
        stz putpal
        lda #26
        jsr bandrow
        lda #27
        jsr bandrow
        lda #BAND
        sta toff
        ldx #(26 * 32 + 2) * 2
        ldy #.loword(s_rfoot)
        jsr puts
        stz toff
        jmp prio

rsband: .word 0, $0000, $1C00, P_BAND, P_BAND, P_BAND
rstext: .word .loword(s_rpick), .loword(s_rtune), .loword(s_ronair), .loword(s_rmiss), .loword(s_rnomsu), .loword(s_roffair)

; render: the text's tilemap in WRAM from the page's lines top.. (A 16, X 16)
.a16
.i16
render:
        jsr clrmap
        lda top                 ; ptr = tbase + top * 29
        jsr lineptr
        lda top
        sta lnum
        lda #(1 * 32 + 2) * 2
        sta mapi
        lda #WINDOW
        sta rows
@row:   lda lnum
        cmp count
        bcc @r0
        jmp @marks
@r0:    ldy #$0000
        lda (ptr),y
        and #$00FF
        cmp #3
        bcs @big
        asl a                   ; 0 text, 1 heading, 2 grey
        tax
        lda attrpal,x
        sta pal
        ldx mapi
        jsr drawln
        bra @nx
@big:   bne @hd
        ldx mapi                ; 3: a thin rule over the text's columns
        lda #COLS
        sta cnt
@ru:    lda #RULE
        sta f:MAP,x
        inx
        inx
        dec cnt
        bne @ru
        bra @nx
@hd:    sec                     ; 4, 5: the headline's top or bottom half
        sbc #4
        clc
        adc #HEAD | P_HEAD
        ldx hlen
        beq @nx
        stx cnt
        ldx mapi
@hl:    sta f:MAP,x
        inc a
        inc a
        inx
        inx
        dec cnt
        bne @hl
@nx:
        lda ptr
        clc
        adc #LINEBYTES
        sta ptr
        inc lnum
        lda mapi
        clc
        adc #64
        sta mapi
        dec rows
        bne @row
@marks:
@head:  lda #P_BAND             ; the running head: the cover's first line on
                                ; the red band, the page's number
        sta pal
        lda #$0000
        jsr bandrow
        lda #BAND
        sta toff
        lda #LINES
        sta ptr
        ldx #(0 * 32 + 1) * 2
        jsr drawln
        lda #P_BAND
        sta putpal
        lda npages
        cmp #$0002
        bcc @up
        ldx #(0 * 32 + 23) * 2
        lda #' '
        jsr putc
        lda page
        inc a
        jsr put2
        lda #'/'
        jsr putc
        lda npages
        jsr put2
@up:    lda top                 ; ^ when there is more above
        beq @foot
        ldx #(0 * 32 + 31) * 2
        lda #'^'
        jsr putc
@foot:  stz pal                 ; the buttons on the dark band
        stz putpal
        lda #26
        jsr bandrow
        lda #27
        jsr bandrow
        ldx #(26 * 32 + 2) * 2
        lda npages
        cmp #$0002
        bcs @mag
        ldy #.loword(s_help)
        lda nsl
        beq @h
        ldy #.loword(s_helpy)
@h:     jsr puts
        lda top                 ; v when there is more below, at the band's
        cmp maxtop              ; end as ^ above (row 25 is the margin's,
        bcs @nv                 ; hdmasrc)
        ldx #(26 * 32 + 31) * 2
        lda #'v'
        jsr putc
@nv:    stz toff
        jmp prio
@mag:   ldy #.loword(s_helpm)
        lda nsl
        beq @h
        ldy #.loword(s_helpmy)
        bra @h

; prio: rows 0, 26 and 27 (the running head and the buttons) over the
; pictures: BG3's priority bit (A 16, X 16)
prio:   ldx #$0000
@a:     lda f:MAP,x
        ora #$2000
        sta f:MAP,x
        inx
        inx
        cpx #64
        bne @a
        ldx #26 * 64
@b:     lda f:MAP,x
        ora #$2000
        sta f:MAP,x
        inx
        inx
        cpx #28 * 64
        bne @b
        rts

; bandrow: row A of MAP all band, palette pal (A 16, X 16)
bandrow:
        asl a
        asl a
        asl a
        asl a
        asl a
        asl a
        tax
        lda #32
        sta cnt
        lda #BAND
        ora pal
@b:     sta f:MAP,x
        inx
        inx
        dec cnt
        bne @b
        rts

; putc: character A at MAP offset X with putpal (and toff) (A 16)
putc:   jsr glyph
        ora putpal
        sta f:MAP,x
        inx
        inx
        rts

; linelen: the line at ptr without its spaces at the end (A 16)
linelen:
        ldy #COLS
@l:     lda (ptr),y
        and #$00FF
        cmp #$20
        bne @e
        dey
        bne @l
@e:     tya
        rts

; mkhead: the page's headline (its line with attribute 4, after the
; picture's rows) as 8x16 letters, tiles HEAD.., plain: colour 1 (forced
; blank) (A 16, X 16)
.a16
.i16
mkhead:
        stz hlen
        lda imgrows
        jsr lineptr
        ldy #$0000
        lda (ptr),y
        and #$00FF
        cmp #4
        bne @x
        jsr linelen
        sta hlen
        inc a
        sta tmp
        sep #$20
        .a8
        ldx #HEAD * 8
        stx $2116
        ldy #$0001
        cpy tmp
        beq @done
@ch:    rep #$20
        .a16
        lda (ptr),y
        stz toff
        jsr glyph
        asl a
        asl a
        asl a
        tax
        sep #$20
        .a8
        lda #8
        sta cnt
@r:     lda font,x
        sta $2118
        stz $2119
        lda font,x
        sta $2118
        stz $2119
        inx
        dec cnt
        bne @r
        iny
        cpy tmp
        bne @ch
@done:  rep #$20
        .a16
@x:     rts

; mkmast: the cover's first line (the magazine's name) as 8x16 letters on
; the band, tiles MAST.. (forced blank) (A 16, X 16)
mkmast:
        lda #LINES
        sta ptr
        jsr linelen
        sta mlen
        inc a
        sta tmp
        sep #$20
        .a8
        ldx #MAST * 8
        stx $2116
        ldy #$0001
        cpy tmp
        beq @done
@ch:    rep #$20
        .a16
        lda (ptr),y
        stz toff
        jsr glyph
        asl a
        asl a
        asl a
        tax
        sep #$20
        .a8
        lda #8                  ; the top half then the bottom half, each
        sta cnt                 ; glyph row twice
@r:     lda font,x
        sta $2118
        lda #$FF
        sta $2119
        lda font,x
        sta $2118
        lda #$FF
        sta $2119
        inx
        dec cnt
        bne @r
        iny
        cpy tmp
        bne @ch
@done:  rep #$20
        .a16
        rts

; lineptr: ptr = tbase + A * 29 (A 16)
lineptr:
        sta tmp
        asl a
        asl a
        asl a
        asl a
        asl a
        sec
        sbc tmp
        sec
        sbc tmp
        sec
        sbc tmp
        clc
        adc tbase
        sta ptr
        rts

; drawln: the 28 characters of the line at ptr to MAP offset X with pal
; (A 16, X 16)
drawln: ldy #$0001
@ch:    lda (ptr),y
        jsr glyph
        ora pal
        sta f:MAP,x
        inx
        inx
        iny
        cpy #COLS + 1
        bne @ch
        rts

; glyph: a character (low byte of A) as its font tile: ASCII $20-$7E 0-94,
; Latin-1 $A0-$FF 95-190, others a space (A 16)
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

; rendercontents: the magazine's contents as a newspaper's front: the
; masthead (its name 8x16 and the line under it on the red band), a double
; rule, each page's number, title and first line of text (the one picked on
; the band), the buttons on the dark band (A 16, X 16)
.a16
.i16
rendercontents:
        lda sel                 ; the one picked on the screen
        cmp ctop
        bcs @s1
        sta ctop
@s1:    lda ctop
        clc
        adc #CROWS
        cmp sel
        beq @s2
        bcs @s3
@s2:    lda sel
        sec
        sbc #CROWS - 1
        sta ctop
@s3:    jsr clrmap
        lda #LINES
        sta tbase
        lda #P_BAND             ; the masthead: rows 0-4 on the band
        sta pal
        lda #$0000
        sta rows
@mb:    lda rows
        jsr bandrow
        inc rows
        lda rows
        cmp #5
        bne @mb
        lda #32                 ; its name, centred, rows 1 and 2
        sec
        sbc mlen
        lsr a
        asl a
        clc
        adc #(1 * 32) * 2
        tax
        lda mlen
        beq @sub
        sta cnt
        lda #MAST | P_BAND
@mn:    sta f:MAP,x
        inc a
        sta f:MAP + 64,x
        inc a
        inx
        inx
        dec cnt
        bne @mn
@sub:   lda #LINES + LINEBYTES  ; the line under it, centred, row 3
        sta ptr
        jsr linelen
        sta tmp
        lda #32
        sec
        sbc tmp
        lsr a
        asl a
        clc
        adc #(3 * 32) * 2
        tax
        lda #BAND
        sta toff
        jsr drawln
        stz toff
        ldx #(5 * 32) * 2       ; a double rule
        lda #32
        sta cnt
        lda #DRULE
@dr:    sta f:MAP,x
        inx
        inx
        dec cnt
        bne @dr
        lda ctop
        sta lnum
        lda #(6 * 32) * 2
        sta mapi
        lda #CROWS
        sta rows
@row:   lda lnum
        cmp npages
        bcc @r0
        jmp @marks
@r0:    asl a                   ; the page's entry
        asl a
        sta tmp
        asl a
        clc
        adc tmp
        tax
        phx
        lda PAGES + 4,x         ; its title: after the rows of a picture above
        beq @nl
        lda PAGES + 9,x
        and #$00FF
        inc a
@nl:    clc
        adc PAGES,x
        cmp tlines
        bcc @r1
        plx
        jmp @next
@r1:    jsr lineptr
        stz toff
        stz pal
        lda #P_HEAD
        sta putpal
        lda lnum
        cmp sel
        bne @num
        lda #P_BAND             ; the one picked: on the band
        sta pal
        sta putpal
        lda mapi
        lsr a
        lsr a
        lsr a
        lsr a
        lsr a
        lsr a
        jsr bandrow
        lda #BAND
        sta toff
@num:   ldx mapi
        inx
        inx
        lda lnum
        inc a
        jsr put2
        ldx mapi
        txa
        clc
        adc #4 * 2
        tax
        jsr drawln
        stz toff
        plx                     ; its first line of text, grey
        lda PAGES + 10,x
        beq @next
        cmp tlines
        bcs @next
        jsr lineptr
        lda #P_GREY
        sta pal
        lda mapi
        clc
        adc #(32 + 4) * 2
        tax
        jsr drawln
@next:  inc lnum
        lda mapi
        clc
        adc #128
        sta mapi
        dec rows
        beq @marks
        jmp @row
@marks: stz toff
        ldx #(25 * 32) * 2      ; a rule
        lda #32
        sta cnt
        lda #RULE
@ru:    sta f:MAP,x
        inx
        inx
        dec cnt
        bne @ru
        lda #P_HEAD
        sta putpal
        lda ctop                ; ^ and v when there are more
        beq @nup
        ldx #(5 * 32 + 30) * 2
        lda #'^'
        jsr putc
@nup:   lda ctop
        clc
        adc #CROWS
        cmp npages
        bcs @foot
        ldx #(25 * 32 + 30) * 2
        lda #'v'
        jsr putc
@foot:  stz pal                 ; the buttons on the dark band
        stz putpal
        lda #26
        jsr bandrow
        lda #27
        jsr bandrow
        lda #BAND
        sta toff
        ldx #(26 * 32 + 2) * 2
        ldy #.loword(s_helpc)
        jsr puts
        stz toff
        jmp prio

; renderslide: the slides' tilemap: the caption (or "Loading..."), the
; slide's number and the buttons (A 16, X 16)
.a16
.i16
renderslide:
        jsr clrmap
        stz putpal
        stz toff
        lda capok
        beq @load
        lda dispbuf
        jsr setbp
        ldx #(24 * 32 + 2) * 2
        ldy #16
        jsr capline
        ldx #(25 * 32 + 2) * 2
        ldy #16 + COLS
        jsr capline
        bra @num
@load:  ldx #(24 * 32 + 2) * 2
        ldy #.loword(s_load)
        jsr puts
@num:   stz pal                 ; the number and the buttons on the dark band
        stz putpal
        lda #26
        jsr bandrow
        lda #27
        jsr bandrow
        lda #BAND
        sta toff
        ldx #(26 * 32 + 2) * 2
        lda cur
        inc a
        jsr put2
        lda #'/'
        jsr putc
        lda nsl
        jsr put2
        ldx #(26 * 32 + 9) * 2
        ldy #.loword(s_hand)
        lda autofr
        beq @p
        ldy #.loword(s_play)
        lda auto
        beq @p
        ldy #.loword(s_stop)
@p:     jsr puts
        stz toff
        jmp prio

; clrmap: MAP empty (A 16, X 16)
clrmap: lda #$0000
        tax
@c:     sta f:MAP,x
        inx
        inx
        cpx #MAPBYTES
        bne @c
        rts

; capline: 28 caption characters at [bp],Y to MAP offset X (A 16)
capline:
        lda #COLS
        sta cnt
@c:     lda [bp],y
        jsr glyph
        sta f:MAP,x
        inx
        inx
        iny
        dec cnt
        bne @c
        rts

; puts: the zero-ended string at Y (bank $80) to MAP offset X with putpal
; (A 16, X 16)
puts:   lda $0000,y
        and #$00FF
        beq @end
        jsr glyph
        ora putpal
        sta f:MAP,x
        inx
        inx
        iny
        bra puts
@end:   rts

; putn: A (0-99) in one or two digits at MAP offset X with putpal (A 16)
putn:   cmp #10
        bcs put2
        clc
        adc #'0'
        jmp putc

; put2: A (0-99) in two digits at MAP offset X with putpal (A 16)
put2:   ldy #$0000
@t:     cmp #10
        bcc @u
        sbc #10
        iny
        bra @t
@u:     sta tmp
        tya
        clc
        adc #'0'
        jsr putc
        lda tmp
        clc
        adc #'0'
        jmp putc

; scrollimg: BG1 follows the text while the picture is on the screen (A 16)
.a16
.i16
scrollimg:
        lda leadsh
        beq @off
        lda top
        cmp imgrows
        bcs @off
        asl a
        asl a
        asl a
        sec
        sbc #1 + DOWN           ; top * 8 - 1, DOWN lines lower as the text
        and #$03FF
        sta bg1v
        lda #$0005              ; BG1 and BG3
        sta tmval
        rts
@off:   lda #$0004              ; BG3 only
        sta tmval
        rts

; nmi: the registers the program keeps in RAM, and MAP when it changed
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
        lda mosaic
        sta $2106
        lda bg1v
        sta $210E
        lda bg1v + 1
        sta $210E
        lda #$FF                ; BG3's vertical scroll -1 at the top; on an
        sta $2112               ; article's page HDMA lowers the text from
        lda #$03                ; line 8 (hdmasrc)
        sta $2112
        lda mode
        bne @nh
        lda #$40
        bra @sh
@nh:    lda #$00
@sh:    sta $420C
        lda tmval
        sta $212C
        lda palreq
        beq @np
        ldx tpal
        cmp #$01
        beq @pp
        ldx #.loword(dark)
@pp:    jsr cgset
        stz palreq
@np:    lda dirty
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
@nd:    lda #$01
        sta nmiflag
        rep #$30
        .a16
        plb
        ply
        plx
        pla
        rti

irq:    rti

bufaddr: .word $0000, $8000, $8000
bufbank: .word $007F, $007F, $007E

s_help:  .byte "B:Town  Up/Dn:Line  L/R:Page", 0
s_helpy: .byte "B:Town Y:Pictures L/R:Page", 0
s_helpm: .byte "B:Index X:Next L/R:Page", 0
s_helpmy: .byte "B:Index X:Next Y:Pictures", 0
s_helpc: .byte "A:Read  B:Town  Up/Dn:Pick", 0
attrpal: .word 0, P_HEAD, P_GREY
; hdmasrc: BG3's vertical scroll on an article's page, per line: -1 on the
; band (lines 0-7); row 25's top (empty) on lines 8 to 7 + DOWN, the margin;
; -1 - DOWN to line 207 (the text DOWN lines lower); -1 on the buttons
hdmasrc: .byte 8, $FF, $03
        .byte DOWN, .lobyte(25 * 8 - 9), .hibyte(25 * 8 - 9)
        .byte 100, .lobyte($3FF - DOWN), .hibyte($3FF - DOWN)
        .byte 100 - DOWN, .lobyte($3FF - DOWN), .hibyte($3FF - DOWN)
        .byte 1, $FF, $03, 0
HDMALEN = * - hdmasrc
s_pask:  .byte "A B X Y: Answer  Start: Town", 0
s_pdone: .byte "B or Start: Town", 0
s_qnext: .byte "A: Next   Start: Town", 0
s_thanks: .byte "THANK YOU! YOUR VOTE IS IN.", 0
s_right: .byte "RIGHT!", 0
s_wrong: .byte "WRONG! THE ANSWER IS ", 0
s_got:   .byte "YOU GOT ", 0
s_of:    .byte " OF ", 0
s_best:  .byte "Best on this server:", 0
pow10:   .word 10000, 1000, 100, 10, 1
s_locked: .byte "ANSWER LOCKED: ", 0
s_bopen: .byte "Open challenges", 0
s_bnone: .byte "None yet: press X to make one!", 0
s_bmsgs: .byte "Messages", 0
s_bnomsg: .byte "None yet: press Y to say hi!", 0
s_bsent: .byte "SENT! IT SHOWS IN A MOMENT.", 0
s_blist: .byte "A:I'm in X:New Y:Say B:Town", 0
s_bnew:  .byte "New challenge: pick a game", 0
s_bnogame: .byte "This server has no games.", 0
s_btime: .byte "When (L/R):", 0
s_bnewf: .byte "Up/Dn L/R A:Post B:Back", 0
s_bsay:  .byte "Say it to the town:", 0
s_bsayf: .byte "A B X Y: Say  Start: Back", 0
s_msu:   .byte "S-MSU1"
s_rconn: .byte "Tuning in to the server...", 0
s_rst:   .byte "Stations", 0
s_rnone: .byte "No stations on this server.", 0
s_rnow:  .byte "Now playing", 0
s_roff:  .byte "Nothing on this station yet.", 0
s_rnext: .byte "Next:", 0
s_rtag:  .byte "ON", 0
s_rpick: .byte "Pick a station and press A.", 0
s_rtune: .byte "TUNING IN...", 0
s_ronair: .byte "ON AIR", 0
s_rvol:  .byte "VOL", 0
s_rmiss: .byte "THIS STATION IS SILENT.", 0
s_rnomsu: .byte "NO MSU-1: UPDATE THE MAIN.", 0
s_roffair: .byte "OFF THE AIR NOW.", 0
s_rfoot: .byte "A:Play X:Stop L/R:Vol B:Town", 0
s_rightp: .byte "RIGHT! +", 0
s_wrongl: .byte "WRONG!", 0
s_noans: .byte "NO ANSWER", 0
s_ready: .byte "GET READY!", 0
s_starts: .byte "Starts in ", 0
s_players: .byte "Players: ", 0
s_answith: .byte "Answer with", 0
s_fast:  .byte "Fast right answers win most", 0
s_final: .byte "FINAL RESULTS", 0
s_nolive: .byte "No live quiz right now.", 0
s_conn:  .byte "Connecting...", 0
s_ltown: .byte "Start: Town", 0
s_waitoth: .byte "Waiting for the others...", 0
s_you:   .byte "You: place ", 0
s_comma: .byte ", ", 0
s_points: .byte " points", 0
badgel:  .byte "ABXY"
circ:    .byte $3C, $7E, $FF, $FF, $FF, $FF, $7E, $3C
badgeg:  .byte $00, $18, $24, $24, $3C, $24, $24, $00   ; A
         .byte $00, $38, $24, $38, $24, $24, $38, $00   ; B
         .byte $00, $24, $24, $18, $18, $24, $24, $00   ; X
         .byte $00, $24, $24, $18, $18, $18, $18, $00   ; Y
; the buttons' colours: BG3 palettes 4-7 (A red, B yellow, X blue, Y green;
; colour 2 the badge, 3 its letter)
badgecols:
        .word $0000, $0C3F, $0C3F, $7FFF
        .word $0000, $0FFF, $0FFF, $0842
        .word $0000, $7C41, $7C41, $7FFF
        .word $0000, $1345, $1345, $7FFF
s_load:  .byte "Loading...", 0
s_hand:  .byte "<>:Pick B:Back", 0
s_play:  .byte "<>:Pick A:Play B:Back", 0
s_stop:  .byte "<>:Pick A:Stop B:Back", 0

; cgset: CGRAM 0-15 (the text's palettes 0-3) from the table at X (A 8;
; forced blank or vblank)
.a8
cgset:  stz $2121
        ldy #32
@c:     lda $0000,x
        sta $2122
        inx
        dey
        bne @c
        rts

; the text's colours (BGR555): backdrop; palette 0 text, band, band letters;
; 1 headings; 2 the red band, its letters; 3 grey
paper:  .word $679D, $1463, $2083, $6BBE
        .word $0000, $0C75, $0000, $0000
        .word $0000, $0000, $1074, $6BBE
        .word $0000, $298D, $0000, $0000
dark:   .word $1042, $7FFF, $0821, $6F7B
        .word $0000, $239F, $0000, $0000
        .word $0000, $0000, $1074, $6BBE
        .word $0000, $5294, $0000, $0000

; a thin rule (row 3) and a double rule (rows 2 and 5), plane 0
rules:  .byte 0, 0, 0, $FF, 0, 0, 0, 0
        .byte 0, 0, $FF, 0, 0, $FF, 0, 0

font:   .incbin "font.bin"

.segment "DOC"
        .byte "NPD3"
        .res 12, 0

.segment "TEXT"
        .byte "NPTV"
        .word 0

; the BS-X file header (fullsnes "Satellaview FLASH File Header"); the server
; writes the date, the title and the checksum
.segment "HEADER"
        .byte "NP"              ; $FFB0 maker
        .dword 0                ; $FFB2 program type: 65816 code
        .res 10, 0              ; $FFB6
        .byte "NETPLAY TEXT    "; $FFC0 title, 16 bytes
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
