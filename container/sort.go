package container

import (
	"regexp"
	"sort"
	"time"

	"github.com/eqms/ctop/config"
)

type sortMethod func(c1, c2 *Container) bool

var stateMap = map[string]int{
	"running": 3,
	"paused":  2,
	"exited":  1,
	"created": 0,
	"":        0,
}

var idSorter = func(c1, c2 *Container) bool { return c1.Id < c2.Id }
var nameSorter = func(c1, c2 *Container) bool { return c1.GetMeta("name") < c2.GetMeta("name") }

var Sorters = map[string]sortMethod{
	"id":   idSorter,
	"name": nameSorter,
	"cpu": func(c1, c2 *Container) bool {
		// Use secondary sort method if equal values
		if c1.Metrics().CPUUtil == c2.Metrics().CPUUtil {
			return nameSorter(c1, c2)
		}
		return c1.Metrics().CPUUtil > c2.Metrics().CPUUtil
	},
	"mem": func(c1, c2 *Container) bool {
		// Use secondary sort method if equal values
		if c1.Metrics().MemUsage == c2.Metrics().MemUsage {
			return nameSorter(c1, c2)
		}
		return c1.Metrics().MemUsage > c2.Metrics().MemUsage
	},
	"mem %": func(c1, c2 *Container) bool {
		// Use secondary sort method if equal values
		if c1.Metrics().MemPercent == c2.Metrics().MemPercent {
			return nameSorter(c1, c2)
		}
		return c1.Metrics().MemPercent > c2.Metrics().MemPercent
	},
	"net": func(c1, c2 *Container) bool {
		sum1 := sumNet(c1)
		sum2 := sumNet(c2)
		// Use secondary sort method if equal values
		if sum1 == sum2 {
			return nameSorter(c1, c2)
		}
		return sum1 > sum2
	},
	"pids": func(c1, c2 *Container) bool {
		// Use secondary sort method if equal values
		if c1.Metrics().Pids == c2.Metrics().Pids {
			return nameSorter(c1, c2)
		}
		return c1.Metrics().Pids > c2.Metrics().Pids
	},
	"io": func(c1, c2 *Container) bool {
		sum1 := sumIO(c1)
		sum2 := sumIO(c2)
		// Use secondary sort method if equal values
		if sum1 == sum2 {
			return nameSorter(c1, c2)
		}
		return sum1 > sum2
	},
	"state": func(c1, c2 *Container) bool {
		// Use secondary sort method if equal values
		c1state := c1.GetMeta("state")
		c2state := c2.GetMeta("state")
		if c1state == c2state {
			return nameSorter(c1, c2)
		}
		return stateMap[c1state] > stateMap[c2state]
	},
	"uptime": func(c1, c2 *Container) bool {
		// Use secondary sort method if equal values
		now := time.Now() // one time for both, or equal values would differ
		c1Uptime := c1.Uptime(now)
		c2Uptime := c2.Uptime(now)
		if c1Uptime == c2Uptime {
			return nameSorter(c1, c2)
		}
		return c1Uptime > c2Uptime
	},
}

func SortFields() (fields []string) {
	for k := range Sorters {
		fields = append(fields, k)
	}
	return fields
}

type Containers []*Container

func (a Containers) Sort()         { sort.Sort(a) }
func (a Containers) Len() int      { return len(a) }
func (a Containers) Swap(i, j int) { a[i], a[j] = a[j], a[i] }
func (a Containers) Less(i, j int) bool {
	f, ok := Sorters[config.GetVal("sortField")]
	if !ok { // e.g. from an edited config file
		f = Sorters["state"]
	}
	if config.GetSwitchVal("sortReversed") {
		return f(a[j], a[i])
	}
	return f(a[i], a[j])
}

func (a Containers) Filter() {
	filter := config.GetVal("filterStr")
	re, err := regexp.Compile(filter)
	if err != nil { // match input that is no valid expression literally
		re = regexp.MustCompile(regexp.QuoteMeta(filter))
	}

	for _, c := range a {
		c.Display = true
		// Apply name filter
		if !re.MatchString(c.GetMeta("name")) {
			c.Display = false
		}
		// Apply state filter
		if !config.GetSwitchVal("allContainers") && c.GetMeta("state") != "running" {
			c.Display = false
		}
	}
}

func sumNet(c *Container) int64 { m := c.Metrics(); return m.NetRx + m.NetTx }

func sumIO(c *Container) int64 { m := c.Metrics(); return m.IOBytesRead + m.IOBytesWrite }
