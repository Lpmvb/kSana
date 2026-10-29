package app

import (
	"math"
	"os"
	"testing"

	"github.com/egoist/mygo/ui"
	"kSana/internal/editor"
)

func TestPaletteCirclesAndCenteredSelection(t *testing.T) {
	for _, dark := range []bool{false, true} {
		e := testShotEditor()
		e.tool, e.palette = editor.Arrow, true
		tt := ui.NewTester(e.view, 980, 700)
		tt.SetDark(dark)
		for _, label := range []string{"红色", "黄色", "绿色", "蓝色", "紫色", "黑色", "白色"} {
			if err := tt.Click(label); err != nil {
				t.Fatal(err)
			}
			r, ok := tt.Find(label)
			if !ok || math.Abs(float64(r.W)-28) > .01 || math.Abs(float64(r.H)-28) > .01 {
				t.Fatalf("%s is not a 28 pt circle: %+v", label, r)
			}
		}
		if err := tt.Click("红色"); err != nil {
			t.Fatal(err)
		}
		img := tt.Image()
		r, _ := tt.Find("红色")
		cx, cy := float64(r.X+r.W/2), float64(r.Y+r.H/2)
		face := img.RGBAAt(int(cx), int(cy)-8)
		if face.R < 240 || face.G > 90 || face.B > 100 {
			t.Fatalf("selected red swatch lost its color: %+v", face)
		}
		minX, minY, maxX, maxY := 10000, 10000, -1, -1
		for y := int(cy) - 9; y <= int(cy)+9; y++ {
			for x := int(cx) - 9; x <= int(cx)+9; x++ {
				p := img.RGBAAt(x, y)
				if p.R > 230 && p.G > 230 && p.B > 230 {
					minX, minY = min(minX, x), min(minY, y)
					maxX, maxY = max(maxX, x), max(maxY, y)
				}
			}
		}
		if maxX < 0 || math.Abs(float64(minX+maxX)/2+.5-cx) > 1 || math.Abs(float64(minY+maxY)/2+.5-cy) > 1 {
			t.Fatalf("checkmark is off center: bounds=(%d,%d)-(%d,%d), center=(%v,%v)", minX, minY, maxX, maxY, cx, cy)
		}
		if dir := os.Getenv("KSANA_ARTIFACTS"); dir != "" {
			name := "palette-light.png"
			if dark {
				name = "palette-dark.png"
			}
			saveTestImage(t, dir, name, img)
		}
	}
}
