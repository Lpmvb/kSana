package editor

import "testing"

func TestHistoryBranchesAndLimit(t *testing.T) {
	var h History
	d := Document{Selection: Rect{W: 100, H: 100}}
	if h.Undo(&d) || h.Redo(&d) || h.CanUndo() || h.CanRedo() {
		t.Fatal("empty history performed an edit")
	}
	for i := 0; i < 101; i++ {
		h.Record(&d)
		d.Selection.X++
		if !h.CanUndo() || h.CanRedo() {
			t.Fatal("new edit reported incorrect available actions")
		}
	}
	for i := 0; i < 100; i++ {
		if !h.Undo(&d) {
			t.Fatal("lost retained undo history")
		}
		if !h.CanRedo() {
			t.Fatal("undone edit was not available to redo")
		}
	}
	if h.Undo(&d) || d.Selection.X != 1 {
		t.Fatal("history did not retain exactly the last 100 edits")
	}
	if !h.Redo(&d) || d.Selection.X != 2 {
		t.Fatal("redo restored the wrong state")
	}
	h.Record(&d)
	d.Selection.X = 50
	if h.CanRedo() || h.Redo(&d) {
		t.Fatal("new edit kept a discarded future")
	}
	if !h.Undo(&d) || d.Selection.X != 2 {
		t.Fatal("new branch lost its undo point")
	}
}

func TestHistoryDoesNotAliasPenPoints(t *testing.T) {
	d := Document{Selection: Rect{0, 0, 100, 100}, Marks: []Mark{{Tool: Pencil, A: Point{10, 10}, Points: []Point{{10, 10}, {20, 20}}}}}
	var h History
	h.Record(&d)
	d.Marks[0].Move(20, 10)
	d.Selection = Rect{10, 10, 50, 50}
	h.Undo(&d)
	if d.Marks[0].Points[0] != (Point{10, 10}) || d.Selection.W != 100 {
		t.Fatal("history aliased modified points")
	}
	h.Redo(&d)
	if d.Marks[0].Points[0] != (Point{30, 20}) || d.Selection.W != 50 {
		t.Fatal("redo failed")
	}
}
