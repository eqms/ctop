package render

import (
	"image"
	"testing"

	ui "github.com/gizak/termui"
	tm "github.com/nsf/termbox-go"
)

func TestDrawClipsToArea(t *testing.T) {
	buf := ui.NewBuffer()
	buf.SetArea(image.Rect(1, 1, 3, 2))
	buf.CellMap[image.Pt(1, 1)] = ui.Cell{Ch: 'a', Fg: ui.ColorRed}
	buf.CellMap[image.Pt(3, 1)] = ui.Cell{Ch: 'x'} // right of the area
	buf.CellMap[image.Pt(1, 0)] = ui.Cell{Ch: 'x'} // above the area

	var got []rune
	draw(buf, func(x, y int, ch rune, fg, _ tm.Attribute) {
		got = append(got, ch)
		if x != 1 || y != 1 || fg != tm.ColorRed {
			t.Errorf("cell %q at %d,%d with color %v", ch, x, y, fg)
		}
	})
	if string(got) != "a" {
		t.Errorf("drew %q, want only the cell inside the area", string(got))
	}
}
