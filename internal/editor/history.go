package editor

type snapshot struct {
	selection Rect
	marks     []Mark
}
type History struct{ past, future []snapshot }

func take(d *Document) snapshot {
	s := snapshot{selection: d.Selection, marks: append([]Mark(nil), d.Marks...)}
	for i := range s.marks {
		s.marks[i].Points = append([]Point(nil), s.marks[i].Points...)
	}
	return s
}
func apply(d *Document, s snapshot) { d.Selection = s.selection; d.Marks = s.marks }
func (h *History) Record(d *Document) {
	h.past = append(h.past, take(d))
	h.future = nil
	if len(h.past) > 100 {
		h.past = append([]snapshot(nil), h.past[len(h.past)-100:]...)
	}
}
func (h *History) Undo(d *Document) bool {
	if len(h.past) == 0 {
		return false
	}
	h.future = append(h.future, take(d))
	i := len(h.past) - 1
	apply(d, h.past[i])
	h.past = h.past[:i]
	return true
}
func (h *History) Redo(d *Document) bool {
	if len(h.future) == 0 {
		return false
	}
	h.past = append(h.past, take(d))
	i := len(h.future) - 1
	apply(d, h.future[i])
	h.future = h.future[:i]
	return true
}
func (h *History) CanUndo() bool { return len(h.past) > 0 }
func (h *History) CanRedo() bool { return len(h.future) > 0 }
