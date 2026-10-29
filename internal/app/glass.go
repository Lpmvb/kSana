package app

import (
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
	"kSana/internal/appearance"
)

// The system supplies the actual NSGlassEffectView below MyGo's transparent
// surface. Never run a software blur over screenshot pixels or mutate Theme.
func usesGlass(c *ui.Context) bool {
	return c.Vibrancy() && allowsGlass(c)
}

func prepareGlass(c *ui.Context) {
	background := c.Theme().Background
	if usesGlass(c) {
		background = ui.Transparent
	}
	c.Root().Background(background)
}

func chromeBackground(c *ui.Context) ui.Color {
	if usesGlass(c) {
		return ui.Transparent
	}
	return c.Theme().Background
}

func glassSurface(c *ui.Context) ui.Color {
	return glassTint(c, c.Theme().Surface, .34)
}

func glassBorder(c *ui.Context) ui.Color {
	return glassTint(c, c.Theme().Border, .6)
}

func glassTint(c *ui.Context, ink ui.Color, opacity float32) ui.Color {
	if usesGlass(c) {
		return ink.Alpha(opacity)
	}
	return ink
}

func allowsGlass(c *ui.Context) bool {
	return !c.Preferences().HighContrast && !appearance.ReduceTransparency()
}

// A screen-selection hint sits over the frozen screenshot, so its backdrop
// must be sampled inside that window rather than from the live desktop.
func hintMaterial(c *ui.Context, e ui.Element) ui.Element {
	if allowsGlass(c) {
		return e.Material(glass.Glass{Style: glass.Regular})
	}
	return e.Background(c.Theme().Surface).Border(1, c.Theme().Border)
}
