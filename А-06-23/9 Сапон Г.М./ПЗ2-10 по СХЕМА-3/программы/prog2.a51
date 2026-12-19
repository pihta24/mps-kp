; Сапон Г.М., А-06-23, 9, v1
$INCLUDE (vars.inc)             ; адреса, биты, константы варианта; в файл для робота mpscode вклеит его текст
DSEG AT 30h
; указатели HEAD и TAIL объявлены в vars.inc (38h–3Bh)
CSEG AT 0h
        sjmp START              ; переход к инициализации после сброса
org 03h ; "заглушка" для INT0
        nop
        reti
org 0bh ; "заглушка" для Tmr0_ovf
        nop
        reti
org 13h ; "заглушка" для INT1
        nop
        reti
org 1bh ; "заглушка" для Tmr1_ovf
        nop
        reti
org 23h ; "заглушка" для UART
        nop
        reti
org 2bh
START:
; Инициализация МК **********************************************
        mov SP, #07h            ; вершина стека на начало ОЗУ после банка 0
        setb PIN_CSEN           ; разрешаем работу дешифратора внешних устройств
        mov HEAD_L, #LOW(BUF_START)  ; младший байт «головы» на начало буфера
        mov HEAD_H, #HIGH(BUF_START) ; старший байт «головы» на начало буфера
        mov TAIL_L, #LOW(BUF_START)  ; младший байт «хвоста» на начало буфера
        mov TAIL_H, #HIGH(BUF_START) ; старший байт «хвоста» на начало буфера
        setb F_EMPTY            ; помечаем буфер как пустой
        clr F_OVF               ; сбрасываем флаг переполнения
        mov A, #55h             ; пример отсчёта для записи
        call BufWrite ; %proc%
        jmp $ ; %stop%

; BufWrite — запись отсчёта в кольцевой буфер; если буфер полон — затирается самый старый.
; Вход: A — отсчёт. Выход: F_EMPTY = 0; F_OVF = 1, если отсчёт затёр самый старый.
; Портит: A, DPTR, R7, PSW.
BufWrite:
        mov R7, A               ; сохраняем записываемый отсчёт
        jb F_EMPTY, BufDoWrite  ; если буфер пуст, переполнения нет
        mov A, HEAD_L           ; проверяем совпадение младших байтов HEAD и TAIL
        cjne A, TAIL_L, BufDoWrite ; не равны — в буфере есть свободное место
        mov A, HEAD_H           ; проверяем совпадение старших байтов HEAD и TAIL
        cjne A, TAIL_H, BufDoWrite ; не равны — в буфере есть свободное место
        setb F_OVF              ; буфер полон — фиксируем переполнение
        mov DPL, TAIL_L         ; загружаем указатель «хвоста» для сдвига
        mov DPH, TAIL_H
        inc DPTR                ; сдвигаем «хвост» на следующий элемент
        mov A, DPL              ; проверяем достижение границы заворота BUF_END
        cjne A, #LOW(BUF_END), BufSaveTail
        mov A, DPH
        cjne A, #HIGH(BUF_END), BufSaveTail
        mov DPTR, #BUF_START    ; заворот «хвоста» на начало кольцевого буфера
BufSaveTail:
        mov TAIL_L, DPL         ; сохраняем обновлённый указатель «хвоста»
        mov TAIL_H, DPH
BufDoWrite:
        mov DPL, HEAD_L         ; загружаем текущий адрес «головы»
        mov DPH, HEAD_H
        mov A, R7               ; восстанавливаем байт отсчёта
        movx @DPTR, A           ; записываем отсчёт в внешнее ОЗУ буфера
        inc DPTR                ; сдвигаем «голову» на следующую ячейку
        mov A, DPL              ; проверяем достижение границы заворота BUF_END
        cjne A, #LOW(BUF_END), BufSaveHead
        mov A, DPH
        cjne A, #HIGH(BUF_END), BufSaveHead
        mov DPTR, #BUF_START    ; заворот «головы» на начало кольцевого буфера
BufSaveHead:
        mov HEAD_L, DPL         ; сохраняем обновлённый указатель «головы»
        mov HEAD_H, DPH
        clr F_EMPTY             ; после записи буфер гарантированно не пуст
        ret
END
