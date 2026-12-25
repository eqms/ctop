package widgets

import (
	"sync"

	"github.com/eqms/ctop/render"
	ui "github.com/gizak/termui"
	"github.com/mattn/go-runewidth"
)

type ToggleText interface {
	// returns text for toggle on/off
	Toggle(on bool) string
}

// TextView reads and lays out text in goroutines of its own.
type TextView struct {
	mu sync.Mutex // guards all fields below
	ui.Block
	inputStream <-chan ToggleText
	redraw      chan struct{} // pending request to lay out and draw
	done        chan struct{} // closed when there is no more input
	draw        func(...ui.Bufferer)
	toggleState bool
	Text        []ToggleText // all the text
	TextOut     []string     // text to be displayed
	TextFgColor ui.Attribute
	TextBgColor ui.Attribute
	padding     Padding
}

func NewTextView(title string, lines <-chan ToggleText) *TextView {
	return newTextView(title, lines, render.TermWidth(), render.TermHeight(), render.Render)
}

func newTextView(title string, lines <-chan ToggleText, width, height int, draw func(...ui.Bufferer)) *TextView {
	t := &TextView{
		Block:       *ui.NewBlock(),
		inputStream: lines,
		redraw:      make(chan struct{}, 1),
		done:        make(chan struct{}),
		draw:        draw,
		Text:        []ToggleText{},
		TextOut:     []string{},
		TextFgColor: ui.ThemeAttr("menu.text.fg"),
		TextBgColor: ui.ThemeAttr("menu.text.bg"),
		padding:     Padding{4, 2},
	}

	t.BorderLabel = title
	t.BorderFg = ui.ThemeAttr("menu.border.fg")
	t.BorderLabelFg = ui.ThemeAttr("menu.label.fg")
	t.Height = height
	t.Width = width

	t.readInputLoop()
	t.renderLoop()
	return t
}

// Adjusts text inside this view according to the window size. No need to call ui.Render(...)
// after calling this method, it is called automatically
func (t *TextView) Resize() {
	render.Clear()
	t.mu.Lock()
	t.Height = render.TermHeight()
	t.Width = render.TermWidth()
	t.mu.Unlock()
	t.requestRedraw()
}

// Toggles text inside this view. No need to call ui.Render(...) after calling this method,
// it is called automatically
func (t *TextView) Toggle() {
	t.mu.Lock()
	t.toggleState = !t.toggleState
	t.mu.Unlock()
	t.requestRedraw()
}

func (t *TextView) Buffer() ui.Buffer {
	t.mu.Lock()
	defer t.mu.Unlock()

	var cell ui.Cell
	buf := t.Block.Buffer()

	x := t.Block.X + t.padding[0]
	y := t.Block.Y + t.padding[1]

	for _, line := range t.TextOut {
		for _, ch := range line {
			cell = ui.Cell{Ch: ch, Fg: t.TextFgColor, Bg: t.TextBgColor}
			buf.Set(x, y, cell)
			x = x + runewidth.RuneWidth(ch)
		}
		x = t.Block.X + t.padding[0]
		y++
	}
	return buf
}

// requestRedraw never blocks, requests are merged while one is pending
func (t *TextView) requestRedraw() {
	select {
	case t.redraw <- struct{}{}:
	default:
	}
}

func (t *TextView) renderLoop() {
	go func() {
		for {
			select {
			case <-t.done:
				return
			case <-t.redraw:
				t.layout()
				t.draw(t)
			}
		}
	}()
}

// layout selects and wraps the newest lines that fit into the view
func (t *TextView) layout() {
	t.mu.Lock()
	defer t.mu.Unlock()

	maxWidth := t.Width - (t.padding[0] * 2)
	height := max(0, t.Height-(t.padding[1]*2))
	t.TextOut = []string{}
	for i := len(t.Text) - 1; i >= 0; i-- {
		lines := splitLine(t.Text[i].Toggle(t.toggleState), maxWidth)
		t.TextOut = append(lines, t.TextOut...)
		if len(t.TextOut) > height {
			t.TextOut = t.TextOut[:height]
			break
		}
	}
}

func (t *TextView) readInputLoop() {
	go func() {
		for line := range t.inputStream {
			t.mu.Lock()
			t.Text = append(t.Text, line)
			t.mu.Unlock()
			t.requestRedraw()
		}
		close(t.done)
	}()
}

// splitLine wraps a line, with at least one byte per row in tiny terminals
func splitLine(line string, lineSize int) []string {
	lineSize = max(1, lineSize)
	if line == "" {
		return []string{}
	}

	var lines []string
	for {
		if len(line) <= lineSize {
			lines = append(lines, line)
			return lines
		}
		lines = append(lines, line[:lineSize])
		line = line[lineSize:]
	}
}
