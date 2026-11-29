; sound_driver.s: the boss fight's sound driver for the SPC700 (spc_asm.py;
; battle_sound.py adds the instrument and effect tables, the scripts, the
; sample directory and the samples). The program uploads it through the IPL
; ROM and sends commands on the ports: 1 the effect, 2 its argument, then 0
; a counter that changes ($01-$7D); $FE in port 0 is the BS-X BIOS's own
; request to go back to the IPL ROM (it uploads its driver again in the town).
;
; Each effect starts scripts on fixed voices. A script is bytecode run at
; 200 ticks a second (timer 0): notes with their pitch, waits, slides of the
; pitch and the volume, the noise generator, echo, ADSR, loops. The S-DSP's
; echo (64 ms, a low-pass FIR) gives the room.

tptrl   = $10                   ; per voice (8 each): the script's place
tptrh   = $18
twait   = $20                   ;   ticks to wait
tact    = $28                   ;   running
tpitl   = $30                   ;   pitch (14 bits)
tpith   = $38
tsll    = $40                   ;   pitch slide per tick (signed)
tslh    = $48
tvl     = $50                   ;   volume left, right (0-127)
tvr     = $58
tfade   = $60                   ;   a factor on both (0-255)
tvsl    = $68                   ;   its slide per tick (signed)
tjit    = $70                   ;   pitch jitter (a mask on a random byte)
tlcnt   = $78                   ;   loop count
tlpl    = $80                   ;   loop start
tlph    = $88
lastcmd = $90
kon     = $91
kof     = $92
kofs    = $93                   ; KOF as written
non     = $94
eon     = $95
nclk    = $96
rnd     = $97
cvoice  = $98
tickn   = $99
ptr     = $9A                   ; 2 bytes
tmp     = $9C
tmp2    = $9D
targ    = $9E                   ; the effect's argument

ECHOVOL = $22
NOPS    = 22

        .org $0200
init:   mov x,#$FF
        mov sp,x
        clrp
        mov a,#0
        mov x,#$EF
@c:     mov (x),a
        dec x
        bne @c
        mov (x),a
        mov x,#0
@r:     mov a,!dsptab+x         ; the DSP's settings
        cmp a,#$FF
        beq @rd
        mov $F2,a
        inc x
        mov a,!dsptab+x
        mov $F3,a
        inc x
        bra @r
@rd:    mov ptr,#0              ; the echo buffer cleared ($D800-$F7FF)
        mov ptr+1,#$D8
        mov a,#0
        mov y,#0
@e:     mov [ptr]+y,a
        inc y
        bne @e
        inc ptr+1
        cmp ptr+1,#$F8
        bne @e
        mov $F2,#$6C            ; echo writes on, sound on
        mov $F3,#$00
        mov $F2,#$2C
        mov $F3,#ECHOVOL
        mov $F2,#$3C
        mov $F3,#ECHOVOL
        mov $FA,#40             ; timer 0: 8 kHz / 40 = 200 ticks a second
        mov $F1,#$81            ; (the IPL ROM kept for the way back)
        mov rnd,#$A5
        mov kofs,#$FF
        mov a,$F4               ; the CPU's port 0 now is not a command
        mov lastcmd,a
        mov $F6,#$5A            ; running
        mov $F7,#$A5

main:   mov a,$F4
        cmp a,$F4
        bne main
        cmp a,#$FE
        beq toipl
        cmp a,lastcmd
        beq @t
        mov lastcmd,a
        mov a,$F6
        mov targ,a
        mov a,$F5
        call start
        mov a,lastcmd
        mov $F4,a               ; taken
@t:     mov a,$FD               ; ticks since the last look (reading clears it)
        beq main
        mov tickn,a
@k:     call tick
        dbnz tickn,@k
        bra main

; toipl: all quiet, echo writes off, back to the IPL ROM (it shows $BBAA)
toipl:  mov $F2,#$5C
        mov $F3,#$FF
        mov $F2,#$6C
        mov $F3,#$60
        mov $F2,#$2C
        mov $F3,#0
        mov $F2,#$3C
        mov $F3,#0
        mov $F2,#$4D
        mov $F3,#0
        mov $F2,#$3D
        mov $F3,#0
        mov $F1,#$B0
        jmp !$FFC0

; start: effect A (0: all off) with its argument (targ)
start:  cmp a,#0
        bne @s
        mov x,#7
@a:     mov a,#0
        mov tact+x,a
        dec x
        bpl @a
        mov kof,#$FF
        ret
@s:     cmp a,#NSFX
        bcc @ok
        ret
@ok:    asl a
        mov x,a
        mov a,!sfxtab+x
        mov ptr,a
        mov a,!sfxtab+1+x
        mov ptr+1,a
        mov y,#0
        mov a,[ptr]+y           ; its scripts
        mov tmp,a
        inc y
@tr:    mov a,[ptr]+y           ; a voice
        inc y
        mov x,a
        mov a,[ptr]+y           ; its script
        inc y
        mov tptrl+x,a
        mov a,[ptr]+y
        inc y
        mov tptrh+x,a
        mov a,#1
        mov tact+x,a
        mov a,#0
        mov twait+x,a
        mov tsll+x,a
        mov tslh+x,a
        mov tvsl+x,a
        mov tjit+x,a
        mov tlcnt+x,a
        mov a,#64
        mov tvl+x,a
        mov tvr+x,a
        mov a,#$FF
        mov tfade+x,a
        mov a,!bits+x           ; off until it keys on; no noise, no echo
        or a,kof
        mov kof,a
        mov a,!nbits+x
        and a,non
        mov non,a
        mov a,!nbits+x
        and a,eon
        mov eon,a
        dec tmp
        bne @tr
        call nonset
        jmp !eonset

; tick: every running script one tick: its commands when its wait is over,
; then its slides into the DSP; the keys at the end
tick:   mov x,#0
@v:     mov a,tact+x
        beq @n
        mov cvoice,x
        mov a,twait+x
        beq @run
        dec a
        mov twait+x,a
        bra @mod
@run:   call exec
        mov x,cvoice
        mov a,tact+x
        beq @n
@mod:   call modulate
        mov x,cvoice
@n:     inc x
        cmp x,#8
        bne @v
        mov a,kof
        or a,kofs
        mov kofs,a
        mov a,kon
        eor a,#$FF
        and a,kofs
        mov kofs,a
        mov $F2,#$5C
        mov $F3,a
        mov a,kon
        beq @k
        mov $F2,#$4C
        mov $F3,a
@k:     mov kon,#0
        mov kof,#0
        ret

; exec: voice cvoice's commands until one waits (X the voice)
exec:   mov a,tptrl+x
        mov ptr,a
        mov a,tptrh+x
        mov ptr+1,a
        mov y,#0
cmdloop:
        mov a,[ptr]+y
        inc y
        cmp a,#NOPS
        bcc @d
        mov a,#0
@d:     asl a
        mov x,a
        jmp [!optab+x]

optab:  .dw op_end, op_ins, op_vol, op_keyon, op_keyoff, op_wait, op_slide, op_vslide
        .dw op_noise, op_noiseoff, op_adsr, op_gain, op_echo, op_echooff, op_loop, op_endloop
        .dw op_jitter, op_pitch, op_retrig, op_nclk, op_fade, op_stop

; waitn: wait A ticks (1-255; this one counts), keep the place
waitn:  mov x,cvoice
        dec a
        mov twait+x,a
savep:  mov a,y
        clrc
        adc a,ptr
        mov tptrl+x,a
        mov a,ptr+1
        adc a,#0
        mov tptrh+x,a
        ret

op_end: mov x,cvoice            ; the end: its voice released
        mov a,#0
        mov tact+x,a
        mov a,!bits+x
        or a,kof
        mov kof,a
        ret

op_stop:
        mov x,cvoice            ; the end, its sample left to finish
        mov a,#0
        mov tact+x,a
        ret

op_ins: mov a,[ptr]+y           ; instrument n: its sample and ADSR
        inc y
        mov tmp,a
        asl a
        clrc
        adc a,tmp
        mov x,a
        mov a,cvoice
        xcn a
        or a,#4
        mov $F2,a
        mov a,!instab+x
        mov $F3,a
        inc $F2
        mov a,!instab+1+x
        mov $F3,a
        inc $F2
        mov a,!instab+2+x
        mov $F3,a
        jmp !cmdloop

op_vol: mov x,cvoice
        mov a,[ptr]+y
        inc y
        mov tvl+x,a
        mov a,[ptr]+y
        inc y
        mov tvr+x,a
        jmp !cmdloop

op_keyon:
        mov x,cvoice            ; a note: its pitch, the key, its length
        mov a,[ptr]+y
        inc y
        mov tpitl+x,a
        mov a,[ptr]+y
        inc y
        mov tpith+x,a
op_retrig:
        mov x,cvoice
        mov a,!bits+x
        or a,kon
        mov kon,a
        mov a,[ptr]+y
        inc y
        jmp !waitn

op_keyoff:
        mov x,cvoice
        mov a,!bits+x
        or a,kof
        mov kof,a
op_wait:
        mov a,[ptr]+y
        inc y
        jmp !waitn

op_slide:
        mov x,cvoice
        mov a,[ptr]+y
        inc y
        mov tsll+x,a
        mov a,[ptr]+y
        inc y
        mov tslh+x,a
        jmp !cmdloop

op_vslide:
        mov x,cvoice
        mov a,[ptr]+y
        inc y
        mov tvsl+x,a
        jmp !cmdloop

op_fade:
        mov x,cvoice
        mov a,[ptr]+y
        inc y
        mov tfade+x,a
        jmp !cmdloop

op_jitter:
        mov x,cvoice
        mov a,[ptr]+y
        inc y
        mov tjit+x,a
        jmp !cmdloop

op_pitch:
        mov x,cvoice
        mov a,[ptr]+y
        inc y
        mov tpitl+x,a
        mov a,[ptr]+y
        inc y
        mov tpith+x,a
        jmp !cmdloop

op_noise:
        mov x,cvoice            ; noise on this voice, at clock n
        mov a,!bits+x
        or a,non
        mov non,a
        call nonset
op_nclk:
        mov a,[ptr]+y
        inc y
        and a,#$1F
        mov nclk,a
        mov $F2,#$6C
        mov $F3,a
        jmp !cmdloop

op_noiseoff:
        mov x,cvoice
        mov a,!nbits+x
        and a,non
        mov non,a
        call nonset
        jmp !cmdloop

op_adsr:
        mov a,cvoice
        xcn a
        or a,#5
        mov $F2,a
        mov a,[ptr]+y
        inc y
        mov $F3,a
        inc $F2
        mov a,[ptr]+y
        inc y
        mov $F3,a
        jmp !cmdloop

op_gain:
        mov a,cvoice
        xcn a
        or a,#5
        mov $F2,a
        mov $F3,#0
        or a,#2                 ; (5 | 2 = 7: GAIN)
        mov $F2,a
        mov a,[ptr]+y
        inc y
        mov $F3,a
        jmp !cmdloop

op_echo:
        mov x,cvoice
        mov a,!bits+x
        or a,eon
        mov eon,a
        call eonset
        jmp !cmdloop

op_echooff:
        mov x,cvoice
        mov a,!nbits+x
        and a,eon
        mov eon,a
        call eonset
        jmp !cmdloop

op_loop:
        mov x,cvoice
        mov a,[ptr]+y
        inc y
        mov tlcnt+x,a
        mov a,y
        clrc
        adc a,ptr
        mov tlpl+x,a
        mov a,ptr+1
        adc a,#0
        mov tlph+x,a
        jmp !cmdloop

op_endloop:
        mov x,cvoice
        mov a,tlcnt+x
        beq @x
        dec a
        mov tlcnt+x,a
        beq @x
        mov a,tlpl+x
        mov ptr,a
        mov a,tlph+x
        mov ptr+1,a
        mov y,#0
@x:     jmp !cmdloop

nonset: mov $F2,#$3D
        mov a,non
        mov $F3,a
        ret

eonset: mov $F2,#$4D
        mov a,eon
        mov $F3,a
        ret

; modulate: voice X's pitch and fade slides, its pitch (and jitter) and its
; volumes into the DSP
modulate:
        mov a,tpitl+x
        clrc
        adc a,tsll+x
        mov tpitl+x,a
        mov a,tpith+x
        adc a,tslh+x
        bmi @lo
        cmp a,#$40
        bcc @ok
        mov a,#$3F
        mov tpith+x,a
        mov a,#$FF
        mov tpitl+x,a
        bra @p
@lo:    mov a,#0
        mov tpith+x,a
        mov tpitl+x,a
        bra @p
@ok:    mov tpith+x,a
@p:     mov a,tpitl+x
        mov tmp,a
        mov a,tpith+x
        mov tmp2,a
        mov a,tjit+x
        beq @nj
        call random
        and a,tjit+x
        clrc
        adc a,tmp
        mov tmp,a
        adc tmp2,#0
@nj:    mov a,cvoice
        xcn a
        or a,#2
        mov $F2,a
        mov a,tmp
        mov $F3,a
        inc $F2
        mov a,tmp2
        and a,#$3F
        mov $F3,a
        mov a,tvsl+x            ; the fade
        beq @nf
        bmi @dn
        clrc
        adc a,tfade+x
        bcc @f
        mov a,#$FF
        bra @f
@dn:    clrc
        adc a,tfade+x
        bcs @f
        mov a,#0
@f:     mov tfade+x,a
@nf:    mov a,cvoice            ; the volumes: each * fade / 256
        xcn a
        mov $F2,a
        mov a,tfade+x
        mov y,a
        mov a,tvl+x
        mul ya
        mov $F3,y
        inc $F2
        mov a,tfade+x
        mov y,a
        mov a,tvr+x
        mul ya
        mov $F3,y
        ret

; random: A = the next byte of an 8-bit LFSR (keeps X)
random: mov a,rnd
        asl a
        bcc @n
        eor a,#$1D
@n:     mov rnd,a
        ret

bits:   .db $01, $02, $04, $08, $10, $20, $40, $80
nbits:  .db $FE, $FD, $FB, $F7, $EF, $DF, $BF, $7F

dsptab: .db $6C, $60            ; FLG: echo writes off, muted while set up
        .db $5C, $FF            ; KOF
        .db $0C, MVOL, $1C, MVOL
        .db $2C, $00, $3C, $00  ; EVOL (after the buffer is clear)
        .db $5D, DIRPAGE
        .db $2D, $00, $3D, $00, $4D, $00
        .db $0D, ECHOFB
        .db $6D, $D8, $7D, $04  ; ESA $D800, EDL 4 (64 ms, 8 KB)
        .db $0F, $0C, $1F, $21, $2F, $2B, $3F, $2B
        .db $4F, $13, $5F, $FE, $6F, $F3, $7F, $F9
        .db $FF
