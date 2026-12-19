package schgen

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

// Variant — всё, что в схеме зависит от варианта.
type Variant struct {
	Cols, Rows int     // клавиатура: столбцы × строки (4×3 при чётном M, 3×4 при нечётном)
	Anode      bool    // индикатор с общим анодом (FYS-5612BX)
	CS         CSPins  // P2.x для каждого устройства
	Y1, Y2     string  // P1.x стробов
	KbInt      string  // INT0 | INT1 — вход МК для IRQ клавиатуры
	X2Int      string  // второй INT — строб X2
	Decoder    bool    // ТЗ-2026: CS — выходы 74HC138 (A13..A15, E2 = CS_EN); CS.* = "Y0".."Y7"
	BufLines   int     // ТЗ-2026: адресных линий у IDT7005 по объёму буфера V (⌈log2 V⌉); остальные A — на землю; 0 — все 13
	CSEn       string  // вывод МК CS_EN (P3.4)
	Filter     string  // номинал фильтров на корпус: «68 н» (2025) / «33 н» (2026)
	Style      Style   // вид листа (A–D), см. style.go
	Jitter     *Jitter // «почерк» (jitter.go); nil — Plain
	Fixes      *Fixes  // правки студента по замечаниям (fixes.go); nil — нет
	Date       string
	Student    string
	Checker    string
}

type CSPins struct{ Buf, Y2, Kb, Ind string }

// Имена цепей CS: как в принятой схеме 2025; в режиме дешифратора — как на рис. 6 ТЗ-2026.
var (
	nCSbuf = "~{CSbuf}"
	nCSy2  = "~{CSy2}"
	nCSkb  = "~{CSkb}"
	nCSind = "~{CSind}"
)

func setCSNames(decoder bool) {
	if decoder {
		nCSbuf, nCSy2, nCSkb, nCSind = "~{CS_buf}", "~{CS_rgo}", "~{CS_kbd}", "~{CS_ind}"
	} else {
		nCSbuf, nCSy2, nCSkb, nCSind = "~{CSbuf}", "~{CSy2}", "~{CSkb}", "~{CSind}"
	}
}

const (
	nX2stb = "~{X2stb}" // строб X2: одно имя у вывода МК (INT), R/W правого порта и контакта разъёма (ГОСТ 2.702 — одна цепь, одно имя)
	nWR    = "~{WR}"
	nRD    = "~{RD}"
	nALE   = "ALE"
	nY1    = "~{Y1stb}"
	nY2    = "~{Y2stb}"
	nRDbuf = "~{RD_buf}" // CE левого порта IDT7005 = ИЛИ(CS_buf, RD): левый порт выбран только при чтении буфера
)

// Координаты шин (мм, сетка 1,27).
const (
	yTop = 29.21  // верхняя горизонтальная шина
	xBL  = 45.72  // шина слева от МК (P1/P3)
	xBM  = 100.33 // шина справа от МК
	// правая верхняя часть (IDT7005, её шины, разъёмы XS2/XS3) сдвинута вправо на dxR: освобождено место под столбец регистра Y2,
	// а дешифратор встал в столбец защёлок под защёлкой адреса (как на рис. Прил. А методички; замечание руководителя 06.10.2026 —
	// «нумерация элементов»: дешифратор справа сверху получал последний номер)
	dxR = 43.18
	// блок индикатора (регистр, резисторы, HG1) правее на dxInd: центр регистра — под центром IDT7005, вентили ИЛИ-НЕ и ИЛИ — один столбец
	dxInd = 5.08
	xBI   = 171.45 + dxR // шина слева от IDT7005
	xBR   = 231.14 + dxR // шина справа от IDT7005
	xBY   = 165.1        // шина данных регистра Y2 и выходов дешифратора (от шины yH2 вверх)
	xY2B  = 208.28       // шина выходов регистра Y2 (вниз и вправо под IDT7005 к XS3)
	yH1   = 127.0        // шина под МК к клавиатуре
	xBK   = 22.86        // шина к регистру столбцов
	yH2   = 138.43       // шина к нижнему правому блоку
	xBD   = 195.58       // вертикальная шина нижнего правого блока
)

type builder struct {
	*Sheet
	v        Variant
	connBase map[string]int
	refs     map[string]int
	filterCs []*Comp
	busIn    map[[2]int64]int // занятые точки входа в вертикальные шины: сторона (+1/−1)
}

// gostSyms — символы, у которых есть ГОСТ-вариант «_G» (cmd/mpslib/gost.go).
var gostGateSyms = map[string]bool{"74HC02": true, "74HC32": true, "74HC11": true, "74HC21": true}
var gostICSyms = map[string]bool{"74HC573": true, "74HC173": true, "74HC244": true, "74HC138": true, "IDT7005": true, "AT89S53": true}

var passiveSyms = map[string]bool{"R": true, "C": true, "C_Polarized": true, "Crystal": true}

// showValues — номиналы R, C, ZQ на листе: у всех, кроме руководителя, который просил их не писать (Гольцов 08.10.2026).
func (b *builder) showValues() bool {
	return b.v.Decoder && !strings.Contains(b.v.Checker, "Гольцов") // ТЗ-2025 (архив) — без изменений
}

// Sym ставит символ с учётом стиля: ГОСТ-вариант, если стиль его требует.
func (b *builder) Sym(sym, ref, value string, at Pt, o SymOpt) *Comp {
	// номиналы и типы на листе не пишем — они в перечне (замечание Гольцова: «номиналы и названия микросхем не нужны»);
	// у кнопок «значение» — надпись клавиши (цифра, «Т», «С»), её оставляем
	// Михалин 14.10.2026: «в финальной версии там добавятся номинальные значения, которые не могут размещаться где захочется» —
	// у R, C, ZQ номинал на листе (под обозначением), у микросхем тип — только в перечне. Гольцову номиналы на листе не нужны.
	switch {
	case sym == "SW_Push":
	case passiveSyms[sym] && b.showValues():
		o.HideVal = false
		if o.ValAt == nil && o.RefAt != nil {
			v := o.RefAt.Add(0, 2.54)
			o.ValAt, o.ValJust = &v, o.RefJust
		}
	default:
		o.HideVal = true
	}
	st := b.v.Style
	if (st.GostGates && gostGateSyms[sym]) || (st.GostICs && gostICSyms[sym]) {
		if _, ok := b.lib.Syms[sym+"_G"]; ok {
			sym += "_G"
		}
	}
	return b.Sheet.Sym(sym, ref, value, at, o)
}

// cp — контакт k (с 1) разъёма c с учётом сквозной нумерации частей.
func cp(c *Comp, k int) Pt { return c.Pin(strconv.Itoa(c.PinBase + k)) }

// role запоминает элемент под именем роли: после перенумерации по ГОСТ
// по ролям пишется примечание и проверяется netlist.
func (b *builder) role(name string, c *Comp) *Comp {
	b.Roles[name] = c
	return c
}

func (b *builder) next(prefix string) string {
	b.refs[prefix]++
	return fmt.Sprintf("%s%d", prefix, b.refs[prefix])
}

// mcuPin: "P2.5" → номер вывода AT89S53 в DIP-40.
func mcuPin(p string) string {
	if len(p) != 4 || p[0] != 'P' || p[2] != '.' {
		panic("плохой вывод порта " + p)
	}
	port, bit := int(p[1]-'0'), int(p[3]-'0')
	switch port {
	case 1:
		return strconv.Itoa(1 + bit)
	case 2:
		return strconv.Itoa(21 + bit)
	case 3:
		return strconv.Itoa(10 + bit)
	}
	panic("порт " + p)
}

// tapRight: вывод слева от шины busX → провод до шины, Т-образный вход. Номер линии у входа и имя сигнала на середине
// проводника ставит Sheet.busMarks (замечание Гольцова 08.10.2026, ГОСТ 2.702: «нумерация в шинах арабскими цифрами,
// A8, AD0 — названия сигналов … на прогоне где-то посередине проводника»).
func (b *builder) tapRight(pin Pt, busX float64, name string) { b.tap(pin, busX, name, -1) }

// tapLeft: вывод справа от шины busX.
func (b *builder) tapLeft(pin Pt, busX float64, name string) { b.tap(pin, busX, name, +1) }

// tap: side = +1 — вывод справа от шины, −1 — слева. Если с другой стороны в этой точке шины уже есть вход, вход сдвигается
// по вертикали на 1,27 (иначе два входа напротив читаются как провод, пересекающий шину — замечание Гольцова: «A15–AD4»).
func (b *builder) tap(pin Pt, busX float64, name string, side int) {
	e := Pt{busX + float64(side)*2.54, pin.Y}
	lab := e
	yb := b.busY(busX, pin.Y, side)
	if yb != pin.Y {
		// излом — в 5,08 от шины, а не у самого входа: номер линии остаётся над своим горизонтальным участком
		// и не встаёт под провод соседней линии (проверка листа 14.10.2026: «65/66» налезали друг на друга)
		k := Pt{busX + float64(side)*5.08, pin.Y}
		if math.Abs(pin.X-busX) < 5.08+0.01 {
			k = e
		}
		b.Wire(pin, k, Pt{k.X, yb}, Pt{e.X, yb})
		e = Pt{e.X, yb}
		lab = k
	} else {
		b.Wire(pin, e)
	}
	if side > 0 {
		b.BusEntry(Pt{busX, e.Y + 2.54}, 2.54, -2.54)
	} else {
		b.BusEntry(e, 2.54, 2.54)
	}
	b.Label(name, Pt{lab.X, pin.Y}, side < 0)
}

// busY — точка входа в вертикальную шину busX для вывода на высоте y: та же, если напротив (с другой стороны) в ней
// нет входа, иначе ближайшая свободная со сдвигом на ±1,27.
func (b *builder) busY(busX, y float64, side int) float64 {
	if b.busIn == nil {
		b.busIn = map[[2]int64]int{}
	}
	key := func(yy float64) [2]int64 { return [2]int64{int64(busX*100 + 0.5), int64(yy*100 + 0.5)} }
	for _, d := range []float64{0, 1.27, -1.27, 3.81, -3.81} {
		yy := y + d
		if s, ok := b.busIn[key(yy)]; ok && s != side || ok && d != 0 {
			continue
		}
		if s, ok := b.busIn[key(yy)]; ok && s == side && d == 0 {
			return yy
		}
		b.busIn[key(yy)] = side
		return yy
	}
	return y
}

func (b *builder) gnd(at Pt) { b.Power("GND", at, 0) }
func (b *builder) vcc(at Pt) { b.Power("+5V", at, 0) }
func (b *builder) nc(pins ...Pt) {
	for _, p := range pins {
		b.NoConnect(p)
	}
}

// icLabels — обозначение и тип правее вывода питания сверху, как в принятой схеме.
func (b *builder) icLabels(vccTip Pt) SymOpt {
	if false && b.Sheet.J.RefLeft { // обозначение — только сверху или справа (замечание Гольцова); выбор «почерка» не используется
		r := vccTip.Add(-3.81, -2.54)
		v := vccTip.Add(-3.81, 0)
		return SymOpt{RefAt: &r, ValAt: &v, RefJust: "right", ValJust: "right"}
	}
	r := vccTip.Add(3.81, -2.54)
	v := vccTip.Add(3.81, 0)
	return SymOpt{RefAt: &r, ValAt: &v, RefJust: "left", ValJust: "left"}
}

// Build собирает лист Э3 под вариант.
func Build(lib *Lib, v Variant, seed string) *Sheet {
	b := &builder{Sheet: NewSheet(lib, seed), v: v, refs: map[string]int{}}
	b.Roles = map[string]*Comp{}
	b.Sheet.J = Plain
	if v.Jitter != nil {
		b.Sheet.J = *v.Jitter
	}
	if v.Fixes != nil {
		b.Sheet.Fixes = v.Fixes
		b.FixErrs = append(b.FixErrs, v.Fixes.applyMoves(&b.Sheet.J)...)
	}
	if b.v.Style.Name == "" {
		b.v.Style = Styles["A"]
	}
	b.SetPerpEntries(true) // отводы только Т-образно, 90° (лекция ч1 с. 10 рис. 1.6, типовые замечания); 45° — замечание руководителя 06.10.2026
	setCSNames(v.Decoder)
	if v.Filter == "" {
		v.Filter = "68 н"
		b.v.Filter = v.Filter
	}
	b.Title = TitleBlock{Date: v.Date, Comments: map[int]string{2: v.Student, 3: v.Checker}}
	b.connectors()
	b.mcu()
	b.addrLatch()
	b.y2Reg()
	b.idt()
	b.power()
	b.keyboard()
	b.rowsAndInt()
	b.indicator()
	if v.Decoder {
		b.decoder() // место фиксировано (столбец защёлок); J.DecDX/DecDY больше не используются
	}
	if v.Decoder {
		b.buses26()
	} else {
		b.buses()
	}
	b.Renumber()
	if v.Fixes != nil {
		b.FixErrs = append(b.FixErrs, b.applyValues(v.Fixes)...)
		b.FixErrs = append(b.FixErrs, b.Sheet.applyCenterGateRefs(v.Fixes)...)
	}
	b.notes()
	return b.Sheet
}

// ---------------------------------------------------------------- МК DD3

func (b *builder) mcu() {
	at := Pt{73.66, 78.74}
	opt := b.icLabels(Pt{73.66, 38.1})
	u := b.role("mcu", b.Sym("AT89S53", "DD3", "AT89S53", at, opt))
	b.vcc(u.Pin("40"))
	b.gnd(u.Pin("20"))

	// левая сторона: стробы, INT, WR/RD — метки к шине BL
	left := map[string]string{
		mcuPin(b.v.Y1): nY1, mcuPin(b.v.Y2): nY2,
		"12": "~{INT0}", "13": "~{INT1}", "16": nWR, "17": nRD,
	}
	left[map[string]string{"INT0": "12", "INT1": "13"}[b.v.X2Int]] = nX2stb // строб X2 — тем же именем, что у разъёма и R/W буфера
	if b.v.Decoder {
		left[mcuPin(b.v.CSEn)] = "CS_EN"
	}
	for _, n := range []string{"1", "2", "3", "4", "5", "6", "7", "8", "10", "11", "12", "13", "14", "15", "16", "17"} {
		if name, ok := left[n]; ok {
			b.tapLeft(u.Pin(n), xBL, name)
		} else {
			b.nc(u.Pin(n))
		}
	}
	// правая сторона: AD0..7, A8..10, CS, ALE
	for i := 0; i < 8; i++ {
		b.tapRight(u.Pin(strconv.Itoa(39-i)), xBM, fmt.Sprintf("AD%d", i))
	}
	if b.v.Decoder {
		// ТЗ-2026: весь P2 — старший байт адреса A8..A15 (A13..A15 — на дешифратор CS)
		for i := 0; i < 8; i++ {
			if a := 8 + i; b.v.BufLines > 0 && a >= b.v.BufLines && a <= 12 {
				b.nc(u.Pin(strconv.Itoa(21 + i))) // старшие адреса буфера не нужны (на IDT7005 — земля)
				continue
			}
			b.tapRight(u.Pin(strconv.Itoa(21+i)), xBM, fmt.Sprintf("A%d", 8+i))
		}
		b.nc(u.Pin("29")) // PSEN: ПЗУ нет
		b.tapRight(u.Pin("30"), xBM, nALE)
		b.reset(u)
		return
	}
	for i := 0; i < 3; i++ {
		b.tapRight(u.Pin(strconv.Itoa(21+i)), xBM, fmt.Sprintf("A%d", 8+i))
	}
	cs := map[string]string{
		mcuPin(b.v.CS.Buf): nCSbuf, mcuPin(b.v.CS.Y2): nCSy2,
		mcuPin(b.v.CS.Kb): nCSkb, mcuPin(b.v.CS.Ind): nCSind,
	}
	for n := 24; n <= 28; n++ {
		if name, ok := cs[strconv.Itoa(n)]; ok {
			b.tapRight(u.Pin(strconv.Itoa(n)), xBM, name)
		} else {
			b.nc(u.Pin(strconv.Itoa(n)))
		}
	}
	b.nc(u.Pin("29")) // PSEN: ПЗУ нет
	b.tapRight(u.Pin("30"), xBM, nALE)
	b.reset(u)
}

// reset — сброс, кварц, EA.
func (b *builder) reset(u *Comp) {
	// сброс: C от +5 В на RST, R с RST на GND; керамический 1 мк (замечание Гольцова 08.10.2026: «10 мкФ электролитический —
	// много на сброс, не более 1 мкФ и керамический»), R = 100 к → τ = 100 мс. Цепь RST идёт через шину (к МК и к MR регистра
	// столбцов — сброс устройств по Reset, лекции ч1 с. 76 п. 5), а не проводом сквозь шину.
	rst := u.Pin("9")
	// узел RC — на 5,08 ниже RST: вход в шину слева и выход к выводу 9 справа не напротив (иначе читается как провод
	// сквозь шину или ступенька — проверка листов 09.10.2026)
	node := Pt{31.75, rst.Y + 5.08} // столбец конденсаторов кварца: C сброса над ними — нумерация однозначна
	c := b.Sym("C", b.next("C"), "1 мк", Pt{31.75, node.Y - 3.81}, SymOpt{
		RefAt: ptr(Pt{34.29, node.Y - 5.08}), RefJust: "left", ValAt: ptr(Pt{34.29, node.Y - 2.54}), ValJust: "left"}) // номинал — над проводом RST
	b.role("cRst", c)
	b.Wire(c.Pin("2"), node)
	b.vcc(c.Pin("1"))
	r := b.Sym("R", b.next("R"), "100 к", Pt{31.75, node.Y + 3.81}, SymOpt{
		RefAt: ptr(Pt{34.29, node.Y + 3.81}), RefJust: "left"})
	b.role("rRst", r)
	b.Wire(node, r.Pin("1"))
	b.gnd(r.Pin("2"))
	b.tapRight(node, xBL, "RST")
	b.tapLeft(rst, xBL, "RST")

	// кварц: ZQ1 вертикально, C слева
	x1, x2 := u.Pin("19"), u.Pin("18")
	// нижний вывод кварца — на уровне XTAL2, верхний заводится на XTAL1 слева от шины: ряд EA слева свободен под знак «+5V»
	zq := b.Sym("Crystal", "ZQ1", "12 МГц", Pt{39.37, x2.Y - 3.81}, SymOpt{Rot: 90,
		RefAt: ptr(Pt{39.37, x2.Y - 12.065}), RefJust: "center", // над кварцем, над его верхним проводом; номинал — под обозначением
		ValAt: ptr(Pt{39.37, x2.Y - 9.525}), ValJust: "center"})
	top, bot := zq.Pin("2"), zq.Pin("1")
	b.Wire(top, Pt{43.18, top.Y}, Pt{43.18, x1.Y}, x1)
	b.Wire(bot, x2)
	// обозначения — над конденсаторами (ГОСТ: сверху или справа; раньше «C2» стояло между ними — замечание Михалина)
	ca := b.Sym("C", b.next("C"), "30 п", Pt{31.75, top.Y}, SymOpt{Rot: 90,
		RefAt: ptr(Pt{31.75, top.Y - 3.048}), RefJust: "center", ValAt: ptr(Pt{31.75, top.Y + 3.048}), ValJust: "center"})
	// C3 — на 5,08 ниже вывода кварца: между C2 и C3 помещаются номинал C2 и обозначение C3, не путаясь
	cbY := bot.Y + 5.08
	cb := b.Sym("C", b.next("C"), "30 п", Pt{31.75, cbY}, SymOpt{Rot: 90,
		RefAt: ptr(Pt{31.75, cbY - 3.048}), RefJust: "center", ValAt: ptr(Pt{33.02, cbY + 3.048}), ValJust: "center"})
	b.role("zq", zq)
	b.role("cX1", ca)
	b.role("cX2", cb)
	b.Wire(ca.Pin("2"), top)
	b.Wire(cb.Pin("2"), Pt{bot.X, cbY}, bot)
	g := Pt{27.94, cbY}
	b.Wire(ca.Pin("1"), Pt{27.94, top.Y}, g)
	b.Wire(cb.Pin("1"), g)
	b.gnd(g)

	// EA на +5 В: работа из внутренней Flash
	ea := u.Pin("31")
	// знак питания — влево, не вниз (замечание Михалина: «нельзя подключение к Vcc направлять вниз»)
	b.Wire(ea, Pt{ea.X - 2.54, ea.Y})
	b.Power("+5V", Pt{ea.X - 2.54, ea.Y}, 90)
}

func ptr(p Pt) *Pt { return &p }

// ---------------------------------------------------------------- защёлка адреса DD4

func (b *builder) latch573(ref string, at Pt) *Comp {
	u := b.Sym("74HC573", ref, "74AC573", at, b.icLabels(Pt{at.X, at.Y - 20.32}))
	b.vcc(u.Pin("20"))
	b.gnd(u.Pin("10"))
	// OE → GND
	oe := u.Pin("1")
	b.Wire(oe, Pt{oe.X - 2.54, oe.Y}, Pt{oe.X - 2.54, oe.Y + 1.27})
	b.gnd(Pt{oe.X - 2.54, oe.Y + 1.27})
	return u
}

func (b *builder) addrLatch() {
	u := b.role("latchA", b.latch573("DD4", Pt{142.24, 57.15})) // на полшага ниже рядов МК и IDT: входы в шины не встают напротив друг друга
	for i := 0; i < 8; i++ {
		b.tapLeft(u.Pin(strconv.Itoa(2+i)), xBM, fmt.Sprintf("AD%d", i))
		b.tapRight(u.Pin(strconv.Itoa(19-i)), xBI, fmt.Sprintf("A%d", i))
	}
	b.tapLeft(u.Pin("11"), xBM, nALE)
}

// ---------------------------------------------------------------- регистр Y2 DD5 + DD1.2

func (b *builder) y2Reg() {
	u := b.role("latchY2", b.latch573("DD5", Pt{185.42, 109.22}))
	for i := 0; i < 8; i++ {
		b.tapLeft(u.Pin(strconv.Itoa(2+i)), xBY, fmt.Sprintf("AD%d", i))
		q := u.Pin(strconv.Itoa(19 - i))
		if b.v.Decoder {
			// прямо в шину слева от IDT7005 — она рядом (Михалин: «длина шин минимально возможная — зачем тянем от XS2 к DD8»);
			// у выводов все восемь линий одинаково сдвинуты на 1,27: у шины они встают между рядами IDT7005 — без ступенек у входа
			k := Pt{q.X + 2.54, q.Y}
			b.Wire(q, k, Pt{k.X, q.Y + 1.27})
			b.tapRight(Pt{k.X, q.Y + 1.27}, xBI, fmt.Sprintf("Y2_%d", i))
			continue
		}
		b.tapRight(q, xY2B, fmt.Sprintf("Y2_%d", i))
	}
	// Load = ИЛИ-НЕ(CSy2, WR): вентиль в столбце защёлок под дешифратором, входы — с шины у МК, выход через шину xBY к Load
	ld := u.Pin("11")
	// ниже Load на 7,62: над вентилем — земля дешифратора, между ними ≥ 2,5 мм (иначе «пересечение УГО», как DD3.1/C2)
	gy := ld.Y + 7.62
	g := b.role("norY2", b.Sym("74HC02", "DD1", "74HC02", Pt{147.32, gy}, SymOpt{Unit: 1,
		RefAt: ptr(Pt{147.32, gy - 6.6}), RefJust: "left", HideVal: true})) // над вентилем, правее земли дешифратора
	// выход — через шину xBY (вход и выход шины на разной высоте), а не проводом поперёк неё (проверка листов 09.10.2026)
	b.tapRight(g.Pin("1"), xBY, "LdY2")
	b.tapLeft(ld, xBY, "LdY2")
	b.tapLeft(g.Pin("2"), xBM, nCSy2)
	b.tapLeft(g.Pin("3"), xBM, nWR)
}

// ---------------------------------------------------------------- IDT7005 DD8

func (b *builder) idt() {
	at := Pt{200.66 + dxR, 81.28}
	r, v := Pt{205.74 + dxR, 34.29}, Pt{205.74 + dxR, 36.83}
	u := b.role("idt", b.Sym("IDT7005", "DD8", "IDT7005S55PF", at, SymOpt{RefAt: &r, ValAt: &v, RefJust: "left", ValJust: "left"}))
	// питание: три VCC сверху связаны, GND снизу
	vt := 35.56
	for _, n := range []string{"8", "13", "57"} {
		p := u.Pin(n)
		b.Wire(p, Pt{p.X, vt})
	}
	b.Wire(Pt{u.Pin("8").X, vt}, Pt{u.Pin("57").X, vt})
	b.vcc(Pt{u.Pin("13").X, vt})
	gy := u.Pin("5").Y + 2.54
	for _, n := range []string{"5", "9", "24", "41"} {
		b.Wire(u.Pin(n), Pt{u.Pin(n).X, gy})
	}
	b.Wire(Pt{u.Pin("5").X, gy}, Pt{u.Pin("41").X, gy})
	b.gnd(Pt{u.Pin("24").X, gy})

	if b.v.Decoder {
		b.idt26(u)
		return
	}
	// левый порт — МК
	b.tapLeft(u.Pin("59"), xBI, nCSbuf)
	b.tapLeft(u.Pin("62"), xBI, nRD)
	for i := 0; i <= 10; i++ {
		b.tapLeft(u.Pin(strconv.Itoa(44+i)), xBI, fmt.Sprintf("A%d", i))
	}
	dl := []string{"63", "64", "1", "2", "3", "4", "6", "7"}
	for i, n := range dl {
		b.tapLeft(u.Pin(n), xBI, fmt.Sprintf("AD%d", i))
	}
	// R/WL ← WR: МК и читает, и пишет буфер (табл. 1 ТЗ: процедура доступа «для нечётных M — запись», данные из A —
	// замечание Михалина «не соответствует варианту»). BUSYL, SEML → +5 В (slave, семафоры не используются).
	b.tapLeft(u.Pin("61"), xBI, nWR)
	xl := u.Pin("42").X - 2.54 // от выводов: у ГОСТ-УГО корпус шире
	// SEML, M/S → +5 В (M/S = 1 — одна микросхема, master); BUSY, INT — выходы, свободны («нельзя выходы включать к источнику» —
	// Михалин 19.10.2026)
	for _, n := range []string{"60", "40"} {
		b.Wire(u.Pin(n), Pt{xl, u.Pin(n).Y})
	}
	b.Wire(Pt{xl, u.Pin("60").Y}, Pt{xl, u.Pin("40").Y})
	b.Power("+5V", Pt{xl, u.Pin("60").Y}, 90)
	b.nc(u.Pin("42"), u.Pin("43"))
	if b.v.Decoder {
		// ТЗ-2026: окно 8 КБ, буфер до 2100 байт — нужны A11, A12
		b.tapLeft(u.Pin("55"), xBI, "A11")
		b.tapLeft(u.Pin("56"), xBI, "A12")
	} else {
		// A11L, A12L → GND (буфер ≤ 2 КБ)
		b.Wire(u.Pin("55"), Pt{xl, u.Pin("55").Y})
		b.Wire(u.Pin("56"), Pt{xl, u.Pin("56").Y}, Pt{xl, u.Pin("55").Y})
		b.Wire(Pt{xl, u.Pin("56").Y}, Pt{xl, u.Pin("56").Y + 1.27})
		b.gnd(Pt{xl, u.Pin("56").Y + 1.27})
	}

	// правый порт — независимый доступ внешнего устройства (ТЗ 2.1 п. 6, п. 9 «отдельный разъём с сигналами для доступа к буферу»;
	// замечание Михалина: включение буфера «не верно по сути»): адрес A0R–A12R, данные и строб записи — с разъёма XS2,
	// R/WR ← строб X2 (он же INT1: МК узнаёт о новом отсчёте), CER = 0 (порт выбран всегда), OER = 1 (порт только пишет).
	xr := u.Pin("19").X + 2.54
	cer := u.Pin("22")
	b.Wire(cer, Pt{xr, cer.Y}, Pt{xr, cer.Y - 2.54}) // земля CER — вверх: провод OER идёт правее под ней
	b.Power("GND", Pt{xr, cer.Y - 2.54}, 180)
	b.tapRight(u.Pin("20"), xBR, nX2stb)
	oer := u.Pin("19")
	// «+5V» OER — у шины, за меткой ~{X2stb} строкой ниже: над ней надпись читалась как подчёркнутая (проверка 09.10.2026)
	// метка ~{X2stb} строкой ниже — у вывода (b.Sheet.LabelAtPin), «+5V» — правее неё, ближе к шине
	if b.Sheet.LabelAtPin == nil {
		b.Sheet.LabelAtPin = map[string]bool{}
	}
	b.Sheet.LabelAtPin[nX2stb] = true
	b.Wire(oer, Pt{xr + 5.08, oer.Y})
	b.Power("+5V", Pt{xr + 5.08, oer.Y}, 270)
	b.Wire(u.Pin("21"), Pt{xr, u.Pin("21").Y})
	b.Power("+5V", Pt{xr, u.Pin("21").Y}, 270)
	b.nc(u.Pin("38"), u.Pin("39"))
	last := 12
	if !b.v.Decoder {
		last = 10 // ТЗ-2025: окно 2 КБ, A11R, A12R → GND
		b.Wire(u.Pin("26"), Pt{xr, u.Pin("26").Y})
		b.Wire(u.Pin("25"), Pt{xr, u.Pin("25").Y}, Pt{xr, u.Pin("26").Y})
		b.Wire(Pt{xr, u.Pin("25").Y}, Pt{xr, u.Pin("25").Y + 1.27})
		b.gnd(Pt{xr, u.Pin("25").Y + 1.27})
	}
	for i := 0; i <= last; i++ {
		b.tapRight(u.Pin(strconv.Itoa(37-i)), xBR, fmt.Sprintf("X2_A%d", i))
	}
	dr := []string{"10", "11", "12", "14", "15", "16", "17", "18"}
	for i, n := range dr {
		b.tapRight(u.Pin(n), xBR, fmt.Sprintf("X2_%d", i))
	}
}

// ---------------------------------------------------------------- разъёмы XS2 (X2), XS3 (Y)

const (
	xConn = 256.54 + dxR // точка подключения выводов разъёмов
	yXS2  = 40.64        // XS2 (доступ к буферу, 23 контакта) — отдельным столбцом справа, начиная выше
	yXS3  = 106.68
)

func (b *builder) connectors() {
	// XS2 — отдельный разъём доступа к буферу (ТЗ 2.1 п. 9): строб записи X2, данные X2_0…7, адрес X2_A0…A12, GND
	x2 := []ConnPin{{Signal: "~{X2stb}"}}
	for i := 0; i < 8; i++ {
		x2 = append(x2, ConnPin{Signal: fmt.Sprintf("X2_%d", i)})
	}
	for i := 0; i <= b.x2AddrLast() && !b.v.Decoder; i++ { // ТЗ-2026: адреса у внешнего устройства нет — только данные и строб
		x2 = append(x2, ConnPin{Signal: fmt.Sprintf("X2_A%d", i)})
	}
	x2 = append(x2, ConnPin{Signal: "GND"})
	y := []ConnPin{{Signal: "~{Y1stb}"}, {Signal: "~{Y2stb}"}}
	for i := 0; i < 8; i++ {
		y = append(y, ConnPin{Signal: fmt.Sprintf("Y2_%d", i)})
	}
	y = append(y, ConnPin{Signal: "GND"})
	pwr := []ConnPin{{Signal: "+5V", Power: true}, {Signal: "GND", Power: true}} // имя как у знаков питания на листе
	cs := b.v.Style.Conn
	if b.v.Style.Sections {
		// один XS1: XS1.1 — X2, XS1.2 — Y, XS1.3 — питание; нумерация контактов сквозная
		b.lib.AddConn("CONN_XS", [][]ConnPin{x2, y, pwr}, cs)
		b.connBase = map[string]int{"x2": 0, "y": len(x2), "pwr": len(x2) + len(y)}
		return
	}
	b.lib.AddConn("CONN_X2", [][]ConnPin{x2}, cs)
	b.lib.AddConn("CONN_Y", [][]ConnPin{y}, cs)
	b.lib.AddConn("CONN_PWR", [][]ConnPin{pwr}, cs)
}

// conn ставит разъём (или его часть при Sections).
func (b *builder) conn(role, which, sym, ref string, at Pt) *Comp {
	if b.v.Style.Sections {
		unit := map[string]int{"x2": 1, "y": 2, "pwr": 3}[which]
		c := b.role(role, b.Sym("CONN_XS", "XS1", "", at, SymOpt{HideVal: true, Unit: unit}))
		c.PinBase = b.connBase[which]
		return c
	}
	return b.role(role, b.Sym(sym, ref, "", at, SymOpt{HideVal: true}))
}

func (b *builder) placeConnXY() {
	const bx = 250.19 + dxR - 6.35 // шина к XS3 (Y): провод до вывода ≥ 7,62
	// XS2 — разъём доступа к буферу (правый порт IDT целиком): отдельным столбцом справа, шина bx2 — продолжение верхней шины
	x2c := xConn + 40.64
	bx2 := x2c - 12.7 // провод от шины до вывода ≥ 7,62: номер линии и имя сигнала не слипаются
	c := b.conn("xsX2", "x2", "CONN_X2", "XS2", Pt{x2c, yXS2})
	names := []string{nX2stb}
	for i := 0; i < 8; i++ {
		names = append(names, fmt.Sprintf("X2_%d", i))
	}
	for i := 0; i <= b.x2AddrLast(); i++ {
		names = append(names, fmt.Sprintf("X2_A%d", i))
	}
	var lastY float64
	for i, n := range names {
		p := cp(c, 1+i)
		b.Wire(p, Pt{bx2 + 2.54, p.Y})
		b.BusEntry(Pt{bx2, p.Y + 2.54}, 2.54, -2.54)
		b.Label(n, Pt{bx2 + 2.54, p.Y}, false)
		lastY = p.Y
	}
	gp := cp(c, 1+len(names))
	b.Wire(gp, Pt{gp.X - 1.27, gp.Y}, Pt{gp.X - 1.27, gp.Y + 1.27})
	b.gnd(Pt{gp.X - 1.27, gp.Y + 1.27})
	b.Bus(Pt{xBR, yTop}, Pt{bx2, yTop}, Pt{bx2, lastY + 2.54})

	// XS3: стробы Y1/Y2 с P1, данные Y2 с DD5
	c = b.conn("xsY", "y", "CONN_Y", "XS3", Pt{xConn, yXS3})
	for i, n := range []string{nY1, nY2} {
		b.tapLeft(cp(c, 1+i), bx, n) // в шину разъёма (она продолжена до верхней шины), а не напротив выводов IDT
	}
	for i := 0; i < 8; i++ {
		p := cp(c, 3+i)
		b.Wire(p, Pt{bx + 2.54, p.Y})
		b.BusEntry(Pt{bx, p.Y + 2.54}, 2.54, -2.54)
		b.Label(fmt.Sprintf("Y2_%d", i), Pt{bx + 2.54, p.Y}, false)
	}
	gp = cp(c, 11)
	b.Wire(gp, Pt{gp.X - 1.27, gp.Y}, Pt{gp.X - 1.27, gp.Y + 1.27})
	b.gnd(Pt{gp.X - 1.27, gp.Y + 1.27})
	// шина Y2: от DD5 вниз, вправо под IDT, вверх к разъёму
	// ниже земли IDT7005 (корпус удлинён на 2,54) и между отводами XS3
	b.Bus(Pt{xY2B, 96.52 + 2.54}, Pt{xY2B, 134.62}, Pt{bx, 134.62})
	b.Bus(Pt{bx, yTop}, Pt{bx, cp(c, 10).Y + 2.54}) // от верхней шины: стробы Y1/Y2 с МК и данные Y2
}

// ---------------------------------------------------------------- клавиатура

// раскладка по рис. 4 ТЗ: [строка][столбец]
func keyLegend(cols, rows int) [][]string {
	if cols == 4 {
		return [][]string{{"1", "2", "3", "Т"}, {"4", "5", "6", "С"}, {"7", "8", "9", "0"}}
	}
	return [][]string{{"1", "2", "3"}, {"4", "5", "6"}, {"7", "8", "9"}, {"0", "Т", "С"}}
}

const (
	kbX0    = 78.74  // первый столбец (вся клавиатура левее на 5,08: справа от C строк — их обозначение и номинал)
	kbDX    = 12.7   // шаг столбцов
	kbRow0  = 182.88 // первая строка
	kbDY    = 12.7
	kbVcc   = 68.58 // вертикаль +5 В подтяжек
	kbPull  = 72.39
	kbRser  = 133.35
	kbC     = 138.43 // до вертикали строк 8,89 мм: метка «RowN» между точками, справа от C — его обозначение и номинал
	kbRowX0 = 147.32 // вертикали строк к 244 и «И» (шаг 2,54: «расстояние между проводниками не менее 2 мм», лекция ч1 с. 10)
	kbColY  = 154.94
)

func (b *builder) rowY(r int) float64 { return kbRow0 + float64(r)*b.Sheet.J.KbDY }

func (b *builder) keyboard() {
	v := b.v
	// DD2 74HC173 — столбцы
	at := Pt{53.34, 157.48} // левее: правый край корпуса не под «+5V» подтяжек (клавиатура сдвинута влево под номиналы)
	u := b.role("kb173", b.Sym("74HC173", "DD2", "74HC173", at, b.icLabels(Pt{at.X, at.Y - 22.86})))
	b.vcc(u.Pin("16"))
	b.gnd(u.Pin("8"))
	for i := 0; i < 4; i++ {
		b.tapLeft(u.Pin(strconv.Itoa(14-i)), xBK, fmt.Sprintf("AD%d", i))
	}
	// Oe1, Oe2 → GND (выходы всегда открыты)
	o1, o2 := u.Pin("1"), u.Pin("2")
	xo := o1.X - 2.54
	b.Wire(o1, Pt{xo, o1.Y}, Pt{xo, o2.Y})
	b.Wire(o2, Pt{xo, o2.Y})
	b.gnd(Pt{xo, o2.Y}) // вниз, под M, N — до E1 свободно
	// E1, E2 ← CSkb
	e1, e2 := u.Pin("9"), u.Pin("10")
	b.tapLeft(e2, xBK, nCSkb)
	b.Wire(e1, Pt{e1.X - 5.08, e1.Y}, Pt{e1.X - 5.08, e2.Y})
	// Cp ← WR: фронт в конце записи, данные на P0 стоят уже сотни нс (ч1 лекций, с. 76–78);
	// E1, E2 = CSkb разрешают запись только при обращении к клавиатуре
	b.tapLeft(u.Pin("7"), xBK, nWR)
	// MR ← RST: при сбросе МК столбцы обнуляются
	b.tapLeft(u.Pin("15"), xBK, "RST")

	// выходы Q → шина столбцов
	xc := 85.09
	for i := 0; i < v.Cols; i++ {
		q := u.Pin(strconv.Itoa(3 + i))
		e := Pt{xc - 2.54, q.Y}
		b.Wire(q, e)
		b.BusEntry(e, 2.54, 2.54)
		b.Label(fmt.Sprintf("Col%d", i+1), Pt{q.X + 1.27, q.Y}, false)
	}
	for i := v.Cols; i < 4; i++ {
		b.nc(u.Pin(strconv.Itoa(3 + i)))
	}
	lastCol := kbX0 + float64(v.Cols-1)*kbDX
	// шина продлена за крайние отводы: вход Т-образный, а не в угол или в конец шины (проверка 09.10.2026)
	b.Bus(Pt{xc, u.Pin("3").Y - 2.54}, Pt{xc, kbColY}, Pt{lastCol + 5.08, kbColY})
	if kbX0-2.54 < xc {
		b.Bus(Pt{xc, kbColY}, Pt{kbX0 - 2.54, kbColY})
	}

	legend := keyLegend(v.Cols, v.Rows)
	lastRow := b.rowY(v.Rows - 1)
	// столбцы: отвод с шины, диод катодом к столбцу, вертикаль вниз
	for c := 0; c < v.Cols; c++ {
		x := kbX0 + float64(c)*kbDX
		top := Pt{x, kbColY + 2.54}
		b.BusEntry(Pt{x + 2.54, kbColY}, -2.54, 2.54)
		b.Label(fmt.Sprintf("Col%d", c+1), top.Add(0, 1.905), false) // ниже номера линии под шиной
		d := b.role(fmt.Sprintf("vd%d", c), b.Sym("D", b.next("VD"), "КД521А", Pt{x, 163.83}, SymOpt{Rot: 270,
			RefAt: ptr(Pt{x + 2.54, 163.83}), RefJust: "left", HideVal: true}))
		b.Wire(top, d.Pin("1"))
		b.Wire(d.Pin("2"), Pt{x, lastRow - 3.81})
	}
	// кнопки: SB нумеруются по столбцам сверху вниз
	for c := 0; c < v.Cols; c++ {
		x := kbX0 + float64(c)*kbDX
		for r := 0; r < v.Rows; r++ {
			y := b.rowY(r) - 3.81
			sw := b.role(fmt.Sprintf("sb%d_%d", c, r), b.Sym("SW_Push", b.next("SB"), legend[r][c], Pt{x + 5.08, y}, SymOpt{
				RefAt: ptr(Pt{x + 5.08, y - 6.35}), ValAt: ptr(Pt{x + 5.08, y - 4.445})}))
			p2 := sw.Pin("2")
			b.Wire(p2, Pt{p2.X, b.rowY(r)})
		}
	}
	// строки: подтяжка 2k к +5 В, последовательный 10k, C на GND (3RC ≥ 5 мс)
	b.vcc(Pt{kbVcc, b.rowY(0) - 2.54}) // ниже — надпись «+5V» не заходит под корпус DD2 с полями
	b.Wire(Pt{kbVcc, b.rowY(0) - 2.54}, Pt{kbVcc, lastRow})
	pull := make([]*Comp, v.Rows)
	for r := 0; r < v.Rows; r++ {
		y := b.rowY(r)
		pull[r] = b.role(fmt.Sprintf("pull%d", r), b.Sym("R", b.next("R"), "2 к", Pt{kbPull, y}, SymOpt{Rot: 90,
			RefAt: ptr(Pt{kbPull, y - 2.54}), ValAt: ptr(Pt{kbPull, y + 2.54})})) // обозначение над корпусом, номинал — под ним
		b.Wire(Pt{kbVcc, y}, pull[r].Pin("1"))
	}
	for r := 0; r < v.Rows; r++ {
		y := b.rowY(r)
		rs := b.role(fmt.Sprintf("ser%d", r), b.Sym("R", b.next("R"), "10 к", Pt{kbRser, y}, SymOpt{Rot: 90,
			RefAt: ptr(Pt{kbRser, y - 2.54}), ValAt: ptr(Pt{kbRser, y + 2.54})})) // обозначение над корпусом, номинал — под ним
		b.Wire(pull[r].Pin("2"), rs.Pin("1"))
		b.Wire(rs.Pin("2"), Pt{kbC, y})
	}
	for r := 0; r < v.Rows; r++ {
		y := b.rowY(r)
		c := b.Sym("C", b.next("C"), "220 н", Pt{kbC, y + 3.81}, SymOpt{
			RefAt: ptr(Pt{kbC + 2.54, y + 2.54}), RefJust: "left", // справа от обкладок, левее вертикалей строк
			ValAt: ptr(Pt{kbC + 2.54, y + 5.08}), ValJust: "left"})
		b.gnd(c.Pin("2"))
		b.role(fmt.Sprintf("ck%d", r), c)
	}
}

// ---------------------------------------------------------------- строки → 244, «И» → INT; OR → OE 244

func (b *builder) rowsAndInt() {
	v := b.v
	at := Pt{173.99, 195.58}
	u := b.role("buf", b.Sym("74HC244", "DD7", "74AC244", at, b.icLabels(Pt{at.X, at.Y - 20.32})))
	b.vcc(u.Pin("20"))
	b.gnd(u.Pin("10"))
	in := []string{"2", "4", "6", "8"}
	outs := []string{"18", "16", "14", "12"}

	// «И» по строкам: 3 строки — 74HC11 (3И), 4 строки — 74HC21 (4И)
	andSym, andIn, andOut := "74HC11", []string{"1", "2", "13"}, "12"
	if v.Rows == 4 {
		andSym, andIn, andOut = "74HC21", []string{"1", "2", "4", "5"}, "6"
	}
	ga := b.role("and", b.Sym(andSym, "DD6", andSym, Pt{168.91, 160.02}, SymOpt{Unit: 1,
		RefAt: ptr(Pt{166.37, 153.67}), RefJust: "left", HideVal: true}))
	for r := 0; r < v.Rows; r++ {
		y := b.rowY(r)
		x := kbRowX0 + float64(r)*2.54
		name := fmt.Sprintf("Row%d", r+1)
		b.Label(name, Pt{kbC + 1.27, y}, false)
		a := ga.Pin(andIn[r])
		pin := u.Pin(in[r])
		b.Wire(Pt{kbC, y}, Pt{x, y})
		b.Wire(Pt{x, y}, Pt{x, a.Y}, a)
		if r == 0 {
			b.Wire(Pt{x, y}, pin)
		} else {
			b.Wire(Pt{x, pin.Y}, pin)
		}
		b.tapRight(u.Pin(outs[r]), xBD, fmt.Sprintf("AD%d", r))
	}
	// выход «И» → вход прерывания клавиатуры
	b.tapRight(ga.Pin(andOut), xBD, "~{"+v.KbInt+"}")

	// неиспользуемые входы 244 → GND
	unused := []string{"8", "17", "15", "13", "11"}[v.Rows-3:]
	xg := 160.02
	var ys []float64
	for _, n := range unused {
		p := u.Pin(n)
		b.Wire(p, Pt{xg, p.Y})
		ys = append(ys, p.Y)
	}
	b.Wire(Pt{xg, ys[0]}, Pt{xg, ys[len(ys)-1]})
	b.gnd(Pt{xg, ys[len(ys)-1]}) // земля сразу под последним входом: ниже её планка упиралась в номер вывода EZ1 (проверка 09.10.2026)
	// ТЗ-2026: на шину данных — все 8 выходов 244 (неиспользуемые входы на земле — читаются нули, шина не висит в третьем
	// состоянии на старших битах; совет Гольцова 19.10.2026 «на шину данных лучше подавать все 8 бит с регистра считывания клавиатуры»)
	for r := v.Rows; r < 4; r++ {
		if v.Decoder {
			b.tapRight(u.Pin(outs[r]), xBD, fmt.Sprintf("AD%d", r))
		} else {
			b.nc(u.Pin(outs[r]))
		}
	}
	for i, n := range []string{"3", "5", "7", "9"} { // 2Y0…2Y3 → AD4…AD7 по порядку
		if v.Decoder {
			b.tapRight(u.Pin(n), xBD, fmt.Sprintf("AD%d", 4+i))
		} else {
			b.nc(u.Pin(n))
		}
	}

	// 1OE, 2OE ← ИЛИ(CSkb, RD): чтение строк только при обращении к клавиатуре
	// вентиль отодвинут от шины: метка ~{CS_kbd} у входа в шину не наезжает на номер вывода
	orU, orA, orB, orY := 1, "1", "2", "3"
	if v.Decoder { // ТЗ-2026: часть 1 — CE левого порта IDT7005 (выше и левее), эта — вторая
		orU, orA, orB, orY = 2, "4", "5", "6"
	}
	g := b.role("or", b.Sym("74HC32", "DD9", "74HC32", Pt{218.44, 213.36}, SymOpt{Unit: orU,
		RefAt: ptr(Pt{215.9, 207.01}), RefJust: "left", HideVal: true}))
	b.tapLeft(g.Pin(orA), xBD, nCSkb)
	b.tapLeft(g.Pin(orB), xBD, nRD)
	o := g.Pin(orY)
	oe1, oe2 := u.Pin("1"), u.Pin("19")
	loopY := max(220.98, b.rowY(v.Rows-1)+5.08) // ниже выхода DD9.1 и последней строки клавиатуры
	b.Wire(o, Pt{228.6, o.Y}, Pt{228.6, loopY}, Pt{157.48, loopY}, Pt{157.48, oe1.Y}, oe1)
	b.Wire(Pt{157.48, oe2.Y}, oe2)
}

// ---------------------------------------------------------------- индикатор: DD10 + DD1.3 + R + HG1

func (b *builder) indicator() {
	at := Pt{238.76 + dxInd, 171.45} // центр — как у IDT7005 над ним: один столбец, нумерация однозначна
	u := b.role("latchInd", b.latch573("DD10", at))
	for i := 0; i < 8; i++ {
		b.tapLeft(u.Pin(strconv.Itoa(2+i)), xBD, fmt.Sprintf("AD%d", i))
	}
	ld := u.Pin("11")
	// ниже Load на 5,08: иначе верхняя грань вентиля ложится на провод D7 (замечание Михалина: «пересечения УГО, см. DD3.1»)
	gy := ld.Y + 5.08
	g := b.role("norInd", b.Sym("74HC02", "DD1", "74HC02", Pt{ld.X - 15.24, gy}, SymOpt{Unit: 2, // центр — под вентилем ИЛИ DD9: один столбец
		RefAt: ptr(Pt{ld.X - 20.32, gy - 6.6}), RefJust: "left", HideVal: true})) // над вентилем
	o := g.Pin("4")
	b.Wire(o, Pt{o.X, ld.Y}, ld) // излом сразу у выхода: до провода OE→земля регистра ≥ 2,54
	b.tapLeft(g.Pin("5"), xBD, nCSind)
	b.tapLeft(g.Pin("6"), xBD, nWR)
	b.indicatorOut(u, dxInd)
}

// indicatorOut — Q регистра индикатора → шина → R → шина → сегменты HG1.
func (b *builder) indicatorOut(u *Comp, dxInd float64) {
	// Q → шина → R → шина → сегменты
	xq, xs := 259.08+dxInd, 281.94+dxInd+5.08 // провода к шинам ≥ 7,62: номер линии и имя сигнала не теснятся
	for i := 0; i < 8; i++ {
		q := u.Pin(strconv.Itoa(19 - i))
		b.tapRight(q, xq, fmt.Sprintf("Q%d", i))
	}
	seg := []string{"a", "b", "c", "d", "e", "f", "g", "dp"}
	y0 := 154.94 // на полшага (1,27) от выводов регистра и индикатора: входы в шины не встают напротив друг друга
	pitch := 5.08
	if b.showValues() {
		pitch = 7.62 // номинал под резистором, обозначение следующего — над ним: шаг шире
	}
	for i := 0; i < 8; i++ {
		y := y0 + float64(i)*pitch
		r := b.role(fmt.Sprintf("rseg%d", i), b.Sym("R", b.next("R"), "330", Pt{270.51 + dxInd + 2.54, y}, SymOpt{Rot: 90,
			RefAt: ptr(Pt{270.51 + dxInd + 2.54, y - 2.286}), RefJust: "center",
			ValAt: ptr(Pt{270.51 + dxInd + 2.54, y + 2.286}), ValJust: "center"})) // обозначение над резистором, номинал — под ним
		b.tapLeft(r.Pin("1"), xq, fmt.Sprintf("Q%d", i)) // вход напротив выхода регистра сдвигается (busY)
		b.tapRight(r.Pin("2"), xs, seg[i])
	}
	// шины продлены за крайние входы на 2,54: все входы Т-образные, не в конец шины (проверка листа 14.10.2026)
	b.Bus(Pt{xq, 158.75}, Pt{xq, y0 + 2.54})
	b.Bus(Pt{xq, y0 + 2.54}, Pt{xq, y0 + 7*pitch + 5.08})
	sym, val := "FYS-5612AX", "FYS-5612AX"
	if b.v.Anode {
		sym, val = "FYS-5612BX", "FYS-5612BX"
	}
	hg := b.role("hg", b.Sym(sym, "HG1", val, Pt{303.53 + dxInd, 166.37}, SymOpt{
		RefAt: ptr(Pt{303.53 + dxInd, 149.86}), ValAt: ptr(Pt{303.53 + dxInd, 152.4}), RefJust: "center", ValJust: "center"}))
	pins := []string{"7", "6", "4", "2", "1", "9", "10", "5"}
	for i, n := range pins {
		b.tapLeft(hg.Pin(n), xs, seg[i])
	}
	b.Bus(Pt{xs, y0}, Pt{xs, y0 + 7*pitch + 5.08})
	c1, c2 := hg.Pin("3"), hg.Pin("8")
	xc := c1.X + 2.54
	b.Wire(c1, Pt{xc, c1.Y}, Pt{xc, c2.Y})
	b.Wire(c2, Pt{xc, c2.Y})
	if b.v.Anode {
		b.Wire(Pt{xc, c1.Y}, Pt{xc, c1.Y - 2.54})
		b.vcc(Pt{xc, c1.Y - 2.54})
	} else {
		b.Wire(Pt{xc, c2.Y}, Pt{xc, c2.Y + 1.27})
		b.gnd(Pt{xc, c2.Y + 1.27})
	}
}

// ---------------------------------------------------------------- питание: XS1, 470u, 68n на каждый корпус

func (b *builder) power() {
	mark := b.mark() // полоса фильтров с XS1 сдвигается целиком (J.PwrDY)
	yv, yg := 238.76, 248.92
	x := 31.75 // столбец сброса и кварца: C сброса, C кварца, C 470 мк — сверху вниз
	b.vcc(Pt{x, yv - 2.54})
	b.Wire(Pt{x, yv - 2.54}, Pt{x, yv})
	ce := b.Sym("C_Polarized", b.next("C"), "470 мк", Pt{x, (yv + yg) / 2}, SymOpt{
		RefAt: ptr(Pt{x - 2.54, (yv+yg)/2 - 1.27}), RefJust: "right", // слева: справа — первый фильтр
		ValAt: ptr(Pt{x - 2.54, (yv+yg)/2 + 1.27}), ValJust: "right"})
	b.role("filter0", ce)
	b.Wire(Pt{x, yv}, ce.Pin("1"))
	b.Wire(ce.Pin("2"), Pt{x, yg})
	b.Wire(Pt{x, yg}, Pt{x, yg + 1.27})
	b.gnd(Pt{x, yg + 1.27})
	xs := x + 8.89 // последний фильтр заметно левее столбца конденсаторов клавиатуры (нумерация, NumberingDoubts)
	pitch := 8.89
	if b.v.Decoder {
		xs, pitch = x+8.89, 8.89 // 11 фильтров: последний левее столбца C клавиатуры больше чем на 7,62
	}
	n := 10 // по конденсатору на корпус DD
	if b.v.Decoder {
		n = 11 // + дешифратор
	}
	for i := 0; i < n; i++ {
		cx := xs + float64(i)*pitch
		// обозначение справа над обкладками: между соседями 8,89 мм, справа от обкладок места нет (проверка листов 09.10)
		c := b.Sym("C", b.next("C"), b.v.Filter, Pt{cx, (yv + yg) / 2}, SymOpt{
			RefAt: ptr(Pt{cx + 0.635, (yv+yg)/2 - 2.54}), RefJust: "left", ValAt: ptr(Pt{cx + 0.635, (yv+yg)/2 + 2.54}), ValJust: "left"})
		b.filterCs = append(b.filterCs, c)
		b.role(fmt.Sprintf("filter%d", i+1), c)
		b.Wire(Pt{cx, yv}, c.Pin("1"))
		b.Wire(c.Pin("2"), Pt{cx, yg})
	}
	last := xs + float64(n-1)*pitch
	b.Wire(Pt{x, yv}, Pt{last, yv})
	b.Wire(Pt{x, yg}, Pt{last, yg})
	xs1At := Pt{175.26 + b.Sheet.J.XS1DX, yv + b.Sheet.J.XS1DY}
	xc := b.conn("xsPwr", "pwr", "CONN_PWR", "XS1", xs1At)
	p1, p2 := cp(xc, 1), cp(xc, 2)
	b.Wire(Pt{last, yv}, Pt{p1.X, yv}, p1)
	xs1GndX := xs1At.X - 6.35
	b.Wire(Pt{last, yg}, Pt{xs1GndX, yg}, Pt{xs1GndX, p2.Y}, p2)
	b.moveSince(mark, 0, b.Sheet.J.PwrDY)

	if b.v.Decoder {
		b.placeConn26()
		return
	}
	b.placeConnXY()
}

// ---------------------------------------------------------------- примечание над штампом

func (b *builder) notes() {
	andUnused := "3, 4, 5, 9, 10, 11"
	if b.v.Rows == 4 {
		andUnused = "9, 10, 12, 13"
	}
	nor, and, or := b.Roles["norY2"].Ref, b.Roles["and"].Ref, b.Roles["or"].Ref
	lines := []string{
		"Примечания",
		fmt.Sprintf("1. %s подключить в непосредственной близости от выводов питания микросхем DD1–DD%d.", refRanges(b.filterCs), len(b.filterCs)),
		fmt.Sprintf("2. %s — вывод 7 на GND, вывод 14 к +5 В.", joinRefs(nor, and, or)),
		fmt.Sprintf("3. Неиспользуемые входы к GND: %s%s выв. %s; %s выв. %s.", nor+" выв. 8, 9, 11, 12; ", and, andUnused, or, map[bool]string{false: "4, 5, 9, 10, 12, 13", true: "9, 10, 12, 13"}[b.v.Decoder]),
		fmt.Sprintf("4. %s, %s устанавливать рядом с ZQ1.", b.Roles["cX1"].Ref, b.Roles["cX2"].Ref),
	}
	if b.Fixes != nil {
		for _, l := range b.Fixes.NoteAdd {
			lines = append(lines, fmt.Sprintf("%d. %s", len(lines), strings.TrimSpace(l)))
		}
		var errs []string
		lines, errs = b.Fixes.replaceNotes(lines)
		b.FixErrs = append(b.FixErrs, errs...)
	}
	if b.v.Decoder {
		// «примечание д.б. выравнено по нижнему краю к рамке» (Михалин, 16.10.2026): нижняя строка — над основной надписью
		at := Pt{229.87, 231.14}
		if b.Fixes != nil && b.Fixes.NoteFrame {
			// keep the anchor fixed relative to the frame when the rest of the sheet is jittered.
			at.X += b.Sheet.J.NoteFixDX - b.Sheet.J.ShiftX
			at.Y += b.Sheet.J.NoteFixDY - b.Sheet.J.ShiftY
		}
		b.TextBottom(strings.Join(lines, "\n"), at, b.Sheet.J.NoteFont)
		return
	}
	b.Text(strings.Join(lines, "\n"), Pt{229.87 + b.Sheet.J.NoteDX, 206.375 + b.notesDY() + b.Sheet.J.NoteDY}, b.Sheet.J.NoteFont)
}

// joinRefs — «DD3, DD6, DD10» в порядке номеров.
func joinRefs(refs ...string) string {
	sort.Slice(refs, func(i, j int) bool { return refNum(refs[i]) < refNum(refs[j]) })
	return strings.Join(refs, ", ")
}

// refRanges — «C5–C10, C14–C17»: подряд идущие номера сворачиваются в диапазон.
func refRanges(cs []*Comp) string {
	var nums []int
	prefix := ""
	for _, c := range cs {
		prefix = refPrefix(c.Ref)
		nums = append(nums, refNum(c.Ref))
	}
	sort.Ints(nums)
	var parts []string
	for i := 0; i < len(nums); {
		j := i
		for j+1 < len(nums) && nums[j+1] == nums[j]+1 {
			j++
		}
		switch {
		case j == i:
			parts = append(parts, fmt.Sprintf("%s%d", prefix, nums[i]))
		case j == i+1:
			parts = append(parts, fmt.Sprintf("%s%d, %s%d", prefix, nums[i], prefix, nums[j]))
		default:
			parts = append(parts, fmt.Sprintf("%s%d–%s%d", prefix, nums[i], prefix, nums[j]))
		}
		i = j + 1
	}
	return strings.Join(parts, ", ")
}

// ---------------------------------------------------------------- дешифратор CS (ТЗ-2026, рис. 6)

func (b *builder) decoder() {
	// в столбце защёлок под защёлкой адреса (рис. Прил. А методички: DC рядом с RG); адрес и CS_EN — с шины у МК, выходы CS — на шину xBY
	at := Pt{142.24, 102.87} // на полшага от рядов МК и регистра Y2 (входы в шины не напротив)
	u := b.role("dec", b.Sym("74HC138", "DD11", "74HC138", at, b.icLabels(Pt{at.X, at.Y - 15.24})))
	b.vcc(u.Pin("16"))
	b.gnd(u.Pin("8"))
	for i, n := range []string{"1", "2", "3"} {
		b.tapLeft(u.Pin(n), xBM, fmt.Sprintf("A%d", 13+i))
	}
	// Ē0, Ē1 → GND; E2 ← CS_EN
	e0, e1 := u.Pin("4"), u.Pin("5")
	xg := e0.X - 5.08 // земля левее подвода CS_EN к E3
	b.Wire(e0, Pt{xg, e0.Y}, Pt{xg, e1.Y}, e1)
	b.gnd(Pt{xg, e1.Y}) // вниз (не поворачиваем GND): провод CS_EN подходит к E3 снизу, под землёй свободно
	e3 := u.Pin("6")
	yc := e3.Y + 5.08
	b.Wire(Pt{e3.X - 1.27, yc}, Pt{e3.X - 1.27, e3.Y}, e3)
	b.tapLeft(Pt{e3.X - 1.27, yc}, xBM, "CS_EN")
	// выходы Yn → CS по варианту
	yPin := []string{"15", "14", "13", "12", "11", "10", "9", "7"}
	cs := map[string]string{b.v.CS.Buf: nCSbuf, b.v.CS.Y2: nCSy2, b.v.CS.Ind: nCSind, b.v.CS.Kb: nCSkb}
	for n := 0; n < 8; n++ {
		p := u.Pin(yPin[n])
		name, ok := cs[fmt.Sprintf("Y%d", n)]
		if !ok {
			b.nc(p)
			continue
		}
		b.tapRight(p, xBY, name)
	}
}

// ---------------------------------------------------------------- шины

func (b *builder) busNames() {
	st := b.v.Style
	t := func(s string, at Pt) { b.Text(s, at, 2.5) }
	switch {
	case st.BusNames && b.v.Decoder: // ТЗ-2026: одна основная шина (от МК до IDT7005, регистров и разъёмов), столбцы, индикатор
		dxI := dxInd
		t("B1", Pt{xBM + 1.27, yTop + 1.27})
		t("B2", Pt{88.9, kbColY - 3.81})
		t("B3", Pt{259.08 + dxI + 1.27, 148.59})
		t("B4", Pt{281.94 + dxI + 5.08 + 1.27, 148.59})
	case st.BusNames: // ГОСТ: шины Bx
		t("B1", Pt{xBM + 1.27, yTop + 1.27})
		t("B1", Pt{xBD + 1.27, yH2 + 1.27})
		t("B2", Pt{xY2B + 1.27, 128.27})
		t("B3", Pt{88.9, kbColY - 3.81})
		t("B4", Pt{259.08 + dxInd + 1.27, 148.59})
		t("B5", Pt{281.94 + dxInd + 5.08 + 1.27, 148.59})
	case st.MainBus != "":
		t(st.MainBus, Pt{xBM + 1.27, yTop + 1.27})
	}
}

func (b *builder) buses() {
	b.busNames()
	b.Bus(Pt{xBL, 101.6}, Pt{xBL, yTop}, Pt{xBR, yTop}, Pt{xBR, 121.92})
	b.Bus(Pt{xBM, yTop}, Pt{xBM, yH2})
	b.Bus(Pt{xBI, yTop}, Pt{xBI, 121.92})
	b.Bus(Pt{xBM, yH1}, Pt{xBK, yH1}, Pt{xBK, 177.8})
	b.Bus(Pt{xBM, yH2}, Pt{xBD, yH2}, Pt{xBD, 218.44})
	b.Bus(Pt{xBY, 88.9}, Pt{xBY, yH2})
}

// x2AddrLast — старший разряд адреса правого порта на разъёме: A12 (ТЗ-2026, окно 8 КБ) или A10 (ТЗ-2025, 2 КБ).
func (b *builder) x2AddrLast() int {
	if b.v.Decoder {
		return 12
	}
	return 10
}

// ---------------------------------------------------------------- ТЗ-2026: IDT7005 по схеме методички

// Включение буфера (замечания Михалина 06.10–19.10.2026; ответ 19.10: «нельзя выходы включать к источнику; кто управляет буфером?
// какие операции слева и справа должны быть по ТЗ?; DD11, DD12 не требуются»). Буфером управляет МК: оба порта выбираются CS_buf
// и получают адрес с шины МК (рис. Прил. А методички). Слева — только чтение МК (OEL ← RD, R/WL = 1), справа — только запись X2
// (R/WR ← WR, OER = 1, данные — с разъёма X2): обработчик INT1 по стробу X2 делает movx-запись по адресу «головы», и в ячейку
// попадает байт X2 с разъёма. M/S = 1 (одна микросхема — master), выходы BUSY и INT свободны (не на питании); на +5 В только
// входы (R/WL, SEM, OER). Адресных линий — по объёму буфера V, старшие A обоих портов — на землю.
const (
	xR26  = 269.24 // шина справа от IDT7005
	xCn26 = 281.94 // выводы разъёмов X2, Y — в 12,7 от шины
)

func (b *builder) idt26(u *Comp) {
	n := b.v.BufLines
	if n <= 0 || n > 13 {
		n = 13
	}
	// левый порт — МК, только чтение. CEL = ИЛИ(CS_buf, RD): в режиме master при одновременном обращении обоих портов к одной
	// ячейке логика BUSY может заблокировать запись правого порта («Writes to the right port are internally ignored when BUSYR
	// outputs are driving low», даташит IDT7005, табл. II, прим. 3). Левый порт выбран только при чтении — запись X2 правым
	// портом по WR никогда не совпадает с обращением слева.
	g := b.role("orBuf", b.Sym("74HC32", "DD9", "74HC32", Pt{185.42, 74.93}, SymOpt{Unit: 1,
		RefAt: ptr(Pt{180.34, 68.33}), RefJust: "left", HideVal: true}))
	b.tapLeft(g.Pin("1"), xBY, nCSbuf)
	b.tapLeft(g.Pin("2"), xBY, nRD)
	b.tapRight(g.Pin("3"), xBI, nRDbuf)
	b.tapLeft(u.Pin("59"), xBI, nRDbuf)
	b.tapLeft(u.Pin("62"), xBI, nRD)
	xl := u.Pin("61").X - 2.54
	// R/WL, SEML, M/S → +5 В (входы): у каждого свой знак — общая вертикаль шла бы мимо свободных BUSY и INT, как будто и они на питании
	for _, p := range []string{"61", "60", "40"} {
		b.Wire(u.Pin(p), Pt{xl, u.Pin(p).Y})
		b.Power("+5V", Pt{xl, u.Pin(p).Y}, 90)
	}
	b.nc(u.Pin("42"), u.Pin("43")) // BUSYL, INTL — выходы, свободны
	dl := []string{"63", "64", "1", "2", "3", "4", "6", "7"}
	for i, p := range dl {
		b.tapLeft(u.Pin(p), xBI, fmt.Sprintf("AD%d", i))
	}
	// правый порт — запись X2 по WR МК
	xs := u.Pin("22").X + 2.54
	b.tapRight(u.Pin("22"), xR26, nCSbuf)
	b.tapRight(u.Pin("20"), xR26, nWR)
	for _, p := range []string{"19", "21"} { // OER, SEMR → +5 В (входы); знак вбок — не вниз и не на шину
		b.Wire(u.Pin(p), Pt{xs, u.Pin(p).Y})
		b.Power("+5V", Pt{xs, u.Pin(p).Y}, 270)
	}
	b.nc(u.Pin("39"), u.Pin("38")) // BUSYR, INTR — выходы, свободны
	dr := []string{"10", "11", "12", "14", "15", "16", "17", "18"}
	for i, p := range dr {
		b.tapRight(u.Pin(p), xR26, fmt.Sprintf("X2_%d", i))
	}
	// адрес: A0…A(n−1) — с шины на оба порта, старшие — на землю (оба порта)
	for i := 0; i <= 12; i++ {
		pl, pr := u.Pin(strconv.Itoa(44+i)), u.Pin(strconv.Itoa(37-i))
		if i < n {
			b.tapLeft(pl, xBI, fmt.Sprintf("A%d", i))
			b.tapRight(pr, xR26, fmt.Sprintf("A%d", i))
			continue
		}
		b.Wire(pl, Pt{xl, pl.Y})
		b.Wire(pr, Pt{xs, pr.Y})
	}
	if n < 13 {
		top, bot := u.Pin(strconv.Itoa(44+n)).Y, u.Pin("56").Y
		b.Wire(Pt{xl, top}, Pt{xl, bot})
		b.Wire(Pt{xs, top}, Pt{xs, bot})
		b.gnd(Pt{xl, bot})
		b.gnd(Pt{xs, bot})
	}
}

func (b *builder) placeConn26() {
	x2 := b.conn("xsX2", "x2", "CONN_X2", "XS2", Pt{xCn26, 40.64})
	names := []string{nX2stb}
	for i := 0; i < 8; i++ {
		names = append(names, fmt.Sprintf("X2_%d", i))
	}
	for i, n := range names {
		b.tapLeft(cp(x2, 1+i), xR26, n)
	}
	// подтяжка строба к +5 В: при отключённом разъёме вход INT1 и CE/R/W правого порта не висят (ложные прерывания и записи)
	sp := cp(x2, 1)
	rx := xCn26 - 2.54 // у самого разъёма: провод к шине и метка ~{X2stb} левее
	ru := b.role("rX2", b.Sym("R", b.next("R"), "10 к", Pt{rx, sp.Y - 6.35}, SymOpt{
		RefAt: ptr(Pt{rx - 1.905, sp.Y - 7.62}), RefJust: "right", ValAt: ptr(Pt{rx - 1.905, sp.Y - 5.08}), ValJust: "right"}))
	b.vcc(ru.Pin("1"))
	b.Wire(ru.Pin("2"), Pt{rx, sp.Y})
	gp := cp(x2, 1+len(names))
	b.Wire(gp, Pt{gp.X - 1.27, gp.Y}, Pt{gp.X - 1.27, gp.Y + 1.27})
	b.gnd(Pt{gp.X - 1.27, gp.Y + 1.27})

	c := b.conn("xsY", "y", "CONN_Y", "XS3", Pt{xCn26, 86.36})
	for i, n := range []string{nY1, nY2} {
		b.tapLeft(cp(c, 1+i), xR26, n)
	}
	for i := 0; i < 8; i++ {
		b.tapLeft(cp(c, 3+i), xR26, fmt.Sprintf("Y2_%d", i))
	}
	gp = cp(c, 11)
	b.Wire(gp, Pt{gp.X - 1.27, gp.Y}, Pt{gp.X - 1.27, gp.Y + 1.27})
	b.gnd(Pt{gp.X - 1.27, gp.Y + 1.27})
}

// buses26 — шины ТЗ-2026: как можно короче (замечание Михалина 14.10.2026: «зачем вы ведёте шину вокруг DD10?»). Верхняя шина —
// только от МК к шине xBM; к IDT7005, регистру Y2, разъёмам и индикатору — снизу, одной горизонталью yH2.
func (b *builder) buses26() {
	b.busNames()
	b.Bus(Pt{xBL, 101.6}, Pt{xBL, yTop}, Pt{xBM, yTop})
	b.Bus(Pt{xBM, yTop}, Pt{xBM, yH2})
	b.Bus(Pt{xBI, 40.64}, Pt{xBI, yH2})
	b.Bus(Pt{xBM, yH1}, Pt{xBK, yH1}, Pt{xBK, 177.8})
	b.Bus(Pt{xBM, yH2}, Pt{xR26, yH2})
	b.Bus(Pt{xBD, yH2}, Pt{xBD, 218.44})
	b.Bus(Pt{xBY, 69.85}, Pt{xBY, yH2})  // выше дешифратора — к вентилю CE левого порта IDT7005
	b.Bus(Pt{xR26, 38.1}, Pt{xR26, yH2}) // кончается на yH2 — Т-образно, без креста (Михалин 19.10: «крестообразное пересечение шин — отсутствие соединений»)
}

// notesDY — «Примечания» ниже, если резисторы сегментов разнесены под номиналы (шаг 7,62).
func (b *builder) notesDY() float64 {
	if b.showValues() {
		// ниже концов шин сегментов (213,4) и выше штампа (232): «почерк» NoteDY 0…7,62 сжат втрое
		return 8.89 - b.Sheet.J.NoteDY*2/3
	}
	return 0
}
