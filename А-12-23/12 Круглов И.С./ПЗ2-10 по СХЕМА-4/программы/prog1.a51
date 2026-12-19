; Круглов И.С., А-12-23, 12, v2
$INCLUDE (vars.inc)
CSEG AT 0h
        sjmp START
org 03h                         ; INT0 — нажатие клавиши
        call KbScan ; %proc%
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
        mov DPTR, #ADR_KB
        clr A
        movx @DPTR, A
        setb IT0
        clr IE0
        setb EX0
        setb EA
        jmp $ ; %stop%

; KbScan — сканирование матрицы клавиатуры по столбцам.
; Назначение: найти единственную замкнутую клавишу и вернуть её код.
; Вход: нет. Выход: A — код клавиши или 0FFh, если нажатий нет или их несколько.
; Портит: A, R1–R7, DPTR, PSW.
KbScan:
        mov R5, #00h            ; начинаем подсчёт без найденных клавиш
        mov R4, #0FFh           ; код по умолчанию для случая без единственной клавиши
        mov R7, #00h            ; начинаем обход с первого столбца
        mov R6, #01h            ; одноразрядная маска текущего столбца
        mov DPTR, #ADR_KB       ; адрес регистра строк и столбцов клавиатуры
KbColumn:
        mov A, #(1 SHL KB_COLS)-1 ; пока ни один столбец не выбран
        xrl A, R6               ; активируем только текущий столбец низким уровнем
        movx @DPTR, A           ; подаём маску сканирования на клавиатуру
        movx A, @DPTR           ; считываем уровни строк для выбранного столбца
        anl A, #(1 SHL KB_ROWS)-1
        cpl A                   ; у замкнутой клавиши вход строки активен нулём
        anl A, #(1 SHL KB_ROWS)-1
        mov R1, A               ; сохраняем найденные в этом столбце строки
        mov R2, #00h            ; начинаем проверку с первой строки
        mov R3, #01h            ; маска первой строки
KbRow:
        mov A, R1               ; берём сохранённые состояния строк
        anl A, R3               ; оставляем только проверяемую строку
        jz KbNextRow
        inc R5                  ; учитываем ещё одну замкнутую клавишу
        cjne R5, #02h, KbSaveKey
        sjmp KbDone             ; двух клавиш достаточно для неоднозначного ответа
KbSaveKey:
        cjne R7, #KB_COLS-1, KbDigit
        cjne R2, #KB_ROWS-1, KbSpecial
        mov R4, #00h            ; последняя строка, последний столбец — «0»
        sjmp KbNextRow
KbSpecial:
        mov A, #0Ah             ; «Т» и «С» имеют коды 10 и 11
        add A, R2
        mov R4, A
        sjmp KbNextRow
KbDigit:
        mov A, R2
        add A, R2
        add A, R2               ; номер строки умножить на 3
        add A, R7
        inc A                   ; цифровые коды начинаются с 1
        mov R4, A
KbNextRow:
        inc R2                  ; переходим к следующей строке
        mov A, R3
        rl A                    ; сдвигаем маску строки на один разряд
        mov R3, A
        cjne R2, #KB_ROWS, KbRow
        inc R7                  ; все строки проверены — следующий столбец
        mov A, R6
        rl A                    ; сдвигаем маску выбранного столбца
        mov R6, A
        cjne R7, #KB_COLS, KbColumn
KbDone:
        clr A
        movx @DPTR, A           ; после опроса все столбцы опущены в 0
        clr IE0
        cjne R5, #01h, KbInvalid
        mov A, R4
        ret
KbInvalid:
        mov A, #0FFh
        ret
END
