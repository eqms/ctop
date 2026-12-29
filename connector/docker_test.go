package connector

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/eqms/ctop/config"
	"github.com/eqms/ctop/container"
)

func TestMain(m *testing.M) {
	config.Init()
	m.Run()
}

const testID = "0123456789abcdef0123456789abcdef"

// fakeDocker serves the part of the Docker API used by the connector, for a
// single container.
type fakeDocker struct {
	mu        sync.Mutex
	exists    bool
	status    string
	ip        string
	hostPort  string
	startedAt time.Time

	events       chan string // actions to send, closing it ends the event stream
	statsCalls   atomic.Int32
	statsFailing atomic.Bool
	inspectGate  chan struct{} // blocks inspecting until closed, if set
}

func (f *fakeDocker) set(fn func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn()
}

func (f *fakeDocker) inspect() map[string]any {
	ports := map[string]any{"80/tcp": nil}
	if f.hostPort != "" {
		ports["80/tcp"] = []map[string]string{{"HostIp": "192.0.2.1", "HostPort": f.hostPort}}
	}
	return map[string]any{
		"Id": testID, "Name": "/web", "Created": "2026-01-01T00:00:00Z",
		"Config": map[string]any{"Image": "img"},
		"NetworkSettings": map[string]any{
			"Networks": map[string]any{"net": map[string]any{"IPAddress": f.ip}},
			"Ports":    ports,
		},
		"State": map[string]any{
			"Status": f.status, "Running": f.status == "running", "StartedAt": f.startedAt,
		},
	}
}

func (f *fakeDocker) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	reply := func(v any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
		w.(http.Flusher).Flush()
	}
	f.mu.Lock()
	exists, inspect, status := f.exists, f.inspect(), f.status
	f.mu.Unlock()

	switch p := r.URL.Path; {
	case strings.HasSuffix(p, "/info"):
		reply(map[string]string{"ID": "fake"})
	case strings.HasSuffix(p, "/events"):
		w.(http.Flusher).Flush()
		for {
			select {
			case action, ok := <-f.events:
				if !ok {
					return
				}
				reply(map[string]any{"Type": "container", "Action": action, "status": action, "id": testID,
					"Actor": map[string]any{"ID": testID}, "timeNano": time.Now().UnixNano(), "time": time.Now().Unix()})
			case <-r.Context().Done():
				return
			}
		}
	case strings.HasSuffix(p, "/containers/json"):
		if exists {
			reply([]any{map[string]any{"Id": testID, "Names": []string{"/web"}, "State": status}})
		} else {
			reply([]any{})
		}
	case !exists || !strings.Contains(p, testID):
		http.Error(w, `{"message":"no such container"}`, http.StatusNotFound)
	case strings.HasSuffix(p, "/stats"):
		f.statsCalls.Add(1)
		if f.statsFailing.Load() {
			http.Error(w, `{"message":"try again"}`, http.StatusInternalServerError)
			return
		}
		for r.Context().Err() == nil {
			reply(map[string]any{"pids_stats": map[string]int{"current": 7}})
			time.Sleep(20 * time.Millisecond)
		}
	default:
		if f.inspectGate != nil {
			select {
			case <-f.inspectGate:
			case <-r.Context().Done():
			}
		}
		reply(inspect)
	}
}

func connect(t *testing.T, f *fakeDocker) *Docker {
	t.Helper()
	f.events = make(chan string)
	srv := httptest.NewServer(f)
	t.Cleanup(func() {
		srv.CloseClientConnections()
		srv.Close()
	})
	t.Setenv("DOCKER_HOST", "tcp://"+srv.Listener.Addr().String())
	t.Setenv("DOCKER_TLS_VERIFY", "")
	cm, err := NewDocker()
	if err != nil {
		t.Fatal(err)
	}
	return cm.(*Docker)
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(8 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("timed out waiting for %s", what)
}

func getContainer(t *testing.T, cm *Docker) *container.Container {
	t.Helper()
	var c *container.Container
	eventually(t, "container details", func() bool {
		c, _ = cm.Get(testID)
		return c != nil && c.GetMeta("image") == "img"
	})
	return c
}

// Docker assigns addresses and ports anew whenever a container starts.
func TestStartEventRefreshesDetails(t *testing.T) {
	f := &fakeDocker{exists: true, status: "exited"}
	c := getContainer(t, connect(t, f))

	f.set(func() { f.status, f.ip, f.hostPort, f.startedAt = "running", "192.0.2.7", "32768", time.Now() })
	f.events <- "start"

	eventually(t, "address and port", func() bool {
		return c.GetMeta("IPs") == "net:192.0.2.7" && c.GetMeta("ports") == "192.0.2.1:32768 -> 80/tcp"
	})
	if got := c.GetMeta("Web Port"); got != "192.0.2.1:32768" {
		t.Errorf("Web Port = %q", got)
	}

	f.set(func() { f.status, f.ip, f.hostPort = "exited", "", "" })
	f.events <- "die"
	eventually(t, "port removal", func() bool { return c.GetMeta("Web Port") == "" && c.GetMeta("ports") == "80/tcp" })
}

// The state is known from the event, so it must not wait for a slow daemon.
func TestStateIsShownWhileInspectIsSlow(t *testing.T) {
	f := &fakeDocker{exists: true, status: "running", inspectGate: make(chan struct{})}
	cm := connect(t, f)
	defer close(f.inspectGate)
	eventually(t, "container", func() bool { _, ok := cm.Get(testID); return ok })
	c, _ := cm.Get(testID)
	for range 40 { // the client may lock up with more than 100 events at once
		f.events <- "die"
		f.events <- "start"
	}
	eventually(t, "paused state", func() bool {
		f.events <- "pause" // repeated, as the client may deliver it before the others
		time.Sleep(100 * time.Millisecond)
		return c.GetMeta("state") == "paused"
	})
}

func TestStartEventAddsUnknownContainer(t *testing.T) {
	f := &fakeDocker{status: "running"}
	cm := connect(t, f)
	f.set(func() { f.exists = true })
	f.events <- "start"
	getContainer(t, cm)
}

func TestUptimeAdvances(t *testing.T) {
	f := &fakeDocker{exists: true, status: "running", startedAt: time.Now().Add(-10 * time.Second)}
	c := getContainer(t, connect(t, f))
	before := c.GetMeta("uptime")
	eventually(t, fmt.Sprintf("uptime to advance from %q", before), func() bool { return c.GetMeta("uptime") != before })
}

func TestStatsAreRetriedAfterError(t *testing.T) {
	f := &fakeDocker{exists: true, status: "running"}
	f.statsFailing.Store(true)
	c := getContainer(t, connect(t, f))
	eventually(t, "failed stats request", func() bool { return f.statsCalls.Load() > 0 })
	f.statsFailing.Store(false)
	eventually(t, "metrics", func() bool { return c.Metrics().Pids == 7 })
}

// The supervisor replaces a closed connector, which must not keep polling.
func TestClosedConnectorStopsCollecting(t *testing.T) {
	f := &fakeDocker{exists: true, status: "running"}
	cm := connect(t, f)
	c := getContainer(t, cm)
	eventually(t, "metrics", func() bool { return c.Metrics().Pids == 7 })

	close(f.events)
	cm.Wait()
	eventually(t, "collection to end", func() bool { return c.Metrics().Pids == -1 })
}
