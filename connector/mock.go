//go:build !release
// +build !release

package connector

import (
	"math/rand"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/eqms/ctop/connector/collector"
	"github.com/eqms/ctop/connector/manager"
	"github.com/eqms/ctop/container"
	"github.com/google/uuid"
	"github.com/jgautheron/codename-generator"
)

func init() { enabled["mock"] = NewMock }

type Mock struct {
	lock       sync.RWMutex
	containers container.Containers
}

func NewMock() (Connector, error) {
	cs := &Mock{}
	go cs.Init()
	go cs.Loop()
	return cs, nil
}

// Create Mock containers
func (cs *Mock) Init() {
	for i := 0; i < 4; i++ {
		cs.makeContainer(3, true)
	}

	for i := 0; i < 16; i++ {
		cs.makeContainer(1, false)
	}

}

func (cs *Mock) Wait() struct{} {
	ch := make(chan struct{})
	go func() {
		time.Sleep(30 * time.Second)
		close(ch)
	}()
	return <-ch
}

var healthStates = []string{"starting", "healthy", "unhealthy"}

func (cs *Mock) makeContainer(aggression int64, health bool) {
	collector := collector.NewMock(aggression)
	manager := manager.NewMock()
	c := container.New(makeID(), collector, manager)
	c.SetMeta("name", makeName())
	c.SetState(makeState())
	if health {
		var i int
		c.SetMeta("health", healthStates[i])
		go func() {
			for {
				i++
				if i >= len(healthStates) {
					i = 0
				}
				c.SetMeta("health", healthStates[i])
				time.Sleep(12 * time.Second)
			}
		}()
	}
	cs.lock.Lock()
	defer cs.lock.Unlock()
	cs.containers = append(cs.containers, c)
}

func (cs *Mock) Loop() {
	iter := 0
	for {
		// Change state for random container
		if all := cs.snapshot(); iter%5 == 0 && len(all) > 0 {
			all[rand.Intn(len(all))].SetState(makeState())
		}
		iter++
		time.Sleep(3 * time.Second)
	}
}

func (cs *Mock) snapshot() container.Containers {
	cs.lock.RLock()
	defer cs.lock.RUnlock()
	return slices.Clone(cs.containers)
}

// Get a single container, by ID
func (cs *Mock) Get(id string) (*container.Container, bool) {
	for _, c := range cs.snapshot() {
		if c.Id == id {
			return c, true
		}
	}
	return nil, false
}

// All returns array of all containers, sorted by field
func (cs *Mock) All() container.Containers {
	all := cs.snapshot()
	all.Sort()
	all.Filter()
	return all
}

func makeID() string {
	return strings.ReplaceAll(uuid.New().String(), "-", "")[:12]
}

func makeName() string {
	n, err := codename.Get(codename.Sanitized)
	nsp := strings.Split(n, "-")
	if len(nsp) > 2 {
		n = strings.Join(nsp[:2], "-")
	}
	if err != nil {
		panic(err)
	}
	return strings.ReplaceAll(n, "-", "_")
}

func makeState() string {
	switch rand.Intn(10) {
	case 0, 1, 2:
		return "exited"
	case 3:
		return "paused"
	}
	return "running"
}
