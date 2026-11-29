; rxtest.s: the receiver test (ROADMAP 6K I0). A program the BS-X BIOS
; downloads into PSRAM like the text viewer. It reads the receiver's stream 2
; (the BIOS uses stream 1) for 10 seconds on each of two channels the server
; sends test packets on, checks every byte, and shows how fast it read:
;   channel $01F0: Main's normal pace (200 frames a second)
;   channel $3F01: in Main's fast range ($3F00-$3FFE), no pace
; A test packet is 187 frames: the 10-byte fragment header and 4104 data bytes
; 0, 1, ... 255, 0, ... (from 0 again in each packet). B or Start goes back to
; the town (the BIOS's warm reboot hook, as the viewer).
;
; Build: build.sh -> ../bsx_rxtest.bin (32 KiB, LoROM at $80:8000).

.p816
.smart -

CH_A      = $01F0
CH_B      = $3F01
SECONDS   = 10
MAP       = $7F0000
MAPBYTES  = 32 * 28 * 2

frames  = $00               ; vblanks in this phase
nfr     = $02               ; frames read
bad     = $04               ; bytes not as expected
pkts    = $06               ; packets ended
exp     = $08               ; the next data byte expected (8 bits)
st      = $0A               ; the frame's status
lastvb  = $0C
tmp     = $0E
dig     = $10
chan    = $12
res     = $20               ; A: frames, bad, packets; B: the same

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
        plb
        lda #$8F
        sta $2100
        stz $4200
        stz $420B
        stz $420C
        ldx #$2101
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
        lda #$FF
        sta $210E
        lda #$03
        sta $210E
        lda #$10
        sta $2107               ; BG1 map at word $1000 (mode 0, tiles at 0)
        lda #$01
        sta $212C
        lda #$30
        sta $2130
        lda #$E0
        sta $2132
        lda #$80
        sta $2115
        ldx #$0000
        stx $2116
@font:  lda font,x
        sta $2118
        stz $2119
        inx
        cpx #95 * 8
        bne @font
        stz $2121
        lda #$82
        sta $2122
        lda #$28
        sta $2122               ; backdrop
        lda #$FF
        sta $2122
        lda #$7F
        sta $2122               ; text white

        rep #$30
        .a16
        .i16
        lda #$0000
        tax
@clr:   sta f:MAP,x
        inx
        inx
        cpx #MAPBYTES
        bne @clr
        ldx #(2 * 32 + 2) * 2
        ldy #.loword(s_title)
        jsr puts
        ldx #(4 * 32 + 2) * 2
        ldy #.loword(s_a)
        jsr puts
        ldx #(11 * 32 + 2) * 2
        ldy #.loword(s_b)
        jsr puts
        ldx #(20 * 32 + 2) * 2
        ldy #.loword(s_run)
        jsr puts
        jsr upload
        sep #$20
        .a8
        lda #$0F
        sta $2100
        rep #$20
        .a16

        lda #CH_A
        jsr phase
        lda nfr
        sta res
        lda bad
        sta res + 2
        lda pkts
        sta res + 4
        ldx #(5 * 32 + 2) * 2
        jsr results
        jsr vbupload

        lda #CH_B
        jsr phase
        lda nfr
        sta res + 6
        lda bad
        sta res + 8
        lda pkts
        sta res + 10
        ldx #(12 * 32 + 2) * 2
        jsr results
        ldx #(20 * 32 + 2) * 2
        ldy #.loword(s_done)
        jsr puts
        jsr vbupload

        sep #$20
        .a8
        lda #$01
        sta $4200               ; joypad reading
@wait:  lda $4212
        bpl @wait
@w2:    lda $4212
        and #$01
        bne @w2
        lda $4219
        and #$90                ; B, Start
        beq @wait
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
        sta f:$C00000           ; the memory pack back to reading (as the viewer)
        jml $105C3C

; phase: read stream 2 on channel A for SECONDS seconds (A 16, X 16)
.a16
.i16
phase:
        sta chan
        stz frames
        stz nfr
        stz bad
        stz pkts
        sep #$20
        .a8
        lda chan
        sta $218E
        lda chan + 1
        sta $218F               ; the channel (the queue starts empty)
        lda #$01
        sta $2191               ; status and data on
        sta $2192
        stz exp
        lda $4212
        and #$80
        sta lastvb
@loop:  lda $4212
        and #$80
        cmp lastvb
        beq @novb
        sta lastvb
        cmp #$00
        beq @novb               ; vblank ended
        rep #$20
        .a16
        inc frames
        lda frames
        cmp #SECONDS * 60
        sep #$20
        .a8
        bcs @done
@novb:  lda $2190               ; frames waiting
        beq @loop
        lda $2191               ; this frame's status
        sta st
        bit #$10
        beq @d22
        ldx #10                 ; a packet's first frame: the header
@hdr:   lda $2192
        dex
        bne @hdr
        stz exp
        ldx #12
        bra @bytes
@d22:   ldx #22
@bytes: lda $2192
        cmp exp
        beq @ok
        rep #$20
        .a16
        inc bad
        sep #$20
        .a8
@ok:    inc exp
        dex
        bne @bytes
        rep #$20
        .a16
        inc nfr
        sep #$20
        .a8
        lda st
        bit #$80
        beq @loop
        rep #$20
        .a16
        inc pkts
        sep #$20
        .a8
        bra @loop
@done:  rep #$20
        .a16
        rts

; results: the phase's numbers below its title at MAP offset X (A 16)
.a16
results:
        phx
        ldy #.loword(s_frames)
        jsr puts
        plx
        phx
        txa
        clc
        adc #12 * 2
        tax
        lda nfr
        jsr putnum
        plx
        txa
        clc
        adc #64
        tax
        phx
        ldy #.loword(s_rate)
        jsr puts
        plx
        phx
        txa
        clc
        adc #12 * 2
        tax
        lda nfr                 ; frames a second (nfr / SECONDS), then * 22
        sta tmp
        stz dig
@div:   lda tmp
        cmp #SECONDS
        bcc @dd0
        sec
        sbc #SECONDS
        sta tmp
        inc dig
        bra @div
@dd0:   lda dig
        cmp #2979
        bcc @mul
        lda #65535 / 22
@mul:   asl a                   ; * 22 = * 16 + * 4 + * 2
        sta tmp
        asl a
        sta chan
        asl a
        asl a
        clc
        adc chan
        adc tmp
        sta dig
@dd:    lda dig
        jsr putnum
        plx
        txa
        clc
        adc #64
        tax
        phx
        ldy #.loword(s_pkts)
        jsr puts
        plx
        phx
        txa
        clc
        adc #12 * 2
        tax
        lda pkts
        jsr putnum
        plx
        txa
        clc
        adc #64
        tax
        phx
        ldy #.loword(s_bad)
        jsr puts
        plx
        txa
        clc
        adc #12 * 2
        tax
        lda bad
        jsr putnum
        rts

; puts: the zero-ended string at Y (bank $80) to MAP offset X (A 16, X 16)
puts:   lda $0000,y
        and #$00FF
        beq @end
        sec
        sbc #$20
        sta f:MAP,x
        inx
        inx
        iny
        bra puts
@end:   rts

; putnum: A in 5 decimal digits at MAP offset X
putnum: sta tmp
        ldy #$0000
@next:  lda #'0' - $20
        sta dig
        lda tmp
@sub:   cmp pow10,y
        bcc @put
        sec
        sbc pow10,y
        inc dig
        bra @sub
@put:   sta tmp
        lda dig
        sta f:MAP,x
        inx
        inx
        iny
        iny
        cpy #10
        bne @next
        rts

; vbupload: wait for vblank, then upload (A 16)
vbupload:
        sep #$20
        .a8
@w1:    lda $4212
        bmi @w1
@w2:    lda $4212
        bpl @w2
        rep #$20
        .a16
        jsr upload
        rts

; upload: the map to VRAM $1000 by DMA from WRAM (A 16, X 16)
upload: sep #$20
        .a8
        ldx #$1000
        stx $2116
        ldx #$1801
        stx $4300
        ldx #.loword(MAP)
        stx $4302
        lda #^MAP
        sta $4304
        ldx #MAPBYTES
        stx $4305
        lda #$01
        sta $420B
        rep #$20
        .a16
        rts

nmi:    rti

pow10:  .word 10000, 1000, 100, 10, 1
s_title: .byte "RECEIVER TEST, STREAM 2", 0
s_a:     .byte "PACED, CHANNEL 01F0", 0
s_b:     .byte "FAST, CHANNEL 3F01", 0
s_run:   .byte "10 SECONDS EACH...", 0
s_done:  .byte "DONE. B: BACK TO TOWN", 0
s_frames: .byte "  FRAMES", 0
s_rate:  .byte "  BYTES/S", 0
s_pkts:  .byte "  PACKETS", 0
s_bad:   .byte "  BAD BYTES", 0

font:   .incbin "font.bin"

.segment "TEXT"

.segment "HEADER"
        .byte "NP"
        .dword 0
        .res 10, 0
        .byte "RECEIVER TEST   "
        .dword 0
        .word 0
        .byte $00, $00
        .byte $20
        .byte $80
        .byte $33
        .byte $02
        .word $FFFF, $0000

.segment "VECTORS"
        .word 0, 0
        .word .loword(nmi), .loword(nmi), .loword(nmi), .loword(nmi), 0, .loword(nmi)
        .word 0, 0
        .word .loword(nmi), 0, .loword(nmi), .loword(nmi)
        .word .loword(reset), .loword(nmi)
