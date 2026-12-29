package container

import (
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/eqms/ctop/config"
	"github.com/eqms/ctop/connector/collector"
	"github.com/eqms/ctop/models"
)

// endingCollector has runs that end on their own, as after a failed request.
type endingCollector struct {
	mu     sync.Mutex
	stream chan models.Metrics // nil when not running
	last   chan models.Metrics
	starts int
}

func (c *endingCollector) Start() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.starts++
	c.stream = make(chan models.Metrics)
	c.last = c.stream
}

// Stop ends the current run, whether requested or not.
func (c *endingCollector) Stop() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.stream != nil {
		close(c.stream)
		c.stream = nil
	}
}
func (c *endingCollector) Running() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.stream != nil
}
func (c *endingCollector) Stream() chan models.Metrics {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.last
}
func (c *endingCollector) Logs() collector.LogCollector { return nil }
func (c *endingCollector) startCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.starts
}

func TestCollectorIsRestartedWhileRunning(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		col := &endingCollector{}
		c := New("0123456789abcdef", col, nil)
		c.SetState(running)
		for want := 2; want < 5; want++ {
			col.Stop()
			time.Sleep(retryDelay)
			synctest.Wait()
			if n := col.startCount(); n != want {
				t.Fatalf("collector started %d times, want %d", n, want)
			}
		}
		c.Close()
		time.Sleep(time.Minute) // let the pending retry end
	})
}

func TestCollectorIsNotRestarted(t *testing.T) {
	for name, end := range map[string]func(*Container){
		"after exit":  func(c *Container) { c.SetState("exited") },
		"after close": func(c *Container) { c.Close(); c.SetState(running) },
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				col := &endingCollector{}
				c := New("0123456789abcdef", col, nil)
				c.SetState(running)
				end(c)
				time.Sleep(time.Minute)
				if n := col.startCount(); n != 1 || col.Running() {
					t.Errorf("started %d times, running = %t, want 1 and false", n, col.Running())
				}
			})
		})
	}
}

// Only the metrics are gone when a stream ends, not the name of the container.
func TestDetailsStayVisibleWithoutMetrics(t *testing.T) {
	c := New("0123456789abcdef", &countingCollector{}, nil)
	c.SetMeta("name", "webserver")
	stream := make(chan models.Metrics)
	done := c.Read(stream)
	close(stream)
	<-done

	c.Widgets.SetY(1)
	c.Widgets.SetWidths(200, []int{3, 30, 12, 20, 20, 20, 20, 4, 20})
	var row strings.Builder
	buf := c.Widgets.Buffer()
	for x := 0; x < 200; x++ {
		row.WriteRune(buf.At(x, 1).Ch)
	}
	if !strings.Contains(row.String(), "webserver") {
		t.Errorf("name missing in row %q", row.String())
	}
}

func TestSortByUptime(t *testing.T) {
	config.Update("sortField", "uptime")
	defer config.Update("sortField", "state")

	now := time.Now()
	mk := func(name string, started, finished time.Time) *Container {
		c := New(name, &countingCollector{}, nil)
		c.SetMeta("name", name)
		c.SetRuntime(started, finished)
		return c
	}
	cs := Containers{
		mk("never-b", time.Time{}, time.Time{}),
		mk("never-a", time.Time{}, time.Time{}),
		mk("9 seconds b", now.Add(-9*time.Second), time.Time{}),
		mk("9 seconds a", now.Add(-9*time.Second), time.Time{}),
		mk("30 minutes", now.Add(-30*time.Minute), time.Time{}),
		mk("2 weeks", now.Add(-14*24*time.Hour), time.Time{}),
		mk("ran 5 hours", now.Add(-48*time.Hour), now.Add(-43*time.Hour)),
		mk("10 days", now.Add(-10*24*time.Hour), time.Time{}),
	}
	cs.Sort()
	var got []string
	for _, c := range cs {
		got = append(got, c.GetMeta("name"))
	}
	want := "2 weeks, 10 days, ran 5 hours, 30 minutes, 9 seconds a, 9 seconds b, never-a, never-b"
	if s := strings.Join(got, ", "); s != want {
		t.Errorf("order:\n got %s\nwant %s", s, want)
	}
}

func TestUptimeText(t *testing.T) {
	now := time.Now()
	for name, tc := range map[string]struct {
		started, finished time.Time
		want              string
	}{
		"running":         {now.Add(-2*time.Hour - time.Minute), time.Time{}, "2 hours"},
		"ended":           {now.Add(-2 * time.Hour), now.Add(-time.Hour), "1 hour"},
		"never started":   {time.Time{}, time.Time{}, ""},
		"clock is behind": {now.Add(time.Minute), time.Time{}, "0 seconds"},
	} {
		t.Run(name, func(t *testing.T) {
			c := New("0123456789abcdef", &countingCollector{}, nil)
			c.SetRuntime(tc.started, tc.finished)
			if got := c.GetMeta("uptime"); got != tc.want {
				t.Errorf("uptime = %q, want %q", got, tc.want)
			}
		})
	}
}
