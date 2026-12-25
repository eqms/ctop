// Package render draws widgets and serializes access to the terminal.
//
// termui.Render builds and draws buffers in a goroutine of its own, while the
// caller already modifies the widgets, or clears the screen, for the next
// frame. The functions here return only when they are done, and may be called
// from any goroutine.
package render

import (
	"sync"

	ui "github.com/gizak/termui"
	tm "github.com/nsf/termbox-go"
)

var mu sync.Mutex // guards the termbox screen buffer

// Render draws all widgets in the given order, later ones on top.
func Render(bs ...ui.Bufferer) {
	// before taking the lock, as building a buffer may use this package
	bufs := make([]ui.Buffer, len(bs))
	for n, b := range bs {
		bufs[n] = b.Buffer()
	}

	mu.Lock()
	defer mu.Unlock()
	for _, buf := range bufs {
		draw(buf, tm.SetCell)
	}
	_ = tm.Flush()
}

// draw sets the cells of a buffer, except those outside of its area
func draw(buf ui.Buffer, setCell func(x, y int, ch rune, fg, bg tm.Attribute)) {
	for p, c := range buf.CellMap {
		if p.In(buf.Area) {
			setCell(p.X, p.Y, c.Ch, tm.Attribute(c.Fg), tm.Attribute(c.Bg))
		}
	}
}

// Clear empties the screen buffer.
func Clear() {
	mu.Lock()
	defer mu.Unlock()
	_ = tm.Clear(tm.ColorDefault, tm.ColorDefault)
}

// TermWidth returns the current width of the terminal.
func TermWidth() int {
	mu.Lock()
	defer mu.Unlock()
	return ui.TermWidth()
}

// TermHeight returns the current height of the terminal.
func TermHeight() int {
	mu.Lock()
	defer mu.Unlock()
	return ui.TermHeight()
}
