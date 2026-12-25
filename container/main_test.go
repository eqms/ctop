package container

import (
	"strconv"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/eqms/ctop/config"
	"github.com/eqms/ctop/connector/collector"
	"github.com/eqms/ctop/models"
)

func TestMain(m *testing.M) {
	config.Init()
	m.Run()
}

// countingCollector records how often it was started without being stopped.
type countingCollector struct {
	running atomic.Bool
	starts  atomic.Int32
}

func (c *countingCollector) Stream() chan models.Metrics {
	ch := make(chan models.Metrics)
	close(ch)
	return ch
}
func (c *countingCollector) Logs() collector.LogCollector { return nil }
func (c *countingCollector) Running() bool                { return c.running.Load() }
func (c *countingCollector) Start()                       { c.starts.Add(1); c.running.Store(true) }
func (c *countingCollector) Stop()                        { c.running.Store(false) }

// inParallel runs all functions at the same time, n times each.
func inParallel(n int, fns ...func(i int)) {
	var wg sync.WaitGroup
	for _, fn := range fns {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range n {
				fn(i)
			}
		}()
	}
	wg.Wait()
}

// The connector goroutines write while the UI sorts, filters and draws.
// Fails under -race if any of that state is unprotected.
func TestConcurrentUpdateAndDisplay(t *testing.T) {
	config.Update("sortField", "cpu")
	defer config.Update("sortField", "state")

	c := New("0123456789abcdef", &countingCollector{}, nil)
	other := New("fedcba9876543210", &countingCollector{}, nil)
	stream := make(chan models.Metrics)
	c.Read(stream)
	defer close(stream)

	inParallel(200,
		func(i int) { c.SetMeta("health", strconv.Itoa(i)) },
		func(i int) { c.SetMeta("name", strconv.Itoa(i)) },
		func(i int) { stream <- models.Metrics{CPUUtil: i} },
		func(int) {
			cs := Containers{c, other}
			cs.Sort()
			cs.Filter()
			c.Widgets.SetY(3)
			c.Widgets.Highlight()
			c.Widgets.Buffer()
			c.Widgets.UnHighlight()
		},
	)
}

func TestConcurrentStateChangeStartsCollectorOnce(t *testing.T) {
	for range 200 {
		col := &countingCollector{}
		c := New("0123456789abcdef", col, nil)
		set := func(int) { c.SetState(running) }
		inParallel(1, set, set, set, set)
		if n := col.starts.Load(); n != 1 {
			t.Fatalf("collector started %d times, want 1", n)
		}
	}
}

func TestFilterTreatsInvalidRegexAsLiteral(t *testing.T) {
	config.Update("filterStr", "web(")
	defer config.Update("filterStr", "")

	match := New("a", &countingCollector{}, nil)
	match.SetMeta("name", "my-web(1)")
	miss := New("b", &countingCollector{}, nil)
	miss.SetMeta("name", "db")

	Containers{match, miss}.Filter()
	if !match.Display || miss.Display {
		t.Errorf("Display = %t/%t, want true/false", match.Display, miss.Display)
	}
}

func TestSortUnknownFieldFallsBackToState(t *testing.T) {
	config.Update("sortField", "nosuchfield")
	defer config.Update("sortField", "state")

	stopped := New("a", &countingCollector{}, nil)
	stopped.SetMeta("state", "exited")
	up := New("b", &countingCollector{}, nil)
	up.SetMeta("state", "running")

	cs := Containers{stopped, up}
	cs.Sort()
	if cs[0] != up {
		t.Errorf("first container state = %q, want running", cs[0].GetMeta("state"))
	}
}

// After a quick restart the reader of the previous run may still be active.
func TestOutdatedStreamDoesNotAffectCurrentMetrics(t *testing.T) {
	c := New("0123456789abcdef", &countingCollector{}, nil)
	previous, current := make(chan models.Metrics), make(chan models.Metrics)
	previousDone := c.Read(previous)
	c.Read(current)
	defer close(current)

	current <- models.Metrics{Pids: 7}
	current <- models.Metrics{Pids: 7} // the first one has been processed now
	previous <- models.Metrics{Pids: 1}
	close(previous)
	<-previousDone

	if got := c.Metrics().Pids; got != 7 {
		t.Errorf("Pids = %d, want 7 from the current stream", got)
	}
}
