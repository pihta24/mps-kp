package schgen

import (
	"fmt"
	"sort"
	"strings"
)

// Fixes — точечные правки листа студента по замечаниям руководителя: students/<ник>/schema/fixes.yaml.
// Только оформление и номиналы/типы — связи (электрику) так не меняют: их правят в построителе для всех.
// Обозначения — как на листе (после нумерации по ГОСТ): посмотреть их можно в СХЕМА-N/sheet.json (refs, bom).
type Fixes struct {
	Values         map[string]string     `yaml:"values"`           // значение на листе: R10: "300", C16: "330 н", DD4: "74HC573"
	BOMNames       map[string]string     `yaml:"bom_names"`        // наименование в перечне целиком: R10: "С2-33Н-0,125 300 Ом ±5 %"
	BOMNotes       map[string]string     `yaml:"bom_notes"`        // «Примечание» в перечне: DD8: "Двухпортовое ОЗУ 8К×8"
	NoteAdd        []string              `yaml:"note_add"`         // строки в конец «Примечания» на листе (номер ставится сам)
	NoteReplace    map[string]string     `yaml:"note_replace"`     // буквальные замены в сгенерированных строках примечания
	NoteFrame      bool                  `yaml:"note_frame"`       // привязать нижнюю строку примечания к рамке с учётом сдвига листа
	CenterGateRefs bool                  `yaml:"center_gate_refs"` // выровнять по центру обозначения логических элементов (DDx.y)
	Move           map[string][2]float64 `yaml:"move"`             // сдвиг, мм [вправо, вниз]: note, power, xs1, sheet
}

var moveKeys = map[string]bool{"note": true, "power": true, "xs1": true, "sheet": true} // dec — дешифратор теперь в столбце защёлок, не двигается

// applyMoves — сдвиги из fixes поверх «почерка» (до построения листа).
func (f *Fixes) applyMoves(j *Jitter) []string {
	var errs []string
	for k, d := range f.Move {
		switch k {
		case "note":
			j.NoteDX, j.NoteDY = j.NoteDX+d[0], j.NoteDY+d[1]
			j.NoteFixDX, j.NoteFixDY = j.NoteFixDX+d[0], j.NoteFixDY+d[1]
		case "dec":
			j.DecDX, j.DecDY = j.DecDX+d[0], j.DecDY+d[1]
		case "power":
			j.PwrDY += d[1]
		case "xs1":
			j.XS1DX, j.XS1DY = j.XS1DX+d[0], j.XS1DY+d[1]
		case "sheet":
			j.ShiftX, j.ShiftY = j.ShiftX+d[0], j.ShiftY+d[1]
		default:
			errs = append(errs, fmt.Sprintf("move: «%s» — нельзя, можно: note, power, xs1, sheet", k))
		}
	}
	return errs
}

// applyCenterGateRefs меняет только положение надписи Reference, не затрагивая символы и соединения.
func (s *Sheet) applyCenterGateRefs(f *Fixes) []string {
	if !f.CenterGateRefs {
		return nil
	}
	var errs []string
	count := 0
	for _, c := range s.syms {
		sym := strings.TrimSuffix(c.Sym, "_G")
		if !gostGateSyms[sym] {
			continue
		}
		x0, x1, ok := s.bodyX(c)
		if !ok {
			errs = append(errs, fmt.Sprintf("center_gate_refs: не удалось определить корпус %s", c.Ref))
			continue
		}
		found := false
		for _, prop := range c.node.All("property") {
			if prop.Arg(0) != "Reference" {
				continue
			}
			at := prop.Find("at")
			if at == nil || len(at.Kids) < 3 {
				errs = append(errs, fmt.Sprintf("center_gate_refs: у %s нет координат Reference", c.Ref))
				continue
			}
			at.Kids[1] = F((x0 + x1) / 2)
			if effects := prop.Find("effects"); effects != nil {
				kids := effects.Kids[:0]
				for _, kid := range effects.Kids {
					if kid.Head() != "justify" {
						kids = append(kids, kid)
					}
				}
				effects.Kids = kids
			}
			found = true
			break
		}
		if !found {
			errs = append(errs, fmt.Sprintf("center_gate_refs: не найден Reference для %s", c.Ref))
			continue
		}
		count++
	}
	if count == 0 && len(errs) == 0 {
		errs = append(errs, "center_gate_refs: на листе нет логических элементов")
	}
	return errs
}

// replaceNotes performs deterministic literal substitutions and reports stale source text.
func (f *Fixes) replaceNotes(lines []string) ([]string, []string) {
	var keys []string
	for old := range f.NoteReplace {
		keys = append(keys, old)
	}
	sort.Strings(keys)
	var errs []string
	for _, old := range keys {
		if old == "" {
			errs = append(errs, "note_replace: исходная строка не может быть пустой")
			continue
		}
		found := false
		for i, line := range lines {
			if strings.Contains(line, old) {
				lines[i] = strings.ReplaceAll(line, old, f.NoteReplace[old])
				found = true
			}
		}
		if !found {
			errs = append(errs, fmt.Sprintf("note_replace: не найден текст %q", old))
		}
	}
	return lines, errs
}

// applyValues — значения на листе (после нумерации).
func (s *Sheet) applyValues(f *Fixes) []string {
	byRef := map[string][]*Comp{}
	var refs []string
	for _, c := range s.syms {
		if strings.HasPrefix(c.Ref, "#") {
			continue
		}
		if _, ok := byRef[c.Ref]; !ok {
			refs = append(refs, c.Ref)
		}
		byRef[c.Ref] = append(byRef[c.Ref], c)
	}
	sort.Strings(refs)
	var errs []string
	check := func(what string, m map[string]string) {
		for r := range m {
			if _, ok := byRef[r]; !ok {
				errs = append(errs, fmt.Sprintf("%s: на листе нет %s (есть: %s)", what, r, strings.Join(refs, ", ")))
			}
		}
	}
	check("values", f.Values)
	check("bom_names", f.BOMNames)
	check("bom_notes", f.BOMNotes)
	for r, v := range f.Values {
		for _, c := range byRef[r] {
			c.setValue(v)
		}
	}
	return errs
}

func (c *Comp) setValue(v string) {
	c.Value = v
	c.node.Walk(func(n *Node) {
		if n.Head() == "property" && n.Arg(0) == "Value" {
			n.Kids[2] = Q(v)
		}
	})
}
