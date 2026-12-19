package schgen

import (
	"strings"
	"testing"
)

func TestFixes(t *testing.T) {
	lib, err := LoadLib("../../masters/lib/mps.kicad_sym")
	if err != nil {
		t.Fatal(err)
	}
	v := variants[3] // ТЗ-2026, дешифратор
	seed := "А-12-23|12"
	v.Style = PickStyle("", seed)
	j := MakeJitter(seed, v.Rows)
	v.Jitter = &j
	v.Fixes = &Fixes{
		Values:         map[string]string{"R1": "10 к", "R10": "300"},
		BOMNames:       map[string]string{"R1": "МЛТ-0,125 10 кОм ±5 %"},
		BOMNotes:       map[string]string{"DD8": "ОЗУ двухпортовое"},
		NoteAdd:        []string{"Резисторы R10–R17 — С2-33Н."},
		NoteReplace:    map[string]string{"Неиспользуемые входы к GND:": "Подключить к GND выводы:"},
		NoteFrame:      true,
		CenterGateRefs: true,
		Move:           map[string][2]float64{"note": {0, 5.08}, "xs1": {-25.4, 0}},
	}
	sh := Build(lib, v, "fix")
	if len(sh.FixErrs) > 0 {
		t.Fatalf("ошибки правок: %v", sh.FixErrs)
	}
	shiftX := sh.J.ShiftX
	src := sh.String()
	if !strings.Contains(src, `"Value" "300"`) {
		t.Error("значение R10 на листе не поменялось")
	}
	if !strings.Contains(src, `"Value" "10 к"`) {
		t.Error("значение R1 на листе не поменялось")
	}
	if !strings.Contains(src, "5. Резисторы R10–R17 — С2-33Н.") {
		t.Error("строки в «Примечании» нет")
	}
	if strings.Contains(src, "Неиспользуемые входы к GND:") || !strings.Contains(src, "Подключить к GND выводы:") {
		t.Error("замена сгенерированного текста примечания не применена")
	}
	foundNote := false
	for _, item := range sh.items {
		if item.Head() != "text" || !strings.HasPrefix(item.Arg(0), "Примечания\n") {
			continue
		}
		at := item.Find("at")
		if round(at.Num(0)) != round(229.87+sh.J.NoteFixDX) || round(at.Num(1)) != round(231.14+sh.J.NoteFixDY) {
			t.Errorf("примечание не привязано к рамке: at=(%v,%v)", at.Num(0), at.Num(1))
		}
		foundNote = true
		break
	}
	if !foundNote {
		t.Fatal("блок примечания не найден")
	}
	if got := sh.Roles["xsPwr"].At.X; round(got) != 149.86 {
		t.Errorf("XS1 не сдвинут влево: X=%v, ожидалось 149.86", got)
	}
	if sh.Roles["orBuf"] == nil {
		t.Fatal("вентиль DD9.1 нельзя убрать: он формирует сигнал выбора левого порта")
	}
	var centered int
	for _, c := range sh.syms {
		sym := strings.TrimSuffix(c.Sym, "_G")
		if !gostGateSyms[sym] {
			continue
		}
		x0, x1, ok := sh.bodyX(c)
		if !ok {
			t.Fatalf("не удалось найти корпус %s", c.Ref)
		}
		for _, prop := range c.node.All("property") {
			if prop.Arg(0) == "Reference" {
				if got := prop.Find("at").Num(0); round(got) != round((x0+x1)/2+shiftX) {
					t.Errorf("%s Reference X=%v, корпус центр=%v", c.Ref, got, (x0+x1)/2)
				}
				if justify := prop.Find("effects").Find("justify"); justify != nil {
					t.Errorf("%s Reference сохраняет выравнивание влево", c.Ref)
				}
				centered++
				break
			}
		}
	}
	if centered == 0 {
		t.Fatal("логические элементы не найдены")
	}
	if doubts := sh.NumberingDoubts(); len(doubts) > 0 {
		t.Errorf("нумерация неоднозначна: %v", doubts)
	}
	if overlaps, err := Overlaps(src); err != nil {
		t.Fatal(err)
	} else if len(overlaps) > 0 {
		t.Errorf("правки создают наложения: %v", overlaps)
	}
	var r10, dd8 bool
	var r1 bool
	for _, l := range sh.BOM(true) {
		if strings.Contains(l.Refs, "R10") && strings.Contains(l.Name, "300 Ом") {
			r10 = true
		}
		if strings.Contains(l.Refs, "R1,") && strings.Contains(l.Name, "10 кОм") {
			r1 = true
		}
		if l.Refs == "DD8" && l.Note == "ОЗУ двухпортовое" {
			dd8 = true
		}
	}
	if !r1 || !r10 || !dd8 {
		t.Errorf("перечень без правок: R1 %v, R10 %v, DD8 %v", r1, r10, dd8)
	}

	v.Fixes = &Fixes{Values: map[string]string{"R99": "1 к"}, NoteReplace: map[string]string{"old text": "new text"}, Move: map[string][2]float64{"kb": {1, 1}}}
	if sh := Build(lib, v, "fix"); len(sh.FixErrs) != 3 {
		t.Errorf("ждём 3 ошибки (R99, note_replace, move kb), есть %v", sh.FixErrs)
	}
}
