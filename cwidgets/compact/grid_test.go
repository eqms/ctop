package compact

import (
	"testing"

	"github.com/eqms/ctop/config"
)

func TestMain(m *testing.M) {
	config.Init()
	m.Run()
}

func TestCalcWidthsWithOnlyFixedColumns(t *testing.T) {
	cg := &CompactGrid{Width: 80, cols: []CompactCol{NewStatus(), NewNameCol(), NewCIDCol()}}
	got := cg.calcWidths()
	for n, col := range cg.cols {
		if got[n] != col.FixedWidth() {
			t.Errorf("width[%d] = %d, want %d", n, got[n], col.FixedWidth())
		}
	}
}

func TestHighlightWithFewColumns(t *testing.T) {
	for _, cols := range [][]CompactCol{nil, {NewNameCol()}} {
		row := &CompactRow{Bg: NewRowBg(), Cols: cols}
		row.Highlight()
		row.UnHighlight()
	}
}

// The terminal can be too small to show even a single row.
func TestMaxRowsIsNeverBelowOne(t *testing.T) {
	cg := NewCompactGrid()
	cg.SetY(2)
	if got := cg.maxRows(2 + cg.header.Height); got != 1 {
		t.Errorf("maxRows() = %d, want 1", got)
	}
}
