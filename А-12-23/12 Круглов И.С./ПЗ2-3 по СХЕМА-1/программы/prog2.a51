; Круглов И.С., А-12-23, 12, v1
$INCLUDE (vars.inc)
DSEG AT 30h
CSEG AT 0h
        sjmp START
org 03h                         ; заглушка для INT0
        nop
        reti
org 0bh                         ; заглушка для Timer0
        nop
        reti
org 13h                         ; заглушка для INT1
        nop
        reti
org 1bh                         ; заглушка для Timer1
        nop
        reti
org 23h                         ; заглушка для UART
        nop
        reti
org 2bh
START:
; Инициализация МК **********************************************
        mov SP, #07h
        setb PIN_CSEN
        mov DPTR, #BUF_START    ; обе границы очереди начинают с первой ячейки
        mov HEAD_L, DPL
        mov HEAD_H, DPH
        mov TAIL_L, DPL
        mov TAIL_H, DPH
        setb F_EMPTY
        clr F_OVF
        call BufRead ; %proc%
        jmp $ ; %stop%

; BufRead — чтение самого старого отсчёта из кольцевого буфера.
; Назначение: вернуть следующий отсчёт и передвинуть хвост очереди.
; Вход: нет. Выход: A — отсчёт или 0 при пустом буфере; F_EMPTY и F_OVF — актуальные флаги.
; Портит: A, DPTR, R7, PSW.
BufRead:
        jnb F_EMPTY, BufReadData
        mov A, #00h             ; при пустом буфере адреса и флаги не меняются
        ret
BufReadData:
        mov DPL, TAIL_L         ; адрес чтения берётся из 16-битного хвоста
        mov DPH, TAIL_H
        movx A, @DPTR           ; читаем самый старый отсчёт через левый порт IDT7005
        mov R7, A               ; сохраняем байт, пока обновляется указатель
        inc TAIL_L
        mov A, TAIL_L
        jnz BufCheckEnd
        inc TAIL_H              ; перенос в старший байт при переходе через границу 00h
BufCheckEnd:
        mov DPTR, #BUF_END      ; точка заворота задаётся параметром схемы
        mov A, TAIL_L
        cjne A, DPL, BufNotEnd
        mov A, TAIL_H
        cjne A, DPH, BufNotEnd
        mov DPTR, #BUF_START    ; после последней ячейки снова первая
        mov TAIL_L, DPL
        mov TAIL_H, DPH
BufNotEnd:
        mov A, TAIL_L
        cjne A, HEAD_L, BufMoreData
        mov A, TAIL_H
        cjne A, HEAD_H, BufMoreData
        setb F_EMPTY            ; хвост догнал голову: больше отсчётов нет
BufMoreData:
        clr F_OVF               ; успешное чтение освобождает место в буфере
        mov A, R7
        ret
END
