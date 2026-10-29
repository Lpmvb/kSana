package editor

type snapshot struct {
	selection Rect
	marks     []Mark
}
type History struct{ past, future []snapshot }

func take(d *Document) snapshot {
	copy := d.Snapshot()
	return snapshot{selection: copy.Selection, marks: copy.Marks}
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
	return transferHistory(d, &h.past, &h.future)
}
func (h *History) Redo(d *Document) bool {
	return transferHistory(d, &h.future, &h.past)
}

func transferHistory(d *Document, from, to *[]snapshot) bool {
	if len(*from) == 0 {
		return false
	}
	*to = append(*to, take(d))
	i := len(*from) - 1
	apply(d, (*from)[i])
	*from = (*from)[:i]
	return true
}
func (h *History) CanUndo() bool { return len(h.past) > 0 }
func (h *History) CanRedo() bool { return len(h.future) > 0 }
