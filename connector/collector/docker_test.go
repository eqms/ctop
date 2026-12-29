package collector

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	api "github.com/fsouza/go-dockerclient"
)

// Docker reports "Read" with cgroup v1 and "read" with cgroup v2.
func TestDockerReadIO(t *testing.T) {
	for name, ops := range map[string][2]string{
		"cgroup v1": {"Read", "Write"},
		"cgroup v2": {"read", "write"},
	} {
		t.Run(name, func(t *testing.T) {
			var s api.Stats
			s.BlkioStats.IOServiceBytesRecursive = []api.BlkioStatsEntry{
				{Major: 8, Op: ops[0], Value: 100}, {Major: 8, Op: ops[1], Value: 10},
				{Major: 9, Op: ops[0], Value: 200}, {Major: 9, Op: ops[1], Value: 20},
				{Major: 9, Op: "Total", Value: 220},
			}
			var st dockerStats
			st.ReadIO(&s)
			if st.IOBytesRead != 300 || st.IOBytesWrite != 30 {
				t.Errorf("read/write = %d/%d, want 300/30", st.IOBytesRead, st.IOBytesWrite)
			}
		})
	}
}

// The result has to match "docker stats", which leaves out inactive file cache.
func TestDockerReadMem(t *testing.T) {
	for name, tc := range map[string]struct {
		usage, cache, totalInactive, inactive uint64
		want                                  int64
	}{
		"cgroup v1":               {usage: 1000, cache: 600, totalInactive: 400, inactive: 100, want: 600},
		"cgroup v2":               {usage: 1000, inactive: 400, want: 600},
		"no cache":                {usage: 1000, want: 1000},
		"cache larger than usage": {usage: 100, cache: 200, inactive: 200, want: 100},
	} {
		t.Run(name, func(t *testing.T) {
			var s api.Stats
			s.MemoryStats.Usage, s.MemoryStats.Limit = tc.usage, 2000
			s.MemoryStats.Stats.Cache = tc.cache
			s.MemoryStats.Stats.TotalInactiveFile = tc.totalInactive
			s.MemoryStats.Stats.InactiveFile = tc.inactive
			var st dockerStats
			st.ReadMem(&s)
			if st.MemUsage != tc.want || st.MemPercent != int(tc.want/20) {
				t.Errorf("usage = %d (%d%%), want %d (%d%%)", st.MemUsage, st.MemPercent, tc.want, tc.want/20)
			}
		})
	}
}

// The client never returns if the connection fails before there is a response.
func TestDockerRunEndsWithoutResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		conn, _, err := w.(http.Hijacker).Hijack()
		if err == nil {
			_ = conn.Close()
		}
	}))
	defer srv.Close()
	client, err := api.NewClient(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	c := NewDocker(client, "abc")
	c.timeout = 50 * time.Millisecond
	c.Start()
	select {
	case _, ok := <-c.Stream():
		if ok || c.Running() {
			t.Errorf("got metrics = %t, running = %t, want neither", ok, c.Running())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("run did not end")
	}
}
