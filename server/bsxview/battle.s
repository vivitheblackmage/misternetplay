; battle.s: the boss fight (ROADMAP 6 E2, server bsx_battle.go), the boss's
; own program from its building: a side-view fight with time bars in the
; style of 16-bit role-playing games. Everyone in it fights the same boss on
; the town's HP: the server keeps the fight and sends it on the live channel
; LCH (Main fetches it four times a second with the player's name); a command
; goes back as stream 2 tuned to ACT + command * 8 + target.
;
; The pictures (battle_art.py, from concept art) are not in this
; file: the program fetches five parts from fast channels when it starts
; (DOC: "NPB3", the first channel, their number), about 75 KB/s:
;   0 "NPS1" the battlefield (BG2 rows 0-17), the marble under the windows
;     (rows 18-27), its palettes and the light's pulse
;   1 "NPH1" the heroes (four, five poses, 32 x 32), the hand, a shadow,
;     light motes, a crystal, a chest, digits; sprite palettes 0-6
;   2, 3 "NPX1" the spells' effects (six each, up to eight frames of 32 x 32
;     and a palette), kept in WRAM: the one a deed needs goes into sprite
;     VRAM while the hero steps forward
;   4 "NPF1" the boss: idle and attack ("NPI2" each, four palettes), both in
;     BG1's VRAM, switched with their maps
;
; The screen (mode 1): BG2 the battlefield, its light rays pulsing (palettes
; 5-6 stepped from the part's table), and the marble; BG1 the boss, on the
; left, slowly floating; BG3 above all the windows' frames, the text and the
; gauges (the top window's marble: BG2's map there switched); sprites: the
; heroes with shadows (the player first, at the top), effects, the hand,
; numbers that bounce, light motes drifting up behind the boss.
;
; VRAM (words): BG3 font and frames $0000, BG3 map $1000, BG1 map $1400, BG2
; map $1800, BG1 tiles $2000 (511), BG2 tiles $4000 (512), sprites $6000
; (8x8 and 32x32; tiles 384-511 at $7800 the effect playing).
; CGRAM: BG3 0-15, the boss 16-79, the battlefield 80-111, the marble
; 112-127, the heroes 128-191, small sprites 192-239, the effect 240-255.
; Priorities: BG3, heroes and effects (sprites 3), the boss (BG1 high), motes
; and shadows (sprites 2), the battlefield (BG2 low).
;
; Each deed in the packets plays once in order: the name in the top window,
; the hero steps forward and acts (the boss shows its attack), the effect on
; the target with colour flashes, the number, back. A full bar opens the
; menu: Attack, Magic (the four spells the player wears: sptxt, command 11 +
; its place), Items (Potion, Tonic, Scope, Phoenix Down), Guard; a spell for
; a friend (one up, or knocked out), a Potion and a Phoenix Down go to a
; friend picked with the hand. Start leaves.
;
; Build: build_battle.sh -> ../bsx_battle.bin (32 KiB, LoROM).

.p816
.smart -

.macro A8
        sep #$20
        .a8
.endmacro
.macro A16
        rep #$20
        .a16
.endmacro

LCH       = $3F43
.include "art/sfx.inc"
ACT       = $2E00
DOC       = $FF80
NPARTS    = 7
PKT       = $0400           ; the packet, copied from LBUF
PKTBYTES  = 506
MMARK     = $05FC           ; the song asked for: its mark (P_MUSIC), after the packet
DQ        = $0600           ; the deeds waiting: 8 x 20
SHOWHP    = $0700           ; per place (words): the HP shown
ATBD      = $0708           ;   the time bar shown (0-255)
HEROX     = $0710           ;   a step forward (negative: to the left)
POSE      = $0718           ;   0 idle, 1 step, 2 attack, 3 cast, 4 hurt, 5 knocked out
HURT      = $0720           ;   frames of being hit
NUMS      = $0780           ; numbers: 8 x 8 bytes: x, y, value, time, palette (words)
HPALW     = $0880           ; the places' palettes as shown: their hero in its colours
                            ;   (dark when knocked out, light when hit), 4 x 32
LOOKS     = $7E6000         ; the heroes in their colours: 16 x 32 (hero * 4 + look)
SCN0      = $0900           ; BG2's map rows 0-2 (the battlefield)
MRB0      = $09C0           ;   rows 18-20 (the marble)
TOPB      = $0A80           ;   rows 0-2 with the top window's marble
MOTES     = $0B40           ; light motes: 10 x 8 bytes: x, y, y's fraction, speed
OAMB      = $0C00           ; the sprites (512 + 32)
PULSE     = $1000           ; the light's pulse: 8 steps x palettes 5-6
SNDOK     = $0B90           ; the sound driver runs
SCNT      = $0B92           ;   the last value in port 0
SQH       = $0B94           ;   the effects waiting: head, tail
SQT       = $0B96
SQ        = $0BA0           ;   8 words: effect, argument
SNDBUF    = $7F0000         ; buffer 3: the sound part (64 KB: buffers 0 and 1, before them)
MQON      = $0BB0           ; the top line scrolls (too long for its window)
MQPOS     = $0BB2           ;   its scroll (pixels)
MQWAIT    = $0BB4           ;   frames to wait (at the start, at the end)
MQLEN     = $0BB6           ;   the scroll's end
MQL       = $0BB8           ;   the line's length
LINEBUF   = $1300           ; the line (48 characters)
CAT       = $7E5000         ; the armory's catalog ("NPE1", 16 + 32 an item)
AMSLOT    = $0BC0           ; the armory: the slot picked (0 hero, 1 weapon, 2 armour, 3 charm, 4 spells, 5 fight)
AMSEL     = $0BC2           ;   the item picked in its list
AMTOP     = $0BC4           ;   the list's first row
AMN       = $0BC6           ;   its length
AMLIST    = $1400           ;   its items (the catalog's numbers)
PTGT      = $0BC8           ; the boss's part aimed at last (4-6, 7 the core)
CALLW     = $0BCA           ; the callouts' window: L ($20) or R ($10) held, 0 none
CALLCD    = $0BCC           ;   frames before the next may go
ALOOK     = $0BCE           ; the hero list: the colours picked (0-3), shown on place 0
CURST     = $0BD0           ; a boss rush: the boss shown (its stage, 0 the first)
PGMODE    = $0BD2           ; the armory's page shows (1): BG3 all its own, BG2 the marble at $1C00
FULLUP    = $0BD4           ;   the NMI sends all of BG3's rows (the page, and once after it)
RLEV      = $0BD6           ;   the refining of the item shown (0-9)
PGN       = $0BD8           ;   scratch: numl, rlevel
PGIT      = $0BDA           ;   the item shown
PGV       = $0BDC           ;   scratch: a value shown
DUEL      = $0BE0           ; the arena's duel (the document's byte 8): duel.s
LCHV      = $0BE2           ; the live channel: LCH, the duel's $3F4C
DSEL      = $0BE4           ;   the lobby's pick, the command picked
DSEQ      = $0BE6           ;   the last deed played
DPOSE     = $0BE8           ;   me, the other: frames in a deed's pose (2 words)
DPOSK     = $0BEC           ;   that pose (2 words)
DHIT      = $0BF0           ;   frames of being hit (2 words)
DMSG      = $0BF4           ;   frames a deed's name shows
DLAST     = $0BF6           ;   the state last seen
DLOBN     = $0BF8           ;   the lobby's players
DENT      = $0BFA           ;   scratch: a lobby's entry, a table's place
BOSSID    = $0BFC           ; the boss's look in BG1 (its id; the document's at first)
STARS     = $0BFE           ; the battlefield has stars (BG3 behind all, rows 3-17; a part's "stars")
STHA      = $1500           ;   HDMA tables for BG3's scroll, one built while the other shows (128 each)
STHB      = $1580
STHP      = $1600           ;   the one the NMI shows
STON      = $1602           ;   the stars' bands this frame (channel 1)
STN       = $1604           ;   their number (1-24)
STB       = $1606           ;   each: its lines, its speed (8.8 pixels a frame), its place (8.8): 6 bytes
STMAP     = $7E7000         ;   their map: BG3's rows 3-17 (15 x 32 words)
STAR0     = 256
PBSL      = $16C0           ; pblock: the place, its record (place * 24), MP always (mine above the panels)
PBX       = $16C2
PBMP      = $16C4
MOPEN     = $16C6           ; menus: the category open ($FFFF none)
MMEM      = $16C8           ; the last pick in Magic, in Items (2 words)
SCENEID   = $16CC           ; the battlefield in BG2 (its id; the document's at first)             ;   their tiles in BG3 (2 bpp, 64 at most)
DNAME     = $1380           ;   a deed's name (10)
PGHX      = 20              ;   the hero's sprite on the page
PGHY      = 38
PGMARB    = $7E4000         ;   the page's marble map, made from the scene's (32 x 32)
MQCPY     = $1330           ;   the one scrolling
HDT1      = $1360           ; HDMA: BG3's scroll on the line's row
HDT2      = $1370           ;   BG3 masked at the edges there (window 1)
MQROW     = 1               ; the line's row
BPAL      = $1200           ; the boss's palettes: 2 frames x 4
MAP       = $7E2000         ; BG3's map
BMAP      = $7E3000         ; the boss's maps: 2 frames x 32 x 32
LBUF      = $7E8000         ; buffer 2: the parts on their way, the live packet
MAPBYTES  = 32 * 28 * 2
COLS      = 28
FRAME     = 384             ; window frame tiles (3 x 3), the gauge in 9 steps, its ends
GAUGE     = 393
GLEFT     = 402
GRIGHT    = 403
GL2       = 404             ; the duel's gauges: a left end filled 0-7, a middle 0-8, a right end 0-7
GB2       = 412
GR2       = 421
PRI       = $2000
PW        = PRI             ; BG3 palette 0: white (1), its shadow (2), the frames' lilac (3)
PY        = PRI | $0400     ; 1: yellow; the gauges (blue frame)
PG        = PRI | $0800     ; 2: grey
PR        = PRI | $0C00     ; 3: red; the boss's bar
HX0       = 176             ; the first hero (the others step down and right:
HY0       = 56              ; heroxt, heroyt), its sprite's top left (on the floor, as the duel's: the user
                            ; 2026-11-29: "placera gubbarna bättre mot bakgrunden så de inte står i luften")
P_PHASE   = PKT + 4
P_ME      = PKT + 5         ; 0 in the armory, 1 ready, 2 waiting, 3 knocked out
P_BBAR    = PKT + 6
P_FLAGS   = PKT + 7         ; 1 raging, 2 charging, 4 music, 8 barrier (blows), 16 (magic), 32 exposed, 64 regen, 128 staggered
P_SEQ     = PKT + 16
P_POT     = PKT + 18
P_DROP    = PKT + 19
P_SCOPE   = PKT + 20
P_PHNUM   = PKT + 21        ; its phase (1-4), of how many
P_PHCNT   = PKT + 22
P_BREAK   = PKT + 23        ; the charge's break (0-255)
P_BNAME   = PKT + 24        ; 16
P_PHNAME  = PKT + 40        ; 14
P_BHITS   = PKT + 54
P_PARTY   = PKT + 56        ; 4 x 24: there, hero, state, bar, HP, its most, MP, its most (16 bits), statuses, role, name (10)
P_DEEDS   = PKT + 152       ; 6 x 20
P_LINE    = PKT + 272       ; 48
P_INTEL   = PKT + 320       ; 2 x 28
P_DMG     = PKT + 376
P_RANK    = PKT + 380
P_HITS    = PKT + 381
P_WON     = PKT + 382       ; the shards won (16 bits)
P_FOUND   = PKT + 384       ; the item found (+1)
P_HERO    = PKT + 385       ; the armory: the hero
P_GEAR    = PKT + 386       ;   weapon, armour, charm (+1)
P_SHARDS  = PKT + 390
P_OWNED   = PKT + 392       ;   a bit per item (8 bytes)
P_PARTS   = PKT + 400       ; the boss's parts: their number; 3 x 11: name (8), HP 0-255, role, place
P_LEVEL   = PKT + 389       ; the level the player fights on
P_XP      = PKT + 434       ; after the fight: the XP they won (16 bits)
P_STAGE   = PKT + 436       ; a boss rush: its boss now (0 the first)
P_STAGES  = PKT + 437       ;   of how many (0: no rush)
P_BOSSID  = PKT + 492       ; the boss the fight shows: its look's id (0: none)
P_BOSSCH  = PKT + 494       ;   a fast channel with that look alone (0: none)
P_SCENEID = PKT + 496       ; its battlefield: its id (0: none)
P_SCENECH = PKT + 498       ;   a fast channel with it alone
P_PHX     = PKT + 438       ; Phoenix Downs left (a friend knocked out back up)
P_REFINE  = PKT + 440       ; the armory: each item's refining, 4 bits (item 0 low, 1 high, ..)
P_STHP    = PKT + 472       ;   the player's HP, MP (16 bits)
P_STMP    = PKT + 474
P_STATS   = PKT + 476       ;   STR, MAG, DEF, MDEF, SPD, LCK
P_POWER   = PKT + 482       ;   power (16 bits)
P_CLASS   = PKT + 484       ;   0 Hybrid, 1 Knight, 2 Healer, 3 Mage
P_WP      = PKT + 485       ;   the weapon's power
P_XPPCT   = PKT + 486       ;   towards the next level (per cent)
P_TIME    = PKT + 488       ; after the fight: its time, first blow to the end (seconds, 16 bits)
P_UP      = PKT + 490       ;   the levels it brought
P_LVNOW   = PKT + 491       ;   the level now
P_HEX     = PKT + 487       ; the spells on the boss: 1 poisoned, 2 slowed, 4 silenced
P_MUSIC   = PKT + 504       ; the song's mark (with P_FLAGS 4): another, asked for again
P_SPELLS  = PKT + 500       ; the spells the player wears (4: their ids, sptxt; 255 none)
K_ATTACK  = 1
K_FIRE    = 2
K_ICE     = 3
K_BOLT    = 4
K_CURE    = 5
K_LIFE    = 6
K_POTION  = 7
K_TONIC   = 8
K_GUARD   = 9
K_BOSS    = 10
K_BOSSALL = 11
K_CHARGE  = 12
K_ENRAGE  = 13
K_KO      = 14
K_BACK    = 15
K_DEFEAT  = 16
K_BARRIER = 17
K_BREAK   = 18
K_STAGGER = 19
K_STATUS  = 20
K_SCOPE   = 21
K_BHEAL   = 22
K_HOLY    = 23              ; the spells after the first ones (bsx_spells.go)
K_DRAIN   = 24
K_HEX     = 25              ; Poison, Slow or Silence on the boss (flags as K_STATUS's)
K_HASTE   = 26
K_REGEN   = 27
K_DISPEL  = 28
SPELLS    = 13              ; the spells (bsx_spells.go, sptxt): their ids in the packets
TG_FOE    = 0               ;   a spell's target: the boss (the other in a duel),
TG_FRIEND = 1               ;   a friend up (oneself in a duel),
TG_FALLEN = 2               ;   a friend knocked out
T_HAND    = 320             ; sprite tiles (battle_art.py heroes_part)
T_SHADOW  = 338
T_MOTE    = 324
T_CRYSTAL = 328
T_CHEST   = 332
T_DIGIT   = 352
T_FX      = 384
FX_DARK   = 8               ; effects (battle_art.py FX)
FX_STATUS = 11
NMOTES    = 10
J_BOSS    = 1               ; the NMI's jobs
J_FX0     = 2
J_FX1     = 3

held    = $00
newb    = $02
tmp     = $04
tmp2    = $06
tmp3    = $08
dirty   = $0A
nmiflag = $0C
bright  = $0E
mosaic  = $10
bg1v    = $12
bg2v    = $14
cgadd   = $16               ; colour maths: $2131
coldat  = $18               ; the fixed colour: channels and intensity ($2132)
tmval   = $1A
rxch    = $1C
rxbuf   = $1E
rxpos   = $20
rxgot   = $22
rxp     = $24               ; 3 bytes
st      = $28
bufch   = $2A               ; 4 words
rxleft  = $FE
wch     = $32
wbuf    = $34
ptr     = $36
cnt     = $38
pal     = $3A
putpal  = $3C
toff    = $3E
mapi    = $40
rows    = $42
picw    = $44
pich    = $46
npal    = $48
ntiles  = $4A
mapoff  = $4C
tileoff = $4E
x0      = $50
y0      = $52
bp      = $54               ; 3 bytes
pbuf    = $58
rxlim   = $5A               ; the buffer's end (rxpoll)
row     = $5C
src     = $5E
vaddr   = $60
bank    = $62
dmab    = $64
zw      = $66               ; always 0 (DMA source)
have    = $68
lastseq = $6A
qhead   = $6C
qtail   = $6E
at      = $70               ; the playing deed's frame
dptr    = $72               ; its record in DQ
playing = $74
menu    = $76               ; 0 none, 1 commands, 2 magic, 3 items, 4 a friend
msel    = $78
mcmd    = $7A
mlast   = $7C
waiting = $7E
retune  = $80
fcount  = $82
shake   = $84
msu     = $86               ; 0 none, 1 there, 2 mounting, 3 playing, 4 off
mvol    = $88
oami    = $8A
victory = $8C
vt      = $8E
bossx   = $90               ; the boss's middle (the effects' aim)
bossy   = $92
fxst    = $94               ; the deed's frame where its effect starts
job     = $96               ; the NMI's job (J_*), 0 none
jsrc    = $98               ;   its sources
jsrc2   = $9A
msgon   = $9C
loading = $9E               ; 1 while the parts come, 2 no parts
part    = $A0               ; the part awaited
tgt     = $A2
ox      = $A4
oy      = $A6
ot      = $A8
oa      = $AA
os      = $AC
spd     = $AE
bosson  = $B0
numdone = $B2
dkind   = $B4
dwho    = $B6
dtg     = $B8
dflag   = $BA
damt    = $BC
dur     = $BE
shy     = $C0               ; the screen's shake now
ex      = $C2
ey      = $C4
numx    = $C6
digs    = $C8               ; 5 words: a number's digits
col     = $D2
stv     = $D4
jbank   = $D6
fxid    = $D8               ; the effect in sprite VRAM ($FF none)
fxwant  = $DA               ; the one the deed needs ($FF none)
fxload  = $DC               ; the one on its way
fxn     = $DE               ; its frames
bframe  = $E0               ; the boss's frame shown
bwant   = $E2               ;   wanted
bframes = $E4               ;   it has
psrc    = $E6               ; the pulse's step shown (its address)
rng     = $E8
lwait   = $EA               ; frames waiting for the part
topup   = $EC               ; TOPB to BG2's map
tcol    = $EE               ; the top window: its column, its width (0 none)
tcnt    = $F0
ucol    = $F2               ;   as in TOPB
ucnt    = $F4
charged = $F6               ; the boss gathered its power: its next wave is the big one
bob     = $F8               ; the boss floating (pixels up)
mfr     = $FA               ; a mote's frame
fxf     = $FC               ; the effect's frame now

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
        A8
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
        ldx #$0400              ; this program's RAM ($0400-$16FF; below it the
@wr:    stz $00,x               ; BIOS's, kept for the town): the MiSTer keeps
        inx                     ; what the program before left there (an old
        cpx #$1700              ; packet showed another boss before the armory)
        bne @wr
        ldx #$2101              ; the PPU registers the BIOS may have set
@c1:    stz $00,x
        inx
        cpx #$210D
        bne @c1
@c2:    stz $00,x
        stz $00,x
        inx
        cpx #$2115
        bne @c2
        ldx #$2123
@c3:    stz $00,x
        inx
        cpx #$2134
        bne @c3
        lda #$80
        sta $2115
        ldx #$0000              ; VRAM empty
        stx $2116
        lda #$18
        sta dmab
        ldx #zw
        stx src
        stz bank
        ldx #$0000              ; (64 KB)
        lda #$09
        jsr dmago
        lda #$23
        sta $2101               ; sprites 8x8 and 32x32, tiles at $6000
        lda #$09
        sta $2105               ; mode 1, BG3 above all
        lda #$14
        sta $2107               ; BG1: map $1400
        lda #$18
        sta $2108               ; BG2: map $1800
        lda #$10
        sta $2109               ; BG3: map $1000
        lda #$42
        sta $210B               ; BG1 tiles $2000, BG2 $4000
        stz $210C
        lda #$FF                ; BG3 a line up (tile row 0 on line 0)
        sta $2112
        lda #$03
        sta $2112
        ldx #$0000              ; the font with its shadow: the glyph colour 1,
        stx $2116               ; right and below it colour 2
@f1:    lda font,x
        sta tmp
        stz tmp2
        txa
        and #$07
        beq @f2
        lda font - 1,x
        sta tmp2
@f2:    lda tmp
        lsr a
        sta tmp + 1
        lda tmp2
        lsr a
        ora tmp2
        ora tmp + 1
        sta tmp + 1
        lda tmp
        eor #$FF
        and tmp + 1
        xba
        lda tmp
        sta $2118
        xba
        sta $2119
        inx
        cpx #191 * 8
        bne @f1
        ldx #FRAME * 8          ; the windows' frames and gauges (2 bpp)
        stx $2116
        ldx #$0000
@w:     lda win_tiles,x
        sta $2118
        inx
        lda win_tiles,x
        sta $2119
        inx
        cpx #win_end - win_tiles
        bne @w
        ldx #$0000              ; HDMA tables: the line's row (lines 9-16)
@h:     lda hdtab,x
        sta HDT1,x
        inx
        cpx #hdtab_end - hdtab
        bne @h
        lda #$02                ; channel 1: BG3 H-scroll, twice
        sta $4310
        lda #$11
        sta $4311
        ldx #HDT1
        stx $4312
        stz $4314
        stz $4320               ; channel 2: the main screen's window mask
        lda #$2E
        sta $4321
        ldx #HDT2
        stx $4322
        stz $4324
        lda #$03                ; window 1 on BG3, outside 8-247 masked
        sta $2124
        lda #8
        sta $2126
        lda #247
        sta $2127
        stz $2121               ; BG3's colours
        ldx #$0000
@p0:    lda bg3pal,x
        sta $2122
        inx
        cpx #32
        bne @p0
        A16
        lda #$03FF
        sta bg1v
        sta bg2v
        lda #$0004              ; BG3 only while the parts come
        sta tmval
        lda #$00FF
        sta fxid
        sta fxwant
        lda #$ACE1
        sta rng
        lda #.loword(PULSE)
        sta psrc
        ldx #$0000              ; the sprites away
@o:     lda #$F000
        sta OAMB,x
        stz OAMB + 2,x
        inx
        inx
        inx
        inx
        cpx #512
        bne @o
@o2:    stz OAMB,x
        inx
        inx
        cpx #544
        bne @o2
        jsr msucheck
        bcs @nomsu
        lda #$0001
        sta msu
@nomsu: lda #$FFFF
        sta held
        lda #$0001
        sta spd
        sta loading
        lda #$00C0
        sta mvol
        stz part
        lda DOC + 7             ; a rush: the boss it came with
        and #$00FF
        sta CURST
        lda DOC + 10            ; the boss's look it came with, its battlefield
        sta BOSSID
        lda DOC + 12
        sta SCENEID
        stz MMEM                ; (the lists' last picks: the first)
        stz MMEM + 2
        stz STARS               ; (a part's stars set it)
        stz STON
        lda #HDT1
        sta STHP
        lda #LCH                ; the fight's live channel, or the duel's
        sta LCHV
        stz DUEL
        lda #$FFFF
        sta DLAST
        stz DFXON
        sta DMATCH              ; (A: $FFFF, no duel seen)
        lda DOC + 8
        and #$00FF
        beq @nd
        lda #$0001
        sta DUEL
        lda #$3F4C
        sta LCHV
        jsr dclear              ; (nothing of what the RAM held)
        jsr dzero
@nd:
        lda DOC                 ; the document: "NPB3", the first channel
        cmp #$504E
        bne @nodoc
        lda DOC + 2
        cmp #$3342
        bne @nodoc
        lda DOC + 4
        beq @nodoc
        jsr askpart
        bra @go
@nodoc: lda #$0002
        sta loading
@go:    jsr render
        lda #$000F
        sta bright
        lda #$0001
        sta dirty
        A8
        lda #$81
        sta $4200
main:   lda dirty               ; the last frame's picture sent first: a
        bne main                ; frame's work never overlaps a send
        lda nmiflag
        beq main
        stz nmiflag
        jsr rxpoll
        jsr frame
        bra main

; bg3pal: BG3's palettes: 0 white text, its dark shadow, the frames' lilac;
; 1 yellow, the gauges' light row; 2 grey; 3 red, the boss's bar and its light row
bg3pal: .word $0000, $7FFF, $0C43, $5214
        .word $0000, $137F, $0C43, $4BDF  ; (colour 3: the gauges' light row, yellow)
        .word $0000, $5AB5, $0C43, $5214
        .word $0000, $14DF, $0C43, $425F  ; (and red)

; hdtab: the HDMA tables' start (copied to HDT1, HDT2): the line's row is
; scanlines 9-16 (BG3 a line up); HDMA writes in the H-blank after a line, so
; the first entry is 8 lines: its scroll, BG3 masked at the edges, then back
hdtab:  .byte 8, 0, 0, 8, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0
        .byte 8, $00, 8, $04, 1, $00, 0
hdtab_end:

; ---------------------------------------------------------------- the parts

; askpart: part `part` from its fast channel into its buffer (A 16)
.a16
.i16
askpart:
        stz lwait
        ldx part
        lda partbuf,x
        and #$00FF
        sta wbuf
        lda DOC + 4
        clc
        adc part
        sta wch
        A8
        jsr want
        A16
        rts

partbuf: .byte 2, 2, 3, 0, 1, 2, 2

; loader: once a frame while the parts come: the one awaited whole? (A 16)
loader: lda loading
        cmp #$0003
        bne @l1
        jmp loadnext
@l1:    cmp #$0004
        bne @l2
        jmp loadscene
@l2:    cmp #$0001
        bne @x
        inc lwait
        lda wbuf
        asl a
        tax
        lda bufch,x
        cmp wch
        beq @got
        lda lwait               ; 10 s: say so (Start leaves)
        cmp #600
        bne @x
        jsr render
@x:     rts
@got:   lda part                ; the sound: the screen stays on (no VRAM)
        cmp #$0002
        bne @v
        jsr psound
        bra @nx
@v:     A8
        lda #$80                ; the screen off, no NMI: VRAM is ours
        sta $2100
        stz $4200
        A16
        lda part
        asl a
        tax
        jsr (.loword(parts),x)
        lda part                ; the battlefield in: on (BG2) while the rest
        bne @v8                 ; comes, not a black screen; the duel: its
        lda DUEL                ; lobby on its rock (dlpart)
        bne @dl
        lda tmval
        ora #$0002
        sta tmval
        bra @v8
@dl:    jsr dlpart
@v8:    A8
        lda #$81
        sta $4200
        A16
@nx:    inc part
        lda part
        cmp #5                  ; the duel has no boss: its part skipped (the
        bne @n5                 ; lobby comes sooner)
        lda DUEL
        beq @n5
        inc part
@n5:    lda part
        cmp #NPARTS
        bcs @done
        jsr askpart
        jmp render
@done:  stz loading             ; the fight: its live channel
        lda #$0016              ; BG2, BG3, sprites; the boss (BG1) once a
        sta tmval               ; packet says it is there (bossvis)
        jsr motesinit
        lda LCHV
        sta wch
        lda #$0002
        sta wbuf
        A8
        jsr want
        A16
        jmp render

parts:  .word .loword(pscene), .loword(pheroes), .loword(psound), .loword(pnone), .loword(pnone), .loword(pboss), .loword(pcat)

; stagenew: carry set when the boss now is not the one shown: another look
; (a program opened before it came, or for another boss), or a rush's next
; (A 16)
stagenew:
        lda P_PHASE             ; (in its fight: the armory's page shows none)
        and #$00FF
        cmp #$0002
        bne @r
        lda P_BOSSCH            ; (a channel to fetch it from)
        beq @r
        lda P_BOSSID
        beq @r
        cmp BOSSID
        bne @yes
@r:     lda P_STAGES
        and #$00FF
        beq @no
        lda P_STAGE
        and #$00FF
        cmp CURST
        beq @no
@yes:   sec
        rts
@no:    clc
        rts

; nextboss: the boss now: its look from the packet's channel, else a rush's
; part (the document's 8th on: 7 + its stage), into buffer 2 instead of the
; live packets, the boss hidden meanwhile; loadnext shows it (A 16)
nextboss:
        lda P_BOSSID
        sta BOSSID
        lda P_STAGE
        and #$00FF
        sta CURST
        clc
        adc #NPARTS
        sta part
        lda tmval
        and #$00FE
        sta tmval
        stz bosson
        lda menu                ; (the armory's menu stays)
        cmp #5
        bcs @km
        stz menu
@km:    stz lwait
        lda #$0003
        sta loading
        lda #$0002
        sta wbuf
        lda P_BOSSCH
        bne @ch
        lda DOC + 4
        clc
        adc part
@ch:    sta wch
        A8
        jsr want
        A16
        jmp render

; loadnext: once a frame while a rush's next boss comes: once whole into
; VRAM (the screen off a moment), the live packets again; after 10 s
; without it the live packets anyway (the boss as it was) (A 16)
loadnext:
        inc lwait
        lda bufch + 4
        cmp wch
        beq @got
        lda lwait
        cmp #600
        bcs @back
        rts
@got:   A8
        lda #$80
        sta $2100
        stz $4200
        A16
        jsr pboss
        A8
        lda #$81
        sta $4200
        A16
@back:  stz loading             ; (the boss shown again: bossvis)
        lda LCHV
        sta wch
        lda #$0002
        sta wbuf
        A8
        jsr want
        A16
        jmp render

; scenenew: carry set when the fight's battlefield is not the one in BG2
; (in its fight; a channel to fetch it from) (A 16)
scenenew:
        lda P_PHASE
        and #$00FF
        cmp #$0002
        bne @no
        lda P_SCENECH
        beq @no
        lda P_SCENEID
        beq @no
        cmp SCENEID
        beq @no
        sec
        rts
@no:    clc
        rts

; nextscene: the battlefield now from the packet's channel into buffer 2
; instead of the live packets; loadscene shows it (A 16)
nextscene:
        lda P_SCENEID
        sta SCENEID
        stz lwait
        lda #$0004
        sta loading
        lda #$0002
        sta wbuf
        lda P_SCENECH
        sta wch
        A8
        jsr want
        A16
        rts

; loadscene: once a frame while a battlefield comes: once whole into VRAM
; (the screen off a moment), the live packets again; after 10 s without it
; the live packets anyway (the battlefield as it was) (A 16)
loadscene:
        inc lwait
        lda bufch + 4
        cmp wch
        beq @got
        lda lwait
        cmp #600
        bcs @back
        rts
@got:   A8
        lda #$80
        sta $2100
        stz $4200
        A16
        jsr pscene
        lda #$0001              ; (BG3's rows sent again: its stars, or none)
        sta FULLUP
        A8
        lda #$81
        sta $4200
        A16
@back:  stz loading
        lda LCHV
        sta wch
        lda #$0002
        sta wbuf
        A8
        jsr want
        A16
        jmp render

pnone:  rts

; pcat: the armory's catalog ("NPE1": 16 bytes, then 32 an item) into CAT (A 16)
pcat:   lda f:LBUF
        cmp #$504E
        bne @x
        lda f:LBUF + 2
        cmp #$3145              ; "E1"
        bne @x
        ldx #$0000
@c:     lda f:LBUF,x
        sta f:CAT,x
        inx
        inx
        cpx #16 + 64 * 32
        bne @c
@x:     rts

; psound: the sound part ("NPA1" in buffer 3) into the SPC700 through its
; IPL ROM (the BS-X BIOS leaves it there for a program): first a stub that
; silences the DSP (its echo writes off) and goes back to the IPL, then the
; driver with its samples, started; SNDOK when it answers (A 16)
psound: lda f:SNDBUF
        cmp #$504E
        bne @x
        lda f:SNDBUF + 2
        cmp #$3141              ; "A1"
        bne @x
        ldx #$0004              ; the stub
        jsr iplblk
        bcs @x
        ldx #$000C              ; the driver
        jsr iplblk
        bcs @x
        ldx #$0000              ; it runs: $5A, $A5 in ports 2-3
@w:     lda $2142
        cmp #$A55A
        beq @ok
        dex
        bne @w
@x:     rts
@ok:    lda #$0001
        sta SNDOK
        rts

; iplblk: the block whose head is at SNDBUF + X (its offset in the part, its
; ARAM address, its length, its entry) through the IPL; carry set: no IPL
; (A 16)
iplblk: lda f:SNDBUF,x
        sta bp
        lda #^SNDBUF
        sta bp + 2
        lda f:SNDBUF + 2,x
        sta vaddr
        lda f:SNDBUF + 4,x
        sta cnt
        lda f:SNDBUF + 6,x
        sta ptr
        A8
        jsr ipl
        A16
        rts

; spcwait: carry clear when the IPL ROM is ready ($AA, $BB in ports 0-1); a
; BS-X driver still running is asked for it ($FE, the BIOS's way); about a
; quarter second (A 8)
.a8
spcwait:
        ldx #$0000
@w:     lda $2140
        cmp #$AA
        bne @n
        lda $2141
        cmp #$BB
        bne @n
        clc
        rts
@n:     lda #$FE
        sta $2140
        dex
        bne @w
        sec
        rts

; ipl: cnt bytes from [bp] to ARAM vaddr, then the IPL jumps to ptr; SCNT
; the last value in port 0 (the driver takes it as no command) (A 8)
ipl:    jsr spcwait
        bcs @x
        rep #$20
        .a16
        lda vaddr
        sta $2142
        sep #$20
        .a8
        lda #$01
        sta $2141
        lda #$CC
        sta $2140
@k:     cmp $2140
        bne @k
        ldy #$0000
        lda #$00
@d:     xba
        lda [bp],y
        sta $2141
        xba
        sta $2140
@e:     cmp $2140
        bne @e
        inc a
        iny
        cpy cnt
        bne @d
        sta tmp3                ; (the next counter)
        rep #$20                ; the start
        .a16
        lda ptr
        sta $2142
        sep #$20
        .a8
        stz $2141
        lda tmp3
        inc a                   ; (at least two past the last byte's; never 0 or $FE)
        bne @n0
        inc a
@n0:    cmp #$FE
        bne @n1
        inc a
@n1:    sta $2140
@f:     cmp $2140
        bne @f
        sta SCNT
        stz SCNT + 1
        clc
@x:     rts

; sfx: effect A (its argument in the high byte) to the queue (A 16; X, Y kept)
.a16
sfx:    phx
        ldx SQT
        sta SQ,x
        txa
        inc a
        inc a
        and #$000F
        cmp SQH
        beq @f
        sta SQT
@f:     plx
        rts

; sndpoll: one waiting effect to the driver a frame (ports 1-2, then the
; counter in port 0) (A 16)
sndpoll:
        lda SNDOK
        beq @x
        ldx SQH
        cpx SQT
        beq @x
        lda SQ,x
        A8
        sta $2141
        xba
        sta $2142
        lda SCNT
        inc a
        cmp #$7E
        bcc @c
        lda #$01
@c:     sta SCNT
        sta $2140
        A16
        txa
        inc a
        inc a
        and #$000F
        sta SQH
@x:     rts

; sndoff: the driver back to the IPL ROM for the BIOS ($FE: it shows $BBAA)
; (A 16)
sndoff: lda SNDOK
        beq @x
        stz SNDOK
        A8
        jsr spcwait
        A16
@x:     rts

; vdma: VRAM at vaddr from bank:src, X bytes (A 16)
vdma:   lda vaddr
        sta $2116
        A8
        lda #$18
        sta dmab
        lda #$01
        jsr dmago
        A16
        rts

; cdma: CGRAM at colour A from bank:src, X bytes (A 16)
cdma:   A8
        sta $2121
        lda #$22
        sta dmab
        lda #$00
        jsr dmago
        A16
        rts

; pgmarb: the armory page's BG2 map ($1C00): the marble (the scene's rows
; 18-27) down the whole screen, every other ten rows mirrored (the rows
; backwards, each tile flipped) so the texture meets itself (A 16)
pgmarb: ldy #$0000              ; the page's row * 64
@r:     tya
        lsr a
        lsr a
        lsr a
        lsr a
        lsr a
        lsr a
        tax
        lda pgrow,x             ; the marble's row (0-9) and its flip
        and #$00FF
        sta PGN
        and #$000F
        asl a
        asl a
        asl a
        asl a
        asl a
        asl a
        clc
        adc f:LBUF + 6
        adc #18 * 64
        tax                     ; (LBUF offset of that row)
        lda PGN
        and #$0080
        beq @nf
        lda #$8000
@nf:    sta PGIT
        lda #32
        sta PGN
@c:     lda f:LBUF,x
        eor PGIT
        phx
        tyx
        sta f:PGMARB,x
        plx
        inx
        inx
        iny
        iny
        dec PGN
        bne @c
        cpy #32 * 64
        bcc @r
        lda #.loword(PGMARB)
        sta src
        lda #^PGMARB
        sta bank
        lda #$1C00
        sta vaddr
        ldx #32 * 64
        jsr vdma
        lda #$007E              ; (the scene's bank again for pscene)
        sta bank
        rts

pgrow:  .byte 0, 1, 2, 3, 4, 5, 6, 7, 8, 9, $89, $88, $87, $86, $85, $84, $83, $82, $81, $80
        .byte 0, 1, 2, 3, 4, 5, 6, 7, 8, 9, $89, $88

; pscene: the battlefield: tiles, map, palettes 5-7; the pulse, the rows
; under the top window (A 16)
pscene: stz STARS               ; (none, unless this one has them)
        lda f:LBUF
        cmp #$504E
        beq @m
@x0:    rts
@m:     lda f:LBUF + 2
        cmp #$3153              ; "S1"
        bne @x0
        lda #$007E
        sta bank
        lda #$8010
        sta src
        lda #$4000
        sta vaddr
        lda f:LBUF + 4          ; the tiles (512 at most)
        cmp #513
        bcc @t
        lda #512
@t:     asl a
        asl a
        asl a
        asl a
        asl a
        tax
        jsr vdma
        lda f:LBUF + 6          ; the map
        clc
        adc #$8000
        sta src
        lda #$1800
        sta vaddr
        ldx #MAPBYTES
        jsr vdma
        lda f:LBUF + 6          ; row 0 again as row 31, row 27 as row 28: what
        clc                     ; a shake shows at the screen's top and bottom
        adc #$8000
        sta src
        lda #$1800 + 31 * 32
        sta vaddr
        ldx #64
        jsr vdma
        lda f:LBUF + 6
        clc
        adc #$8000 + 27 * 64
        sta src
        lda #$1800 + 28 * 32
        sta vaddr
        ldx #64
        jsr vdma
        jsr pgmarb              ; the page's marble ($1C00)
        lda f:LBUF + 8          ; the palettes
        clc
        adc #$8000
        sta src
        ldx #96
        lda #80
        jsr cdma
        lda f:LBUF + 10         ; the pulse (8 x 64 bytes)
        tax
        ldy #$0000
@p:     lda f:LBUF,x
        sta PULSE,y
        inx
        inx
        iny
        iny
        cpy #512
        bne @p
        lda f:LBUF + 6          ; rows 0-2 and 18-20
        tax
        ldy #$0000
@r:     lda f:LBUF,x
        sta SCN0,y
        sta TOPB,y
        lda f:LBUF + 18 * 64,x
        sta MRB0,y
        inx
        inx
        iny
        iny
        cpy #192
        bne @r
        lda f:LBUF + 14         ; its stars (0: none: BG3's rows 3-17 clear)
        beq @x
        jmp pstars
@x:     lda #$1000 + 3 * 32
        sta $2116
        ldx #15 * 32
@z:     stz $2118
        dex
        bne @z
        rts

; pstars: a scene's stars ("stars" at its offset X: their tiles, bands, the
; tiles 2 bpp into BG3 from STAR0, their map (15 rows x 32, BG3's rows 3-17,
; behind all) into STMAP and straight into BG3's map, each band's lines and
; speed (8.8, + to the left) into STB; the screen is off (A 16)
pstars: tax
        lda f:LBUF,x            ; tiles (64 at most), bands (1-24)
        beq @n0
        cmp #65
        bcs @n0
        sta tmp
        lda f:LBUF + 2,x
        beq @n0
        cmp #25
        bcc @go
@n0:    rts
@go:    sta STN
        txa
        clc
        adc #4
        sta tmp2                ; its tiles: there
        clc
        adc #$8000
        sta src
        lda #$007E
        sta bank
        lda #STAR0 * 8
        sta vaddr
        lda tmp                 ; 16 bytes a tile
        asl a
        asl a
        asl a
        asl a
        pha
        tax
        jsr vdma
        pla
        clc
        adc tmp2
        sta tmp2                ; the map: there
        tax
        ldy #$0000
@m:     lda f:LBUF,x
        phx
        tyx
        sta f:STMAP,x
        plx
        inx
        inx
        iny
        iny
        cpy #15 * 64
        bne @m
        phx
        lda tmp2                ; the map straight into BG3's
        clc
        adc #$8000
        sta src
        lda #$1000 + 3 * 32
        sta vaddr
        ldx #15 * 64
        jsr vdma
        plx
        ldy #$0000              ; the bands: lines, speed; their place 0
@b:     lda f:LBUF,x
        sta STB,y
        lda f:LBUF + 2,x
        sta STB + 2,y
        lda #$0000
        sta STB + 4,y
        inx
        inx
        inx
        inx
        tya
        clc
        adc #6
        tay
        cmp #6 * 24
        bcs @ok
        lda STN
        asl a
        sta tmp
        asl a
        clc
        adc tmp                 ; (STN * 6)
        sta tmp
        cpy tmp
        bcc @b
@ok:    lda #$0001
        sta STARS
@n:     rts

; starfill: the stars' map into BG3's rows 3-17 (MAP), after a page cleared
; them (A 16)
starfill:
        lda STARS
        beq @x
        ldx #$0000
@c:     lda f:STMAP,x
        sta f:MAP + 3 * 64,x
        inx
        inx
        cpx #15 * 64
        bne @c
@x:     rts

; stars: each band's place moved by its speed, and the HDMA table for BG3's
; scroll built in the one the NMI does not show: lines 0-7 none, 8-15 the
; scrolling top line's, 16-23 none, the bands, the windows none; none while
; a page covers BG3 (A 16)
stars:  stz STON
        lda STARS
        beq @x
        lda PGMODE
        beq @go
@x:     rts
@go:    ldx #$0000
        ldy STN
@m:     lda STB + 4,x
        clc
        adc STB + 2,x
        sta STB + 4,x
        txa
        clc
        adc #6
        tax
        dey
        bne @m
        ldy #STHA               ; the one not shown
        lda STHP
        cmp #STHA
        bne @t
        ldy #STHB
@t:     sty tmp3
        A8
        lda #8
        sta $0000,y
        sta $0003,y
        sta $0006,y
        lda #0
        sta $0001,y
        sta $0002,y
        sta $0004,y
        sta $0005,y
        sta $0007,y
        sta $0008,y
        lda MQON
        beq @nq
        lda HDT1 + 4
        sta $0004,y
        lda HDT1 + 5
        sta $0005,y
@nq:    iny
        iny
        iny
        iny
        iny
        iny
        iny
        iny
        iny
        ldx #$0000
@b:     lda STB,x               ; its lines, its place's whole pixels
        sta $0000,y
        lda STB + 5,x
        sta $0001,y
        lda #0
        sta $0002,y
        iny
        iny
        iny
        A16
        txa
        clc
        adc #6
        tax
        A8
        cpx #6 * 24
        bcs @e
        A16
        lda STN
        asl a
        sta tmp
        asl a
        clc
        adc tmp
        sta tmp
        cpx tmp
        A8
        bcc @b
@e:     lda #1                  ; the windows: none
        sta $0000,y
        lda #0
        sta $0001,y
        sta $0002,y
        sta $0003,y
        A16
        lda tmp3
        sta STHP
        lda #$0001
        sta STON
        rts
; pheroes: the sprites' tiles; the heroes in their colours (after the
; part's palettes) into LOOKS, its palettes 4-6 into CGRAM (A 16)
pheroes:
        lda f:LBUF
        cmp #$504E
        bne @x
        lda f:LBUF + 2
        cmp #$3148              ; "H1"
        bne @x
        lda #$007E
        sta bank
        lda #$8010
        sta src
        lda #$6000
        sta vaddr
        ldx #384 * 32
        jsr vdma
        ldx #$0000
@h:     lda f:LBUF + $10 + 384 * 32 + 7 * 32,x
        sta f:LOOKS,x
        inx
        inx
        cpx #16 * 32
        bne @h
        lda #$8010 + 384 * 32 + 128
        sta src
        ldx #3 * 32
        lda #192
        jmp cdma
@x:     rts

; pboss: the boss's frames: their tiles into BG1's VRAM one after the
; other, a map and palettes each into BMAP and BPAL, the first shown (A 16)
pboss:  lda f:LBUF
        cmp #$504E
        beq @m
@x0:    rts
@m:     lda f:LBUF + 2
        cmp #$3146              ; "F1"
        bne @x0
        lda f:LBUF + 4
        and #$00FF
        beq @x0
        cmp #3
        bcc @n
        lda #2
@n:     sta bframes
        lda #$0001
        sta tileoff
        stz tmp3                ; the frame
@f:     lda tmp3
        asl a
        tax
        lda f:LBUF + 6,x        ; its "NPI2"
        sta pbuf
        tax
        lda f:LBUF + 4,x
        and #$00FF
        sta picw
        lda f:LBUF + 5,x
        and #$00FF
        sta pich
        lda f:LBUF + 6,x
        sta ntiles
        lda f:LBUF + 8,x
        and #$00FF
        sta npal
        lda picw                ; 32 x 18 tiles at most
        beq @done
        cmp #33
        bcs @done
        lda pich
        beq @done
        cmp #19
        bcs @done
        lda tileoff             ; and room for its tiles
        clc
        adc ntiles
        cmp #513
        bcs @done
        jsr bframe1
        lda tileoff
        clc
        adc ntiles
        sta tileoff
        inc tmp3
        lda tmp3
        cmp bframes
        bcc @f
@done:  lda tmp3
        bne @some
        rts
@some:  sta bframes
        cmp #2
        beq @s
        ldx #$0000              ; one frame: it is its attack too
@c:     lda f:BMAP,x
        sta f:BMAP + $800,x
        inx
        inx
        cpx #$800
        bne @c
        ldx #$0000
@c2:    lda BPAL,x
        sta BPAL + $80,x
        inx
        inx
        cpx #$80
        bne @c2
@s:     lda #.loword(BMAP)      ; the first frame shown
        sta src
        lda #^BMAP
        sta bank
        lda #$1400
        sta vaddr
        ldx #$800
        jsr vdma
        lda #.loword(BPAL)
        sta src
        stz bank
        ldx #$80
        lda #16
        jsr cdma
        lda DUEL                ; the duel (no boss): its gauges' colours there (BG3 palettes 4-6)
        beq @nd
        lda #.loword(dgpals)
        sta src
        lda #^dgpals
        sta bank
        ldx #24
        lda #16
        jsr cdma
@nd:    lda #$0001
        sta bosson
        stz bframe
        stz bwant
        rts

; bframe1: frame tmp3 from its "NPI2" at LBUF + pbuf (picw, pich, ntiles,
; npal read): its palettes into BPAL, its tiles into VRAM from tileoff, its
; map into BMAP; frame 0 sets the place (x0, y0: centred on column 10,
; standing on row 17) and the effects' aim (A 16)
bframe1:
        lda npal                ; the palettes (4 at most)
        cmp #5
        bcc @np
        lda #4
@np:    asl a
        asl a
        asl a
        asl a
        asl a
        sta cnt
        lda tmp3
        xba
        lsr a                   ; frame * 128
        tay
        lda pbuf
        clc
        adc #72
        tax
        lda cnt
        beq @pd
@pl:    lda f:LBUF,x
        sta BPAL,y
        inx
        inx
        iny
        iny
        dec cnt
        dec cnt
        bne @pl
@pd:    lda npal                ; the map after all its palettes
        asl a
        asl a
        asl a
        asl a
        asl a
        clc
        adc pbuf
        clc
        adc #72
        sta mapoff
        lda picw                ; the tiles after the map
        xba
        ora pich
        sta $4202
        nop
        nop
        nop
        nop
        lda $4216
        asl a
        clc
        adc mapoff
        clc
        adc #.loword(LBUF)
        sta src
        lda #^LBUF
        sta bank
        lda tileoff
        asl a
        asl a
        asl a
        asl a
        clc
        adc #$2000
        sta vaddr
        lda ntiles
        beq @nt
        asl a
        asl a
        asl a
        asl a
        asl a
        tax
        jsr vdma
@nt:    lda tmp3
        bne @pos
        lda #21
        sec
        sbc picw
        bpl @x0
        lda #$0000
@x0:    lsr a
        sta x0
        lda #18
        sec
        sbc pich
        sta y0
        lda picw                ; the aim: the picture's middle
        asl a
        asl a
        sta tmp
        lda x0
        asl a
        asl a
        asl a
        clc
        adc tmp
        sta bossx
        lda pich
        asl a
        asl a
        sta tmp
        lda y0
        asl a
        asl a
        asl a
        clc
        adc tmp
        sta bossy
@pos:   lda tmp3                ; BMAP + frame * $800, cleared
        xba
        asl a
        asl a
        asl a
        sta tmp2
        tax
        ldy #$0400
        lda #$0000
@cl:    sta f:BMAP,x
        inx
        inx
        dey
        bne @cl
        stz row
@r:     lda row
        clc
        adc y0
        cmp #32
        bcs @nr
        asl a
        asl a
        asl a
        asl a
        asl a
        clc
        adc x0
        asl a
        clc
        adc tmp2
        sta vaddr               ; (the place in BMAP)
        lda #$2000              ; high, but under the top window's rows
        sta putpal
        lda row
        clc
        adc y0
        cmp #3
        bcs @hi
        stz putpal
@hi:    lda picw                ; the row's entries: mapoff + row * width * 2
        xba
        ora row
        sta $4202
        nop
        nop
        nop
        nop
        lda $4216
        asl a
        clc
        adc mapoff
        tax
        lda picw
        sta cnt
@e:     lda f:LBUF,x
        beq @z
        sta tmp
        and #$1C00              ; its palette
        sta ptr
        lda tmp
        and #$03FF
        clc
        adc tileoff
        dec a
        ora ptr
        ora putpal              ; above the motes
@z:     phx
        ldx vaddr
        sta f:BMAP,x
        plx
        inx
        inx
        inc vaddr
        inc vaddr
        dec cnt
        bne @e
@nr:    inc row
        lda row
        cmp pich
        bcc @r
        rts

; motesinit: the light motes somewhere in the light (A 16)
motesinit:
        ldx #$0000
@m:     jsr random
        and #$007F
        clc
        adc #$0040
        sta MOTES,x             ; x
        jsr random
        and #$007F
        clc
        adc #$0008
        sta MOTES + 2,x         ; y
        stz MOTES + 4,x         ; its fraction
        jsr random
        and #$003F
        clc
        adc #$0020
        sta MOTES + 6,x         ; speed (1/256 a frame)
        txa
        clc
        adc #8
        tax
        cpx #NMOTES * 8
        bne @m
        rts

; random: A = the next of a 16-bit Galois LFSR (A 16)
random: lda rng
        lsr a
        bcc @n
        eor #$B400
@n:     sta rng
        rts

; ---------------------------------------------------------------- a frame

.a8
.i16
frame:
@j:     lda $4212
        and #$01
        bne @j
        A16
        lda $4218
        tax
        eor held
        sta tmp
        txa
        and tmp
        sta newb
        stx held
        inc fcount
        lda newb
        and #$1000              ; Start: the town
        beq @s
        jmp quit
@s:     lda DUEL                ; (the duel: B is its own)
        bne @p
        lda P_PHASE             ; B too when there is no fight (not from the armory's lists)
        and #$00FF
        cmp #$0002
        beq @p
        lda menu
        cmp #6
        beq @p
        lda newb
        and #$8000
        beq @p
        jmp quit
@p:     jsr stars
        lda loading
        beq @f
        jsr loader
        lda #$0001              ; (the windows as render left them)
        sta dirty
        A8
        rts
.a16
@f:     lda DUEL
        beq @f0
        jmp dframe
@f0:    jsr packet
        jsr retunes
        jsr input
        jsr animate
        jsr sndpoll
        jsr nums
        jsr music
        jsr gauges
        jsr scene
        jsr marquee
        jsr palfx
        jsr oam
        lda #$0001
        sta dirty
        A8
        rts

; quit: the music off, back to the town
.a16
quit:   jsr sndoff
        lda msu
        cmp #$0003
        bne @q
        A8
        stz $2007
@q:     jmp leave

; tune: stream 2 to channel A (A 16)
.a16
tune:   A8
        sta $218E
        xba
        sta $218F
        A16
        rts

; rearm: the next packet on LCH (A 16)
rearm:  stz bufch + 4
        lda LCHV
        sta rxch
        lda #$0002
        sta rxbuf
        stz rxpos
        stz rxgot
        rts

; retunes: back to LCH after a command (A 16)
retunes:
        lda retune
        beq @x
        dec retune
        bne @x
        lda LCHV
        jsr tune
        jsr rearm
@x:     rts

; dqaddr: A = DQ + A * 20 (A 16)
dqaddr: and #$0007
        asl a
        asl a
        sta tmp
        asl a
        asl a
        clc
        adc tmp
        clc
        adc #DQ
        rts

; ---------------------------------------------------------------- packets

.a16
packet: lda bufch + 4
        cmp LCHV
        beq @pk
        rts
@pk:    lda f:LBUF
        cmp #$504E              ; "NP"
        beq @p2
        jmp @re
@p2:    lda f:LBUF + 2
        cmp #$3442              ; "B4"
        beq @p3
        jmp @re
@p3:    ldx #$0000
@cp:    lda f:LBUF,x
        sta PKT,x
        inx
        inx
        cpx #PKTBYTES
        bcc @cp
        lda have
        bne @deeds
        lda #$0001              ; the first: what happened before is not played
        sta have
        lda P_SEQ
        sta lastseq
        jmp @after
@deeds: ldx #$0000              ; the new deeds, oldest first, into the queue
@dl:    lda P_DEEDS,x
        beq @dn
        sec
        sbc lastseq
        beq @dn
        bmi @dn
        lda P_DEEDS,x
        sta lastseq
        phx
        lda qtail
        inc a
        and #$0007
        cmp qhead
        bne @room
        lda qhead               ; full: the oldest goes
        inc a
        and #$0007
        sta qhead
@room:  lda qtail
        jsr dqaddr
        tay
        plx
        phx
        lda #10
        sta cnt
@cw:    lda P_DEEDS,x
        sta $0000,y
        inx
        inx
        iny
        iny
        dec cnt
        bne @cw
        lda qtail
        inc a
        and #$0007
        sta qtail
        plx
@dn:    txa
        clc
        adc #20
        tax
        cpx #6 * 20
        bcc @dl
@after: lda playing             ; the HP as the server has it, unless a deed plays
        bne @sync
        ldx #$0000
@hp:    txa
        asl a
        asl a
        asl a
        sta tmp
        asl a
        clc
        adc tmp
        tay
        lda P_PARTY + 4,y
        sta tmp
        txa
        asl a
        tay
        lda tmp
        sta SHOWHP,y
        inx
        cpx #$0004
        bcc @hp
@sync:  lda P_PHASE             ; the fight over: no menu
        and #$00FF
        cmp #$0001              ; (coming: the armory already)
        beq @arm
        cmp #$0002
        bne @nomenu
        lda P_ME                ; in the armory: its menu
        and #$00FF
        bne @infi
@arm:   lda menu
        cmp #5
        beq @mus0
        cmp #6
        beq @mus0
        lda #5
        sta menu
        lda #5                  ; (the hand on FIGHT!)
        sta AMSLOT
@mus0:  bra @mus
@infi:  pha                     ; in the fight: the armory's menu gone
        lda menu
        cmp #5
        bcc @inf2
        cmp #7
        beq @inf2
        stz menu
@inf2:  pla
        cmp #$0001              ; the menu: open when ready, gone when not
        beq @rdy
@nomenu:
        stz waiting
        stz menu
        bra @mus
@rdy:   lda menu
        bne @mus
        lda waiting
        bne @mus
        lda P_PHASE
        and #$00FF
        cmp #$0002
        bne @mus
        lda #$0001
        sta menu
        lda mlast
        sta msel
        lda #SFX_READY
        jsr sfx
@mus:   lda msu                 ; the fight's music when it has some
        cmp #$0002              ; asked for or playing: another song (a rush's
        beq @mch                ; boss with its own) asked for again
        cmp #$0003
        beq @mch
        cmp #$0001
        bne @r
        lda P_FLAGS
        and #$0004
        beq @r
        lda P_PHASE
        and #$00FF
        cmp #$0002
        bne @r
        A8
        lda #$FF
        sta $2004
        lda #$F0
        sta $2005               ; track $F0FF: Main streams the fight's music
        A16
        lda #$0002
        sta msu
        lda P_MUSIC
        and #$00FF
        sta MMARK
@r:     jsr render
@re:    jmp rearm
@mch:   lda P_FLAGS
        and #$0004
        beq @r
        lda P_MUSIC
        and #$00FF
        cmp MMARK
        beq @r
        sta MMARK
        A8
        lda #$FF
        sta $2004
        lda #$F0
        sta $2005               ; the same track: Main streams it from the start,
        A16                     ; the server the song now
        lda #$0002
        sta msu
        bra @r

; music: the track mounted: play; won: fade out (A 16)
music:  lda msu
        cmp #$0002
        bne @f
        A8
        lda $2000
        bit #$40
        bne @w
        bit #$08
        bne @miss
        lda mvol
        sta $2006
        lda #$03
        sta $2007
        A16
        lda #$0003
        sta msu
        rts
@miss:  A16
        lda #$0004
        sta msu
        rts
@w:     A16
        rts
@f:     cmp #$0003
        bne @x
        lda victory
        beq @x
        lda fcount
        and #$0003
        bne @x
        lda mvol
        sec
        sbc #$0004
        bpl @v
        lda #$0000
@v:     sta mvol
        A8
        sta $2006
        A16
        bne @x
        A8
        stz $2007
        A16
        lda #$0004
        sta msu
@x:     rts

; msucheck: carry clear when the MSU-1 answers "S-MSU1" (A 16)
msucheck:
        A8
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
@no:    A16
        sec
        rts

; ---------------------------------------------------------------- the menu

.a16
input:  jsr callin              ; L or R held: the callouts have the pad
        bcc @in
        rts
@in:    lda waiting             ; a command sent: wait for the server
        beq @w
        inc waiting
        lda waiting
        cmp #200
        bcc @x
        stz waiting             ; no answer: the menu again
        lda #$0001
        sta menu
        jsr render
@x:     rts
@w:     lda menu
        bne @m
        lda P_PHASE             ; the victory (or an escape): A to the armory
        and #$00FF
        cmp #$0003
        bcc @x0
        lda newb
        and #$0080
        beq @x0
        lda #$2F09
        jsr sendch
        jmp rconfirm
@x0:    rts
@m:     cmp #$0007
        bne @m5
        jmp aim
@m5:    cmp #$0005
        bcc @m4
        jmp armory
@m4:    cmp #$0004
        bne @lists
        jmp friend
@lists: jsr mcount
        sta tmp2
        lda newb
        and #$0800              ; Up
        beq @dn
        lda msel
        bne @u1
        lda tmp2
@u1:    dec a
        sta msel
        jmp rcursor
@dn:    lda newb
        and #$0400              ; Down
        beq @a
        lda msel
        inc a
        cmp tmp2
        bcc @d1
        lda #$0000
@d1:    sta msel
        jmp rcursor
@a:     lda newb
        and #$0080              ; A
        bne @pick
        lda newb                ; Right: Magic or Items open, as with A
        and #$0100
        beq @bk
        lda menu
        cmp #$0001
        bne @x2
        lda msel
        dec a
        cmp #$0002
        bcc @pick
        rts
@bk:    lda newb
        and #$8200              ; B or Left: back (the list's pick kept)
        beq @x2
        lda menu
        cmp #$0001
        beq @x2
        cmp #$0002
        bne @b3
        lda msel
        sta MMEM
        lda #$0001
        sta msel
        bra @b1
@b3:    lda msel
        sta MMEM + 2
        lda #$0002
        sta msel
@b1:    lda #$0001
        sta menu
        jmp rcancel
@x2:    rts
@pick:  lda menu
        cmp #$0001
        bne @mg
        lda msel                ; the commands
        sta mlast
        bne @c1
        lda #$0000              ; Attack
        jmp tboss
@c1:    cmp #$0003
        bne @c2
        lda #$0008              ; Guard
        ldx #7
        jmp send
@c2:    cmp #$0001              ; Magic (2), Items (3): no Magic when silenced
        bne @c3
        lda P_PARTY + 12
        and #$0002
        beq @c4
        jmp nope
@c4:    lda #$0001
@c3:    inc a
        sta menu
        sec                     ; (its last pick, while the list holds it)
        sbc #$0002
        asl a
        tax
        lda MMEM,x
        sta msel
        jsr mcount
        cmp msel
        beq @c5
        bcs @c6
@c5:    stz msel
@c6:    jmp rconfirm
@mg:    cmp #$0002
        bne @it
        lda msel
        sta MMEM
        jsr spat                ; Magic: the spell worn there (sptxt), enough MP?
        cmp #SPELLS
        bcs @mn
        tax
        lda spmp,x
        and #$00FF
        sta tmp
        lda P_PARTY + 8
        cmp tmp
        bcs @mp
@mn:    jmp nope
@mp:    lda sptg,x              ; its target: the boss, or a friend (up, or fallen)
        and #$00FF
        tay
        lda msel                ; (the command: its place, 11 + k)
        clc
        adc #11
        cpy #$0000
        bne @heal
        jmp tboss
@heal:  sta mcmd
        jmp tofriend
@it:    lda msel                ; Items
        sta MMEM + 2
        cmp #$0002
        bne @pt
        lda P_SCOPE             ; Scope: one of its secrets, for all
        and #$00FF
        beq @x3
        lda #$0009
        ldx #7
        jmp send
@pt:    lda msel
        cmp #$0003
        bne @pt2
        lda P_PHX               ; Phoenix Down: a friend knocked out
        and #$00FF
        beq @x3
        lda #$000A
        sta mcmd
        jmp tofriend
@pt2:   lda msel
        bne @tonic
        lda P_POT
        and #$00FF
        beq @x3
        lda #$0006              ; Potion: a friend
        sta mcmd
        jmp tofriend
@tonic: lda P_DROP
        and #$00FF
        beq @x3
        lda #$0007              ; Tonic: the player
        ldx #7
        jmp send
@x3:    jmp nope

; ---------------------------------------------------------------- the armory

; armory: its menus (5 the slots, 6 a slot's list): up and down, A to open,
; wear, buy or fight, B back (A 16)
armory: lda menu
        cmp #6
        bne @slots
        jmp alist
@slots: lda newb
        and #$0800              ; Up
        beq @dn
        lda AMSLOT
        bne @u
        lda #6
@u:     dec a
        sta AMSLOT
        jmp rcursor
@dn:    lda newb
        and #$0400              ; Down
        beq @a
        lda AMSLOT
        inc a
        cmp #6
        bcc @d
        lda #0
@d:     sta AMSLOT
        jmp rcursor
@a:     lda newb
        and #$0080              ; A
        bne @pick
        rts
@pick:  lda AMSLOT
        cmp #5
        bne @open
        lda P_PHASE             ; into the fight (when it is here)
        and #$00FF
        cmp #$0002
        beq @go
        jmp nope
@go:    lda #$2F08
        jsr sendch
        jmp rconfirm
@open:  jsr amake               ; a slot: its list, the hand on what it wears
        lda #6
        sta menu
        jmp rconfirm

; alist: a slot's list; in the heroes' Left and Right their colours (A 16)
alist:  lda newb
        and #$0800
        beq @dn
        lda AMSEL
        bne @up
        rts
@up:    dec a
        sta AMSEL
        jsr alook
        jsr atop
        jmp rcursor
@dn:    lda newb
        and #$0400
        beq @lr
        lda AMSEL
        inc a
        cmp AMN
        bcc @dw
        rts
@dw:    sta AMSEL
        jsr alook
        jsr atop
        jmp rcursor
@lr:    lda AMSLOT
        bne @a
        lda newb
        and #$0300
        beq @a
        and #$0100              ; Right: the next colours, Left: the one before
        beq @lf
        lda ALOOK
        inc a
        bra @ls
@lf:    lda ALOOK
        dec a
@ls:    and #$0003
        sta ALOOK
        jmp rcursor
@a:     lda newb
        and #$4000              ; Y: refine the one picked (theirs, below +9,
        beq @aa                 ; on the step's level, the shards there; not a spell)
        lda AMSLOT
        beq @x
        cmp #4
        beq @x
        ldx AMSEL
        lda AMLIST,x
        and #$00FF
        sta tmp2
        jsr owned
        bcs @ro
        jmp nope
@ro:    lda tmp2
        jsr rlevel
        cmp #9
        bcs @rn
        sta RLEV
        jsr rneed
        sta PGN
        lda P_LEVEL
        and #$00FF
        cmp PGN
        bcc @rn
        lda tmp2
        jsr rcost
        cmp P_SHARDS
        beq @rk
        bcs @rn
@rk:    lda tmp2
        clc
        adc #$2F40
        jsr sendch
        lda #SFX_COIN
        jsr sfx
        jmp render
@rn:    jmp nope
@aa:    lda newb
        and #$0080
        bne @pick
        lda newb
        and #$8000              ; B: back to the slots
        beq @x
        lda #5
        sta menu
        jmp rcancel
@x:     rts
@pick:  lda AMSLOT
        bne @item
        lda AMSEL               ; a hero in its colours: $2F20 + hero * 4 + look
        asl a
        asl a
        ora ALOOK
        clc
        adc #$2F20
        jsr sendch
        jmp rconfirm
@item:  ldx AMSEL               ; an item: wear it, or buy it
        lda AMLIST,x
        and #$00FF
        sta tmp2
        jsr owned
        bcc @buy
        lda tmp2
        clc
        adc #$2E80
        jsr sendch
        jmp rconfirm
@buy:   lda tmp2
        jsr catrec
        lda f:CAT + 19,x        ; its price: enough shards?
        cmp #$FFFF
        beq @no
        cmp P_SHARDS
        beq @ok
        bcs @no
@ok:    lda tmp2
        clc
        adc #$2EC0
        jsr sendch
        lda #SFX_COIN
        jsr sfx
        jmp render
@no:    jmp nope

; alook: the colours for the hero picked in the list: those worn for the
; hero worn, else the first (A 16)
alook:  stz ALOOK
        lda P_HERO
        and #$0003
        cmp AMSEL
        bne @x
        lda P_HERO
        lsr a
        lsr a
        and #$0003
        sta ALOOK
@x:     rts

; atop: the list's first row so that the picked one shows (7 rows) (A 16)
atop:   lda AMSEL
        cmp AMTOP
        bcs @b
        sta AMTOP
        rts
@b:     sec
        sbc #6
        bmi @x
        cmp AMTOP
        bcc @x
        sta AMTOP
@x:     rts

; amake: the picked slot's list in AMLIST (its items in the catalog's
; order; the heroes for slot 0), the hand on what it wears (A 16)
amake:  stz AMTOP
        stz AMSEL
        lda AMSLOT
        bne @g
        lda #4                  ; the heroes
        sta AMN
        lda P_HERO
        and #$0003
        sta AMSEL
        jsr alook
        jmp atop
@g:     stz AMN
        lda f:CAT + 4
        and #$00FF
        sta cnt
        stz tmp3                ; the item
@l:     lda tmp3
        cmp cnt
        bcs @w
        jsr catrec
        lda f:CAT + 18,x
        and #$00FF
        inc a
        cmp AMSLOT
        bne @n
        lda AMN
        cmp #64
        bcs @n
        tax
        lda tmp3
        sep #$20
        .a8
        sta AMLIST,x
        rep #$20
        .a16
        ldx AMSLOT              ; worn: the hand on it (the spells: the first)
        cpx #4
        beq @nw
        lda P_GEAR - 1,x
        and #$00FF
        dec a
        cmp tmp3
        bne @nw
        lda AMN
        sta AMSEL
@nw:    inc AMN
@n:     inc tmp3
        bra @l
@w:     jmp atop

; catrec: X = item A's place in CAT (16 + A * 32) (A 16)
catrec: and #$003F
        asl a
        asl a
        asl a
        asl a
        asl a
        clc
        adc #16
        tax
        rts

; owned: carry set when the player may wear item A (its bit in P_OWNED) (A 16)
owned:  pha
        lsr a
        lsr a
        lsr a
        tax
        lda P_OWNED,x
        sta tmp
        pla
        and #$0007
        tax
        lda tmp
@s:     cpx #0
        beq @t
        lsr a
        dex
        bra @s
@t:     lsr a                   ; (bit 0 to carry)
        rts

; sendch: stream 2 tuned to channel A, back to LCH after a while; the menu
; stays (A 16)
sendch: jsr tune
        lda #$0006
        sta retune
        rts

; ltext: cnt characters from [bp] (the catalog) at X in pal (A 16)
ltext:  ldy #$0000
@c:     lda [bp],y
        jsr glyph
        ora pal
        sta f:MAP,x
        inx
        inx
        iny
        cpy cnt
        bne @c
        rts

; catname: item A's name (10) at X in pal (A 16)
catname:
        phx
        jsr catrec
        txa
        clc
        adc #.loword(CAT)
        sta bp
        lda #^CAT
        sta bp + 2
        plx
        lda #10
        sta cnt
        jmp ltext

; results: the fight over (won, or it escaped): one window under the
; battlefield instead of the boss's and the party's (the user 2026-11-28:
; "när man klarat bossen behöver ju inte ens namn och hp visas längst ner,
; då är det bättre att göra plats till annat där, tex tid det tog, och a
; för shoppen"): the outcome and the time it took; damage and rank; shards
; and XP; a level gained; the item found; the button to the armory (A 16)
results:
        lda #$0000              ; rows 18-27 clear: one window
        ldx #18 * 64
@c:     sta f:MAP,x
        inx
        inx
        cpx #28 * 64
        bne @c
        lda #32
        sta cnt
        lda #10
        sta rows
        lda #0
        ldy #18
        jsr box
        ldy #.loword(s_won)
        lda #PY
        sta pal
        lda P_PHASE
        and #$00FF
        cmp #$0004
        bne @o
        ldy #.loword(s_esc)
        lda #PR
        sta pal
@o:     phy
        lda #2
        ldy #19
        jsr mxy
        ply
        jsr text
        lda P_TIME              ; the time: m:ss
        beq @dm
        lda #PG
        sta pal
        lda #21
        ldy #19
        jsr mxy
        ldy #.loword(s_time)
        jsr text
        lda #PW
        sta pal
        lda P_TIME
        sta tmp
        lda #60
        jsr udiv
        sta PGV                 ; (the minutes; the seconds in tmp)
        lda #10
        jsr udiv
        pha                     ; (the tens)
        lda tmp
        sta PGN                 ; (the ones)
        lda #29
        ldy #19
        jsr mxy
        pla
        clc
        adc #'0'
        jsr pgchr
        lda PGN
        clc
        adc #'0'
        jsr pgchr
        lda #28
        ldy #19
        jsr mxy
        lda #':'
        jsr pgchr
        lda #27
        ldy #19
        jsr mxy
        lda PGV
        jsr putnum
@dm:    lda P_RANK              ; the damage (in thousands: a k after it)
        and #$00FF
        bne @d1
        lda P_DMG
        beq @sh
@d1:    lda #PG
        sta pal
        lda #2
        ldy #21
        jsr mxy
        ldy #.loword(s_damage)
        jsr text
        lda #PW
        sta pal
        lda #9
        ldy #21
        jsr mxy
        lda P_DMG
        jsr numl
        lda P_DMG + 2
        and #$00FF
        beq @rk
        lda #'k'
        jsr pgchr
@rk:    lda P_RANK              ; the rank: n of hitters
        and #$00FF
        beq @sh
        lda #PG
        sta pal
        lda #18
        ldy #21
        jsr mxy
        ldy #.loword(s_rank)
        jsr text
        lda #PY
        sta pal
        inx
        inx
        lda P_RANK
        and #$00FF
        jsr numl
        lda #PG
        sta pal
        ldy #.loword(s_of)
        jsr text
        lda P_HITS
        and #$00FF
        jsr numl
@sh:    lda #PG                 ; the shards, the XP
        sta pal
        lda #2
        ldy #22
        jsr mxy
        ldy #.loword(s_shards)
        jsr text
        lda #PY
        sta pal
        lda #9
        ldy #22
        jsr mxy
        lda #'+'
        jsr pgchr
        lda P_WON
        jsr numl
        lda #PG
        sta pal
        lda #18
        ldy #22
        jsr mxy
        ldy #.loword(s_xp)
        jsr text
        lda #PY
        sta pal
        lda #23
        ldy #22
        jsr mxy
        lda #'+'
        jsr pgchr
        lda P_XP
        jsr numl
        lda P_UP                ; a level gained
        and #$00FF
        beq @fd
        lda #PY
        sta pal
        lda #2
        ldy #23
        jsr mxy
        ldy #.loword(s_lvup)
        jsr text
        lda P_LVNOW
        and #$00FF
        jsr numl
@fd:    lda P_FOUND             ; the item found
        and #$00FF
        beq @a
        lda #PG
        sta pal
        lda #2
        ldy #24
        jsr mxy
        ldy #.loword(s_found2)
        jsr text
        lda #PY
        sta pal
        lda #9
        ldy #24
        jsr mxy
        lda P_FOUND
        and #$00FF
        dec a
        jsr catname
@a:     ldy #.loword(s_toarm)   ; A: to the armory
        jsr pghint
        jmp topsync

.include "duel.s"

; ---------------------------------------------------------------- the armory's page

; pgset: the armory's page shows: its menus (5 the slots, 6 a slot's list),
; the parts loaded, a packet there (A 16)
pgset:  stz PGMODE
        lda loading
        bne @x
        lda have
        beq @x
        lda menu
        cmp #5
        beq @p
        cmp #6
        bne @x
@p:     lda #1
        sta PGMODE
@x:     rts

; clrall: BG3's map clear, all its rows (A 16)
clrall: lda #$0000
        tax
@c:     sta f:MAP,x
        inx
        inx
        cpx #MAPBYTES
        bne @c
        rts

; apage: the armory as a page of its own (the user 2026-11-28: "så menyn
; täcker hela ... lite som när man går in i settings i ett final fantasy
; spel"): the marble behind it (BG2's map at $1C00, no boss), the title and
; the shards; the hero (its sprite at PGHX, PGHY), its class, level, stats
; and power; the slots and what is worn, or a slot's list (7 rows); the one
; picked: its name, step, tag, stats, price and next step; the buttons
; (A 16)
apage:  jsr clrall
        stz tcnt
        stz MQON
        lda #1
        sta FULLUP
        ldx #$0000              ; the windows
@w:     lda pgwin + 2,x
        sta cnt
        lda pgwin + 4,x
        sta rows
        phx
        lda pgwin + 6,x
        tay
        lda pgwin,x
        jsr box
        plx
        txa
        clc
        adc #8
        tax
        cpx #5 * 8
        bne @w
        lda #PY                 ; the title, the shards
        sta pal
        lda #2
        ldy #1
        jsr mxy
        ldy #.loword(s_armory)
        jsr text
        lda #PG
        sta pal
        lda #19
        ldy #1
        jsr mxy
        ldy #.loword(s_shards)
        jsr text
        lda #PY
        sta pal
        lda #30
        ldy #1
        jsr mxy
        lda P_SHARDS
        jsr putnum
        jsr pghero
        jsr pgslots
        lda menu
        cmp #6
        beq @l
        jsr pgworn
        jsr pginfo5
        jmp topsync
@l:     jsr pglist
        jsr pginfo6
        jmp topsync

; the page's windows: column, width, rows, row
pgwin:  .word 0, 32, 3, 0       ; the title
        .word 0, 32, 8, 3       ; the hero
        .word 0, 11, 9, 11      ; the slots
        .word 11, 21, 9, 11     ; what is worn, or the list (the hand at its left, inside)
        .word 0, 32, 8, 20      ; the one picked

; pghero: the hero's window: its name and colours (the hero list: the one
; picked), its class; its stats from the packet (pgtab) (A 16)
pghero: lda #PW
        sta pal
        lda P_HERO
        and #$00FF
        sta PGIT
        lda menu
        cmp #6
        bne @h
        lda AMSLOT
        bne @h
        lda ALOOK
        asl a
        asl a
        ora AMSEL
        sta PGIT
@h:     lda #8
        ldy #4
        jsr mxy
        lda PGIT
        and #$0003
        asl a
        tay
        lda herotxt,y
        tay
        jsr text
        inx
        inx
        lda PGIT
        jsr lookname
        lda #PY                 ; its class
        sta pal
        lda #25
        ldy #4
        jsr mxy
        lda P_CLASS
        and #$0003
        asl a
        tay
        lda clstxt,y
        tay
        jsr text
        stz PGN                 ; the stats: label, value
@s:     ldx PGN
        lda pgtab + 4,x
        tay
        lda pgtab + 2,x
        jsr mxy
        lda #PG
        sta pal
        phx
        ldx PGN
        ldy pgtab,x
        plx
        jsr text
        ldx PGN
        ldy pgtab + 8,x         ; the value: a byte, or a word
        lda $0000,y
        ldy pgtab + 10,x
        bne @wd
        and #$00FF
@wd:    pha
        lda pgtab + 4,x
        tay
        lda pgtab + 6,x
        jsr mxy
        lda #PW
        sta pal
        pla
        jsr putnum
        lda PGN
        clc
        adc #12
        sta PGN
        cmp #PGTABN * 12
        bcc @s
        lda #22                 ; (XP in per cent)
        ldy #5
        jsr mxy
        lda #'%'
        jmp pgchr

; pgtab: the hero's stats: label, its column and row, the value's last
; digit's column, the value, 1 a word (0 a byte)
pgtab:  .word .loword(s_level), 8, 5, 15, P_LEVEL, 0
        .word .loword(s_xp), 17, 5, 21, P_XPPCT, 0
        .word .loword(s_hp), 8, 6, 15, P_STHP, 1
        .word .loword(s_mpx), 17, 6, 22, P_STMP, 1
        .word .loword(s_atk), 25, 6, 30, P_WP, 0
        .word .loword(s_str), 8, 7, 15, P_STATS, 0
        .word .loword(s_mag), 17, 7, 22, P_STATS + 1, 0
        .word .loword(s_def), 25, 7, 30, P_STATS + 2, 0
        .word .loword(s_mdf), 8, 8, 15, P_STATS + 3, 0
        .word .loword(s_spd), 17, 8, 22, P_STATS + 4, 0
        .word .loword(s_lck), 25, 8, 30, P_STATS + 5, 0
        .word .loword(s_power), 8, 9, 18, P_POWER, 1
PGTABN = 12
clstxt: .word .loword(s_cls0), .loword(s_cls1), .loword(s_cls2), .loword(s_cls3)

; pgslots: the slots, the one picked yellow; FIGHT! grey before the boss
; comes (A 16)
pgslots:
        stz tmp2
@sl:    lda #PW
        sta pal
        lda tmp2
        cmp AMSLOT
        bne @sp
        lda #PY
        sta pal
@sp:    lda tmp2
        cmp #5
        bne @sq
        lda P_PHASE
        and #$00FF
        cmp #$0002
        beq @sq
        lda #PG
        sta pal
@sq:    lda tmp2
        asl a
        tax
        lda slrow,x
        tay
        lda #3
        jsr mxy
        lda tmp2
        asl a
        tay
        lda sltxt,y
        tay
        jsr text
        inc tmp2
        lda tmp2
        cmp #6
        bcc @sl
        rts

; pgworn: what is worn, beside the slots: the hero and its colours, the
; weapon, armour and charm with their steps, the spells two a row (A 16)
pgworn: lda #PW
        sta pal
        lda #14
        ldy #12
        jsr mxy
        lda P_HERO
        and #$0003
        asl a
        tay
        lda herotxt,y
        tay
        jsr text
        inx
        inx
        lda P_HERO
        jsr lookname
        lda #1
        sta tmp2
@wn:    lda #PW
        sta pal
        lda tmp2
        clc
        adc #12
        tay
        lda #14
        jsr mxy
        ldy tmp2
        lda P_GEAR - 1,y
        and #$00FF
        beq @wx
        dec a
        sta PGIT
        jsr catname
        inx
        inx
        lda PGIT
        jsr pgplus
@wx:    inc tmp2
        lda tmp2
        cmp #4
        bcc @wn
        stz tmp2                ; the spells: places 0, 1 on row 16, 2, 3 on 17
@sw:    lda tmp2
        jsr spat
        cmp #SPELLS
        bcs @sx
        asl a
        tax
        lda sptxt,x
        pha
        lda tmp2
        and #$0001
        beq @s0
        lda #8
@s0:    clc
        adc #14
        pha
        lda tmp2
        lsr a
        clc
        adc #16
        tay
        pla
        jsr mxy
        ply
        jsr text
@sx:    inc tmp2
        lda tmp2
        cmp #4
        bcc @sw
        rts

; pglist: the slot's list, 7 rows from AMTOP: a hero (its colours, YOU), or
; an item (a boss's own unfound: a secret; its step; its price, OWN or
; WORN) (A 16)
pglist: stz tmp2
@ll:    lda tmp2
        clc
        adc AMTOP
        cmp AMN
        bcc @li
        rts
@li:    sta tmp3
        lda tmp2
        clc
        adc #12
        sta row
        lda #PW
        sta pal
        lda tmp3
        cmp AMSEL
        bne @lp
        lda #PY
        sta pal
@lp:    lda AMSLOT
        bne @lit
        lda tmp3                ; a hero
        asl a
        tay
        lda herotxt,y
        tay
        lda #14
        phy
        ldy row
        jsr mxy
        ply
        jsr text
        lda tmp3                ; its colours: picked, or worn
        cmp AMSEL
        bne @lw
        lda #20
        ldy row
        jsr mxy
        lda ALOOK
        asl a
        asl a
        ora tmp3
        jsr lookname
        bra @ly
@lw:    lda P_HERO
        and #$0003
        cmp tmp3
        beq @lw2
        jmp @ln
@lw2:   lda #20
        ldy row
        jsr mxy
        lda P_HERO
        jsr lookname
@ly:    lda P_HERO
        and #$0003
        cmp tmp3
        beq @ly2
        jmp @ln
@ly2:   lda #27
        ldy row
        jsr mxy
        ldy #.loword(s_you)
        jsr text
        jmp @ln
@lit:   ldx tmp3                ; an item
        lda AMLIST,x
        and #$00FF
        sta numx
        jsr owned
        bcs @own
        lda numx
        jsr catrec
        lda f:CAT + 19,x
        cmp #$FFFF
        bne @price
        lda #14                 ; a boss's own, not found: a secret
        ldy row
        jsr mxy
        ldy #.loword(s_unknown)
        jsr text
        lda #27
        ldy row
        jsr mxy
        ldy #.loword(s_find)
        jsr text
        jmp @ln
@price: pha
        lda #14
        ldy row
        jsr mxy
        lda numx
        jsr catname
        lda #30
        ldy row
        jsr mxy
        pla
        jsr putnum
        jmp @ln
@own:   lda #14
        ldy row
        jsr mxy
        lda numx
        jsr catname             ; (X after its 10 characters: its step)
        lda numx
        jsr pgplus
        lda numx
        jsr isworn
        ldy #.loword(s_own)
        bcc @ot
        ldy #.loword(s_worn)
@ot:    lda #27
        phy
        ldy row
        jsr mxy
        ply
        jsr text
@ln:    inc tmp2
        lda tmp2
        cmp #7
        bcs @x
        jmp @ll
@x:     rts

; pginfo5: the slots: the one picked (its item, the hero, the fight) and
; its button (A 16)
pginfo5:
        lda AMSLOT
        beq @hero
        cmp #4
        beq @spl
        bcs @fight
        tay
        lda P_GEAR - 1,y
        and #$00FF
        beq @x
        dec a
        jsr pgitem
        ldy #.loword(s_h5)
        jmp pghint
@hero:  lda P_HERO
        jsr pghtr
        ldy #.loword(s_h5h)
        jmp pghint
@spl:   stz tmp2                ; the spells worn: name, MP, what it does
@sl:    lda tmp2
        jsr spat
        cmp #SPELLS
        bcs @sn
        sta PGIT
        lda tmp2
        clc
        adc #21
        sta row
        lda PGIT
        jsr pgsp
@sn:    inc tmp2
        lda tmp2
        cmp #4
        bcc @sl
        ldy #.loword(s_h5)
        jmp pghint
@fight: lda P_PHASE
        and #$00FF
        cmp #$0002
        beq @go
        lda #PG
        sta pal
        ldy #.loword(s_notyet)
        bra @f
@go:    lda #PY
        sta pal
        ldy #.loword(s_go)
@f:     phy
        lda #2
        ldy #21
        jsr mxy
        ply
        jmp text
@x:     rts

; pginfo6: a slot's list: the one picked and its buttons (A 16)
pginfo6:
        lda AMSLOT
        bne @it
        lda AMSEL               ; the heroes: the one picked, its lean
        jsr pghtr
        ldy #.loword(s_hinth)
        jmp pghint
@it:    ldx AMSEL
        lda AMLIST,x
        and #$00FF
        sta PGIT
        lda AMSLOT
        cmp #4
        bne @gear
        jmp pgspell
@gear:  lda PGIT
        jsr owned
        bcs @mine
        lda PGIT
        jsr catrec
        lda f:CAT + 19,x
        cmp #$FFFF
        bne @sale
        lda #PG                 ; a boss's own, not found
        sta pal
        lda #2
        ldy #21
        jsr mxy
        ldy #.loword(s_secret)
        jmp text
@sale:  lda PGIT
        jsr pgitem
        ldy #.loword(s_hintb)
        jmp pghint
@mine:  lda PGIT
        jsr pgitem
        ldy #.loword(s_hinto)
        jmp pghint

; pgspell: the spell picked in the list (catalog item PGIT): its name, MP
; and what it does (row 21); its price, or OWN / WORN (row 23); a spell not
; for the arena's duel (row 24); its buttons (A 16)
pgspell:
        lda PGIT
        jsr catrec
        lda f:CAT + 21,x        ; (its id)
        and #$00FF
        cmp #SPELLS
        bcc @in
        rts
@in:    ldy #21
        sty row
        jsr pgsp
        lda PGIT
        jsr owned
        bcs @own
        lda PGIT                ; its price: yellow when the shards are there
        jsr catrec
        lda f:CAT + 19,x
        sta PGV
        lda #PG
        sta pal
        lda #12
        ldy #23
        jsr mxy
        ldy #.loword(s_price)
        jsr text
        lda #PY
        sta pal
        lda PGV
        cmp P_SHARDS
        beq @py
        bcc @py
        lda #PG
        sta pal
@py:    lda #22
        ldy #23
        jsr mxy
        lda PGV
        jsr putnum
        ldy #.loword(s_hintb)
        bra @du
@own:   lda PGIT                ; OWN or WORN: A puts it on or takes it off
        jsr isworn
        ldy #.loword(s_own)
        ldx #.loword(s_hintw)
        bcc @ow
        ldy #.loword(s_worn)
        ldx #.loword(s_hintf)
@ow:    phx
        lda #PY
        sta pal
        lda #12
        phy
        ldy #23
        jsr mxy
        ply
        jsr text
        ply
@du:    phy
        lda PGIT                ; none of its MP in a duel: not there
        jsr catrec
        lda f:CAT + 24,x
        and #$00FF
        bne @hn
        lda #PG
        sta pal
        lda #2
        ldy #24
        jsr mxy
        ldy #.loword(s_noduel)
        jsr text
@hn:    ply
        jmp pghint

; pgsp: spell A on row `row` of the lowest window: its name, its MP, what it
; does (A 16)
pgsp:   sta PGV
        asl a
        tay
        lda sptxt,y
        pha
        lda #PW
        sta pal
        lda #2
        ldy row
        jsr mxy
        ply
        jsr text
        ldx PGV
        lda spmp,x
        and #$00FF
        pha
        lda #10
        ldy row
        jsr mxy
        pla
        jsr putnum
        lda #PG
        sta pal
        lda #12
        ldy row
        jsr mxy
        ldy #.loword(s_mpx)
        jsr text
        lda PGV
        asl a
        tay
        lda spdo,y
        pha
        lda #PW
        sta pal
        lda #15
        ldy row
        jsr mxy
        ply
        jmp text

; isworn: carry set when catalog item A is worn (a spell: one of the four)
; (A 16)
isworn: sta PGN
        jsr catrec
        lda f:CAT + 18,x
        and #$00FF
        cmp #3
        bcs @sp
        tax
        lda P_GEAR,x
        and #$00FF
        dec a
        cmp PGN
        beq @y
        clc
        rts
@sp:    lda f:CAT + 21,x
        and #$00FF
        sta PGN
        ldx #$0003
@l:     lda P_SPELLS,x
        and #$00FF
        cmp PGN
        beq @y
        dex
        bpl @l
        clc
        rts
@y:     sec
        rts

; pghtr: hero A's lean and knack (bsx_refine.go heroTraits) on rows 21-23:
; what it has more of (white), less of (grey), its knack (yellow) (A 16)
pghtr:  and #$0003
        asl a
        sta PGV
        asl a
        clc
        adc PGV
        sta PGV                 ; (hero * 6: three words)
        lda #PW
        sta pal
        ldx PGV
        ldy heroln,x
        phy
        lda #2
        ldy #21
        jsr mxy
        ply
        jsr text
        lda #PG
        sta pal
        ldx PGV
        ldy heroln + 2,x
        phy
        lda #2
        ldy #22
        jsr mxy
        ply
        jsr text
        lda #PY
        sta pal
        ldx PGV
        ldy heroln + 4,x
        phy
        lda #2
        ldy #23
        jsr mxy
        ply
        jmp text

heroln: .word .loword(s_h0a), .loword(s_h0b), .loword(s_h0c)
        .word .loword(s_h1a), .loword(s_h1b), .loword(s_h1c)
        .word .loword(s_h2a), .loword(s_h2b), .loword(s_h2c)
        .word .loword(s_h3a), .loword(s_h3b), .loword(s_h3c)

; pghint: the buttons' line Y at the window's foot, grey (A 16)
pghint: phy
        lda #PG
        sta pal
        lda #2
        ldy #26
        jsr mxy
        ply
        jmp text

; pgitem: item A in the lowest window: its name, step and tag (row 21);
; its bonuses on its step (row 22); a weapon's power, its price or OWN /
; WORN (row 23); its next step: the button and its cost, the level it
; needs, or none left (row 24) (A 16)
pgitem: sta PGIT
        jsr rlevel
        sta RLEV
        lda #PW
        sta pal
        lda #2
        ldy #21
        jsr mxy
        lda PGIT
        jsr catname
        inx
        inx
        lda PGIT
        jsr pgplus
        lda PGIT                ; its tag
        jsr catrec
        txa
        clc
        adc #.loword(CAT) + 10
        sta bp
        lda #^CAT
        sta bp + 2
        lda #PY
        sta pal
        lda #22
        ldy #21
        jsr mxy
        lda #8
        sta cnt
        jsr ltext
        jsr pgbon
        lda PGIT                ; a weapon: its power on its step
        jsr catrec
        lda f:CAT + 18,x
        and #$00FF
        bne @pr
        lda f:CAT + 30,x
        and #$00FF
        clc
        adc RLEV
        adc RLEV
        pha
        lda #PG
        sta pal
        lda #2
        ldy #23
        jsr mxy
        ldy #.loword(s_atk)
        jsr text
        lda #PW
        sta pal
        lda #8
        ldy #23
        jsr mxy
        pla
        jsr putnum
@pr:    lda PGIT                ; its price, or OWN / WORN
        jsr owned
        bcs @own
        lda PGIT
        jsr catrec
        lda f:CAT + 19,x
        pha
        lda #PG
        sta pal
        lda #12
        ldy #23
        jsr mxy
        ldy #.loword(s_price)
        jsr text
        pla
        sta PGV
        lda #PY                 ; yellow when the shards are there
        sta pal
        lda PGV
        cmp P_SHARDS
        beq @py
        bcc @py
        lda #PG
        sta pal
@py:    lda #22
        ldy #23
        jsr mxy
        lda PGV
        jmp putnum
@own:   lda PGIT                ; worn in its slot?
        jsr catrec
        lda f:CAT + 18,x
        and #$0003
        tax
        lda P_GEAR,x
        and #$00FF
        dec a
        ldy #.loword(s_own)
        cmp PGIT
        bne @ow
        ldy #.loword(s_worn)
@ow:    phy
        lda #PY
        sta pal
        lda #12
        ldy #23
        jsr mxy
        ply
        jsr text
        lda RLEV                ; its next step
        cmp #9
        bcc @nx
        lda #PG
        sta pal
        lda #2
        ldy #24
        jsr mxy
        ldy #.loword(s_refmax)
        jmp text
@nx:    jsr rneed
        sta PGV
        lda P_LEVEL
        and #$00FF
        cmp PGV
        bcs @can
        lda #PG                 ; +n needs level L
        sta pal
        lda #2
        ldy #24
        jsr mxy
        jsr pgstep
        ldy #.loword(s_needs)
        jsr text
        lda PGV
        jmp numl
@can:   lda PGIT                ; Y: refine to +n for C shards
        jsr rcost
        sta PGV
        lda #PY
        sta pal
        lda PGV
        cmp P_SHARDS
        beq @cy
        bcc @cy
        lda #PG
        sta pal
@cy:    lda #2
        ldy #24
        jsr mxy
        ldy #.loword(s_refy)
        jsr text
        jsr pgstep
        ldy #.loword(s_for)
        jsr text
        lda PGV
        jsr numl
        ldy #.loword(s_shardw)
        jmp text

; pgstep: "+n" for the next step (RLEV + 1) at X (A 16)
pgstep: lda #'+'
        jsr pgchr
        lda RLEV
        inc a
        clc
        adc #'0'
        jmp pgchr

; pgbon: the item's bonuses on its step (RLEV) on row 22: STR+3 .. (HP
; and MP in the catalog in fives) (A 16)
pgbon:  lda PGIT
        jsr catrec
        stx numx
        lda #2
        ldy #22
        jsr mxy
        stx col
        stz tmp2
@s:     lda tmp2
        clc
        adc numx
        tax
        lda f:CAT + 21,x
        and #$00FF
        cmp #$0080
        bcc @p
        ora #$FF00
@p:     cmp #$0000
        bne @nz
        jmp @n
@nz:    bmi @neg
        jsr rmul                ; (a bonus grows with the step)
@neg:   sta tmp3
        lda tmp2                ; HP and MP in fives
        cmp #6
        bcc @v
        lda tmp3
        asl a
        asl a
        clc
        adc tmp3
        sta tmp3
@v:     lda col
        cmp #(22 * 32 + 25) * 2 ; (room left on the row)
        bcc @room
        jmp @n
@room:  tax
        lda #PW
        sta pal
        lda tmp2
        asl a
        tay
        lda stattxt,y
        tay
        jsr text
        lda tmp3                ; the sign
        bmi @m
        lda #'+'
        bra @sg
@m:     eor #$FFFF
        inc a
        sta tmp3
        lda #'-'
@sg:    jsr pgchr
        txa                     ; the number after it
        clc
        adc #2
        tax
        lda tmp3
        cmp #10
        bcc @one
        inx
        inx
        cmp #100
        bcc @one
        inx
        inx
        cmp #1000
        bcc @one
        inx
        inx
@one:   phx
        dex
        dex
        jsr putnum
        plx
        inx
        inx                     ; (a space)
        stx col
@n:     inc tmp2
        lda tmp2
        cmp #8
        bcs @e
        jmp @s
@e:     rts

; pgplus: "+n" at X when item A is refined (A 16)
pgplus: jsr rlevel
        beq @x
        sta PGN
        lda #'+'
        jsr pgchr
        lda PGN
        clc
        adc #'0'
        jmp pgchr
@x:     rts

; pgchr: character A at X in pal, X after it (A 16)
pgchr:  jsr glyph
        ora pal
        sta f:MAP,x
        inx
        inx
        rts

; numl: A as a number from X on, X after it (A 16)
numl:   pha
        stx PGN
        ldy #$0000
        cmp #10
        bcc @w
        iny
        cmp #100
        bcc @w
        iny
        cmp #1000
        bcc @w
        iny
        cmp #10000
        bcc @w
        iny
@w:     tya
        asl a
        clc
        adc PGN
        sta PGN
        tax
        pla
        jsr putnum
        lda PGN
        inc a
        inc a
        tax
        rts

; rlevel: item A's refining (0-9, its 4 bits in P_REFINE); X kept (A 16)
rlevel: phx
        pha
        lsr a
        tax
        lda P_REFINE,x
        and #$00FF
        sta PGN
        pla
        plx
        and #$0001
        beq @l
        lda PGN
        lsr a
        lsr a
        lsr a
        lsr a
        rts
@l:     lda PGN
        and #$000F
        rts

; rneed: the level step RLEV + 1 needs: 5 + 10 x RLEV (bsx_refine.go
; refineLevel) (A 16)
rneed:  lda RLEV
        asl a
        sta PGN
        asl a
        asl a
        clc
        adc PGN
        adc #5
        rts

; rcost: the shards for item A's step RLEV + 1: the catalog's base in fives
; times refsteps (bsx_refine.go refineCost) (A 16)
rcost:  jsr catrec
        lda f:CAT + 31,x
        A8
        sta $4202
        A16
        ldx RLEV
        lda refsteps + 1,x
        A8
        sta $4203
        A16
        nop
        nop
        nop
        nop
        lda $4216
        rts

refsteps: .byte 0, 5, 14, 26, 40, 56, 74, 92, 113, 135, 0

; rmul: a bonus A (1-127) on step RLEV: A x (2 + RLEV) / 2 (bsx_refine.go
; refined) (A 16)
rmul:   A8
        sta $4202
        lda RLEV
        clc
        adc #2
        sta $4203
        A16
        nop
        nop
        nop
        nop
        lda $4216
        lsr a
        rts

; ahand: the hand in the armory (A 16)
ahand:  lda fcount              ; it moves a little
        lsr a
        lsr a
        lsr a
        and #$0001
        sta tmp2
        lda menu
        cmp #6
        beq @l
        lda AMSLOT
        asl a
        tax
        lda slrow,x
        asl a
        asl a
        asl a
        sec
        sbc #4
        sta oy
        lda #5
        clc
        adc tmp2
        sta ox
        jmp o16
@l:     lda AMSEL
        sec
        sbc AMTOP
        clc
        adc #12
        asl a
        asl a
        asl a
        sec
        sbc #4
        sta oy
        lda #96
        clc
        adc tmp2
        sta ox
        jmp o16

slrow:    .word 12, 13, 14, 15, 16, 18
sltxt:    .word .loword(s_hero), .loword(s_weapon), .loword(s_armor), .loword(s_charm), .loword(s_spells), .loword(s_fight)
herotxt:  .word .loword(s_cael), .loword(s_veyra), .loword(s_brann), .loword(s_astra)
looktxt:  .word .loword(s_lk0), .loword(s_lk1), .loword(s_lk2), .loword(s_lk3)       ; Cael
          .word .loword(s_lk4), .loword(s_lk0), .loword(s_lk2), .loword(s_lk1)       ; Veyra
          .word .loword(s_lk6), .loword(s_lk2), .loword(s_lk0), .loword(s_lk7)       ; Brann
          .word .loword(s_lk1), .loword(s_lk0), .loword(s_lk4), .loword(s_lk8)       ; Astra

; lookname: the name of the colours A (hero | look << 2) at the place set
; (A 16)
lookname:
        sta tmp
        and #$0003
        asl a
        asl a
        sta numx
        lda tmp
        lsr a
        lsr a
        and #$0003
        ora numx
        asl a
        tay
        lda looktxt,y
        tay
        jmp text
stattxt:  .word .loword(s_str), .loword(s_mag), .loword(s_def), .loword(s_mdf), .loword(s_spd), .loword(s_lck), .loword(s_hp), .loword(s_mpx)

; ---------------------------------------------------------------- the boss's parts

; tboss: Attack or a spell (A: 0, 11-14) at the boss: straight at it when none
; of its parts is up; else the hand on its core and parts (A 16)
tboss:  sta mcmd
        jsr partsup
        bne @pick
        lda mcmd
        ldx #7
        jmp send
@pick:  lda #7
        sta menu
        lda PTGT                ; the one aimed at last, when it is still up
        sta tgt
        jsr tgtok
        bcs @k
        lda #7
        sta tgt
@k:     jmp rconfirm

; tgtok: carry set when target A (4-6 a part, 7 the core) can be aimed at (A 16)
tgtok:  cmp #7
        beq @y
        cmp #4
        bcc @n
        sec
        sbc #4
        pha                     ; (the part)
        lda P_PARTS
        and #$00FF
        cmp #4
        bcc @c
        lda #3
@c:     cmp 1,s                 ; not that many: none
        beq @n1
        bcc @n1
        pla
        jsr partrec
        tax
        lda $0008,x
        and #$00FF
        beq @n
@y:     sec
        rts
@n1:    pla
@n:     clc
        rts

; partsup: A (Z) not 0 when a part of the boss is up (A 16)
partsup:
        lda #4
@l:     pha
        jsr tgtok
        pla
        bcs @y
        inc a
        cmp #7
        bcc @l
        lda #$0000
        rts
@y:     lda #$0001
        rts

; nexttg: tgt to the next one up, in step A (1 or -1): parts 4-6, core 7 (A 16)
nexttg: sta tmp2
        lda #4
        sta cnt
        lda tgt
@l:     sec
        sbc #4
        clc
        adc tmp2
        and #$0003
        clc
        adc #4
        pha
        jsr tgtok
        pla
        bcs @ok
        dec cnt
        bne @l
        rts
@ok:    sta tgt
        rts

; aim: the hand on the boss: left or up the one before, right or down the
; next, A to strike, B back to the list it came from (A 16)
aim:    lda newb
        and #$0A00              ; Up, Left
        beq @dn
        lda #$FFFF
        jsr nexttg
        jmp rcursor
@dn:    lda newb
        and #$0500              ; Down, Right
        beq @a
        lda #$0001
        jsr nexttg
        jmp rcursor
@a:     lda newb
        and #$0080
        beq @b
        lda tgt
        jsr tgtok
        bcs @ok
        jmp nope
@ok:    lda tgt
        sta PTGT
        tax
        lda mcmd
        jmp send
@b:     lda newb
        and #$8000
        beq @x
        lda mcmd
        bne @sp
        lda #$0001              ; Attack: the commands
        sta menu
        stz msel
        jmp rcancel
@sp:    sec                     ; a spell (11 + its place): the spells
        sbc #11
        sta msel
        lda #$0002
        sta menu
        jmp rcancel
@x:     rts

; tgtxy: ex, ey = target A's middle on the screen: 7 the core (the
; picture's middle), 4-6 a part (its place: a quarter of the picture to
; the left, right, top or bottom) (A 16)
tgtxy:  cmp #7
        bcc @p
        lda bossx
        sta ex
        lda bossy
        sta ey
        rts
@p:     sec
        sbc #4
        jsr partrec
        tax
        lda bossx
        sta ex
        lda bossy
        sta ey
        lda $000A,x
        and #$0003
        beq @l
        cmp #$0001
        beq @r
        cmp #$0002
        beq @t
        lda pich                ; the bottom
        asl a
        clc
        adc ey
        sta ey
        rts
@t:     lda ey
        sec
        sbc pich
        sec
        sbc pich
        sta ey
        rts
@l:     lda ex
        sec
        sbc picw
        sec
        sbc picw
        sta ex
        rts
@r:     lda picw
        asl a
        clc
        adc ex
        sta ex
        rts

; ---------------------------------------------------------------- callouts

; callin: in the fight, L or R held: the callouts in the right window; a
; direction with it calls one out (one a second at most). Carry set while
; held: the pad is theirs (A 16)
callin: lda CALLCD
        beq @cd
        dec CALLCD
@cd:    lda P_PHASE
        and #$00FF
        cmp #$0002
        bne @off
        lda P_ME
        and #$00FF
        beq @off                ; (the armory)
        lda held
        and #$0030
        bne @on
@off:   lda CALLW               ; let go: the party again
        beq @no
        stz CALLW
        jsr render
@no:    clc
        rts
@on:    cmp #$0030              ; both: L
        bne @one
        lda #$0020
@one:   cmp CALLW
        beq @dir
        sta CALLW
        lda #SFX_CURSOR
        jsr sfx
        jsr render
@dir:   lda newb
        and #$0F00
        beq @held
        ldx #$0000              ; Up 0, Right 1, Down 2, Left 3
        xba
        and #$000F
        cmp #$0008
        bcs @k
        inx
        cmp #$0001
        beq @k
        inx
        cmp #$0004
        beq @k
        inx
@k:     lda CALLCD              ; too soon, or a command still on its way
        ora retune
        bne @nope
        txa
        ldx CALLW
        cpx #$0020
        beq @l
        clc
        adc #4                  ; R: 4-7
@l:     clc
        adc #$2F10
        jsr tune
        lda #$0006
        sta retune
        lda #60
        sta CALLCD
        lda #SFX_CONFIRM
        jsr sfx
@held:  sec
        rts
@nope:  jsr nope
        sec
        rts

; callwin: the callouts on L or R in the right window (A 16)
callwin:
        lda #PY
        sta pal
        lda #13
        ldy #19
        jsr mxy
        ldy #.loword(s_calll)
        lda CALLW
        cmp #$0020
        beq @t
        ldy #.loword(s_callr)
@t:     jsr text
        stz tmp2
@r:     lda #PG
        sta pal
        lda tmp2
        clc
        adc #21
        sta row
        tay
        lda #14
        jsr mxy
        lda tmp2
        asl a
        tay
        lda calldir,y
        tay
        jsr text
        lda #PW
        sta pal
        lda tmp2                ; (L 0-3, R 4-7)
        ldx CALLW
        cpx #$0020
        beq @l
        clc
        adc #4
@l:     asl a
        tay
        lda calltxt,y
        pha
        lda #16
        ldy row
        jsr mxy
        ply
        jsr text
        inc tmp2
        lda tmp2
        cmp #4
        bcc @r
        rts

calldir:  .word .loword(s_aup), .loword(s_aright), .loword(s_adown), .loword(s_aleft)
calltxt:  .word .loword(s_co0), .loword(s_co1), .loword(s_co2), .loword(s_co3)
          .word .loword(s_co4), .loword(s_co5), .loword(s_co6), .loword(s_co7)

; mcount: the number of entries in the menu: Magic the spells worn (one at
; least) (A 16)
mcount: lda menu
        cmp #$0002
        bne @n
        ldx #$0000
@w:     lda P_SPELLS,x
        and #$00FF
        cmp #SPELLS
        bcs @e
        inx
        cpx #4
        bcc @w
@e:     txa
        bne @r
        inc a
@r:     rts
@n:     cmp #$0003
        bne @c
        lda #$0004              ; (Potion, Tonic, Scope, Phoenix Down)
        rts
@c:     lda #$0004
        rts

; tofriend: the hand on the friends: the first that fits (A 16)
tofriend:
        lda #$0004
        sta menu
        lda #$FFFF
        sta tgt
        lda #$0001
        jsr nextfr
        jmp rconfirm

; ok: carry set when place A fits the command waiting (there; knocked
; out for Life and a Phoenix Down, up for the others) (A 16)
okfr:   sta tmp3
        asl a
        asl a
        asl a
        sta tmp
        asl a
        clc
        adc tmp
        tax                     ; place * 24
        lda P_PARTY,x
        and #$00FF
        beq @no
        lda P_PARTY + 2,x
        and #$00FF
        cmp #$0002
        beq @ko
        jsr mfall
        bcs @no
        sec
        rts
@ko:    jsr mfall
        bcs @kok
@no:    clc
@kok:   rts

; mfall: carry set when the command waiting is for a friend knocked out (a
; Phoenix Down, a spell for the fallen) (A 16)
mfall:  lda mcmd
        cmp #$000A
        beq @y
        cmp #11
        bcc @n
        sbc #11                 ; (carry set)
        jsr spat
        cmp #SPELLS
        bcs @n
        tax
        lda sptg,x
        and #$00FF
        cmp #TG_FALLEN
        beq @y
@n:     clc
        rts
@y:     sec
        rts

; spat: A = the spell worn in place A (255 none) (A 16)
spat:   and #$0003
        tax
        lda P_SPELLS,x
        and #$00FF
        rts

; nextfr: tgt to the next place that fits, in step A (1 or -1) (A 16)
nextfr: sta tmp2
        lda #$0004
        sta cnt
        lda tgt
@l:     clc
        adc tmp2
        and #$0003
        pha
        jsr okfr
        pla
        bcs @ok
        dec cnt
        bne @l
        lda tgt                 ; none: as it was
        bpl @x
        lda #$0000
@ok:    sta tgt
@x:     rts

friend: lda newb
        and #$0800
        beq @d
        lda #$FFFF
        jsr nextfr
        jmp rcursor
@d:     lda newb
        and #$0400
        beq @a
        lda #$0001
        jsr nextfr
        jmp rcursor
@a:     lda newb
        and #$0080
        beq @b
        lda tgt
        bmi @no
        jsr okfr
        bcs @ok
@no:    jmp nope
@ok:    lda mcmd
        ldx tgt
        jmp send
@b:     lda newb
        and #$8000
        beq @x
        lda mcmd                ; back to the list it came from (its pick)
        cmp #$0006
        beq @bi
        cmp #$000A
        beq @bi
        lda #$0002
        sta menu
        lda MMEM
        sta msel
        jmp rcancel
@bi:    lda #$0003
        sta menu
        lda MMEM + 2
        sta msel
        jmp rcancel
@x:     rts

; send: command A on target X: stream 2 tuned to ACT + A * 8 + X (A 16)
send:   asl a
        asl a
        asl a
        stx tmp
        clc
        adc tmp
        clc
        adc #ACT
        jsr tune
        lda #$0006
        sta retune
        lda #$0001
        sta waiting
        stz menu
        jmp rconfirm

; the menu's sounds, then the windows again (A 16)
rcursor:
        lda #SFX_CURSOR
        jsr sfx
        jmp render
rconfirm:
        lda #SFX_CONFIRM
        jsr sfx
        jmp render
rcancel:
        lda #SFX_CANCEL
        jsr sfx
        jmp render
nope:   lda #SFX_BUZZ
        jmp sfx


; ---------------------------------------------------------------- deeds

; animate: the next deed, its frames (A 16)
.a16
animate:
        lda playing
        beq @q
        jmp @run
@q:     lda qhead
        cmp qtail
        bne @start
        jmp idle
@start: lda qhead
        jsr dqaddr
        sta dptr
        lda qhead
        inc a
        and #$0007
        sta qhead
        stz at
        stz numdone
        lda #$0001
        sta playing
        sta spd
        lda qtail               ; deeds waiting: twice the speed
        sec
        sbc qhead
        and #$0007
        cmp #$0002
        bcc @s1
        lda #$0002
        sta spd
@s1:    ldy #$0002
        lda (dptr),y
        and #$00FF
        sta dwho
        iny
        lda (dptr),y
        and #$00FF
        sta dkind
        iny
        lda (dptr),y
        and #$00FF
        sta dtg
        iny
        lda (dptr),y
        and #$00FF
        sta dflag
        iny
        lda (dptr),y
        sta damt
        lda #72
        sta dur
        lda dkind
        cmp #K_DISPEL + 1
        bcc @k
        stz dkind
@k:     cmp #K_DEFEAT
        bne @s2
        lda #120
        sta dur
@s2:    ldx dkind               ; its effect, when it starts
        lda fxkind,x
        and #$00FF
        sta fxwant
        lda fxfrom,x
        and #$00FF
        sta fxst
        lda dkind               ; the power it gathered: darkness on all
        cmp #K_CHARGE
        bne @s3
        lda #$0001
        sta charged
        bra @s4
@s3:    cmp #K_BOSSALL
        bne @s4
        lda charged
        beq @s4
        stz charged
        lda #FX_DARK
        sta fxwant
@s4:    stz msgon               ; the name up, not for falling or rising
        lda dkind
        cmp #K_KO
        beq @s5
        cmp #K_BACK
        beq @s5
        lda #$0001
        sta msgon
@s5:    jsr render
@run:   jsr deed
        lda at
        clc
        adc spd
        sta at
        cmp dur
        bcc @x
        stz playing             ; done: as it was
        stz cgadd
        stz bwant
        lda dwho
        cmp #$0004
        bcs @e
        asl a
        tax
        stz HEROX,x
@e:     lda qhead               ; another waits: its name next (no flash between)
        cmp qtail
        bne @x
        stz msgon
        jsr render
@x:     rts

; a deed's effect (battle_art.py FX; $FF none) and the frame it starts on
; (the spells after the first ones: Holy holy, Drain dark, a hex its status,
; Haste and Regen heal, Dispel the shockwave)
fxkind: .byte $FF, 0, 1, 2, 3, 4, 5, 4, 9, 10, 6, 7, 9, 8, 11, 5, 6, 10, 6, 7, 11, 9, 4
        .byte 5, 8, 11, 4, 4, 7
fxfrom: .byte 0, 18, 20, 20, 20, 20, 20, 20, 20, 16, 12, 12, 4, 4, 0, 4, 0, 4, 0, 0, 4, 16, 4
        .byte 20, 20, 20, 20, 20, 20

; deed: what the deed does at frame `at` (A 16)
deed:   lda dkind               ; falling, rising, a break, a stagger: no steps
        cmp #K_KO
        beq @fx0
        cmp #K_BACK
        beq @fx0
        cmp #K_BREAK
        beq @fx0
        cmp #K_STAGGER
        bne @mv
@fx0:   jmp @fx
@mv:    lda dwho                ; the actor: a hero steps forward, acts, back
        cmp #$0004
        bcs @boss
        asl a
        tax
        lda at
        cmp #8
        bcs @a1
        asl a
        eor #$FFFF
        inc a
        sta HEROX,x
        lda #$0001
        sta POSE,x
        bra @fx
@a1:    cmp #56
        bcs @a2
        lda #$FFF0
        sta HEROX,x
        lda #$0003              ; casting, or striking
        ldy dkind
        cpy #K_ATTACK
        bne @ps
        lda #$0002
@ps:    sta POSE,x
        bra @fx
@a2:    sec
        sbc #56
        asl a
        sec
        sbc #16
        bmi @a3
        stz POSE,x
        stz HEROX,x
        bra @fx
@a3:    sta HEROX,x
        lda #$0001
        sta POSE,x
        bra @fx
@boss:  cmp #$0007              ; the boss: its attack while it strikes
        bne @fx
        stz bwant
        lda dkind
        cmp #K_DEFEAT
        beq @fx
        lda at
        cmp #6
        bcc @fl
        cmp #44
        bcs @fl
        lda #$0001
        sta bwant
@fl:    lda dkind               ; it flashes before it strikes
        cmp #K_CHARGE
        bcs @fx
        lda at
        cmp #10
        bcs @fx
        and #$0004
        beq @nf
        lda #$0001
        sta cgadd
        lda #$E0 | 14
        sta coldat
        bra @fx
@nf:    stz cgadd
@fx:    jsr cue                 ; its sounds
        lda dkind               ; the colours and the numbers by kind
        asl a
        tax
        jmp (.loword(kinds),x)

; cue: the deed's sounds whose frame this frame reached (a table per kind:
; frame, effect; $FF ends; the boss's blow and wave pick theirs) (A 16)
cue:    lda dkind
        asl a
        tax
        lda cuetab,x
        sta ptr
        ldy #$0000
@l:     lda (ptr),y
        and #$00FF
        cmp #$00FF
        beq @x
        sta mfr
        lda at
        cmp mfr
        bcc @n
        sec
        sbc spd
        bmi @hit
        cmp mfr
        bcs @n
@hit:   lda (ptr),y
        xba
        and #$00FF
        jsr cuepick
        beq @n
        jsr sfx
@n:     iny
        iny
        bra @l
@x:     rts

; cuepick: the effect A for this deed (0 none): a blow Rend or Crush, the
; wave Shockwave or, after Power up, Cataclysm (A 16; Y kept)
cuepick:
        cmp #SFX_STEP           ; steps: a hero on the screen
        bne @b
        lda dwho
        cmp #$0004
        bcs @no
        lda #SFX_STEP
        rts
@b:     cmp #CUE_BLOW
        bne @w
        phy
        ldy #8                  ; its name: "Crush"?
        lda (dptr),y
        ply
        and #$00FF
        cmp #'C'
        beq @c
        lda #SFX_BOSSHIT
        rts
@c:     lda #SFX_CRUSH
        rts
@w:     cmp #CUE_WAVE
        bne @d
        lda fxwant
        cmp #FX_DARK
        beq @no
        lda #SFX_SHOCKWAVE
        rts
@d:     cmp #CUE_DARK
        bne @r
        lda fxwant
        cmp #FX_DARK
        bne @no
        lda #SFX_CATACLYSM
        rts
@no:    lda #$0000
@r:     rts

CUE_BLOW = 250
CUE_WAVE = 251
CUE_DARK = 252
cuetab: .word .loword(c_none), .loword(c_attack), .loword(c_fire), .loword(c_ice), .loword(c_bolt)
        .word .loword(c_cure), .loword(c_life), .loword(c_potion), .loword(c_tonic), .loword(c_guard)
        .word .loword(c_boss), .loword(c_all), .loword(c_charge), .loword(c_enrage), .loword(c_ko)
        .word .loword(c_back), .loword(c_defeat), .loword(c_barrier), .loword(c_break), .loword(c_stagger)
        .word .loword(c_status), .loword(c_scope), .loword(c_bheal)
        .word .loword(c_holy), .loword(c_drain), .loword(c_hex), .loword(c_haste), .loword(c_cure), .loword(c_dispel)
c_none:   .byte $FF
c_attack: .byte 0, SFX_STEP, 20, SFX_SLASH, $FF
c_fire:   .byte 0, SFX_STEP, 20, SFX_FIRE, $FF
c_ice:    .byte 0, SFX_STEP, 20, SFX_ICE, $FF
c_bolt:   .byte 0, SFX_STEP, 30, SFX_THUNDER, $FF
c_cure:   .byte 0, SFX_STEP, 20, SFX_HEAL, $FF
c_life:   .byte 0, SFX_STEP, 20, SFX_LIFE, $FF
c_potion: .byte 0, SFX_STEP, 20, SFX_POTION, $FF
c_tonic:  .byte 0, SFX_STEP, 20, SFX_TONIC, $FF
c_guard:  .byte 0, SFX_STEP, 16, SFX_GUARD, $FF
c_boss:   .byte 10, CUE_BLOW, $FF
c_all:    .byte 0, CUE_DARK, 12, CUE_WAVE, $FF
c_charge: .byte 4, SFX_CHARGE, $FF
c_enrage: .byte 2, SFX_ROAR, $FF
c_ko:     .byte 0, SFX_KO, $FF
c_back:   .byte 4, SFX_REVIVE, $FF
c_defeat: .byte 0, SFX_BOOMA, 8, SFX_BOOMB, 16, SFX_BOOMA, 26, SFX_BOOMB, 40, SFX_DISSOLVE, $FF
c_barrier: .byte 4, SFX_BARRIER, $FF
c_break:  .byte 0, SFX_BREAK, $FF
c_stagger: .byte 0, SFX_STAGGER, $FF
c_status: .byte 4, SFX_HEX, $FF
c_scope:  .byte 0, SFX_STEP, 16, SFX_SCAN, $FF
c_bheal:  .byte 4, SFX_HEAL, $FF
c_holy:   .byte 0, SFX_STEP, 20, SFX_LIFE, $FF
c_drain:  .byte 0, SFX_STEP, 20, SFX_DISSOLVE, $FF
c_hex:    .byte 0, SFX_STEP, 20, SFX_HEX, $FF
c_haste:  .byte 0, SFX_STEP, 20, SFX_TONIC, $FF
c_dispel: .byte 0, SFX_STEP, 20, SFX_BREAK, $FF

kinds:  .word .loword(dnone), .loword(dattack), .loword(dfire), .loword(dice), .loword(dbolt), .loword(dheal), .loword(dheal), .loword(dheal), .loword(dheal), .loword(dnone)
        .word .loword(dhit), .loword(dhit), .loword(dcharge), .loword(denrage), .loword(dko), .loword(dback), .loword(ddefeat)
        .word .loword(dbarrier), .loword(dbreak), .loword(dstagger), .loword(dnone), .loword(dnone), .loword(dheal)
        .word .loword(dholy), .loword(ddrain), .loword(dhex), .loword(dheal), .loword(dheal), .loword(ddispel)

dnone:  rts

; number: the numbers on the targets once, at frame 44 (A 16)
number: lda numdone
        beq @n0
        rts
@n0:    lda at
        cmp #44
        bcs @n1
        rts
@n1:    lda #$0001
        sta numdone
        lda damt
        bne @n2
        rts
@n2:    lda dtg                 ; the boss
        and #$0080
        beq @h
        lda bossx
        sta ex
        lda bossy
        sec
        sbc #16
        sta ey
        jsr addnum
@h:     ldx #$0000              ; its parts
@pl:    lda dtg
        and pbit,x
        beq @pn
        phx
        txa
        lsr a
        clc
        adc #4
        jsr tgtxy
        lda ey
        sec
        sbc #12
        sta ey
        jsr addnum
        plx
@pn:    inx
        inx
        cpx #6
        bcc @pl
        ldx #$0000              ; the heroes (place * 2): their HP shown too
@l:     lda dtg
        and bit4,x
        beq @n
        phx
        lda heroyt,x
        clc
        adc #HY0 + 4
        sta ey
        lda heroxt,x
        clc
        adc #HX0 + 20
        sta ex
        jsr addnum
        plx
        lda dflag
        and #$0004
        bne @heal
        lda SHOWHP,x
        sec
        sbc damt
        bpl @s
        lda #$0000
@s:     sta SHOWHP,x
        lda #24
        sta HURT,x
        bra @n
@heal:  lda SHOWHP,x
        clc
        adc damt
        sta SHOWHP,x
@n:     inx
        inx
        cpx #8
        bcc @l
        jsr render
@x:     rts

bit4:   .word 1, 2, 4, 8
pbit:   .word 16, 32, 64
p20:    .word 0, 24, 48, 72     ; a place's record in the packet

; addnum: a number (damt) at ex, ey, in the colour of the deed (A 16)
addnum: ldx #$0000
@f:     lda NUMS + 6,x          ; a free one
        beq @u
        txa
        clc
        adc #8
        tax
        cpx #8 * 8
        bcc @f
        rts
@u:     lda ex
        sta NUMS,x
        lda ey
        sta NUMS + 2,x
        lda damt
        sta NUMS + 4,x
        lda dflag
        and #$0004
        beq @nh
        lda #$0501              ; green: healing
        sta NUMS + 6,x
        rts
@nh:    lda dflag
        and #$0003
        beq @nw
        lda #$0601              ; yellow: critical, weak
        sta NUMS + 6,x
        rts
@nw:    lda #$0401              ; white
        sta NUMS + 6,x
        rts

dattack:
        jsr number
        lda at
        cmp #26
        bcc @x
        cmp #32
        bcs @o
        lda #$0001              ; the boss blinks under the blow
        sta cgadd
        lda #$E0 | 18
        sta coldat
        rts
@o:     stz cgadd
@x:     rts

dfire:  jsr number
        lda at
        cmp #24
        bcc @x
        cmp #52
        bcs @o
        and #$0004
        beq @o
        lda #$0001              ; red pulses
        sta cgadd
        lda #$20 | 18
        sta coldat
        rts
@o:     stz cgadd
@x:     rts

dice:   jsr number
        lda at
        cmp #36
        bcc @x
        cmp #52
        bcs @o
        and #$0004
        beq @o
        lda #$0001              ; blue light
        sta cgadd
        lda #$80 | 20
        sta coldat
        rts
@o:     stz cgadd
@x:     rts

dbolt:  jsr number
        lda at
        cmp #30
        bcc @x
        cmp #34
        bcs @b
        lda #$003F              ; the whole screen flashes
        sta cgadd
        lda #$E0 | 26
        sta coldat
        rts
@b:     cmp #40
        bcs @o
        lda #$0001
        sta cgadd
        lda #$E0 | 16
        sta coldat
        rts
@o:     stz cgadd
@x:     rts

dheal:  jmp number

; dholy, ddrain, dhex, ddispel: the spells after the first ones on the boss:
; its number (Holy, Drain), pulses on it: light, dark, violet, pale (A 16)
dholy:  jsr number
        ldx #$0001
        lda #$E0 | 16
        bra bpulse
ddrain: jsr number
        ldx #$0081              ; (subtracted: darker)
        lda #$E0 | 10
        bra bpulse
dhex:   ldx #$0001
        lda #$A0 | 12
        bra bpulse
ddispel:
        ldx #$0001
        lda #$C0 | 14
; bpulse: the boss pulses in colour maths X, colour A (frames 24-51) (A 16)
bpulse: sta tmp
        lda at
        cmp #24
        bcc @x
        cmp #52
        bcs @o
        and #$0004
        beq @o
        stx cgadd
        lda tmp
        sta coldat
        rts
@o:     stz cgadd
@x:     rts

dhit:   lda dflag               ; the brink: everyone to 1 HP
        and #$0080
        beq @nb
        lda at
        cmp #14
        bne @nb
        ldx #$0000
@bk:    lda dtg
        and bit4,x
        beq @bn
        lda SHOWHP,x
        beq @bn
        lda #$0001
        sta SHOWHP,x
@bn:    inx
        inx
        cpx #8
        bcc @bk
        lda #$003F
        sta cgadd
        lda #$20 | 24
        sta coldat
        lda #16
        sta shake
        jmp render
@nb:    jsr number              ; the boss's blow: on one or on all
        lda at
        cmp #14
        bne @x
        lda dkind
        cmp #K_BOSSALL
        bne @x
        lda #16                 ; all: the screen shakes and flashes
        sta shake
        lda damt
        cmp #25
        bcc @x
        lda #$003F
        sta cgadd
        lda #$E0 | 20
        sta coldat
@x:     lda at
        cmp #20
        bne @y
        stz cgadd
@y:     rts

dcharge:
        lda at                  ; it gathers its power: red pulses
        and #$0008
        beq @o
        lda #$0001
        sta cgadd
        lda #$20 | 22
        sta coldat
        rts
@o:     stz cgadd
        rts

denrage:
        lda at
        cmp #2
        bne @p
        lda #24
        sta shake
@p:     cmp #40
        bcs @o
        and #$0004
        beq @o
        lda #$0001
        sta cgadd
        lda #$20 | 28
        sta coldat
        rts
@o:     stz cgadd
        rts

dbarrier:
        lda at                  ; its barrier rises: it shines
        cmp #4
        bcc @x
        cmp #20
        bcs @o
        and #$0004
        beq @o
        lda #$0001
        sta cgadd
        lda #$E0 | 12
        sta coldat
        rts
@o:     stz cgadd
@x:     rts

dbreak: lda at                  ; the barrier or a part breaks: a flash, a jolt
        bne @x
        lda #$003F
        sta cgadd
        lda #$E0 | 16
        sta coldat
        lda #10
        sta shake
@x:     cmp #6
        bne @y
        stz cgadd
@y:     rts

dstagger:
        lda at                  ; staggered: it reels
        bne @x
        lda #20
        sta shake
@x:     cmp #24
        bcs @o
        and #$0004
        beq @o
        lda #$0001
        sta cgadd
        lda #$60 | 10
        sta coldat
        rts
@o:     stz cgadd
        rts

dko:    lda at                  ; a friend falls
        bne @x
        jsr tgslot
        bmi @x
        asl a
        tax
        lda #$0005
        sta POSE,x
        stz SHOWHP,x
@x:     rts

dback:  lda at                  ; back on their feet
        bne @x
        jsr tgslot
        bmi @x
        asl a
        tax
        stz POSE,x
@x:     rts

; tgslot: the first hero place in the deed's targets (negative: none) (A 16)
tgslot: lda dtg
        and #$000F
        beq @n
        ldx #$0000
@l:     lsr a
        bcs @f
        inx
        bra @l
@f:     txa
        rts
@n:     lda #$FFFF
        rts

ddefeat:
        lda at                  ; the boss falls: explosions, flashes, then it dissolves in light
        cmp #40
        bcs @d
        and #$0004
        beq @o
        lda #$0001
        sta cgadd
        lda #$E0 | 24
        sta coldat
        rts
@o:     stz cgadd
        rts
@d:     cmp #104
        bcs @gone
        sec
        sbc #40
        lsr a
        lsr a
        cmp #15
        bcc @m
        lda #15
@m:     asl a
        asl a
        asl a
        asl a
        ora #$0001
        sta mosaic
        lda #$0001              ; into the light
        sta cgadd
        lda at
        sec
        sbc #40
        lsr a
        cmp #31
        bcc @c
        lda #31
@c:     ora #$E0
        sta coldat
        rts
@gone:  jmp won

; won: the boss gone, the victory; in a rush with its next boss on the way
; only the boss gone (idle brings the next one) (A 16)
won:    stz mosaic
        stz cgadd
        stz bosson
        lda tmval
        and #$00FE
        sta tmval
        jsr stagenew
        bcc @v
        rts
@v:     lda victory
        bne @x
        lda #$0001
        sta victory
        stz vt
        lda #SFX_FANFARE
        jsr sfx
@x:     rts

; idle: no deed playing: the party as the server has it; nothing before
; the first packet (A 16)
idle:   lda have
        bne @i1
        rts
@i1:    jsr stagenew           ; a rush's next boss: its part
        bcc @i0
        jsr nextboss
        bra @i
@i0:    jsr scenenew            ; then its battlefield (the user 2026-11-29: "fixa
        bcc @i                  ; så den byter arena med")
        jsr nextscene
@i:     stz bwant
        ldx #$0000              ; (place * 2)
@l:     ldy p20,x
        lda P_PARTY + 4,y
        sta SHOWHP,x
        stz HEROX,x
        lda P_PARTY + 2,y
        and #$00FF
        cmp #$0002
        bne @up
        lda #$0005              ; knocked out
        bra @n
@up:    lda victory             ; won: the arms up
        beq @hp
        lda #$0003
        bra @n
@hp:    lda P_PARTY + 6,y       ; weak (below a quarter of its most): kneeling
        lsr a
        lsr a
        sta tmp
        lda SHOWHP,x
        cmp tmp
        bcs @ok
        lda #$0004
        bra @n
@ok:    lda #$0000
@n:     sta POSE,x
        inx
        inx
        cpx #8
        bcc @l
        lda menu                ; the player steps forward to act
        beq @c
        lda #$FFF8
        sta HEROX
@c:     stz cgadd
        lda P_FLAGS             ; a barrier: blue against magic, gold against blows
        and #$0018
        beq @gp
        lda #$0001
        sta cgadd
        lda #$80 | 6
        sta coldat
        lda P_FLAGS
        and #$0008
        beq @gp
        lda #$60 | 6
        sta coldat
@gp:    lda P_FLAGS             ; gathering power: it glows red
        and #$0002
        beq @v
        lda fcount
        and #$0010
        beq @v
        lda #$0001
        sta cgadd
        lda #$20 | 12
        sta coldat
@v:     lda victory             ; won here before, and a fight again: a new one
        beq @v1
        lda P_PHASE
        and #$00FF
        cmp #$0002
        bne @v1
        jsr refight
@v1:    jsr bossvis
@v2:    lda P_PHASE             ; defeated (seen late): no boss, the victory
        and #$00FF
        cmp #$0003
        bne @x
        lda victory
        bne @x
        jsr won
        jsr render
@x:     rts

; bossvis: the boss (BG1) shown when a packet says it is there: its look
; loaded, not fallen, not the wardrobe without a boss (no HP), not a duel
; (A 16)
bossvis:
        lda tmval
        and #$00FE
        sta tmval
        lda have
        beq @x
        lda DUEL
        bne @x
        lda bosson
        beq @x
        lda victory
        bne @x
        lda P_PHASE
        and #$00FF
        cmp #$0001
        bne @on
        lda PKT + 12
        ora PKT + 14
        beq @x
@on:    lda tmval
        ora #$0001
        sta tmval
@x:     rts

; refight: a new fight after a victory in the same run: the boss back (its
; tiles are still in VRAM; another look comes by stagenew), its first frame
; sent again, the music again (A 16)
refight:
        stz victory
        stz vt
        stz mosaic
        stz cgadd
        lda bframes
        beq @m
        lda #$0001
        sta bosson
        stz bwant
        lda #$00FF              ; (not the frame shown: the NMI sends frame 0)
        sta bframe
@m:     lda #$00C0
        sta mvol
        lda msu                 ; faded out: asked for again
        cmp #$0004
        bne @x
        lda #$0001
        sta msu
@x:     rts

; nums: the numbers' time; the shake, the boss floating (A 16)
nums:   ldx #$0000
@l:     lda NUMS + 6,x
        and #$00FF
        beq @n
        inc a
        cmp #64
        bcc @k
        lda #$0000
        sta NUMS + 6,x
        bra @n
@k:     A8
        sta NUMS + 6,x
        A16
@n:     txa
        clc
        adc #8
        tax
        cpx #8 * 8
        bcc @l
        lda shake
        beq @s0
        dec shake
        and #$0002
        beq @s1
        lda #$0002
        bra @s2
@s1:    lda #$FFFE
@s2:    sta shy
        bra @sv
@s0:    stz shy
@sv:    lda fcount              ; up and down by 3 pixels, about every 2 s
        lsr a
        lsr a
        lsr a
        lsr a
        and #$0007
        tax
        lda floaty,x
        and #$00FF
        sta bob
        lda shy
        clc
        adc #$03FF
        and #$03FF
        sta bg2v
        clc
        adc bob
        and #$03FF
        sta bg1v
        lda victory
        beq @x
        inc vt
        lda vt                  ; the chest lands; the crystals now and then
        cmp #27
        bne @cr
        lda #SFX_CHEST
        jmp sfx
@cr:    cmp #64
        bcc @x
        and #$003F
        bne @x
        lda #SFX_TWINKLE
        jmp sfx
@x:     rts

floaty: .byte 0, 1, 2, 3, 3, 2, 1, 0

; ---------------------------------------------------------------- the scene

; scene: the light's pulse step; the NMI's next job: the boss's frame wanted,
; the effect wanted; the motes (A 16)
scene:  lda fcount              ; a step every 16 frames
        lsr a
        lsr a
        lsr a
        lsr a
        and #$0007
        xba
        lsr a
        lsr a                   ; * 64
        clc
        adc #.loword(PULSE)
        sta psrc
        lda job
        bne @m
        lda bosson
        beq @fx
        lda bwant
        cmp bframe
        beq @fx
        sta bframe
        xba
        asl a
        asl a
        asl a                   ; * $800
        clc
        adc #.loword(BMAP)
        sta jsrc
        lda bframe
        xba
        lsr a                   ; * 128
        clc
        adc #.loword(BPAL)
        sta jsrc2
        lda #J_BOSS
        sta job
        bra @m
@fx:    lda fxwant
        cmp #12
        bcs @m
        cmp fxid
        beq @m
        sta fxload
        jsr fxrec
        lda #$00FF
        sta fxid
        lda #J_FX0
        sta job
@m:     jmp motes

; fxrec: effect A's record in WRAM (buffer 0 for 0-5, 1 for 6-11): jsrc its
; tiles, jsrc2 its palette, jbank, fxn its frames (A 16)
fxrec:  ldx #$0000
        cmp #6
        bcc @b
        sbc #6
        ldx #$8000
@b:     stx tmp
        sta tmp2                ; * $1030: * $1000 + * $20 + * $10
        xba
        asl a
        asl a
        asl a
        asl a
        sta tmp3
        lda tmp2
        asl a
        asl a
        asl a
        asl a
        sta ptr
        asl a
        clc
        adc ptr
        clc
        adc tmp3
        clc
        adc tmp
        clc
        adc #16
        sta bp
        clc
        adc #16
        sta jsrc2
        clc
        adc #32
        sta jsrc
        lda #$007F
        sta jbank
        sta bp + 2
        lda [bp]
        and #$00FF
        cmp #9
        bcc @n
        lda #8
@n:     sta fxn
        rts

; motes: the light motes rise and come again at the bottom (A 16)
motes:  ldx #$0000
@m:     lda MOTES + 4,x
        clc
        adc MOTES + 6,x
        sta MOTES + 4,x
        xba
        and #$00FF
        beq @n
        sta tmp
        lda MOTES + 4,x
        and #$00FF
        sta MOTES + 4,x
        lda MOTES + 2,x
        sec
        sbc tmp
        sta MOTES + 2,x
        cmp #8
        bpl @n
        jsr random
        and #$007F
        clc
        adc #$0040
        sta MOTES,x
        jsr random
        and #$001F
        clc
        adc #$0070
        sta MOTES + 2,x
@n:     txa
        clc
        adc #8
        tax
        cpx #NMOTES * 8
        bne @m
        rts

; palfx: the places' colours as shown: their hero in its colours (place 0
; the hero list's pick while it is open), darker when knocked out, lighter
; while hit (blinking) (A 16)
palfx:  stz tmp3                ; the place * 2
@k:     ldx tmp3
        ldy p20,x
        lda P_PARTY + 1,y       ; its hero and colours
        cpx #$0000
        bne @nv
        jsr preview
@nv:    sta tmp
        and #$0003              ; LOOKS: (hero * 4 + look) * 32
        asl a
        asl a
        sta tmp2
        lda tmp
        lsr a
        lsr a
        and #$0003
        ora tmp2
        asl a
        asl a
        asl a
        asl a
        asl a
        sta tmp2
        stz tmp                 ; 0 as it is, 2 knocked out, 4 hit and lit
        lda POSE,x
        cmp #$0005
        bne @nk0
        lda #$0002
        sta tmp
        bra @to
@nk0:   lda HURT,x
        and #$0004
        sta tmp
@to:    lda tmp3                ; HPALW: the place * 32
        asl a
        asl a
        asl a
        asl a
        tay
        ldx tmp2
        clc
        adc #32
        sta tmp2                ; (its end)
        lda tmp
        cmp #$0004
        beq @lit
        cmp #$0002
        beq @dark
@same:  lda f:LOOKS,x
        sta HPALW,y
        inx
        inx
        iny
        iny
        cpy tmp2
        bne @same
        bra @nx
@dark:  lda f:LOOKS,x
        lsr a
        and #$3DEF
        sta HPALW,y
        inx
        inx
        iny
        iny
        cpy tmp2
        bne @dark
        bra @nx
@lit:   lda f:LOOKS,x
        lsr a
        and #$3DEF
        clc
        adc #$4210
        sta HPALW,y
        inx
        inx
        iny
        iny
        cpy tmp2
        bne @lit
@nx:    lda tmp3
        inc a
        inc a
        sta tmp3
        cmp #8
        bcs @x
        jmp @k
@x:     rts

; preview: place 0's hero and colours: A as it came, or the hero list's
; pick while it is open (hero | look << 2) (A 16)
preview:
        pha
        lda menu
        cmp #6
        bne @no
        lda AMSLOT
        bne @no
        pla
        lda ALOOK
        asl a
        asl a
        ora AMSEL
        rts
@no:    pla
        rts

; ---------------------------------------------------------------- the screen

; text: the string at Y (bank $80) at MAP offset X in pal (A 16)
.a16
text:   lda $0000,y
        and #$00FF
        beq @e
        jsr glyph
        ora pal
        sta f:MAP,x
        inx
        inx
        iny
        bra text
@e:     rts

; ptext: cnt characters from (ptr) at X in pal (A 16)
ptext:  ldy #$0000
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

; putnum: A as a number, its last digit at X, in pal (A 16)
putnum: sta tmp3
@d:     lda tmp3
        sta tmp
        lda #10
        jsr udiv
        sta tmp3
        lda tmp
        clc
        adc #('0' - $20)
        ora pal
        sta f:MAP,x
        dex
        dex
        lda tmp3
        bne @d
        rts

; udiv: tmp / A (1-255): the quotient in A, the remainder in tmp (A 16)
udiv:   A8
        pha
        A16
        lda tmp
        sta $4204
        A8
        pla
        sta $4206
        A16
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

; mxy: X = the MAP offset of column A, row Y (A 16)
mxy:    sta tmp
        tya
        asl a
        asl a
        asl a
        asl a
        asl a
        clc
        adc tmp
        asl a
        tax
        rts

; box: a window's frame at column A, row Y, cnt wide, rows high (A 16)
box:    sta tmp2
        sty tmp3
        lda rows
        sec
        sbc #2
        sta rows                ; the inside rows
        lda tmp2
        ldy tmp3
        jsr mxy
        lda #FRAME | PW
        jsr bline
        inc tmp3
@m:     lda tmp2
        ldy tmp3
        jsr mxy
        lda #(FRAME + 3) | PW
        sta f:MAP,x
        lda cnt
        dec a
        asl a
        sta tmp
        txa
        clc
        adc tmp
        tax
        lda #(FRAME + 5) | PW
        sta f:MAP,x
        inc tmp3
        dec rows
        bne @m
        lda tmp2
        ldy tmp3
        jsr mxy
        lda #(FRAME + 6) | PW
        jmp bline

; bline: a frame's top or bottom row from X: A the left corner (A 16)
bline:  sta f:MAP,x
        inc a
        sta tmp
        ldy cnt
        dey
        dey
@l:     inx
        inx
        lda tmp
        sta f:MAP,x
        dey
        bne @l
        inx
        inx
        inc a
        sta f:MAP,x
        rts


; render: the windows and their text (A 16, X 16)
render: lda DUEL
        beq @rb
        jmp drender
@rb:    jsr pgset
        lda PGMODE
        beq @nrm
        jmp apage
@nrm:   lda FULLUP              ; the page just left: its rows cleared once
        beq @nf
        jsr clrall
        jsr starfill
@nf:    jsr clrmap
        stz tcnt
        stz MQON
        lda #12                 ; the windows
        sta cnt
        lda #10
        sta rows
        lda #0
        ldy #18
        jsr box
        lda #20
        sta cnt
        lda #10
        sta rows
        lda #12
        ldy #18
        jsr box
        lda loading
        bne @load
        jmp @fight
@load:  cmp #$0002
        bne @ld3
        jmp @nogfx
@ld3:   cmp #$0003
        bne @ld1
        lda #PW                 ; a rush's next boss on its way
        sta pal
        lda #1
        ldy #19
        jsr mxy
        ldy #.loword(s_nextb)
        jsr text
        jmp topsync
@ld1:
        lda #PW                 ; the parts on their way
        sta pal
        lda #1
        ldy #19
        jsr mxy
        ldy #.loword(s_load)
        jsr text
        lda #PG
        sta pal
        lda #3
        ldy #21
        jsr mxy
        lda part
        inc a
        jsr putnum
        lda #4
        ldy #21
        jsr mxy
        ldy #.loword(s_of5)
        jsr text
        lda lwait
        cmp #600
        bcc @t
        lda #PR
        sta pal
        lda #13
        ldy #19
        jsr mxy
        ldy #.loword(s_slow)
        jsr text
        lda #PG
        sta pal
        lda #13
        ldy #21
        jsr mxy
        ldy #.loword(s_back2)
        jsr text
@t:     jmp topsync
@nogfx: lda #PR
        sta pal
        lda #1
        ldy #19
        jsr mxy
        ldy #.loword(s_nogfx)
        jsr text
        lda #PG
        sta pal
        lda #13
        ldy #19
        jsr mxy
        ldy #.loword(s_back2)
        jsr text
        jmp topsync
@fight: lda msgon               ; the top window: the deed's name or the line
        beq @line
        lda dptr
        clc
        adc #8
        sta ptr
        lda #12
        jsr topwin
        bra @bot
@line:  lda P_LINE
        and #$00FF
        cmp #'!'                ; blank (or no packet yet): none
        bcc @bot
        lda P_PHASE             ; "VICTORY!" once the boss has fallen here
        and #$00FF
        cmp #$0003
        bne @say
        lda victory
        beq @bot
@say:   ldx #$0000              ; the line (48)
@lb:    lda P_LINE,x
        sta LINEBUF,x
        inx
        inx
        cpx #48
        bne @lb
        lda #.loword(LINEBUF)
        sta ptr
        lda #48
        jsr topwin
@bot:   lda have
        bne @party
        lda #PG
        sta pal
        lda #1
        ldy #19
        jsr mxy
        ldy #.loword(s_join)
        jsr text
        jmp topsync
@party: lda victory             ; the fight over: its results instead
        bne @res
        lda P_PHASE
        and #$00FF
        cmp #$0004
        bne @pt
@res:   jmp results
@pt:    jsr bossinfo            ; the boss on the left, always
        lda CALLW               ; the right: the callouts, me and the panels, or the party
        beq @pm
        jsr callwin
        jmp topsync
@pm:    lda menu
        beq @pa
        cmp #5
        bcc @mn
        cmp #7
        bne @pa
@mn:    jsr menus
        jmp topsync
@pa:    jsr party
        jmp topsync

; topwin: a window at the top with A characters from (ptr), trailing
; spaces left out, centred; the marble under it (tcol, tcnt) (A 16)
topwin: sta cnt
@t:     ldy cnt                 ; the length without spaces at the end
        dey
        lda (ptr),y
        and #$00FF
        cmp #' '
        bne @n
        dec cnt
        bne @t
        rts
@n:     lda cnt
        cmp #29
        bcc @fit
        jmp mqwin
@fit:   clc
        adc #4
        sta tmp2
        lda #32
        sec
        sbc tmp2
        lsr a
        sta col                 ; the left column
        sta tcol
        lda tmp2
        sta cnt
        sta tcnt
        lda #3
        sta rows
        lda col
        ldy #0
        jsr box
        lda col                 ; the name, white on the marble
        inc a
        inc a
        ldy #1
        jsr mxy
        lda cnt
        sec
        sbc #4
        sta cnt
        lda #PW
        sta pal
        jmp ptext

; mqwin: a line too long for the top window (cnt its length): a banner as
; wide as the screen, the line scrolling on its row (marquee: HDMA scrolls
; BG3 there, window 1 hides the edges; the map's row a ring of 32 tiles);
; a new line starts from its beginning (A 16)
mqwin:  stz tcol
        lda #32
        sta tcnt
        ldx #$0000              ; its lines, no corners
@e:     lda #(FRAME + 1) | PW
        sta f:MAP,x
        lda #(FRAME + 7) | PW
        sta f:MAP + 2 * 64,x
        inx
        inx
        cpx #64
        bne @e
        ldx #$0000              ; the same line as before?
@c:     lda LINEBUF,x
        cmp MQCPY,x
        bne @new
        inx
        inx
        cpx #48
        bne @c
        bra @on
@new:   ldx #$0000
@cp:    lda LINEBUF,x
        sta MQCPY,x
        inx
        inx
        cpx #48
        bne @cp
        lda cnt
        sta MQL
        clc                     ; the end: its last character two columns in
        adc #4
        asl a
        asl a
        asl a
        sec
        sbc #256
        sta MQLEN
        stz MQPOS
        lda #60
        sta MQWAIT
@on:    lda #$0001
        sta MQON
        jmp mqrow

; mqrow: the line's row in MAP for MQPOS: slot j & 31 holds the line's
; character j - 2 for the 32 columns from MQPOS / 8; its scroll in HDT1 (A 16)
mqrow:  lda MQPOS
        sta HDT1 + 4
        lsr a
        lsr a
        lsr a
        sta tmp3                ; the first column's place in the line + 2
        ldy #32
@k:     lda tmp3
        and #$001F
        asl a
        tax
        lda tmp3                ; its character: two blank, the line, blank
        sec
        sbc #2
        bmi @sp
        cmp MQL
        bcs @sp
        phx
        tax
        lda MQCPY,x
        plx
        bra @g
@sp:    lda #' '
@g:     jsr glyph
        ora #PW
        sta f:MAP + MQROW * 64,x
        inc tmp3
        dey
        bne @k
        rts

; marquee: the scroll a frame: a pause at the start, a pixel a frame, a
; pause at the end, back to the start (A 16)
marquee:
        lda MQON
        beq @x
        lda MQWAIT
        beq @go
        dec MQWAIT
        bne @x
        lda MQPOS               ; the pause over: from the end back to the start
        cmp MQLEN
        bcc @x
        stz MQPOS
        lda #60
        sta MQWAIT
        jmp mqrow
@go:    inc MQPOS
        lda MQPOS
        cmp MQLEN
        bcc @r
        lda #90
        sta MQWAIT
@r:     jmp mqrow
@x:     rts

; topsync: BG2's rows under the top window: the marble where it is (TOPB,
; sent by the NMI) (A 16)
topsync:
        lda tcnt
        cmp ucnt
        bne @b
        lda tcol
        cmp ucol
        bne @b
        rts
@b:     stz topup
        lda tcol
        sta ucol
        lda tcnt
        sta ucnt
        ldx #$0000
@c:     lda SCN0,x
        sta TOPB,x
        inx
        inx
        cpx #192
        bne @c
        lda ucnt
        beq @u
        stz row
@r:     lda row
        asl a
        asl a
        asl a
        asl a
        asl a
        clc
        adc ucol
        asl a
        tax
        lda ucnt
        sta cnt
@e:     lda MRB0,x
        ora #$2000              ; above the boss's top rows
        sta TOPB,x
        inx
        inx
        dec cnt
        bne @e
        inc row
        lda row
        cmp #3
        bcc @r
@u:     lda #$0001
        sta topup
        rts

; party: the right window: each place's block as mine in the duel (the
; user 2026-11-28: "se till att menyn i bossfighten följer samma mönster
; så det blir konsekvent") (A 16)
party:  stz tmp2
@l:     lda tmp2
        jsr pblock
        inc tmp2
        lda tmp2
        cmp #4
        bcc @l
        rts

; pblock: place A's block on rows 19 + 2A and the next: its name (column
; DMCAT) and HP (DMCMD, the value at 30, red below a quarter of its most);
; below its bar (gauges) and its MP, or its state instead (in the armory,
; down, guarding, two statuses); PBMP set: its MP always (mine above the
; panels) (A 16)
pblock: sta PBSL
        asl a
        asl a
        asl a
        sta tmp
        asl a
        clc
        adc tmp
        sta PBX                 ; place * 24
        tax
        lda P_PARTY,x
        and #$00FF
        bne @t
        rts
@t:     lda PBSL
        asl a
        clc
        adc #19
        sta row
        txa
        clc
        adc #.loword(P_PARTY) + 14
        sta ptr
        lda #PW
        sta pal
        lda #6
        sta cnt
        lda #DMCAT
        ldy row
        jsr mxy
        jsr ptext
        lda #PG
        sta pal
        lda #DMCMD
        ldy row
        jsr mxy
        ldy #.loword(s_hp)
        jsr text
        lda PBSL                ; HP as shown
        asl a
        tax
        lda SHOWHP,x
        sta tmp3
        ldx PBX
        lda P_PARTY + 6,x
        lsr a
        lsr a
        sta tmp
        lda #PW
        sta pal
        lda tmp3
        cmp tmp
        bcs @hp
        lda #PR
        sta pal
@hp:    lda #30
        ldy row
        jsr mxy
        lda tmp3
        jsr putnum
        inc row                 ; below: MP, or its state
        ldx PBX
        lda PBMP
        bne @mp
        lda P_PARTY + 2,x       ; (2 down, 3 guarding, 4 in the armory)
        and #$00FF
        cmp #$0004
        bne @k
        ldy #.loword(s_armory)
        lda #PG
        bra @say
@k:     cmp #$0002
        bne @g
        ldy #.loword(s_down)
        lda #PR
        bra @say
@g:     cmp #$0003
        bne @sts
        ldy #.loword(s_grd)
        lda #PY
        bra @say
@sts:   lda P_PARTY + 12,x      ; statuses: two, three letters each
        and #$00FF
        beq @mp
        sta ex
        lda #PR
        sta pal
        lda #DMCMD
        ldy row
        jsr mxy
        lda #2
        sta cnt
        ldy #$0000
@sl:    lda stbits,y
        beq @x
        and ex
        beq @sn
        phy
        lda sttpal,y
        sta pal
        lda sttags,y
        tay
        jsr text
        inx
        inx                     ; (a space)
        ply
        dec cnt
        beq @x
@sn:    iny
        iny
        bra @sl
@say:   sta pal
        phy
        lda #DMCMD
        ldy row
        jsr mxy
        ply
        jmp text
@mp:    lda #PG
        sta pal
        lda #DMCMD
        ldy row
        jsr mxy
        ldy #.loword(s_mpx)
        jsr text
        lda #PW
        sta pal
        ldx PBX                 ; (the value first: mxy leaves the place in X)
        lda P_PARTY + 8,x
        pha
        lda #30
        ldy row
        jsr mxy
        pla
        jsr putnum
@x:     rts

; bossinfo: the left window without the menu: the boss, its phase, its
; state, the parts (their bars: gauges); or the victory (A 16)
bossinfo:
        lda victory
        beq @f
        jmp @won
@f:     lda #.loword(P_BNAME)   ; its name (10)
        sta ptr
        lda #10
        sta cnt
        lda #PW
        sta pal
        lda menu                ; aimed at: yellow
        cmp #7
        bne @nm
        lda tgt
        cmp #7
        bne @nm
        lda #PY
        sta pal
@nm:
        lda #1
        ldy #19
        jsr mxy
        jsr ptext
        lda P_PHCNT             ; its phase's name, when it has phases
        and #$00FF
        cmp #2
        bcc @np
        lda #.loword(P_PHNAME)
        sta ptr
        lda #10
        sta cnt
        lda #PG
        sta pal
        lda #1
        ldy #20
        jsr mxy
        jsr ptext
@np:    lda #22                 ; (the row for the spells on it: below its state)
        sta row
        ldx #$0000              ; its state: the first of these
@st:    lda stflag,x
        beq @ns
        and P_FLAGS
        bne @s1
        inx
        inx
        bra @st
@s1:    lda stpal,x
        sta pal
        lda sttxt,x
        pha
        lda #1
        ldy #22
        jsr mxy
        ply
        jsr text
        inc row
@ns:    lda #24                 ; (and above its parts and the break's gauge)
        sta rows
        lda P_FLAGS             ; a charge that can be broken: its gauge (gauges)
        and #$0002
        beq @hx
        lda P_BREAK
        and #$00FF
        beq @hx
        dec rows
        lda #PY
        sta pal
        lda #1
        ldy #23
        jsr mxy
        ldy #.loword(s_brk)
        jsr text
@hx:    lda P_HEX               ; the spells on it (the players'), two a row
        and #$0007
        beq @pt
        ldx #1
        stx tmp3
        ldx #2
        stx cnt
        jsr dtags
@pt:    lda P_PARTS             ; its parts: names (6), broken grey
        and #$00FF
        cmp #4
        bcc @pc
        lda #3
@pc:    sta col
        stz tmp3
@p:     lda tmp3
        cmp col
        bcs @w
        jsr partrec
        sta ptr
        tax
        lda #PW
        sta pal
        lda 8,x
        and #$00FF
        bne @alive
        lda #PG
        sta pal
@alive: lda menu                ; aimed at: yellow
        cmp #7
        bne @al2
        lda tgt
        sec
        sbc #4
        cmp tmp3
        bne @al2
        lda #PY
        sta pal
@al2:   lda #6
        sta cnt
        lda tmp3
        clc
        adc #24
        tay
        lda #1
        jsr mxy
        jsr ptext
        inc tmp3
        bra @p
@w:     rts
@won:   lda #PY             ; the victory: damage, rank, shards, the item found
        sta pal
        lda #1
        ldy #19
        jsr mxy
        ldy #.loword(s_victory)
        jsr text
        lda #PW
        sta pal
        lda #1
        ldy #20
        jsr mxy
        ldy #.loword(s_damage)
        jsr text
        lda #9
        ldy #21
        jsr mxy
        lda P_DMG + 2           ; in thousands: a k after it
        and #$00FF
        bne @k
        inx
        inx
@k:     lda P_DMG
        jsr putnum
        lda P_DMG + 2
        and #$00FF
        beq @rk
        lda #10
        ldy #21
        jsr mxy
        lda #'k'
        jsr glyph
        ora pal
        sta f:MAP,x
@rk:    lda P_RANK
        and #$00FF
        beq @sh
        lda #1
        ldy #22
        jsr mxy
        ldy #.loword(s_rank)
        jsr text
        lda #PY
        sta pal
        lda #7
        ldy #22
        jsr mxy
        lda P_RANK
        and #$00FF
        jsr putnum
        lda #PG
        sta pal
        lda #8
        ldy #22
        jsr mxy
        lda #'/'
        jsr glyph
        ora pal
        sta f:MAP,x
        lda P_HITS              ; (its last digit at 9, or 10 with two)
        and #$00FF
        cmp #10
        lda #9
        adc #0
        ldy #22
        jsr mxy
        lda P_HITS
        and #$00FF
        jsr putnum
@sh:    lda P_WON
        beq @xp
        lda #PW
        sta pal
        lda #1
        ldy #23
        jsr mxy
        ldy #.loword(s_shards)
        jsr text
        lda #PY
        sta pal
        lda #10
        ldy #23
        jsr mxy
        lda P_WON
        jsr putnum
@xp:    lda P_XP                ; the XP won, the level now
        beq @fd
        lda #PW
        sta pal
        lda #1
        ldy #24
        jsr mxy
        ldy #.loword(s_xp)
        jsr text
        lda #PY
        sta pal
        lda #10
        ldy #24
        jsr mxy
        lda P_XP
        jsr putnum
@fd:    lda P_FOUND
        and #$00FF
        beq @r
        lda #PY
        sta pal
        lda #1
        ldy #25
        jsr mxy
        ldy #.loword(s_found)
        jsr text
        lda #PW
        sta pal
        lda #1
        ldy #26
        jsr mxy
        lda P_FOUND
        and #$00FF
        dec a
        jsr catname
@r:     rts

; partrec: A = the address of part A's record (P_PARTS + 1 + A * 11) (A 16)
partrec:
        and #$0003
        sta tmp
        asl a
        asl a
        asl a
        clc
        adc tmp
        clc
        adc tmp
        clc
        adc tmp
        clc
        adc #.loword(P_PARTS) + 1
        rts

; the party's statuses (their bits, their tags and colours)
stbits: .word 8, 1, 2, 16, 4, 32, 64, 0
sttags: .word .loword(s_mrk), .loword(s_psn), .loword(s_sil), .loword(s_bld), .loword(s_slw), .loword(s_hst), .loword(s_rgn)
sttpal: .word PR, PR, PR, PR, PR, PY, PY

; dtags: the spells on one (A: 1 poison, 2 slow, 4 silence, 8 haste, 16
; regen; the boss's the first three) as tags from column tmp3, row `row`,
; cnt to a row, while the row is above `rows`: the hexes red, Haste and Regen
; yellow; `row` after them (A 16)
dtags:  sta PGV
        stz numx                ; (the tags on this row)
        ldy #$0000
@l:     lda PGV
        and dxbit,y
        beq @n
        lda row
        cmp rows
        bcs @x
        lda numx
        bne @sp
        phy
        lda tmp3
        ldy row
        jsr mxy
        ply
        bra @w
@sp:    inx                     ; (a space)
        inx
@w:     lda dxpal,y
        sta pal
        phy
        lda dxtag,y
        tay
        jsr text
        ply
        inc numx
        lda numx
        cmp cnt
        bcc @n
        stz numx
        inc row
@n:     iny
        iny
        cpy #10
        bcc @l
        lda numx
        beq @x
        inc row
@x:     rts

dxbit:  .word 1, 2, 4, 8, 16
dxtag:  .word .loword(s_psn), .loword(s_slw), .loword(s_sil), .loword(s_hst), .loword(s_rgn)
dxpal:  .word PR, PR, PR, PY, PY

; the boss's states (P_FLAGS bit, its word, its colour)
stflag: .word 128, 16, 8, 2, 1, 64, 32, 0
sttxt:  .word .loword(s_stag), .loword(s_bmag), .loword(s_bhit), .loword(s_gather), .loword(s_enraged), .loword(s_regen), .loword(s_expo)
stpal:  .word PY, PR, PR, PY, PR, PG, PY

; menus: the right window as mine in the duel: my block above, a row free,
; the categories Attack, Magic, Items and Guard (DMCAT) and beside them
; (DMCMD) what the one under the hand or open holds: the spells and their
; MP, the items (how many left below), a friend to pick (its HP below)
; (A 16)
menus:  lda #$0001
        sta PBMP
        lda #$0000
        jsr pblock
        stz PBMP
        jsr mopen
        sta MOPEN
        stz tmp2                ; the categories: the one open yellow, the others grey then
@ct:    lda #PW
        sta pal
        lda MOPEN
        bmi @c0
        lda #PG
        sta pal
        lda tmp2
        cmp MOPEN
        bne @c1
        lda #PY
        sta pal
        bra @c1
@c0:    lda tmp2                ; (Magic, silenced: grey)
        cmp #$0001
        bne @c1
        lda P_PARTY + 12
        and #$0002
        beq @c1
        lda #PG
        sta pal
@c1:    lda tmp2                ; (its name first: mxy leaves the place in X)
        asl a
        tax
        lda cmdtxt,x
        sta tmp3
        lda tmp2
        clc
        adc #DMROW
        tay
        lda #DMCAT
        jsr mxy
        ldy tmp3
        jsr text
        inc tmp2
        lda tmp2
        cmp #4
        bcc @ct
        lda menu                ; beside: a friend to pick, or a category's list
        cmp #$0004
        bne @ls
        jmp mfriends
@ls:    lda MOPEN
        bpl @o
        lda msel                ; (none open: the one under the hand, grey)
@o:     cmp #$0001
        bne @i
        jmp mspells
@i:     cmp #$0002
        bne @x
        jmp mitems
@x:     rts

; mopen: the category open: none ($FFFF: the categories), 1 Magic, 2
; Items, or the command's when aiming or picking (0 Attack) (A 16)
mopen:  lda menu
        cmp #$0001
        bne @m2
        lda #$FFFF
        rts
@m2:    cmp #$0002
        bne @m3
        lda #$0001
        rts
@m3:    cmp #$0003
        bne @m4
        lda #$0002
        rts
@m4:    lda mcmd                ; (aiming or picking: its command's)
        beq @a
        cmp #$0006
        bcc @sp
        cmp #11
        bcc @it
@sp:    lda #$0001              ; (a spell)
        rts
@it:    lda #$0002
        rts
@a:     rts

; mspells: the spells worn beside the categories: white with the MP for
; it (grey without, or closed), yellow the one aimed or picked with; the
; MP of the one under the hand below (A 16)
mspells:
        stz tmp2
@l:     lda tmp2
        jsr spat
        cmp #SPELLS
        bcs @n                  ; (none there)
        tax
        lda spmp,x
        and #$00FF
        sta tmp3
        txa
        asl a
        tax
        lda sptxt,x
        sta ptr
        lda #PG
        sta pal
        lda MOPEN
        bmi @c
        lda P_PARTY + 8
        cmp tmp3
        bcc @c
        lda #PW
        sta pal
        lda menu
        cmp #$0004
        bcc @c
        lda mcmd
        sec
        sbc #11
        cmp tmp2
        bne @c
        lda #PY
        sta pal
@c:     lda tmp2
        clc
        adc #DMROW
        tay
        lda #DMCMD
        jsr mxy
        ldy ptr
        jsr text
@n:     inc tmp2
        lda tmp2
        cmp #4
        bcc @l
        lda menu                ; below: the MP of the one under the hand
        cmp #$0002
        bne @x
        lda msel
        jsr spat
        cmp #SPELLS
        bcs @x
        tax
        lda spmp,x
        and #$00FF
        jmp mpline
@x:     rts

; mitems: the items beside the categories (grey: none left, or closed;
; yellow: the one picking a friend), how many of the one under the hand
; are left below (A 16)
mitems: stz tmp2
@l:     lda tmp2
        asl a
        tax
        lda itcnt,x
        tay
        lda $0000,y
        and #$00FF
        sta tmp3
        lda #PG
        sta pal
        lda MOPEN
        bmi @c
        lda tmp3
        beq @c
        lda #PW
        sta pal
        lda menu
        cmp #$0004
        bne @c
        lda mcmd                ; (Potion 6, Phoenix Down 10)
        ldx #$0000
        cmp #$0006
        beq @w
        ldx #$0003
@w:     txa
        cmp tmp2
        bne @c
        lda #PY
        sta pal
@c:     lda tmp2
        asl a
        tax
        lda ittxt,x
        sta ptr
        lda tmp2
        clc
        adc #DMROW
        tay
        lda #DMCMD
        jsr mxy
        ldy ptr
        jsr text
        inc tmp2
        lda tmp2
        cmp #4
        bcc @l
        lda menu                ; below: how many are left
        cmp #$0003
        bne @x
        lda msel
        asl a
        tax
        lda itcnt,x
        tay
        lda $0000,y
        and #$00FF
        ldy #.loword(s_dleft)
        jmp nline
@x:     rts

; mpline: "A MP" on the panels' bottom line; nline: A and the word Y
; there, grey (A 16)
mpline: ldy #.loword(s_mpx)
nline:  phy
        pha
        lda #PG
        sta pal
        lda #DMCMD + 1
        ldy #DMROW + 4
        jsr mxy
        pla
        jsr putnum
        lda #DMCMD + 3
        ldy #DMROW + 4
        jsr mxy
        ply
        jmp text

; mfriends: the friends beside the categories to pick one (grey: it does
; not fit the command; yellow: the one under the hand on the field), its
; HP below (A 16)
mfriends:
        stz tmp2
@l:     lda tmp2
        asl a
        asl a
        asl a
        sta tmp
        asl a
        clc
        adc tmp
        tax
        lda P_PARTY,x
        and #$00FF
        beq @n
        txa
        clc
        adc #.loword(P_PARTY) + 14
        sta ptr
        lda #PG
        sta pal
        lda tmp2
        jsr okfr
        bcc @c
        lda #PW
        sta pal
        lda tmp2
        cmp tgt
        bne @c
        lda #PY
        sta pal
@c:     lda #6
        sta cnt
        lda tmp2
        clc
        adc #DMROW
        tay
        lda #DMCMD
        jsr mxy
        jsr ptext
@n:     inc tmp2
        lda tmp2
        cmp #4
        bcc @l
        lda tgt                 ; below: its HP
        bmi @x
        lda #PG
        sta pal
        lda #DMCMD
        ldy #DMROW + 4
        jsr mxy
        ldy #.loword(s_hp)
        jsr text
        lda tgt
        asl a
        tax
        lda SHOWHP,x
        pha
        lda #PW
        sta pal
        lda #30
        ldy #DMROW + 4
        jsr mxy
        pla
        jmp putnum
@x:     rts

; the spells (bsx_spells.go spells, by their ids): name, the boss fight's
; MP, target (TG_*), what it does (the armory)
sptxt:  .word .loword(s_fire), .loword(s_ice), .loword(s_bolt), .loword(s_holy), .loword(s_drain), .loword(s_poison), .loword(s_sslow)
        .word .loword(s_silence), .loword(s_cure), .loword(s_sregen), .loword(s_haste), .loword(s_life), .loword(s_dispel)
spmp:   .byte 8, 8, 8, 12, 10, 8, 8, 8, 6, 8, 10, 14, 8
sptg:   .byte TG_FOE, TG_FOE, TG_FOE, TG_FOE, TG_FOE, TG_FOE, TG_FOE, TG_FOE, TG_FRIEND, TG_FRIEND, TG_FRIEND, TG_FALLEN, TG_FOE
spdo:   .word .loword(s_dfire), .loword(s_dice), .loword(s_dbolt), .loword(s_dholy), .loword(s_ddrain), .loword(s_dpois), .loword(s_dslow)
        .word .loword(s_dsil), .loword(s_dcure), .loword(s_dregen), .loword(s_dhaste), .loword(s_dlife), .loword(s_ddisp)

itcnt:    .word .loword(P_POT), .loword(P_DROP), .loword(P_SCOPE), .loword(P_PHX)
ittxt:    .word .loword(s_potion), .loword(s_tonic), .loword(s_scope), .loword(s_phoenixd)
cmdtxt:   .word .loword(s_attack), .loword(s_magic), .loword(s_items), .loword(s_guard)


; gauges: the time bars and the boss's bar, every frame (not in the
; armory) (A 16)
gauges: lda victory             ; (the results' window: no bars)
        bne @gx
        lda P_PHASE
        and #$00FF
        cmp #$0004
        beq @gx
        lda menu
        cmp #5
        bcc @g0
        cmp #7
        beq @g0
@gx:    rts
@g0:    lda CALLW               ; (the callouts' window: no time bars)
        beq @g1
        jmp @boss
@g1:    stz tmp2
@l:     lda tmp2
        asl a
        asl a
        asl a
        sta tmp
        asl a
        clc
        adc tmp
        tay                     ; place * 24
        lda P_PARTY,y
        and #$00FF
        bne @t
        jmp @n
@t:     lda tmp2
        asl a
        tax
        lda P_PARTY + 2,y       ; knocked out: empty
        and #$00FF
        cmp #$0002
        bne @up
        stz ATBD,x
        bra @draw
@up:    lda P_PARTY + 3,y       ; the server's bar
        and #$00FF
        sta tmp3
        cmp #255
        bne @fill
        sta ATBD,x
        bra @draw
@fill:  lda ATBD,x              ; between packets: it fills by itself
        sec
        sbc tmp3
        bpl @pos
        eor #$FFFF
        inc a
@pos:   cmp #48
        bcc @inc
        lda tmp3
        sta ATBD,x
        bra @draw
@inc:   lda ATBD,x
        cmp #255
        bcs @draw
        inc a
        sta ATBD,x
@draw:  lda ATBD,x              ; 54 pixels on 7 tiles, under its name
        ldx #54
        jsr dmul
        xba
        and #$00FF
        sta tmp3
        lda #PY
        sta pal
        lda #7
        sta cnt
        lda tmp2
        asl a
        clc
        adc #20
        tay
        lda #DMCAT
        jsr mxy
        jsr dgbar
@n:     lda menu                ; (the panels: mine alone)
        bne @boss
        inc tmp2
        lda tmp2
        cmp #$0004
        bcs @boss
        jmp @l
@boss:  lda victory              ; the boss's bars in the left window
        bne @x0
        lda have
        bne @b0
@x0:    rts
@b0:    lda P_BBAR              ; 78 pixels on 10 tiles
        and #$00FF
        ldx #78
        jsr dmul
        xba
        and #$00FF
        sta tmp3
        lda #PR
        sta pal
        lda #10
        sta cnt
        lda #1
        ldy #21
        jsr mxy
        jsr dgbar
        lda P_FLAGS             ; the charge's break (40 pixels on 5 tiles)
        and #$0002
        beq @pp
        lda P_BREAK             ; (46 pixels on 6 tiles)
        and #$00FF
        beq @pp
        ldx #46
        jsr dmul
        xba
        and #$00FF
        sta tmp3
        lda #PY
        sta pal
        lda #6
        sta cnt
        lda #5
        ldy #23
        jsr mxy
        jsr dgbar
@pp:    stz tmp2                ; the parts' bars (16 pixels on 2 tiles)
@pl:    lda P_PARTS
        and #$00FF
        cmp tmp2
        beq @x
        bcc @x
        lda tmp2
        cmp #3
        bcs @x
        jsr partrec             ; (22 pixels on 3 tiles)
        tax
        lda $0008,x
        and #$00FF
        ldx #22
        jsr dmul
        xba
        and #$00FF
        sta tmp3
        lda #PR
        sta pal
        lda #3
        sta cnt
        lda tmp2
        clc
        adc #24
        tay
        lda #8
        jsr mxy
        jsr dgbar
        inc tmp2
        bra @pl
@x:     rts

; gline: cnt gauge tiles from X, tmp3 pixels full, in palette A; its ends
; on either side (A 16)
gline:  sta pal
        ora #GLEFT
        sta f:MAP - 2,x
@g:     lda tmp3
        cmp #8
        bcc @p
        sbc #8
        sta tmp3
        lda #GAUGE + 8
        bra @w
@p:     clc
        adc #GAUGE
        stz tmp3
@w:     ora pal
        sta f:MAP,x
        inx
        inx
        dec cnt
        bne @g
        lda pal
        ora #GRIGHT
        sta f:MAP,x
        rts


; ---------------------------------------------------------------- sprites

; oam: the sprites of this frame: numbers and the hand in front, the
; effect, the heroes, the chest, shadows and motes behind (A 16)
.a16
oam:    lda DUEL
        beq @ob
        jmp doam
@ob:    stz oami
        ldx #$0000
@h:     stz OAMB + 512,x
        inx
        inx
        cpx #32
        bne @h
        jsr onums
        jsr ohand
        jsr ofx
        jsr oheroes
        jsr ochest
        jsr oshadows
        jsr omotes
oamend: lda oami                ; the rest away
        cmp #128
        bcs @x
        asl a
        asl a
        tax
        lda #$F000
        sta OAMB,x
        inc oami
        bra oamend
@x:     rts

; obj: a sprite: ox, oy, ot (its tile, 0-511), oa (vhoppp0), os (1: 32x32)
; (A 16)
obj:    lda oami
        cmp #128
        bcc @k
        rts
@k:     asl a
        asl a
        tax
        A8
        lda ox
        sta OAMB,x
        lda oy
        sta OAMB + 1,x
        lda ot
        sta OAMB + 2,x
        lda ot + 1
        and #$01
        ora oa
        sta OAMB + 3,x
        A16
        lda ox                  ; x's ninth bit and the size, in the high table
        xba
        and #$0001
        sta tmp
        lda os
        beq @s
        lda tmp
        ora #$0002
        sta tmp
@s:     lda oami
        and #$0003
        tax
        lda tmp
@sh:    cpx #$0000
        beq @sd
        asl a
        asl a
        dex
        bra @sh
@sd:    sta tmp
        lda oami
        lsr a
        lsr a
        tax
        A8
        lda OAMB + 512,x
        ora tmp
        sta OAMB + 512,x
        A16
        inc oami
        rts

; o16: a 16 x 16 of four small sprites from tile ot at ox, oy (A 16)
o16:    stz os
        jsr obj
        lda ox
        clc
        adc #8
        sta ox
        inc ot
        jsr obj
        lda oy
        clc
        adc #8
        sta oy
        lda ot
        clc
        adc #16
        sta ot
        jsr obj
        lda ox
        sec
        sbc #8
        sta ox
        dec ot
        jmp obj

; ohand: the pointing hand on the menu or on a friend (A 16)
ohand:  lda menu
        bne @m
        rts
@m:     lda #T_HAND
        sta ot
        lda #$0038              ; priority 3, palette 4
        sta oa
        lda menu
        cmp #5
        bcc @fm
        cmp #7
        beq @fm
        jmp ahand
@fm:
        lda fcount              ; it moves a little
        lsr a
        lsr a
        lsr a
        and #$0001
        sta tmp2
        lda menu
        cmp #7
        beq @aim
        cmp #$0004
        beq @f
        ldx #DMCAT * 8 - 16     ; on a category, or on a spell or an item
        cmp #$0001
        beq @hx
        ldx #DMCMD * 8 - 16
@hx:    txa
        clc
        adc tmp2
        sta ox
        lda msel
        clc
        adc #DMROW
        asl a
        asl a
        asl a
        sec
        sbc #4
        sta oy
        jmp o16
@f:     lda tgt
        bmi @x
        asl a
        tax
        lda heroxt,x
        clc
        adc #HX0 - 6
        clc
        adc tmp2
        sta ox
        lda heroyt,x
        clc
        adc #HY0 + 12
        sta oy
        jmp o16
@x:     rts
@aim:   lda tgt                 ; at the boss: left of what it aims at
        jsr tgtxy
        lda ex
        sec
        sbc #24
        clc
        adc tmp2
        sta ox
        lda ey
        sec
        sbc #8
        sec
        sbc bob
        clc
        adc shy
        sta oy
        jmp o16

; onums: the numbers, bouncing (A 16)
onums:  lda PGMODE              ; (none on the armory's page)
        beq @go
        rts
@go:    stz numx
@l:     ldx numx
        lda NUMS + 6,x
        and #$00FF
        bne @u
        jmp @n
@u:     tay
        lda bounce - 1,y        ; how high now
        and #$00FF
        sta tmp2
        lda NUMS + 2,x
        sec
        sbc tmp2
        sta oy
        lda NUMS + 7,x          ; the palette
        and #$0007
        asl a
        ora #$0030
        sta oa
        stz os
        lda NUMS + 4,x
        sta tmp3
        stz cnt
@c:     lda tmp3                ; the digits, the last first
        sta tmp
        lda #10
        jsr udiv
        sta tmp3
        lda cnt
        asl a
        tay
        lda tmp
        sta digs,y
        inc cnt
        lda cnt
        cmp #5
        bcs @cd
        lda tmp3
        bne @c
@cd:    ldx numx                ; centred on x
        lda cnt
        asl a
        asl a
        sta tmp
        lda NUMS,x
        sec
        sbc tmp
        sta ox
@d:     dec cnt                 ; from the first digit (stored last)
        lda cnt
        asl a
        tay
        lda digs,y
        clc
        adc #T_DIGIT
        sta ot
        jsr obj
        lda ox
        clc
        adc #7
        sta ox
        lda cnt
        bne @d
@n:     lda numx
        clc
        adc #8
        sta numx
        cmp #8 * 8
        bcs @x
        jmp @l
@x:     rts

; bounce: how high a number is at each frame of its life
bounce: .byte 2, 5, 8, 10, 12, 13, 13, 12, 10, 7, 4, 1, 3, 4, 4, 3, 2
        .res 47, 2

; ofx: the deed's effect, its frame now on its targets (the boss, heroes,
; else the one who does it) once it is in VRAM (A 16)
ofx:    lda PGMODE              ; (none on the armory's page)
        bne @x
        lda playing
        bne @p
@x:     rts
@p:     lda fxwant
        cmp fxid
        bne @x
        lda dkind
        cmp #K_DEFEAT
        bne @n
        jmp fxdefeat
@n:     cmp #K_KO
        bne @s
        lda #2                  ; knocked out: the skull, still
        cmp fxn
        bcs @x
        sta tmp
        bra @draw
@s:     cmp #K_STATUS           ; a status: its picture (dispel: all of them in turn)
        beq @st
        cmp #K_HEX              ; (a hex on the boss: as a status)
        bne @a
@st:    lda dflag
        and #$001F
        beq @d
        ldx #$0000
@sb:    lsr a
        bcs @sf
        inx
        bra @sb
@sf:    lda stframe,x
        and #$00FF
        bra @sc
@d:     lda at
        lsr a
        lsr a
        lsr a
        and #$0003
@sc:    cmp fxn
        bcs @x
        sta tmp
        lda at
        cmp fxst
        bcc @x
        bra @draw
@a:     lda at
        sec
        sbc fxst
        bmi @x
        lsr a
        lsr a                   ; 4 frames each (the boss's copies 4 more)
        sta tmp
        lda fxn
        clc
        adc #4
        cmp tmp
        bcc @x
        beq @x
@draw:  lda tmp
        sta fxf
        lda #$003E              ; priority 3, palette 7
        sta oa
        lda #$0001
        sta os
        lda dtg                 ; the targets
        bne @t
        lda dwho
        cmp #$0007
        bne @w
        lda #$0080
        bra @t
@w:     cmp #$0004
        bcc @wh
        rts
@wh:    asl a
        tax
        lda bit4,x
@t:     sta tmp2
        and #$0080
        beq @hh
        jsr fxboss
@hh:    lda fxf
        cmp fxn
        bcs @x2
        sta tmp
        jsr fxtile
        ldx #$0000              ; on its parts
@pl:    lda tmp2
        and pbit,x
        beq @pn
        phx
        txa
        lsr a
        clc
        adc #4
        jsr tgtxy
        lda ex
        sec
        sbc #16
        sta ox
        lda ey
        sec
        sbc #16
        sec
        sbc bob
        clc
        adc shy
        sta oy
        jsr obj
        plx
@pn:    inx
        inx
        cpx #6
        bcc @pl
        ldx #$0000              ; on heroes (place * 2)
@hl:    lda tmp2
        and bit4,x
        beq @hn
        phx
        lda heroxt,x
        clc
        adc #HX0 + 4
        clc
        adc HEROX,x
        sta ox
        lda heroyt,x
        clc
        adc #HY0
        clc
        adc shy
        sta oy
        jsr obj
        plx
@hn:    inx
        inx
        cpx #8
        bcc @hl
@x2:    rts

; stframe: the status strip's frame for poison, silence, slow, mark, blind
stframe: .byte 2, 4, 1, 3, 0

; fxboss: the effect on the boss: spells in three places, one after
; another (the boss is big), the frame tmp the first's (A 16)
fxboss: ldx dkind
        lda fxcopies,x
        and #$00FF
        sta cnt
        stz tmp3
@c:     lda fxf                 ; this one's frame: two behind the one before
        sec
        sbc tmp3
        sec
        sbc tmp3
        bmi @n
        cmp fxn
        bcs @n
        sta tmp
        jsr fxtile
        lda tmp3
        asl a
        tax
        lda bossx
        sec
        sbc #16
        clc
        adc bfx,x
        sta ox
        lda bossy
        sec
        sbc #16
        clc
        adc bfy,x
        sec
        sbc bob
        clc
        adc shy
        sta oy
        jsr obj
@n:     inc tmp3
        lda tmp3
        cmp cnt
        bcc @c
        rts

fxcopies: .byte 1, 1, 3, 3, 3, 1, 1, 1, 1, 1, 1, 1, 2, 2, 1, 1, 1, 1, 1, 2, 1, 1, 1
        .byte 3, 2, 1, 1, 1, 1
bfx:    .word 0, .loword(-28), 24
bfy:    .word 0, 14, .loword(-18)

; fxtile: ot = the effect's frame tmp: T_FX + (f / 4) * 64 + (f % 4) * 4 (A 16)
fxtile: lda tmp
        and #$0003
        asl a
        asl a
        sta ot
        lda tmp
        and #$0004
        asl a
        asl a
        asl a
        asl a
        clc
        adc ot
        clc
        adc #T_FX
        sta ot
        rts

; fxdefeat: the boss falls: explosions around it, one after another (A 16)
fxdefeat:
        stz tmp3
@l:     lda tmp3
        asl a
        tax
        lda at
        sec
        sbc dfrom,x
        bmi @n
        lsr a
        lsr a
        cmp fxn
        bcs @n
        sta tmp
        jsr fxtile
        lda #$003E
        sta oa
        lda #$0001
        sta os
        lda tmp3
        asl a
        tax
        lda bossx
        clc
        adc dfx,x
        sta ox
        lda bossy
        clc
        adc dfy,x
        sta oy
        jsr obj
@n:     inc tmp3
        lda tmp3
        cmp #4
        bcc @l
        rts

dfrom:  .word 0, 8, 16, 26
dfx:    .word .loword(-36), .loword(4), .loword(-20), .loword(-12)
dfy:    .word .loword(-24), .loword(-8), .loword(8), .loword(-40)

; oheroes: the four heroes in their poses (A 16)
oheroes:
        stz tmp3                ; the place * 2
@l:     ldx tmp3
        ldy p20,x
        lda P_PARTY,y
        and #$00FF
        bne @t
        jmp @n
@t:     lda P_PARTY + 1,y       ; the hero (place 0: the hero list's pick)
        cpx #$0000
        bne @tv
        jsr preview
@tv:    and #$0003
        sta tmp2
        lda PGMODE              ; the armory's page: the player's hero in its window
        beq @tw
        cpx #$0000
        beq @tp
        jmp @n
@tp:    lda #PGHX
        sta ox
        lda #PGHY
        sta oy
        stz tmp
        jmp @nj
@tw:    lda heroxt,x            ; x: the place, the step, a shake when hit
        clc
        adc #HX0
        clc
        adc HEROX,x
        sta ox
        lda HURT,x
        beq @nh
        dec a
        sta HURT,x
        and #$0002
        beq @nh
        inc ox
        inc ox
@nh:    lda heroyt,x            ; y: the place, the screen's shake
        clc
        adc #HY0
        clc
        adc shy
        sta oy
        lda POSE,x              ; the pose: knocked out (lower), hit, as it is
        cmp #$0005
        bne @nk
        lda oy
        clc
        adc #3
        sta oy
        lda #$0004
        bra @pz
@nk:    ldy HURT,x
        beq @pz
        lda #$0004
@pz:    sta tmp
        lda victory             ; won: they jump (not the knocked out)
        beq @nj
        lda POSE,x
        cmp #$0005
        beq @nj
        lda vt
        clc
        adc tmp3
        adc tmp3
        and #$001F
        tay
        lda jump,y
        and #$00FF
        sta ot
        lda oy
        sec
        sbc ot
        sta oy
@nj:    lda tmp2                ; the tile: i = hero * 5 + pose at
        asl a                   ; (i / 4) * 64 + (i % 4) * 4
        asl a
        clc
        adc tmp2
        clc
        adc tmp
        sta ot
        and #$0003
        asl a
        asl a
        sta mfr
        lda ot
        and #$FFFC
        asl a
        asl a
        asl a
        asl a
        clc
        adc mfr
        sta ot
        lda tmp3                ; the place's palette (place * 2), priority 3
        ora #$0030
        sta oa
        lda #$0001
        sta os
        jsr obj
@n:     lda tmp3
        inc a
        inc a
        sta tmp3
        cmp #8
        bcs @x
        jmp @l
@x:     rts

heroxt: .word 0, 12, 24, 36     ; the heroes' places: a line down to the right
heroyt: .word 0, 16, 32, 48

jump:   .byte 0, 2, 4, 6, 7, 8, 8, 7, 6, 4, 2, 0, 0, 0, 0, 0
        .byte 0, 2, 4, 6, 7, 8, 8, 7, 6, 4, 2, 0, 0, 0, 0, 0

; oshadows: a shadow under each hero (A 16)
oshadows:
        lda PGMODE              ; (none on the armory's page)
        beq @go
        rts
@go:    stz tmp3
@l:     ldx tmp3
        ldy p20,x
        lda P_PARTY,y
        and #$00FF
        beq @n
        lda heroxt,x
        clc
        adc #HX0 + 12
        clc
        adc HEROX,x
        sta ox
        lda heroyt,x
        clc
        adc #HY0 + 27
        clc
        adc shy
        sta oy
        lda #T_SHADOW
        sta ot
        lda #$0028              ; priority 2, palette 4
        sta oa
        stz os
        jsr obj
        lda ox
        clc
        adc #8
        sta ox
        inc ot
        jsr obj
@n:     lda tmp3
        inc a
        inc a
        sta tmp3
        cmp #8
        bcc @l
        rts

; omotes: the light motes, twinkling, behind the boss (A 16)
omotes: lda PGMODE              ; (none on the armory's page)
        beq @go
        rts
@go:    stz tmp3
@m:     lda tmp3
        asl a
        asl a
        asl a
        tax
        lda MOTES,x
        sta ox
        lda MOTES + 2,x
        sta oy
        lda fcount
        lsr a
        lsr a
        lsr a
        clc
        adc tmp3
        and #$0003
        cmp #3
        bcc @f
        lda #1
@f:     clc
        adc #T_MOTE
        sta ot
        lda #$0028              ; priority 2, palette 4
        sta oa
        stz os
        jsr obj
        inc tmp3
        lda tmp3
        cmp #NMOTES
        bcc @m
        rts

; ochest: won: a chest falls where the boss was, crystals sparkle (A 16)
ochest: lda PGMODE
        bne @no
        lda victory
        bne @v
@no:    rts
@v:     lda vt                  ; it falls: 8 + t * t / 8, to 104
        cmp #28
        bcc @f
        lda #104
        bra @y
@f:     sta tmp
        xba
        ora tmp
        sta $4202
        nop
        nop
        nop
        nop
        lda $4216
        lsr a
        lsr a
        lsr a
        clc
        adc #8
        cmp #104
        bcc @y
        lda #104
@y:     sta oy
        lda bossx
        sec
        sbc #16
        sta ox
        lda #T_CHEST
        sta ot
        lda #$0038              ; priority 3, palette 4
        sta oa
        lda #$0001
        sta os
        jsr obj
        lda vt
        cmp #32
        bcc @x
        stz tmp3
@c:     lda tmp3
        asl a
        tax
        lda vt
        clc
        adc cphase,x
        and #$0010
        beq @cn
        lda bossx
        clc
        adc cdx,x
        sta ox
        lda #104
        clc
        adc cdy,x
        sta oy
        lda #T_CRYSTAL
        sta ot
        lda #$0038
        sta oa
        jsr o16
@cn:    inc tmp3
        lda tmp3
        cmp #3
        bcc @c
@x:     rts

cdx:    .word .loword(-36), .loword(22), .loword(-8)
cdy:    .word .loword(0), .loword(-12), .loword(-24)
cphase: .word 0, 6, 11

s_msu:     .byte "S-MSU1"
s_attack:  .byte "Attack", 0
s_magic:   .byte "Magic", 0
s_items:   .byte "Items", 0
s_guard:   .byte "Guard", 0
s_fire:    .byte "Fire", 0
s_ice:     .byte "Ice", 0
s_bolt:    .byte "Bolt", 0
s_cure:    .byte "Cure", 0
s_life:    .byte "Life", 0
s_holy:    .byte "Holy", 0
s_drain:   .byte "Drain", 0
s_poison:  .byte "Poison", 0
s_sslow:   .byte "Slow", 0
s_silence: .byte "Silence", 0
s_sregen:  .byte "Regen", 0
s_haste:   .byte "Haste", 0
s_dispel:  .byte "Dispel", 0
s_dfire:   .byte "Fire damage", 0
s_dice:    .byte "Ice damage", 0
s_dbolt:   .byte "Bolt damage", 0
s_dholy:   .byte "Holy damage", 0
s_ddrain:  .byte "Steals HP", 0
s_dpois:   .byte "Hurts over time", 0
s_dslow:   .byte "Slows the foe", 0
s_dsil:    .byte "Stops its magic", 0
s_dcure:   .byte "Heals a friend", 0
s_dregen:  .byte "Heals over time", 0
s_dhaste:  .byte "Faster turns", 0
s_dlife:   .byte "Revives a friend", 0
s_ddisp:   .byte "Removes shields", 0
s_spells:  .byte "SPELLS", 0
s_hst:     .byte "HST", 0
s_rgn:     .byte "RGN", 0
s_noduel:  .byte "Not in the arena", 0
s_hintw:   .byte "A: wear   B: back", 0
s_hintf:   .byte "A: take off   B: back", 0
s_nil:     .byte 0
s_potion:  .byte "Potion", 0
s_tonic:   .byte "Tonic", 0
s_phoenix: .byte "Fenix", 0              ; (the items' list: the count fits after it)
s_phoenixd: .byte "Phoenix", 0            ; (a friend to pick: the command)
s_pick:    .byte "Pick one", 0
s_back:    .byte "B: back", 0
s_mp:      .byte "MP", 0
s_down:    .byte "DOWN", 0
s_grd:     .byte "GUARD", 0
s_enraged: .byte "RAGING", 0
s_stag:    .byte "STAGGERED", 0
s_bmag:    .byte "BLOCKS MAG", 0
s_bhit:    .byte "BLOCKS HIT", 0
s_regen:   .byte "REGEN", 0
s_expo:    .byte "EXPOSED", 0
s_brk:     .byte "BRK", 0
s_mrk:     .byte "MRK", 0
s_hero:    .byte "HERO", 0
s_weapon:  .byte "WEAPON", 0
s_armor:   .byte "ARMOR", 0
s_charm:   .byte "CHARM", 0
s_fight:   .byte "FIGHT!", 0
s_shards:  .byte "Shards", 0
s_level:   .byte "Level", 0
s_xp:      .byte "XP", 0
s_cael:    .byte "Cael", 0
s_veyra:   .byte "Veyra", 0
s_brann:   .byte "Brann", 0
s_astra:   .byte "Astra", 0
s_worn:    .byte "WORN", 0
s_you:     .byte "YOU", 0
s_colours: .byte "Left Right: colours", 0
s_lk0:     .byte "Blue", 0
s_lk1:     .byte "Red", 0
s_lk2:     .byte "Green", 0
s_lk3:     .byte "Steel", 0
s_lk4:     .byte "Violet", 0
s_lk6:     .byte "Brown", 0
s_lk7:     .byte "Grey", 0
s_lk8:     .byte "Amber", 0
s_rank:    .byte "Rank", 0
s_found:   .byte "Found!", 0
s_calll:   .byte "L: CALL OUT", 0
s_callr:   .byte "R: CALL OUT", 0
s_aup:     .byte "^", 0
s_aright:  .byte ">", 0
s_adown:   .byte "v", 0
s_aleft:   .byte "<", 0
s_co0:     .byte "Heal me!", 0
s_co1:     .byte "Guard!", 0
s_co2:     .byte "Break it!", 0
s_co3:     .byte "Magic now!", 0
s_co4:     .byte "Blows now!", 0
s_co5:     .byte "Scope it!", 0
s_co6:     .byte "Nice!", 0
s_co7:     .byte "Thanks!", 0
s_own:     .byte "OWN", 0
s_unknown: .byte "??????????", 0
s_find:    .byte "FIND", 0
s_str:     .byte "STR", 0
s_mag:     .byte "MAG", 0
s_def:     .byte "DEF", 0
s_mdf:     .byte "MDF", 0
s_spd:     .byte "SPD", 0
s_lck:     .byte "LCK", 0
s_hp:      .byte "HP", 0
s_mpx:     .byte "MP", 0
s_psn:     .byte "PSN", 0
s_sil:     .byte "SIL", 0
s_bld:     .byte "BLD", 0
s_slw:     .byte "SLW", 0
s_scope:   .byte "Scope", 0
s_armory:  .byte "ARMORY", 0
s_arena:   .byte "ARENA", 0
s_player:  .byte "Player", 0
s_lv:      .byte "Lv", 0
s_rating:  .byte "Rating", 0
s_nobody:  .byte "Nobody else here yet", 0
s_dwait:   .byte "Entering the arena...", 0
s_dch:     .byte "A: challenge", 0
s_dback:   .byte "B: take it back", 0
s_dans:    .byte "A: accept   B: decline", 0
s_dleave:  .byte "Start: leave", 0
s_casts:   .byte "casts", 0
s_attacks: .byte "attacks", 0
s_reflect: .byte "Reflect", 0
s_protect: .byte "Protect", 0
s_shell:   .byte "Shell", 0
s_dwin:    .byte "You win", 0
s_dlose:   .byte "You lose", 0
s_ddraw:   .byte "A draw", 0
s_dlobby:  .byte "A: the lobby", 0
s_rflctd:  .byte "Reflected "
s_noeff:   .byte "No effect "
s_h0a:     .byte "HP+10% STR+1 DEF+2", 0
s_h0b:     .byte "MP-10% MAG-2 MDF-1", 0
s_h0c:     .byte "Guard: blows a third lighter", 0
s_h1a:     .byte "MP+15% MAG+2 MDF+1", 0
s_h1b:     .byte "HP-5% STR-2", 0
s_h1c:     .byte "Spells hit a tenth harder", 0
s_h2a:     .byte "SPD+2 LCK+3", 0
s_h2b:     .byte "STR-1 MAG-2 MDF-1", 0
s_h2c:     .byte "Critical blows more often", 0
s_h3a:     .byte "MP+10% MAG+1 MDF+2", 0
s_h3b:     .byte "STR-2 SPD-1", 0
s_h3c:     .byte "Heals 15% more", 0
s_won:     .byte "Victory", 0
s_esc:     .byte "It escaped", 0
s_time:    .byte "Time", 0
s_of:      .byte " of ", 0
s_lvup:    .byte "Level up: ", 0
s_found2:  .byte "Found", 0
s_toarm:   .byte "A: to the armory", 0
s_atk:     .byte "ATK", 0
s_power:   .byte "Power", 0
s_cls0:    .byte "Hybrid", 0
s_cls1:    .byte "Knight", 0
s_cls2:    .byte "Healer", 0
s_cls3:    .byte "Mage", 0
s_price:   .byte "Price", 0
s_refmax:  .byte "Refined all it can be", 0
s_needs:   .byte " needs level ", 0
s_refy:    .byte "Y: refine ", 0
s_for:     .byte " for ", 0
s_shardw:  .byte " shards", 0
s_secret:  .byte "Its boss drops it", 0
s_h5:      .byte "A: change   Up Down: slot", 0
s_h5h:     .byte "A: change hero or colours", 0
s_notyet:  .byte "The boss has not come yet", 0
s_go:      .byte "A: into the fight", 0
s_hinth:   .byte "Left Right: colours  A: pick", 0
s_hintb:   .byte "A: buy and wear   B: back", 0
s_hinto:   .byte "A: wear  Y: refine  B: back", 0
s_gather:  .byte "POWERING", 0
s_victory: .byte "VICTORY!", 0
s_damage:  .byte "Damage", 0
s_join:    .byte "Joining...", 0
s_load:    .byte "Loading", 0
s_nextb:   .byte "The next boss", 0
s_of5:     .byte "/", '0' + NPARTS, 0
s_slow:    .byte "No signal?", 0
s_back2:   .byte "Start: back", 0
s_nogfx:   .byte "NO GRAPHICS", 0

; ---------------------------------------------------------------- NMI

; nmi: the sprites, BG3's map (its top rows and the windows), the top
; window's marble, a job (the boss's frame, an effect's half), the light's
; pulse, the heroes' colours; the scrolls, the colours, the brightness
.a16
.i16
nmi:    rep #$30
        pha
        phx
        phy
        phb
        A8
        lda #$80
        pha
        plb
        lda $4210
        lda dirty               ; a frame's work not finished (it took longer
        bne @go                 ; than a frame): the screen stays as it was
        jmp @done
@go:    stz $2102               ; the sprites from OAMB
        stz $2103
        stz $4300
        lda #$04
        sta $4301
        ldx #OAMB
        stx $4302
        stz $4304
        ldx #544
        stx $4305
        lda #$01
        sta $420B
        lda #$01                ; VRAM: two registers
        sta $4300
        lda #$18
        sta $4301
        ldx #$1000              ; BG3's map: rows 0-2, 18-27 (the rest stays clear)
        stx $2116
        ldx #.loword(MAP)
        stx $4302
        lda #^MAP
        sta $4304
        lda FULLUP              ; the armory's page: all of them (and once after it)
        beq @part
        ldx #MAPBYTES
        stx $4305
        lda #$01
        sta $420B
        lda PGMODE
        bne @nd
        stz FULLUP
        bra @nd
@part:  ldx #3 * 64
        stx $4305
        lda #$01
        sta $420B
        ldx #$1000 + 18 * 32
        stx $2116
        ldx #.loword(MAP) + 18 * 64
        stx $4302
        ldx #10 * 64
        stx $4305
        lda #$01
        sta $420B
@nd:    lda topup               ; the top window's marble
        beq @nt
        ldx #$1800
        stx $2116
        ldx #TOPB
        stx $4302
        stz $4304
        ldx #192
        stx $4305
        lda #$01
        sta $420B
        stz topup
@nt:    lda job
        beq @nj
        jsr nmijob
@nj:    lda loading
        bne @np
        stz $4300               ; CGRAM: one register
        lda #$22
        sta $4301
        stz $4304
        lda #80                 ; the light's pulse (palettes 5-6)
        sta $2121
        ldx psrc
        stx $4302
        ldx #64
        stx $4305
        lda #$01
        sta $420B
        lda #128                ; the heroes' colours
        sta $2121
        ldx #HPALW
        stx $4302
        ldx #128
        stx $4305
        lda #$01
        sta $420B
@np:    ldx #HDT1               ; channel 1's table: the stars' bands, else the line's
        lda STON
        beq @nt1
        ldx STHP
@nt1:   stx $4312
        lda MQON                ; the scrolling line: HDMA channels 1-2
        beq @n1
        lda #$06
        bra @nh
@n1:    lda STON                ; the stars' bands: channel 1 alone
        beq @nh
        lda #$02
@nh:    sta $420C
        lda bg1v
        sta $210E
        lda bg1v + 1
        sta $210E
        lda bg2v
        sta $2110
        lda bg2v + 1
        sta $2110
        lda mosaic
        sta $2106
        lda PGMODE              ; the armory's page: no boss, BG2 its marble map
        beq @tm
        lda tmval
        and #$FE
        sta $212C
        lda #$1C
        bra @b2
@tm:    lda tmval
        sta $212C
        lda #$18
@b2:    sta $2108
        stz $2130
        lda cgadd
        sta $2131
        lda #$E0
        sta $2132
        lda coldat
        sta $2132
        lda bright
        sta $2100
        stz dirty
@done:  lda #$01
        sta nmiflag
        rep #$30
        plb
        ply
        plx
        pla
        rti

; nmijob: job A: the boss's frame (its map, its colours), or an effect's
; first half and colours, or its second half (A 8; DMA 0 set for VRAM)
.a8
.i16
nmijob: cmp #J_BOSS
        bne @f0
        ldx #$1400
        stx $2116
        ldx jsrc
        stx $4302
        lda #^BMAP
        sta $4304
        ldx #$0800
        stx $4305
        lda #$01
        sta $420B
        stz $4300
        lda #$22
        sta $4301
        lda #16
        sta $2121
        ldx jsrc2
        stx $4302
        stz $4304
        ldx #$0080
        stx $4305
        lda #$01
        sta $420B
        stz job
        rts
@f0:    cmp #J_FX0
        bne @f1
        ldx #T_FX * 16 + $6000
        stx $2116
        ldx jsrc
        stx $4302
        lda jbank
        sta $4304
        ldx #$0800
        stx $4305
        lda #$01
        sta $420B
        stz $4300
        lda #$22
        sta $4301
        lda #240
        sta $2121
        ldx jsrc2
        stx $4302
        ldx #32
        stx $4305
        lda #$01
        sta $420B
        lda #J_FX1
        sta job
        rts
@f1:    ldx #T_FX * 16 + $6400
        stx $2116
        rep #$20
        .a16
        lda jsrc
        clc
        adc #$0800
        tax
        sep #$20
        .a8
        stx $4302
        lda jbank
        sta $4304
        ldx #$0800
        stx $4305
        lda #$01
        sta $420B
        ldx fxload
        stx fxid
        stz job
        rts

irq:    rti

; ---------------------------------------------------------------- receiving
; (as viewer.s has them)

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
        cpy rxlim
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

; want: channel wch into buffer wbuf, unless it is there or on its way: the
; buffer is written over (A 8)
.a8
.i16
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
        lda buflim,x
        sta rxlim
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

; leave: back to the town through the BIOS's warm reboot hook ($10:5C3C: to
; Home with the welcome message, no intro). Before that the memory pack goes
; back to reading, as a reset does: the BIOS's download leaves its flash in the
; vendor info mode ($75), which answers $7Fxx/$FFxx (the headers) with the
; vendor table; writes to it are on while a program runs (MCC $0C).
.a8
.i16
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

; dmago: DMA 0 in mode A to register dmab from bank:src, X bytes (A 8)
.a8
.i16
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

; glyph: a character (low byte of A) as its font tile: ASCII $20-$7E 0-94,
; Latin-1 $A0-$FF 95-190, others a space (A 16)
.a16
.i16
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

; clrmap: MAP empty (A 16, X 16)
.a16
.i16
clrmap: lda #$0000              ; (only the rows the NMI sends: 0-2, 18-27)
        tax
@c:     sta f:MAP,x             ; rows 0-2
        sta f:MAP + 18 * 64,x   ; 18-20
        sta f:MAP + 21 * 64,x   ; 21-23
        inx
        inx
        cpx #3 * 64
        bne @c
        tax
@d:     sta f:MAP + 24 * 64,x   ; 24-27
        inx
        inx
        cpx #4 * 64
        bne @d
        rts

bufaddr: .word $0000, $8000, $8000, $0000
bufbank: .word $007F, $007F, $007E, $007F
buflim:  .word $7FE0, $7FE0, $7FE0, $FFE0

font:      .incbin "font.bin"
win_tiles: .incbin "art/win.bin"
          .incbin "art/gauge.bin"     ; the duel's gauges (gauge_tiles.py): GL2, GB2, GR2
win_end:

.segment "DOC"
        .byte "NPB3"
        .word 0                 ; the first fast channel (the server's)
        .byte 0                 ; the parts

; the BS-X file header (fullsnes "Satellaview FLASH File Header"); the server
; writes the date, the title and the checksum
.segment "HEADER"
        .byte "NP"              ; $FFB0 maker
        .dword 0                ; $FFB2 program type: 65816 code
        .res 10, 0              ; $FFB6
        .byte "NETPLAY FIGHT   "; $FFC0 title, 16 bytes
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
        .word .loword(irq), .loword(irq), .loword(irq), .loword(nmi), 0, .loword(irq)
        .word 0, 0              ; $FFF0
        .word .loword(irq), 0, .loword(irq), .loword(irq)
        .word .loword(reset), .loword(irq)
