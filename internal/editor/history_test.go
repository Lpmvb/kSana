package editor

import "testing"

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
