package collector

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/eqms/ctop/models"
	api "github.com/fsouza/go-dockerclient"
)

func within(t *testing.T, what string, fn func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { defer close(done); fn() }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatalf("%s blocks", what)
	}
}

func TestRestartDuringWindDown(t *testing.T) {
	var l lifecycle
	first := l.begin()
	l.Stop()
	second := l.begin()
	if second == nil || !l.Running() {
		t.Fatal("cannot start again after Stop")
	}
	if first.send(models.Metrics{}) {
		t.Error("stopped run still delivers metrics")
	}
	first.finish() // the old run ends late
	if !l.Running() {
		t.Error("end of the old run stopped the new one")
	}
	second.finish()
	if l.Running() {
		t.Error("still running after its data ended")
	}
	within(t, "Stop after the data ended", l.Stop)
}

func TestConcurrentBeginStartsOneRun(t *testing.T) {
	var l lifecycle
	var wg sync.WaitGroup
	runs := make(chan *run, 20)
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if r := l.begin(); r != nil {
				runs <- r
			}
		}()
	}
	wg.Wait()
	if len(runs) != 1 {
		t.Errorf("%d runs started, want 1", len(runs))
	}
}

func dockerCollector(t *testing.T, h http.HandlerFunc) *Docker {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	client, err := api.NewClient(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	return NewDocker(client, "x")
}

func TestDockerCollectorStreamsAndStops(t *testing.T) {
	c := dockerCollector(t, func(w http.ResponseWriter, r *http.Request) {
		for r.Context().Err() == nil {
			_, _ = w.Write([]byte(`{"pids_stats":{"current":7}}`))
			w.(http.Flusher).Flush()
			time.Sleep(5 * time.Millisecond)
		}
	})
	for range 2 { // must be restartable
		c.Start()
		within(t, "reading metrics", func() {
			if m := <-c.Stream(); m.Pids != 7 {
				t.Errorf("Pids = %d, want 7", m.Pids)
			}
		})
		within(t, "Stop", c.Stop)
		if c.Running() {
			t.Error("running after Stop")
		}
		within(t, "end of stream", func() {
			for range c.Stream() {
			}
		})
	}
}

func TestDockerCollectorSurvivesFailedStart(t *testing.T) {
	c := dockerCollector(t, func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"message":"no such container"}`, http.StatusNotFound)
	})
	c.Start()
	within(t, "end of stream", func() {
		for range c.Stream() {
		}
	})
	within(t, "Stop", c.Stop)
}
