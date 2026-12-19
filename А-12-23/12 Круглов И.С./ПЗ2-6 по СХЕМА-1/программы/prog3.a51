; Круглов И.С., А-12-23, 12, v3
$INCLUDE (vars.inc)
DSEG AT 30h
T3_L:   DS 1
T3_H:   DS 1
CSEG AT 0h
        sjmp START
org 03h                         ; неиспользуемое INT0
        nop
        reti
org 0bh                         ; тик Timer0 для отсчёта T3
        ljmp T0Isr
org 13h                         ; неиспользуемое INT1
        nop
        reti
org 1bh                         ; неиспользуемое Timer1
        nop
        reti
org 23h                         ; неиспользуемое UART
        nop
        reti
org 2bh
START:
; Инициализация МК **********************************************
        mov SP, #07h             ; стек начинается после банка регистров 0
        setb PIN_CSEN            ; разрешаем дешифратору внешних устройств
        mov DPTR, #ADR_IND       ; гасим индикатор до первого вызова Show
        mov A, #IND_OFF
        movx @DPTR, A
        mov TMOD, #01h           ; Timer0: режим 1, 16-битный таймер
        mov TH0, #TICK_H         ; задаём начальное значение миллисекундного тика
        mov TL0, #TICK_L
        clr TF0
        clr TR0                  ; таймер начнёт отсчёт в Show
        mov T3_L, #00h           ; до первого вывода время не отсчитывается
        mov T3_H, #00h
        setb ET0                 ; разрешаем прерывание переполнения Timer0
        setb EA                  ; разрешаем прерывания микропроцессора
        mov A, #05h              ; демонстрационный вызов: показать цифру 5
        call Show ; %proc%
        jmp $ ; %stop%

; Show — вывод кода цифры на индикатор и запуск отсчёта T3.
; Вход: A — код 0–9 или 10 для «E»; остальные коды гасят индикатор.
; Выход: символ записан в индикатор; отсчёт T3 начинается заново.
; Портит: A, DPTR, R7, PSW.
Show:
        mov R7, A                ; сохраняем код до преобразования в сегменты
        clr ET0                  ; защищаем счётчик от изменения обработчиком
        clr TR0                  ; останавливаем Timer0 на время обновления
        clr TF0                  ; удаляем переполнение, ожидавшее до остановки
        clr C
        mov A, R7
        cjne A, #0FFh, ShowRange ; 0FFh также означает погасить индикатор
        sjmp ShowOff
ShowRange:
        clr C
        subb A, #0Bh             ; коды 11 и выше не соответствуют символам
        jnc ShowOff
        mov A, R7                ; восстанавливаем индекс таблицы 0–10
        mov DPTR, #SegTable
        movc A, @A+DPTR          ; получаем семисегментный шаблон общего катода
        xrl A, #IND_OFF          ; схема с общим анодом требует инверсии
        sjmp ShowWrite
ShowOff:
        mov A, #IND_OFF          ; недопустимый код отображается как погашенный
ShowWrite:
        mov DPTR, #ADR_IND
        movx @DPTR, A            ; передаём шаблон сегментов внешнему индикатору
        mov T3_L, #00h           ; новый символ получает полный интервал T3
        mov T3_H, #00h
        mov TH0, #TICK_H         ; начинаем новый период с миллисекундного тика
        mov TL0, #TICK_L
        clr TF0
        setb TR0
        setb ET0                 ; после обновления счётчика вновь разрешаем тик
        ret

; T0Isr — миллисекундный тик: считает T3 и по его окончании гасит индикатор.
; Вход: вызов аппаратным Timer0. Выход: обновлены счётчик и индикатор при T3.
; Портит: A, DPTR, PSW; сохраняет их для прерванного кода.
T0Isr:
        push ACC                 ; сохраняем регистры прерванной программы
        push PSW
        push DPL
        push DPH
        mov TH0, #TICK_H         ; перезагружаем Timer0 на следующий тик
        mov TL0, #027h           ; 0Fh сверх TICK_L компенсирует задержку входа в ISR
        inc T3_L                 ; увеличиваем младший байт счётчика миллисекунд
        mov A, T3_L
        jnz T0Compare
        inc T3_H                 ; перенос в старший байт при переполнении младшего
T0Compare:
        mov DPTR, #T3_TICKS      ; сравниваем число тиков с параметром схемы
        mov A, T3_L
        cjne A, DPL, T0Done
        mov A, T3_H
        cjne A, DPH, T0Done
        clr TR0                  ; интервал закончился — прекращаем новые тики
        mov DPTR, #ADR_IND
        mov A, #IND_OFF
        movx @DPTR, A            ; по T3 гасим все сегменты
T0Done:
        pop DPH                  ; восстанавливаем контекст вызывающего кода
        pop DPL
        pop PSW
        pop ACC
        reti

; Шаблоны цифр 0–9 и буквы E для индикатора общего катода.
SegTable:
        DB 03Fh, 006h, 05Bh, 04Fh, 066h, 06Dh
        DB 07Dh, 007h, 07Fh, 06Fh, 079h
END
