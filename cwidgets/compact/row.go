package compact

import (
	"sync"

	"github.com/eqms/ctop/config"
	"github.com/eqms/ctop/logging"
	"github.com/eqms/ctop/models"

	ui "github.com/gizak/termui"
)

const rowPadding = 1

var log = logging.Init()

type RowBufferer interface {
	SetY(int)
	SetWidths(int, []int)
	GetHeight() int
	Buffer() ui.Buffer
}

// CompactRow is updated by connector goroutines while the UI draws it.
type CompactRow struct {
	mu     sync.Mutex
	Bg     *RowBg
	Cols   []CompactCol
	X, Y   int
	Height int
}

func NewCompactRow() *CompactRow {
	row := &CompactRow{
		Bg:     NewRowBg(),
		Cols:   newRowWidgets(),
		X:      rowPadding,
		Height: 1,
	}

	return row
}

func (row *CompactRow) SetMeta(m models.Meta) {
	row.mu.Lock()
	defer row.mu.Unlock()

	for _, w := range row.Cols {
		w.SetMeta(m)
	}
}

func (row *CompactRow) SetMetrics(m models.Metrics) {
	row.mu.Lock()
	defer row.mu.Unlock()

	for _, w := range row.Cols {
		w.SetMetrics(m)
	}
}

// Set gauges, counters, etc. to default unread values
func (row *CompactRow) Reset() {
	row.mu.Lock()
	defer row.mu.Unlock()

	for _, w := range row.Cols {
		w.Reset()
	}
}

func (row *CompactRow) GetHeight() int { return row.Height }

//func (row *CompactRow) SetX(x int)     { row.X = x }

func (row *CompactRow) SetY(y int) {
	row.mu.Lock()
	defer row.mu.Unlock()

	if y == row.Y {
		return
	}

	row.Bg.Y = y
	for _, w := range row.Cols {
		w.SetY(y)
	}
	row.Y = y
}

func (row *CompactRow) SetWidths(totalWidth int, widths []int) {
	row.mu.Lock()
	defer row.mu.Unlock()

	x := row.X

	row.Bg.SetX(x)
	row.Bg.SetWidth(totalWidth)

	for n, w := range row.Cols {
		w.SetX(x)
		w.SetWidth(widths[n])
		x += widths[n] + colSpacing
	}
}

func (row *CompactRow) Buffer() ui.Buffer {
	row.mu.Lock()
	defer row.mu.Unlock()

	buf := ui.NewBuffer()
	buf.Merge(row.Bg.Buffer())
	for _, w := range row.Cols {
		buf.Merge(w.Buffer())
	}
	return buf
}

// cursorCol returns the column marking the selected row: the second one, next
// to the status indicator, or the only one there is.
func (row *CompactRow) cursorCol() CompactCol {
	switch len(row.Cols) {
	case 0:
		return nil
	case 1:
		return row.Cols[0]
	}
	return row.Cols[1]
}

func (row *CompactRow) Highlight() {
	row.mu.Lock()
	defer row.mu.Unlock()

	if col := row.cursorCol(); col != nil {
		col.Highlight()
	}
	if config.GetSwitchVal("fullRowCursor") {
		for _, w := range row.Cols {
			w.Highlight()
		}
	}
}

func (row *CompactRow) UnHighlight() {
	row.mu.Lock()
	defer row.mu.Unlock()

	if col := row.cursorCol(); col != nil {
		col.UnHighlight()
	}
	if config.GetSwitchVal("fullRowCursor") {
		for _, w := range row.Cols {
			w.UnHighlight()
		}
	}
}

type RowBg struct {
	*ui.Par
}

func NewRowBg() *RowBg {
	bg := ui.NewPar("")
	bg.Height = 1
	bg.Border = false
	bg.Bg = ui.ThemeAttr("par.text.bg")
	return &RowBg{bg}
}

func (w *RowBg) Highlight()   { w.Bg = ui.ThemeAttr("par.text.fg") }
func (w *RowBg) UnHighlight() { w.Bg = ui.ThemeAttr("par.text.bg") }
