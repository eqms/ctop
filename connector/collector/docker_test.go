package collector

import (
	"testing"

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
