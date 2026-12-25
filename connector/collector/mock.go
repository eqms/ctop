//go:build !release
// +build !release

package collector

import (
	"math/rand"
	"time"

	"github.com/eqms/ctop/models"
)

// Mock collector
type Mock struct {
	lifecycle
	aggression int64
}

func NewMock(a int64) *Mock {
	return &Mock{aggression: a}
}

func (c *Mock) Start() {
	if r := c.begin(); r != nil {
		go c.collect(r)
	}
}

func (c *Mock) Logs() LogCollector {
	return &MockLogs{make(chan bool)}
}

func (c *Mock) collect(r *run) {
	defer r.finish()

	// set to random static value, once
	m := models.Metrics{
		MemLimit:     2147483648,
		Pids:         rand.Intn(12),
		IOBytesRead:  rand.Int63n(8098) * c.aggression,
		IOBytesWrite: rand.Int63n(8098) * c.aggression,
	}

	for {
		m.CPUUtil += rand.Intn(2) * int(c.aggression)
		if m.CPUUtil >= 100 {
			m.CPUUtil = 0
		}

		m.NetTx += rand.Int63n(60) * c.aggression
		m.NetRx += rand.Int63n(60) * c.aggression
		m.MemUsage += rand.Int63n(m.MemLimit/512) * c.aggression
		if m.MemUsage > m.MemLimit {
			m.MemUsage = 0
		}
		m.MemPercent = percent(float64(m.MemUsage), float64(m.MemLimit))

		if !r.send(m) {
			return
		}
		select {
		case <-r.stop:
			return
		case <-time.After(1 * time.Second):
		}
	}
}
