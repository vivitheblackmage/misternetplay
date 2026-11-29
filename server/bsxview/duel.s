; ---------------------------------------------------------------- the arena's duel

; The arena's duel (bsx_duel.go; the document's byte 8 = 1): this program in
; another mode (included by battle.s). Its packet "NPD1" on $3F4C (LCHV);
; the lobby (the players here: challenge one, answer one) as a page of its
; own; the duel: the two heroes on the battlefield (the other on the left,
; turned to face you), their bars, "casts" for the other's hidden spell,
; the commands for a full bar; the results. Start leaves (the server: a
; duel on is lost).

DPKTBYTES = 344
D_STATE   = PKT + 4         ; 0 the lobby, 1 my challenge out, 2 challenged, 3 the count, 4 the duel, 5 over
D_SEQ     = PKT + 6
D_RES     = PKT + 8         ; 1 won, 2 lost, 3 a draw
D_DELTA   = PKT + 9
D_RATING  = PKT + 10
D_SHARDS  = PKT + 12
D_TIME    = PKT + 14
D_ME      = PKT + 16        ; me, then the other (32 each, DS_*)
D_FOE     = PKT + 48
D_DEEDS   = PKT + 80        ; 6 x 16
D_LOBBY   = PKT + 176       ; 6 x 16
D_LINE    = PKT + 272       ; 48
D_COST    = PKT + 320       ; each command's MP
D_SPMP    = PKT + 336       ; the spells worn: each place's MP (255 not for a duel)
D_SPELL   = PKT + 340       ;   each place's spell (sptxt; 255 none)
DS_HERO   = 1
DS_HP     = 2
DS_HPM    = 4
DS_MP     = 6
DS_BAR    = 10
DS_FLAGS  = 11
DS_CASTP  = 12
DS_POT    = 14
DS_TON    = 15
DS_NAME   = 19
DS_CMD    = 13              ; my cast's command (a new spell: DC_SPELL + its id)
DS_HEX    = 29              ; the spells on it: 1 poison, 2 slow, 4 silence, 8 haste, 16 regen
DC_SLOT   = 11              ; the duel's commands: a place's spell (11-14)
DC_SPELL  = 32              ;   a new spell on its way (its id after)
F_CAST    = 1               ; the flags (bsx_duel.go ds*)
F_SWING   = 2
F_GUARD   = 4
F_REFLECT = 8
F_PROTECT = 16
F_SHELL   = 32
F_KO      = 64
DK_ATTACK = 1               ; the deeds' kinds (dk*)
DK_TONIC  = 7
DK_KO     = 12
DK_DISPEL = 20              ;   the last (13 Holy .. 20 Dispel: the spells after the first ones)
DF_NONE   = 16              ; a deed's flag: no effect (a Ribbon)
DMEX      = 176             ; the heroes' sprites
DMEY      = 52
DFOEX     = 48
DFOEY     = 60
DCMDS     = 11
DFXON     = $1390           ; an effect playing (duel.s's own vars, after DNAME)
DFXX      = $1392           ;   its place
DFXY      = $1394
DFXFL     = $1396           ;   turned ($40) on me (the fight's effects face left)
DFXA      = $1398           ;   its age (frames, once in VRAM)
DMATCH    = $139A           ;   the duel's id last seen (a new one: its deeds from the start)
D_MATCH   = PKT + 331       ;   (16 bits)
D_MUSIC   = PKT + 333       ; 1: the arena has battle music (track $F0FE)
DSRC      = $13A0           ;   the deed's place in the packet (dplay, dpush)
DPEND     = $13A4           ;   a cue waits for its effect's first frame: 1 the deed's feedback, 2 the bounce's
DGAP      = $13A6           ;   frames since the last deed began
DSHP      = $13A8           ;   the HP shown: me, the other (2 words; the server's when idle)
DWASI     = $13AC           ;   1: nothing showing or waiting (last frame)
DPH       = $13AE           ;   dpush: the deed's flags (1: sent back, its bounce first)
DCUR      = $13B0           ;   the deed playing (16)
DCURST    = $13C0           ;   its stage: 0 none, 1 its bounce, 2 its impact
DSKIP     = $13C2           ;   a backlog given up: this packet's other deeds too
DCAT      = $16A0           ;   the panels: the category under the hand (0 Attack, 1 Magic, 2 Items, 3 Defend)
DSUB      = $16A2           ;   the command in it (an open one's)
DLEV      = $16A4           ;   0: on the categories, 1: in one
DMEM      = $16A6           ;   each category's last pick (4 words)
DJT       = $16B0           ; the leap of a blow: me, the other: its step 0-LEAP (2 words)
DJH       = $16B4           ;   frames it stays out after the swing, for its blow to play (2 words)
LEAP      = 24              ;   frames to the other (the swing's 0.5 s is 30)
DHOLD     = $13C4           ;   frames a KO holds the fight's windows (its HP 0 seen) before the results
DQN       = 12              ; the queue: 12 x 20 at DQ (the fight's own, not used in a duel)
DFX_BOUNCE = 10             ; the duel's effects (bsx_duelfx.go): 6 reflect, 7 protect,
                            ; 8 shell, 9 guard, 10 bounce, 11 cast flash

; dframe: a frame of the duel (A 16; returns A 8 as frame does)
.a16
dframe: jsr dpacket
        jsr retunes
        jsr dinput
        jsr dtick
        jsr sndpoll
        jsr dmusic
        jsr music
        jsr nums
        jsr scene
        jsr marquee
        jsr dpal
        jsr oam
        lda #$0001
        sta dirty
        A8
        rts
.a16

; dmusic: the arena's battle music (D_MUSIC: it has some), from the count
; to the results as track $F0FE; back in the lobby it stops (A 16)
dmusic: lda D_STATE
        and #$00FF
        cmp #$0003
        bcc @off                ; the lobby, a challenge: none
        lda msu
        cmp #$0001
        bne @x
        lda D_MUSIC
        and #$00FF
        beq @x
        lda #$00C0
        sta mvol
        A8
        lda #$FE
        sta $2004
        lda #$F0
        sta $2005               ; track $F0FE: Main streams the arena's music
        A16
        lda #$0002
        sta msu
@x:     rts
@off:   lda msu                 ; asked for, playing or faded: off, there again
        cmp #$0002
        bcc @x
        A8
        stz $2007
        A16
        lda #$0001
        sta msu
        rts

; dpacket: the arena's packet: copied, its new deeds played, drawn (A 16)
dpacket:
        lda bufch + 4
        cmp LCHV
        beq @pk
        rts
@pk:    lda f:LBUF
        cmp #$504E              ; "NP"
        bne @re0
        lda f:LBUF + 2
        cmp #$3144              ; "D1"
        beq @ok
@re0:   jmp @re
@ok:    ldx #$0000
@cp:    lda f:LBUF,x
        sta PKT,x
        inx
        inx
        cpx #DPKTBYTES
        bcc @cp
        lda D_MATCH             ; a new duel: its deeds from its start, nothing of the last
        cmp DMATCH
        beq @om
        sta DMATCH
        stz DSEQ                ; (all its deeds, even with its count missed; the
        jsr dclear              ; program's first packet: those before not played, below)
        lda D_ME + DS_HPM       ; a duel starts with all its HP: its deeds from there
        sta DSHP
        lda D_FOE + DS_HPM
        sta DSHP + 2
@om:    lda D_STATE             ; a new state: the pick from the top
        and #$00FF
        cmp DLAST
        beq @same
        sta DLAST
        stz DSEL
        stz DCAT                ; (the panels: Attack, none open, nothing kept)
        stz DSUB
        stz DLEV
        stz DMEM
        stz DMEM + 2
        stz DMEM + 4
        stz DMEM + 6
        cmp #$0003              ; (the lobby: no effects left over)
        bcs @same
        jsr dclear
@same:  lda have
        bne @dd
        lda #$0001              ; the first: what happened before is not played
        sta have
        lda D_SEQ
        sta DSEQ
        bra @r
@dd:    jsr ddeeds              ; (new deeds into the queue first)
@r:     jsr didle               ; nothing new to play: the HP shown as the server has it
        lda #$0000
        rol a
        sta DWASI
        beq @bz
        jsr dsync
@bz:    jsr drender
@re:    jmp rearm

; ddeeds: the new deeds, oldest first (A 16)
ddeeds: stz DSKIP
@again: lda #$FFFF
        sta PGN                 ; (the smallest new sequence number)
        sta PGV                 ;   (its deed)
        ldy #$0000
@k:     lda D_DEEDS,y
        beq @nk
        sec
        sbc DSEQ
        beq @nk
        bmi @nk
        lda D_DEEDS,y
        cmp PGN
        bcs @nk
        sta PGN
        sty PGV
@nk:    tya
        clc
        adc #16
        tay
        cpy #6 * 16
        bcc @k
        ldx PGV
        cpx #$FFFF
        bne @one
        rts
@one:   lda DSEQ                ; not the next one: deeds missed (more than a
        inc a                   ; packet holds): given up, the server's state
        cmp PGN
        beq @in
        jmp dskip
@in:    lda PGN
        sta DSEQ
        jsr dplay
        lda DSKIP
        beq @again
        rts

; dzero: the packet's copy cleared at the start (the hardware's RAM holds
; what it held): the lobby until the first packet comes, nothing else (A 16)
dzero:  ldx #$0000
@z:     stz PKT,x
        inx
        inx
        cpx #DPKTBYTES
        bcc @z
        rts

; dlpart: the battlefield in (loader, the screen off): BG2 on, so the lobby
; shows on its rock while the other parts come, and the gauges' colours
; (BG3 palettes 4-6; pboss puts them there in a fight, the duel has no boss
; part) (A 16)
dlpart: lda tmval
        ora #$0002
        sta tmval
        lda #.loword(dgpals)
        sta src
        lda #^dgpals
        sta bank
        ldx #24
        lda #16
        jsr cdma
        lda #$007E              ; (the parts' bank again)
        sta bank
        rts

; dclear: nothing playing, nothing waiting, nothing left of the last duel:
; no effect (none to load), the queue, the deed playing, the poses, hits,
; numbers, the name; the HP shown the server's (A 16)
dclear: stz DFXON
        stz qhead
        stz qtail
        stz DPEND
        stz DCURST
        stz DMSG
        lda #255
        sta DGAP
        lda #$00FF
        sta fxwant
        ldx #$0000
@p:     stz DPOSE,x
        stz DPOSK,x
        stz DHIT,x
        stz DJT,x
        stz DJH,x
        inx
        inx
        cpx #4
        bcc @p
        ldx #$0000
@n:     stz NUMS,x
        inx
        inx
        cpx #8 * 8
        bcc @n
        stz DHOLD
        lda #$0001
        sta DWASI
        rts

; dskip: a backlog the queue cannot hold, or deeds missed (a gap): what
; plays stops and nothing waits; the rest of this packet's deeds not played
; either; the HP shown the server's once all is idle (dpacket) (A 16)
dskip:  jsr dclear               ; (its name, numbers and poses gone too)
        lda #$0001
        sta DSKIP
        lda D_SEQ
        sta DSEQ
        rts

; dq20: DQ + A x 20 (A 0-11); dqinc: A + 1 round the ring (A 16)
dq20:   asl a
        asl a
        sta tmp
        asl a
        asl a
        clc
        adc tmp
        clc
        adc #DQ
        rts
dqinc:  inc a
        cmp #DQN
        bcc @x
        lda #$0000
@x:     rts

; dsync: the HP shown as the server has it (A 16)
dsync:  lda D_ME + DS_HP
        sta DSHP
        lda D_FOE + DS_HP
        sta DSHP + 2
        rts

; didle: carry set when nothing shows or waits: no effect, no cue waiting,
; no deed's impact to come, the queue empty (A 16)
didle:  lda DFXON
        ora DPEND
        ora DHOLD
        bne @n
        lda DCURST
        cmp #$0001
        beq @n
        lda qhead
        cmp qtail
        bne @n
        sec
        rts
@n:     clc
        rts

; dplay: deed X into the queue that shows them one at a time: one entry,
; a spell sent back with its bounce in it (A 16)
dplay:  stx DSRC
        lda D_DEEDS + 5,x
        and #$0002
        lsr a
        jmp dpush

; dpush: deed DSRC into the queue (A: 1 sent back); a full one (dskip):
; the backlog given up, the server's state shown (A 16)
dpush:  sta DPH
        lda qtail
        jsr dqinc
        cmp qhead
        bne @room
        jmp dskip               ; full (a long gap): what plays and waits given up
@room:  lda qtail
        jsr dq20
        tay
        ldx DSRC
        lda #8
        sta cnt
@c:     lda D_DEEDS,x
        sta $0000,y
        inx
        inx
        iny
        iny
        dec cnt
        bne @c
        lda DPH
        sta $0000,y             ; (its flags after the 16 bytes)
        lda qtail
        jsr dqinc
        sta qtail
        rts

; dnext: once the deed before is over (its effect, its cue): a sent-back
; spell's impact after its bounce; else the next deed, 20 frames after the
; one before unless 4 or more wait (A 16)
dnext:  lda DFXON
        ora DPEND
        bne @x
        lda DCURST
        cmp #$0001
        bne @q
        jmp dimpact
@q:     stz DCURST
        lda qhead
        cmp qtail
        beq @x
        lda qtail               ; (how many wait)
        sec
        sbc qhead
        bpl @n0
        clc
        adc #DQN
@n0:    cmp #4
        bcs @go
        lda DGAP
        cmp #20
        bcc @x
@go:    lda qhead
        jsr dq20
        tay
        ldx #$0000              ; (the deed playing: a copy)
@c:     lda $0000,y
        sta DCUR,x
        iny
        iny
        inx
        inx
        cpx #16
        bcc @c
        lda $0000,y
        sta tmp
        lda qhead
        jsr dqinc
        sta qhead
        stz DGAP
        lda DCUR + 3            ; a kind and sides the tables know
        and #$00FF
        cmp #DK_DISPEL + 1
        bcs @x
        lda tmp
        beq @imp
        lda #$0001              ; sent back: its bounce first, on the one who sent it
        sta DCURST
        lda DCUR + 4
        and #$0001
        asl a
        eor #$0002
        tay
        lda #DFX_BOUNCE
        jsr dfxset
        lda #$0002              ; ("Reflected" and its sound with its first frame)
        sta DPEND
@x:     rts
@imp:   jmp dimpact

; dimpact: the deed playing lands: its doer's pose, its effect on its
; target and, with the effect's first frame, its feedback (no effect: at
; once) (A 16)
dimpact:
        lda #$0002
        sta DCURST
        lda DCUR + 3
        and #$00FF
        sta dkind
        cmp #DK_KO
        beq @fb
        lda DCUR + 5            ; (a spell sent back: its caster is hit, no cast pose)
        and #$0002
        bne @nfx
        lda DCUR + 2            ; the doer: its pose for a while
        and #$0001
        asl a
        tax
        lda #$0003              ; a spell, an item, a defence
        ldy dkind
        cpy #DK_ATTACK
        bne @ps
        lda #$0002              ; a blow
@ps:    sta DPOSK,x
        lda #24
        sta DPOSE,x
@nfx:   lda dkind               ; its effect
        asl a
        tax
        lda dkfx,x
        cmp #$00FF
        beq @fb
        pha
        lda DCUR + 4
        and #$0001
        asl a
        tay
        pla
        jsr dfxset
        lda #$0001              ; (its feedback with its first frame)
        sta DPEND
        rts
@fb:    ldy #DCUR
        jmp dfeed

; dcue: a cue waiting for its effect: once the effect is in VRAM and about
; to show its first frame (before the numbers and the sound of this frame
; are made): the deed's feedback, or the bounce's "Reflected" and shimmer
; (A 16)
dcue:   lda DPEND
        beq @x
        lda DFXON
        beq @x
        lda fxwant
        cmp fxid
        bne @x
        lda DFXA
        bne @x
        lda DPEND
        stz DPEND
        cmp #$0001
        bne @b
        ldy #DCUR
        jmp dfeed
@b:     lda DCUR + 4            ; the bounce: on the other side; numbers there gone
        and #$0001
        asl a
        eor #$0002
        sta DENT
        jsr dnumgo
        jsr drefl
        jsr drender
        lda #SFX_SCAN
        jmp sfx
@x:     rts

; dfeed: deed Y's feedback: its number on its target (an older one there
; gone) and the HP shown there (down for a hit, up for an HP heal, within
; its most; a Tonic's MP leaves it), its hit, sound and name (or
; "Reflected") (A 16)
dfeed:  sty dptr
        lda $0003,y
        and #$00FF
        cmp #DK_DISPEL + 1
        bcc @k
        rts
@k:     sta dkind
        lda $0004,y
        and #$0001
        asl a
        sta DENT
        lda $0006,y
        sta damt
        lda $0005,y             ; the number's colour: healing, critical
        and #$00FF
        sta tmp
        stz dflag
        and #$0008
        beq @h0
        lda #$0004
        sta dflag
@h0:    lda tmp
        and #$0001
        tsb dflag
        jsr dnumgo              ; (an older number on that hero gone: this deed is now)
        lda dkind
        cmp #DK_KO
        bne @nk
        ldy DENT                ; knocked out: its HP shown 0, a while before the results
        lda #$0000
        sta DSHP,y
        lda #48
        sta DHOLD
        lda #SFX_KO
        jsr sfx
        jmp drender
@nk:    ldy DENT
        lda damt
        bne @amt
        jmp @snd
@amt:   lda dkind               ; a Tonic: MP, the HP shown as it is
        cmp #DK_TONIC
        beq @num
        lda dflag
        and #$0004
        bne @heal
        lda #16                 ; a hit: its pose, the HP shown down
        sta DHIT,y
        lda DSHP,y
        sec
        sbc damt
        bcs @hp
        lda #$0000
@hp:    sta DSHP,y
        bra @num
@heal:  lda DSHP,y              ; a heal: up, within its most
        clc
        adc damt
        sta tmp
        ldx dside,y
        lda $0000 + DS_HPM,x
        cmp tmp
        bcc @cl
        lda tmp
@cl:    sta DSHP,y
@num:   lda dhx,y
        clc
        adc #8
        sta ex
        lda dhy,y
        sta ey
        jsr addnum
@snd:   lda dkind               ; its sound
        asl a
        tax
        lda dsfx,x
        beq @msg
        jsr sfx
@msg:   ldy dptr                ; its name for the top window (sent back, no effect: so)
        lda $0005,y
        and #$0002
        beq @nf
        jsr drefl
        jmp drender
@nf:    lda $0005,y
        and #DF_NONE
        beq @nm
        ldy #.loword(s_noeff)
        jsr dname
        jmp drender
@nm:    ldx #$0000
@c:     lda $0008,y
        sta DNAME,x
        iny
        iny
        inx
        inx
        cpx #8
        bcc @c
        lda #$2020
        sta DNAME + 8
        lda #60
        sta DMSG
        jmp drender
@x:     rts

; dnumgo: the numbers over hero DENT / 2 gone (A 16)
dnumgo: ldy DENT
        lda dhx,y
        clc
        adc #8
        sta tmp
        ldx #$0000
@on:    lda NUMS,x
        cmp tmp
        bne @oo
        stz NUMS + 6,x
@oo:    txa
        clc
        adc #8
        tax
        cpx #8 * 8
        bcc @on
        rts

; drefl: "Reflected" for the top window; dname: the 10 characters at Y
; (A 16)
drefl:  ldy #.loword(s_rflctd)
dname:  ldx #$0000
@rf:    lda $0000,y
        sta DNAME,x
        iny
        iny
        inx
        inx
        cpx #10
        bcc @rf
        lda #60
        sta DMSG
        rts

; dfxset: effect A at side Y / 2's hero, from its start (A 16)
dfxset: sta fxwant
        lda dhx,y
        sta DFXX
        lda dhy,y
        sta DFXY
        lda dfxfl,y
        sta DFXFL
        lda fxwant              ; the guard: in front of its own hero (turned the
        cmp #9                  ; other way from what hits); the slash: its arc
        beq @t                  ; the blow's way (the user 2026-11-28: "bågen
        cmp #0                  ; som visar slaget ... åt fel håll")
        bne @f
@t:     lda DFXFL
        eor #$0040
        sta DFXFL
@f:     stz DFXA
        lda #$0001
        sta DFXON
        rts

; the deeds' effects (dk*): slash, fire, blizzard, thunder, heal (Cure,
; Potion, Tonic), guard, reflect, protect, shell; none for a KO; then Holy
; holy, Drain the bounce, Poison, Slow and Silence the cast flash, Haste
; and Regen heal, Dispel the bounce
dkfx:   .word $00FF, 0, 1, 2, 3, 4, 4, 4, 9, 6, 7, 8, $00FF
        .word 5, DFX_BOUNCE, 11, 11, 11, 4, 4, DFX_BOUNCE
dfxfl:  .word $0040, $0000

dsfx:   .word 0, SFX_SLASH, SFX_FIRE, SFX_ICE, SFX_THUNDER, SFX_HEAL, SFX_POTION, SFX_TONIC
        .word SFX_GUARD, SFX_SCAN, SFX_GUARD, SFX_SCAN, SFX_KO
        .word SFX_LIFE, SFX_DISSOLVE, SFX_HEX, SFX_HEX, SFX_HEX, SFX_TONIC, SFX_HEAL, SFX_BREAK
dside:  .word D_ME, D_FOE       ; me, the other: their blocks, sprites, attributes
dhx:    .word DMEX, DFOEX
dhy:    .word DMEY, DFOEY
dha:    .word $0030, $0072      ; (the other: palette 1, turned to face me)

; dtick: the poses', hits' and the name's frames run out (the top window
; drawn again when the name goes) (A 16)
; dleap: a blow's leap (the user 2026-11-28: "när man kör attack så borde
; gubben hoppa fram och attackera i en liten båge, inte med magi dock"):
; with its swing (the server's 0.5 s, the other sees "attacks") the hero
; leaps to the other in an arc, stays there until its blow has played (or
; a while when none comes), then leaps back; a blow that plays before the
; leap is out catches up (A 16)
dleap:  ldx #$0000
@l:     lda dside,x
        tay
        lda $0000 + DS_FLAGS,y
        and #F_SWING
        beq @ns
        lda #20                 ; swinging: out
        sta DJH,x
        lda DJT,x
        cmp #LEAP
        bcs @nx
        inc a
        sta DJT,x
        bra @nx
@ns:    lda DPOSE,x             ; its blow playing: there
        beq @nb
        lda DPOSK,x
        cmp #$0002
        bne @nb
        stz DJH,x
        lda DJT,x
        clc
        adc #4
        cmp #LEAP
        bcc @c
        lda #LEAP
@c:     sta DJT,x
        bra @nx
@nb:    lda DJH,x               ; the swing over: a while for its blow
        beq @bk
        dec DJH,x
        bra @nx
@bk:    lda DJT,x               ; back, a little quicker
        beq @nx
        dec a
        beq @b0
        dec a
@b0:    sta DJT,x
@nx:    inx
        inx
        cpx #4
        bcc @l
        rts

; the leap's path by its step: toward the other (eased), down or up to its
; height, the arc
leapx:   .word 0, 0, 2, 4, 7, 10, 14, 19, 24, 29, 35, 40, 46, 52, 57, 63, 68, 73, 78, 82, 85, 88, 90, 92, 92
leapdy:  .word 0, 0, 1, 1, 1, 2, 2, 2, 3, 3, 3, 4, 4, 4, 5, 5, 5, 6, 6, 6, 7, 7, 7, 8, 8
leaparc: .word 0, 2, 4, 6, 8, 9, 10, 12, 12, 13, 14, 14, 14, 14, 14, 13, 12, 12, 10, 9, 8, 6, 4, 2, 0

dtick:  jsr dleap                ; a blow's leap: out with the swing, back after its blow
        jsr dnext                ; the next deed once the one before is over
        jsr dcue                ; a cue with its effect's first frame
        lda DGAP
        cmp #255
        bcs @g
        inc DGAP
@g:     jsr didle               ; all shown now: the server's HP, a KO, the results;
        lda #$0000              ; busy again: the fight's windows
        rol a
        cmp DWASI
        beq @w
        sta DWASI
        cmp #$0001
        bne @rd
        jsr dsync
@rd:    jsr drender
@w:     lda DHOLD
        beq @w0
        dec DHOLD
@w0:    ldx #$0000
@l:     lda DPOSE,x
        beq @p
        dec DPOSE,x
@p:     lda DHIT,x
        beq @h
        dec DHIT,x
@h:     inx
        inx
        cpx #4
        bcc @l
        lda DMSG
        beq @x
        dec DMSG
        bne @x
        jmp drender
@x:     rts

; dinput: the lobby: Up and Down, A challenges the one picked (or accepts
; the challenge to me), B declines (or takes mine back); the duel: the
; commands for a full bar; over: A to the lobby (A 16)
dinput: lda D_STATE
        and #$00FF
        cmp #$0004
        bne @n4
        jmp dmenu
@n4:    cmp #$0005
        bne @n5
        lda DWASI               ; (once the last deeds have played)
        beq @ov0
        lda newb
        and #$0080
        bne @ov
@ov0:   rts
@ov:    lda #$2F9A
        jmp dsend
@n5:    cmp #$0003
        bne @lb
        rts
@lb:    lda newb                ; the lobby
        and #$0800
        beq @dn
        lda DSEL
        beq @x
        dec DSEL
        jmp rcursor
@dn:    lda newb
        and #$0400
        beq @a
        lda DSEL
        inc a
        cmp DLOBN
        bcs @x
        sta DSEL
        jmp rcursor
@a:     lda newb
        and #$0080
        beq @b
        lda D_STATE
        and #$00FF
        cmp #$0002
        bne @ch
        lda #$2F98              ; yes
        jmp dsend
@ch:    lda DSEL                ; a challenge to the one picked
        asl a
        asl a
        asl a
        asl a
        tax
        lda D_LOBBY,x
        and #$0005              ; (there, not in a duel)
        cmp #$0001
        bne @no
        lda D_LOBBY + 1,x
        and #$00FF
        clc
        adc #$2FA0
        jmp dsend
@b:     lda newb
        and #$8000
        beq @x
        lda D_STATE
        and #$00FF
        beq @x
        lda #$2F99              ; no, or mine back
        jmp dsend
@no:    jmp nope
@x:     rts

dsend:  jsr sendch
        jmp rconfirm

; dmenu: the duel's commands as panels (the user 2026-11-28: "switcha
; paneler i under kategorier på nått sätt så det inte blir så plottrigt,
; men det ska ändå gå snabbt så man hinner med i pvpn"): the categories
; Attack, Magic, Items and Defend on the left, the commands of the one
; picked beside them. Up and Down move (round); A or Right opens a category
; (Attack: A sends it); A sends a command; B or Left goes back. Each
; category keeps its last pick, and picking goes on while the bar fills: A
; sends once it is full (A 16)
dmenu:  lda newb
        and #$0800              ; Up
        beq @dn
        lda #$FFFF
        bra @mv
@dn:    lda newb
        and #$0400              ; Down
        beq @rt
        lda #$0001
@mv:    sta tmp2
        lda DLEV
        bne @ms
        lda DCAT
        clc
        adc tmp2
        and #$0003
        sta DCAT
        jmp rcursor
@ms:    jsr dsubn
        sta cnt
        lda DSUB
        clc
        adc tmp2
        bpl @m1
        lda cnt
        dec a
        bra @m2
@m1:    cmp cnt
        bcc @m2
        lda #$0000
@m2:    sta DSUB
        jmp rcursor
@rt:    lda DLEV
        bne @in
        lda newb
        and #$0180              ; A or Right: the category
        beq @x
        lda DCAT
        bne @open
        lda newb                ; Attack: A sends it
        and #$0080
        beq @x
        lda #$0000
        bra @send
@open:  lda #$0001
        sta DLEV
        lda DCAT
        asl a
        tax
        lda DMEM,x
        sta DSUB
        jmp rconfirm
@in:    lda newb
        and #$8200              ; B or Left: back
        beq @a
        stz DLEV
        jmp rcancel
@a:     lda newb
        and #$0080
        beq @x
        jsr dpick
@send:  sta tmp3                ; (the command)
        jsr dready
        bcc @no
        lda tmp3
        jsr dcan
        bcc @no
        lda DLEV                ; sent: its pick kept, the categories again
        beq @s0
        lda DCAT
        asl a
        tax
        lda DSUB
        sta DMEM,x
@s0:    stz DLEV
        lda tmp3
        clc
        adc #$2F80
        jmp dsend
@no:    jmp nope
@x:     rts

; dsubn: the commands in category DCAT (Magic: the spells worn, one at
; least); dpick: the one at DSUB (A 16)
dsubn:  lda DCAT
        cmp #$0001
        bne @c
        ldx #$0000
@w:     lda D_SPELL,x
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
@c:     asl a
        tax
        lda dcatn,x
        rts
dpick:  lda DCAT
        asl a
        asl a
        clc
        adc DSUB
        asl a
        tax
        lda dcmds,x
        rts

dcatn:  .word 1, 4, 2, 4
dcmds:  .word 0, 0, 0, 0,  11, 12, 13, 14,  5, 6, 0, 0,  7, 8, 9, 10
dcatt:  .word .loword(s_attack), .loword(s_magic), .loword(s_items), .loword(s_defend)

; dready: carry set when my bar is full and nothing of mine on its way (A 16)
dready: lda D_STATE
        and #$00FF
        cmp #$0004
        bne @n
        lda D_ME + DS_BAR
        and #$00FF
        cmp #$00FF
        bne @n
        lda D_ME + DS_FLAGS
        and #F_CAST | F_SWING
        bne @n
        sec
        rts
@n:     clc
        rts

; dcan: carry set when command A can go: its MP (a spell: one there, for
; a duel, not silenced), a potion or tonic left (A 16)
dcan:   tax
        cpx #5
        bne @t
        lda D_ME + DS_POT
        and #$00FF
        bne @y
@n:     clc
        rts
@t:     cpx #6
        bne @m
        lda D_ME + DS_TON
        and #$00FF
        bne @y
        clc
        rts
@m:     cpx #DC_SLOT
        bcc @mp
        lda D_ME + DS_HEX
        and #$0004
        bne @n
@mp:    txa
        jsr dmpof
        cmp #$00FF
        beq @n
        sta tmp
        lda D_ME + DS_MP
        cmp tmp
        rts                     ; (carry set: MP >= its cost)
@y:     sec
        rts

; dmpof: command A's MP (255: a place with none, or not for a duel) (A 16)
dmpof:  tax
        cpx #DC_SLOT
        bcc @c
        lda D_SPMP - DC_SLOT,x
        bra @b
@c:     lda D_COST,x
@b:     and #$00FF
        rts

; dcmdnm: A = the name of command A (a place's spell, a new spell on its
; way: sptxt) (A 16)
dcmdnm: cmp #DC_SPELL
        bcs @sp
        cmp #DC_SLOT
        bcc @c
        tax
        lda D_SPELL - DC_SLOT,x
        and #$00FF
        bra @k
@sp:    sbc #DC_SPELL           ; (carry set)
@k:     cmp #SPELLS
        bcs @no
        asl a
        tax
        lda sptxt,x
        rts
@c:     asl a
        tax
        lda dcmdtx,x
        rts
@no:    lda #.loword(s_nil)
        rts

; dpal: the two heroes' palettes in their colours (HPALW 0 and 1; dark
; when knocked out) (A 16)
dpal:   stz tmp3
@l:     ldx tmp3
        lda dside,x
        tay
        lda $0000 + DS_HERO,y   ; hero * 4 + look
        and #$0003
        asl a
        asl a
        sta tmp2
        lda $0000 + DS_HERO,y
        lsr a
        lsr a
        and #$0003
        ora tmp2
        asl a
        asl a
        asl a
        asl a
        asl a
        tax                     ; (LOOKS' offset)
        lda $0000 + DS_FLAGS,y
        and #F_KO
        sta tmp
        lda DWASI               ; (dark once all before it has shown, or its HP shown is 0)
        bne @ko
        ldy tmp3                ; (X: LOOKS' place; Y is set again below)
        lda DSHP,y
        beq @ko
        stz tmp
@ko:
        lda tmp3
        asl a
        asl a
        asl a
        asl a
        tay                     ; (HPALW's: the side * 32)
        lda #16
        sta cnt
        lda tmp
        bne @k
@c:     lda f:LOOKS,x           ; as it is
        sta HPALW,y
        inx
        inx
        iny
        iny
        dec cnt
        bne @c
        bra @nx
@k:     lda f:LOOKS,x           ; knocked out: dark
        lsr a
        and #$3DEF
        sta HPALW,y
        inx
        inx
        iny
        iny
        dec cnt
        bne @k
@nx:
        lda tmp3
        inc a
        inc a
        sta tmp3
        cmp #4
        bcc @l
        rts

; doam: the duel's sprites: the numbers, the hand, the two heroes (A 16)
doam:   stz oami
        ldx #$0000
@h:     stz OAMB + 512,x
        inx
        inx
        cpx #32
        bne @h
        jsr onums
        jsr dhand
        jsr dfxdraw
        jsr dheroes
        jmp oamend

; dfxdraw: the effect's frame now (4 screen frames each), then none (A 16)
dfxdraw: lda DFXON
        beq @x
        lda fxwant
        cmp fxid
        bne @x
        lda DFXA
        lsr a
        lsr a
        cmp fxn
        bcc @d
        stz DFXON               ; over (dnext: the next deed)
@x:     rts
@d:     inc DFXA                ; (its age: frame 0 shown from age 0, 4 each; its cue: dcue)
        sta tmp                 ; frame f at T_FX + (f / 4) * 64 + (f % 4) * 4
        and #$0003
        asl a
        asl a
        sta mfr
        lda tmp
        and #$FFFC
        asl a
        asl a
        asl a
        asl a
        clc
        adc mfr
        clc
        adc #T_FX
        sta ot
        lda DFXX
        sta ox
        lda DFXY
        sta oy
        lda DFXFL
        ora #$003E              ; priority 3, palette 7
        sta oa
        lda #$0001
        sta os
        jmp obj

; dhand: the hand on the lobby's pick, or on the command picked when my
; bar is full (A 16)
dhand:  lda #T_HAND
        sta ot
        lda #$0038
        sta oa
        lda fcount
        lsr a
        lsr a
        lsr a
        and #$0001
        sta tmp2
        lda D_STATE
        and #$00FF
        cmp #$0003
        bcs @f
        lda DLOBN               ; the lobby
        beq @x
        lda DSEL
        clc
        adc #9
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
@f:     lda D_STATE             ; the panels: on a category, or on a command
        and #$00FF
        cmp #$0004
        bne @x
        jsr dready              ; (it bobs once the bar is full)
        bcs @bob
        stz tmp2
@bob:   lda DCAT
        ldx #DMCAT * 8 - 16
        ldy DLEV
        beq @c
        lda DSUB
        ldx #DMCMD * 8 - 16
@c:     clc
        adc #DMROW
        asl a
        asl a
        asl a
        sec
        sbc #4
        sta oy
        txa
        clc
        adc tmp2
        sta ox
        jmp o16
@x:     rts

; dheroes: the two heroes: knocked out, a deed's pose, casting, winding up a
; blow, hit; the other turned to face me (A 16)
dheroes:
        stz tmp3
@l:     ldx tmp3
        lda dside,x
        tay
        lda $0000,y
        and #$00FF
        bne @t
        jmp @n
@t:     lda $0000 + DS_HERO,y
        and #$0003
        sta tmp2
        lda $0000 + DS_FLAGS,y
        and #$00FF
        sta PGN
        stz tmp
        lda dhy,x
        sta oy
        lda dhx,x
        sta ox
        lda DJT,x               ; on a blow's leap: toward the other, in an arc
        beq @nl
        phy
        asl a
        tay
        lda leapx,y
        cpx #$0000              ; (me: to the left)
        bne @lx
        eor #$FFFF
        inc a
@lx:    clc
        adc ox
        sta ox
        lda leapdy,y            ; (me down to the other's height, the other up)
        cpx #$0000
        beq @ly
        eor #$FFFF
        inc a
@ly:    clc
        adc oy
        sec
        sbc leaparc,y
        sta oy
        ply
@nl:    lda PGN
        and #F_KO
        beq @nk
        lda DWASI               ; (once all before it has shown, or its HP shown is 0)
        bne @ko
        lda DSHP,x
        bne @nk
@ko:
        lda #$0004              ; knocked out: hurt, lower
        sta tmp
        lda oy
        clc
        adc #3
        sta oy
        bra @tile
@nk:    lda DPOSE,x
        beq @nd
        lda DPOSK,x
        sta tmp
        bra @hz
@nd:    lda PGN
        and #F_CAST
        beq @ns
        lda #$0003
        sta tmp
        bra @hz
@ns:    lda PGN
        and #F_SWING
        bne @st
        lda DJT,x               ; (in the air, back: a step)
        beq @hz
@st:    lda #$0001
        sta tmp
@hz:    lda DHIT,x
        beq @tile
        lda #$0004
        sta tmp
        lda DHIT,x
        and #$0002
        beq @tile
        inc ox
        inc ox
@tile:  lda tmp2                ; i = hero * 5 + pose at (i / 4) * 64 + (i % 4) * 4
        asl a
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
        ldx tmp3
        lda dha,x
        sta oa
        lda #$0001
        sta os
        jsr obj
@n:     lda tmp3
        inc a
        inc a
        sta tmp3
        cmp #4
        bcs @x
        jmp @l
@x:     rts

; drender: the lobby's page, or the duel's windows, or its results (A 16)
drender:
        lda D_STATE
        and #$00FF
        cmp #$0003
        bcs @fight
        lda #$0001
        sta PGMODE
        jmp dlobby
@fight: stz PGMODE
        lda FULLUP              ; the lobby just left: its rows cleared once
        beq @nf
        jsr clrall
        jsr starfill
@nf:    jsr clrmap
        stz tcnt
        stz MQON
        lda DMSG                ; the top window: a deed's name, or the line
        beq @ln
        ldx #$0000
@dn:    lda DNAME,x
        sta LINEBUF,x
        inx
        inx
        cpx #10
        bcc @dn
        lda #.loword(LINEBUF)
        sta ptr
        lda #10
        jsr topwin
        bra @bot
@ln:    lda D_STATE             ; over, the last deeds still to play: no line yet
        and #$00FF
        cmp #$0005
        bne @ln0
        lda DWASI
        bne @ln0
        jmp @bot
@ln0:   ldx #$0000
@lc:    lda D_LINE,x
        sta LINEBUF,x
        inx
        inx
        cpx #48
        bcc @lc
        lda #.loword(LINEBUF)
        sta ptr
        lda #48
        jsr topwin
@bot:   lda D_STATE
        and #$00FF
        cmp #$0005
        bne @w
        lda DWASI               ; (the results once the last deeds have shown)
        beq @w
        jsr dresults
        jmp topsync
@w:     jsr dwins
        jmp topsync

; dlobby: the arena's lobby, a page of its own: the title, the server's
; line, the players here (level, power, rating; yellow: challenges me,
; grey: in a duel, red: I challenge them), the buttons (A 16)
dlobby: jsr clrall
        stz tcnt
        stz MQON
        lda #$0001
        sta FULLUP
        ldx #$0000
@w:     lda dlwin + 2,x
        sta cnt
        lda dlwin + 4,x
        sta rows
        phx
        lda dlwin + 6,x
        tay
        lda dlwin,x
        jsr box
        plx
        txa
        clc
        adc #8
        tax
        cpx #4 * 8
        bne @w
        lda #PY
        sta pal
        lda #2
        ldy #1
        jsr mxy
        ldy #.loword(s_arena)
        jsr text
        lda #PW                 ; the server's line
        sta pal
        lda #.loword(D_LINE)
        sta ptr
        lda #28
        sta cnt
        lda #2
        ldy #4
        jsr mxy
        jsr ptext
        lda #PG                 ; the heads
        sta pal
        ldx #$0000
@hd:    stx DENT
        lda dlhead + 2,x        ; its row, its column
        tay
        lda dlhead,x
        jsr mxy
        stx PGV
        ldx DENT
        ldy dlhead + 4,x        ; its words
        ldx PGV
        jsr text
        lda DENT
        clc
        adc #6
        tax
        cpx #4 * 6
        bcc @hd
        stz DLOBN               ; the players
        stz tmp2
@p:     lda tmp2
        asl a
        asl a
        asl a
        asl a
        tax
        lda D_LOBBY,x
        and #$00FF
        bne @pt
        jmp @pn
@pt:    sta PGN
        inc DLOBN
        lda #PW
        sta pal
        lda PGN
        and #$0004
        beq @c1
        lda #PG
        sta pal
@c1:    lda PGN
        and #$0008
        beq @c2
        lda #PR
        sta pal
@c2:    lda PGN
        and #$0002
        beq @c3
        lda #PY
        sta pal
@c3:    lda tmp2
        clc
        adc #9
        sta row
        stx DENT
        txa
        clc
        adc #.loword(D_LOBBY) + 8
        sta ptr
        lda #8
        sta cnt
        lda #3
        ldy row
        jsr mxy
        jsr ptext
        ldx DENT                ; level, power, rating
        lda D_LOBBY + 2,x
        and #$00FF
        ldy #14
        jsr dnumat
        ldx DENT
        lda D_LOBBY + 6,x
        ldy #21
        jsr dnumat
        ldx DENT
        lda D_LOBBY + 4,x
        ldy #29
        jsr dnumat
@pn:    inc tmp2
        lda tmp2
        cmp #6
        bcs @pe
        jmp @p
@pe:    lda DLOBN
        bne @hl
        lda #PG
        sta pal
        lda #3
        ldy #9
        jsr mxy
        ldy #.loword(s_nobody)
        lda have                ; no packet yet: not "nobody", the arena is
        bne @nb                 ; still being entered
        ldy #.loword(s_dwait)
@nb:    jsr text
@hl:    lda DSEL                ; (the pick within the list)
        cmp DLOBN
        bcc @hs
        stz DSEL
@hs:    lda D_STATE             ; the buttons
        and #$00FF
        asl a
        tax
        lda dlhint,x
        tay
        lda #PY
        sta pal
        phy
        lda #2
        ldy #22
        jsr mxy
        ply
        jsr text
        lda #PG
        sta pal
        lda #2
        ldy #24
        jsr mxy
        ldy #.loword(s_dleave)
        jsr text
        jmp topsync

; dnumat: A as a number, its last digit at column Y of row (A 16)
dnumat: pha
        tya
        ldy row
        jsr mxy
        pla
        jmp putnum

dlwin:  .word 0, 32, 3, 0       ; the title
        .word 0, 32, 3, 3       ; the server's line
        .word 0, 32, 14, 6      ; the players
        .word 0, 32, 8, 20      ; the buttons
dlhead: .word 3, 7, .loword(s_player)
        .word 13, 7, .loword(s_lv)
        .word 16, 7, .loword(s_power)
        .word 24, 7, .loword(s_rating)
dlhint: .word .loword(s_dch), .loword(s_dback), .loword(s_dans)

; dwins: the duel's windows: the other on the left (name, HP and its bar,
; "casts" or "attacks" with its progress, its shields), me on the right
; (name, HP, MP, my bar) and the commands (yellow: a shield on; grey: not
; now, or not enough) (A 16)
dwins:  lda #12                 ; the other's window (columns 0-11), mine (12-31)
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
        lda #PW                 ; the other (all from column 1): its name
        sta pal
        lda #.loword(D_FOE + DS_NAME)
        sta ptr
        lda #9
        sta cnt
        lda #DLCOL
        ldy #19
        jsr mxy
        jsr ptext
        lda DSHP + 2            ; its HP (as shown), red
        ldx D_FOE + DS_HPM
        ldy #20
        jsr dgauge
        lda #DMROW              ; (what it does and its shields below, from the menu's row)
        sta row
        lda D_FOE + DS_FLAGS    ; its bar, or what it is about: casts (yellow) or a blow (red) and how far
        and #F_CAST | F_SWING
        bne @do
        lda D_FOE + DS_BAR
        and #$00FF
        ldx #DGTIME
        bra @br
@do:    ldy #.loword(s_casts)
        lda #PY
        sta pal
        lda D_FOE + DS_FLAGS
        and #F_CAST
        bne @cs
        ldy #.loword(s_attacks)
        lda #PR
        sta pal
@cs:    phy
        lda #DLCOL
        ldy row
        jsr mxy
        ply
        jsr text
        inc row
        lda D_FOE + DS_CASTP
        and #$00FF
        ldx #DGCAST
@br:    stx pal
        ldx #10                 ; (10 tiles: 78 pixels)
        stx cnt
        ldx #78
        jsr dmul
        xba
        and #$00FF
        sta tmp3
        lda #DLCOL
        ldy #21
        jsr mxy
        jsr dgbar
        lda #DLCOL              ; the spells on it, two a row
        sta tmp3
        lda #2
        sta cnt
        lda #27
        sta rows
        lda D_FOE + DS_HEX
        and #$00FF
        jsr dtags
        lda D_FOE + DS_FLAGS    ; its shields on, by name, one a row
        and #$00FF
        sta PGN
        ldx #$0000
@sl:    lda dshb,x
        and PGN
        beq @sn
        lda row
        cmp #27
        bcs @sn
        phx
        lda #PY
        sta pal
        lda #DLCOL
        ldy row
        jsr mxy
        lda 1,s
        tay
        lda dsht,y
        tay
        jsr text
        inc row
        plx
@sn:    inx
        inx
        cpx #8
        bcc @sl
        lda #PW                 ; me (columns 15 and 24): my name, HP and MP, my bar
        sta pal
        lda #.loword(D_ME + DS_NAME)
        sta ptr
        lda #9
        sta cnt
        lda #DMCAT
        ldy #19
        jsr mxy
        jsr ptext
        lda #PG
        sta pal
        lda #DMCMD
        ldy #19
        jsr mxy
        ldy #.loword(s_hp)
        jsr text
        lda #DMCMD
        ldy #20
        jsr mxy
        ldy #.loword(s_mpx)
        jsr text
        lda #PW
        sta pal
        lda #30
        ldy #19
        jsr mxy
        lda DSHP
        jsr putnum
        lda #30
        ldy #20
        jsr mxy
        lda D_ME + DS_MP
        jsr putnum
        lda D_ME + DS_BAR       ; my bar: 7 tiles (54 pixels) under my name
        and #$00FF
        ldx #54
        jsr dmul
        xba
        and #$00FF
        sta tmp3
        lda #DGTIME
        sta pal
        lda #7
        sta cnt
        lda #DMCAT
        ldy #20
        jsr mxy
        jsr dgbar
        lda D_ME + DS_FLAGS     ; below: my spell on its way (its name), or the spells on me
        and #F_CAST
        beq @mh
        lda #PY
        sta pal
        lda #DMCAT
        ldy #21
        jsr mxy
        ldy #.loword(s_casts)
        jsr text
        inx
        inx
        phx
        lda D_ME + DS_CMD
        and #$00FF
        jsr dcmdnm
        tay
        plx
        jsr text
        bra @mc
@mh:    lda #DMCAT
        sta tmp3
        lda #21
        sta row
        lda #22
        sta rows
        lda #4
        sta cnt
        lda D_ME + DS_HEX
        and #$00FF
        jsr dtags
@mc:    stz tmp2                ; the categories: the one open yellow, the others grey then
@ct:    lda #PW
        sta pal
        lda DLEV
        beq @c0
        lda #PG
        sta pal
        lda tmp2
        cmp DCAT
        bne @c1
        lda #PY
        sta pal
        bra @c1
@c0:    lda tmp2                ; (Magic, silenced: grey)
        cmp #$0001
        bne @c1
        lda D_ME + DS_HEX
        and #$0004
        beq @c1
        lda #PG
        sta pal
@c1:    lda tmp2                ; (its name first: mxy leaves the place in X)
        asl a
        tax
        lda dcatt,x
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
        lda DCAT                ; the commands of the one under the hand (none for Attack)
        bne @c2
        rts
@c2:    stz tmp2
@cm:    lda DSUB
        pha
        lda tmp2
        sta DSUB
        jsr dpick
        sta tmp3
        pla
        sta DSUB
        lda #PG                 ; grey: closed, or not enough MP or none left
        sta pal
        lda DLEV
        beq @cg
        lda tmp3
        jsr dcan
        bcc @cg
        lda #PW
        sta pal
@cg:    lda tmp3                ; a shield of mine on: yellow
        cmp #DC_SLOT
        bcs @cn
        asl a
        tax
        lda dcmdsh,x
        and D_ME + DS_FLAGS
        and #$00FF
        beq @cn
        lda #PY
        sta pal
@cn:    lda tmp3                ; (its name first: mxy leaves the place in X)
        jsr dcmdnm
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
        jsr dsubn
        cmp tmp2
        beq @hn
        bcs @cm
@hn:    lda DLEV                ; the bottom line: the pick's MP, or how many are left
        beq @x
        jsr dpick
        cmp #5
        beq @it
        cmp #6
        beq @it
        cmp #7                  ; (Guard: no MP)
        beq @x
        jsr dmpof
        cmp #$00FF              ; (a spell not for a duel: none)
        beq @x
        jmp mpline
@it:    ldx #D_ME + DS_POT
        cmp #5
        beq @i0
        ldx #D_ME + DS_TON
@i0:    lda $0000,x
        and #$00FF
        ldy #.loword(s_dleft)
        jmp nline
@x:     rts

DMROW   = 22                    ; the panels' first row (a row free above them)
DMCAT   = 15                    ;   the categories' column, my name's and my bar's
DMCMD   = 24                    ;   the commands', HP's and MP's
DLCOL   = 1                     ; the other's column: its name, bars, what it does, shields
DGHP    = PR                    ; the gauges' palettes: as the boss fight's (their light rows: bg3pal),
DGTIME  = PY                    ;   a cast's or a blow's the duel's own (BG3 6: dgpals)
DGCAST  = PRI | $1800

dshb:   .word F_GUARD, F_REFLECT, F_PROTECT, F_SHELL
dsht:   .word .loword(s_guard), .loword(s_reflect), .loword(s_protect), .loword(s_shell)
dcmdtx: .word .loword(s_attack), .loword(s_fire), .loword(s_ice), .loword(s_bolt), .loword(s_cure), .loword(s_potion)
        .word .loword(s_tonic), .loword(s_guard), .loword(s_reflect), .loword(s_protect), .loword(s_shell)
dcmdsh: .word 0, 0, 0, 0, 0, 0, 0, F_GUARD, F_REFLECT, F_PROTECT, F_SHELL
s_defend: .byte "Defend", 0
s_dleft:  .byte "left", 0

; dgpals: the gauges' colours: none, the fill, the dark track, the fill's
; light row; HP red, the bar gold, a cast or a blow pale blue
dgpals: .word $0000, $14BC, $1043, $425F
        .word $0000, $0EDF, $1043, $4BDF
        .word $0000, $7F56, $1043, $7FFF

; dgauge: HP A of its most X as the other's gauge (10 tiles, 78 pixels) at
; row Y: HP x 78 / its most (both halved till the most fits a byte) (A 16)
dgauge: sta PGN
        stx PGV
        phy
@h:     lda PGV
        cmp #256
        bcc @f
        lsr PGV
        lsr PGN
        bra @h
@f:     stz tmp3
        lda PGV
        beq @g                  ; (no most: empty)
        lda PGN
        ldx #78
        jsr dmul
        sta tmp
        lda PGV
        jsr udiv
        cmp #79
        bcc @s
        lda #78
@s:     sta tmp3
@g:     lda #DGHP
        sta pal
        lda #10
        sta cnt
        ply
        lda #DLCOL
        jsr mxy
        jmp dgbar

; dmul: A x X (each 0-255) by the SNES's multiplier (A 16)
dmul:   A8
        sta $4202
        txa
        sta $4203
        nop
        nop
        nop
        nop
        A16
        lda $4216
        rts

; dgbar: a gauge of cnt tiles (2 at least) at MAP place X, tmp3 of it full
; (pixels), in palette pal: its left end (7 pixels), the middle (8 each),
; its right end (7); its left end on the column's first pixel, under the
; text (A 16)
dgbar:  lda tmp3
        cmp #7
        bcc @l
        lda #7
@l:     sta tmp
        clc
        adc #GL2
        ora pal
        sta f:MAP,x
        inx
        inx
        lda tmp3
        sec
        sbc tmp
        sta tmp3
        lda cnt
        sec
        sbc #2
        sta cnt
        beq @r
@m:     lda tmp3
        cmp #8
        bcc @m1
        lda #8
@m1:    sta tmp
        clc
        adc #GB2
        ora pal
        sta f:MAP,x
        inx
        inx
        lda tmp3
        sec
        sbc tmp
        sta tmp3
        dec cnt
        bne @m
@r:     lda tmp3
        cmp #7
        bcc @r1
        lda #7
@r1:    clc
        adc #GR2
        ora pal
        sta f:MAP,x
        rts

; dresults: the duel over: won, lost or a draw, its time; the rating and
; its change; the shards won; A to the lobby (A 16)
dresults:
        lda #32
        sta cnt
        lda #10
        sta rows
        lda #0
        ldy #18
        jsr box
        lda D_RES
        and #$0003
        asl a
        tax
        lda dresp,x
        sta pal
        ldy dres,x
        phy
        lda #2
        ldy #19
        jsr mxy
        ply
        jsr text
        lda #PG                 ; its time
        sta pal
        lda #21
        ldy #19
        jsr mxy
        ldy #.loword(s_time)
        jsr text
        lda #PW
        sta pal
        lda D_TIME
        sta tmp
        lda #60
        jsr udiv
        sta PGV
        lda #10
        jsr udiv
        pha
        lda tmp
        sta PGN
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
        lda #PG                 ; the rating, its change
        sta pal
        lda #2
        ldy #21
        jsr mxy
        ldy #.loword(s_rating)
        jsr text
        lda #PW
        sta pal
        inx
        inx
        lda D_RATING
        jsr numl
        inx
        inx
        lda D_DELTA
        and #$00FF
        cmp #$0080
        bcc @up
        eor #$00FF
        inc a
        pha
        lda #PR
        sta pal
        lda #'-'
        bra @sg
@up:    pha
        lda #PY
        sta pal
        lda #'+'
@sg:    jsr pgchr
        pla
        jsr numl
        lda D_SHARDS            ; the shards
        beq @a
        lda #PG
        sta pal
        lda #2
        ldy #22
        jsr mxy
        ldy #.loword(s_shards)
        jsr text
        lda #PY
        sta pal
        inx
        inx
        lda #'+'
        jsr pgchr
        lda D_SHARDS
        jsr numl
@a:     ldy #.loword(s_dlobby)
        jmp pghint

dres:   .word .loword(s_ddraw), .loword(s_dwin), .loword(s_dlose), .loword(s_ddraw)
dresp:  .word PW, PY, PR, PW
