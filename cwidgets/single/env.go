package single

import (
	"regexp"

	"github.com/eqms/ctop/redact"
	ui "github.com/gizak/termui"
)

var envPattern = regexp.MustCompile(`(?P<KEY>[^=]+)=(?P<VALUJE>.*)`)

type Env struct {
	*ui.Table
	data map[string]string
}

func NewEnv() *Env {
	p := ui.NewTable()
	p.Height = 4
	p.Width = colWidth[0]
	p.FgColor = ui.ThemeAttr("par.text.fg")
	p.Separator = false
	i := &Env{p, make(map[string]string)}
	i.BorderLabel = "Env"
	return i
}

// Set shows the variables packed by redact.JoinEnv, with secrets masked.
func (w *Env) Set(allEnvs string) {
	w.Rows = [][]string{}
	for _, env := range redact.SplitEnv(allEnvs) {
		match := envPattern.FindStringSubmatch(env)
		if len(match) == 3 {
			key := match[1]
			value := redact.Env(key, match[2])
			w.data[key] = value
			w.Rows = append(w.Rows, mkInfoRows(key, value)...)
		}
	}

	w.Height = len(w.Rows) + 2
}
