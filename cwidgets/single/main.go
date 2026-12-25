package single

import (
	"sync"

	"github.com/eqms/ctop/logging"
	"github.com/eqms/ctop/models"
	"github.com/eqms/ctop/render"
	ui "github.com/gizak/termui"
)

var (
	log       = logging.Init()
	sizeError = termSizeError()
	colWidth  = [2]int{65, 0} // left,right column width
)

// Single is updated by connector goroutines while the UI draws it.
type Single struct {
	mu    sync.Mutex
	Info  *Info
	Net   *Net
	Cpu   *Cpu
	Mem   *Mem
	IO    *IO
	Env   *Env
	X, Y  int
	Width int
}

func NewSingle() *Single { return newSingle(render.TermWidth()) }

func newSingle(width int) *Single {
	return &Single{
		Info:  NewInfo(),
		Net:   NewNet(),
		Cpu:   NewCpu(),
		Mem:   NewMem(),
		IO:    NewIO(),
		Env:   NewEnv(),
		Width: width,
	}
}

func (e *Single) Up() {
	if e.scroll(1) {
		render.Render(e)
	}
}

func (e *Single) Down() {
	if e.scroll(-1) {
		render.Render(e)
	}
}

// scroll moves the view by the given offset, returning false at either end
func (e *Single) scroll(offset int) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if offset > 0 && e.Y >= 0 || offset < 0 && e.Y <= render.TermHeight()-e.getHeight() {
		return false
	}
	e.Y += offset
	e.align(render.TermHeight())
	return true
}

func (e *Single) SetWidth(w int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.Width = w
}

func (e *Single) SetMeta(m models.Meta) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for k, v := range m {
		if k == "[ENV-VAR]" {
			e.Env.Set(v)
		} else {
			e.Info.Set(k, v)
		}
	}
}

func (e *Single) SetMetrics(m models.Metrics) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.Cpu.Update(m.CPUUtil)
	e.Net.Update(m.NetRx, m.NetTx)
	e.Mem.Update(int(m.MemUsage), int(m.MemLimit))
	e.IO.Update(m.IOBytesRead, m.IOBytesWrite)
}

// GetHeight returns total column height
func (e *Single) GetHeight() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.getHeight()
}

func (e *Single) getHeight() (h int) {
	h += e.Info.Height
	h += e.Net.Height
	h += e.Cpu.Height
	h += e.Mem.Height
	h += e.IO.Height
	h += e.Env.Height
	return h
}

func (e *Single) Align() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.align(render.TermHeight())
}

func (e *Single) align(termHeight int) {
	// reset offset if needed
	if e.getHeight() <= termHeight {
		e.Y = 0
	}

	y := e.Y
	for _, i := range e.all() {
		i.SetY(y)
		y += i.GetHeight()
	}

	if e.Width > colWidth[0] {
		colWidth[1] = e.Width - (colWidth[0] + 1)
	}
	e.Mem.Align()
	log.Debugf("align: width=%v left-col=%v right-col=%v", e.Width, colWidth[0], colWidth[1])
}

func (e *Single) Buffer() ui.Buffer {
	e.mu.Lock()
	defer e.mu.Unlock()
	buf := ui.NewBuffer()
	if e.Width < (colWidth[0] + colWidth[1]) {
		render.Clear()
		buf.Merge(sizeError.Buffer())
		return buf
	}
	buf.Merge(e.Info.Buffer())
	buf.Merge(e.Cpu.Buffer())
	buf.Merge(e.Mem.Buffer())
	buf.Merge(e.Net.Buffer())
	buf.Merge(e.IO.Buffer())
	buf.Merge(e.Env.Buffer())
	return buf
}

func (e *Single) all() []ui.GridBufferer {
	return []ui.GridBufferer{
		e.Info,
		e.Cpu,
		e.Mem,
		e.Net,
		e.IO,
		e.Env,
	}
}

func termSizeError() *ui.Par {
	p := ui.NewPar("screen too small!")
	p.Height = 1
	p.Width = 20
	p.Border = false
	return p
}
