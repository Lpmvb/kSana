package app

import (
	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"kSana/internal/appearance"
)

// The system supplies the actual NSGlassEffectView below MyGo's transparent
// surface. Never run a software blur over screenshot pixels or mutate Theme.
// Call usesGlass from a binding: Vibrancy and Preferences are followed there.
func usesGlass() bool {
	c := ui.Current()
	return c.Vibrancy().Get() && allowsGlass()
}

func prepareGlass() {
	ui.Current().Root().Style(s.Background(func() s.Color {
		if usesGlass() {
			return s.Transparent
		}
		return s.Palette.Background
	}))
}

func chromeBackground() s.Color {
	if usesGlass() {
		return s.Transparent
	}
	return s.Palette.Background
}

func glassSurface() s.Color {
	return glassTint(s.Palette.Surface, .34)
}

func glassBorder() s.Color {
	return glassTint(s.Palette.Border, .6)
}

func glassTint(ink s.Color, opacity float32) s.Color {
	if usesGlass() {
		return ink.Alpha(opacity)
	}
	return ink
}

func allowsGlass() bool {
	c := ui.Current()
	return !c.Preferences().HighContrast && !appearance.ReduceTransparency()
}

// A screen-selection hint sits over the frozen screenshot, so its backdrop
// must be sampled inside that window rather than from the live desktop.
func hintMaterial(e ui.Element) ui.Element {
	e.MaterialFunc(func() ui.Material {
		if allowsGlass() {
			return glass.Glass{Style: glass.Regular}
		}
		return nil
	})
	return e.Style(s.Dynamic(func() s.Attr {
		if allowsGlass() {
			return s.Attr{}
		}
		return s.Of(s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	}))
}
