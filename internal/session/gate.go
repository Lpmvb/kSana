// Package session rejects completions belonging to canceled screenshot sessions.
// Gate is confined to the UI thread; workers only receive a token value.
package session

type Gate struct {
	generation uint64
	active     bool
}

func (g *Gate) Begin() (uint64, bool) {
	if g.active {
		return 0, false
	}
	g.generation++
	g.active = true
	return g.generation, true
}
func (g *Gate) Accept(token uint64) bool { return g.active && token == g.generation }
func (g *Gate) Active() bool             { return g.active }
func (g *Gate) Cancel()                  { g.active = false; g.generation++ }
