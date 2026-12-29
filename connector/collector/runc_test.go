//go:build linux

package collector

import (
	"testing"

	"github.com/opencontainers/cgroups"
	"github.com/opencontainers/runc/libcontainer"
)

func TestRuncReadIncludesIOOfAllDevices(t *testing.T) {
	cg := cgroups.NewStats()
	cg.BlkioStats.IoServiceBytesRecursive = []cgroups.BlkioStatEntry{
		{Major: 8, Op: "Read", Value: 100}, {Major: 8, Op: "Write", Value: 10},
		{Major: 9, Op: "Read", Value: 200}, {Major: 9, Op: "Write", Value: 20},
	}
	var st runcStats
	st.Read(&libcontainer.Stats{CgroupStats: cg})
	if st.IOBytesRead != 300 || st.IOBytesWrite != 30 {
		t.Errorf("read/write = %d/%d, want 300/30", st.IOBytesRead, st.IOBytesWrite)
	}
}

func TestRuncReadMemWithoutInactiveCache(t *testing.T) {
	for name, stats := range map[string]map[string]uint64{
		"cgroup v1": {"total_inactive_file": 400, "inactive_file": 100},
		"cgroup v2": {"inactive_file": 400},
	} {
		t.Run(name, func(t *testing.T) {
			cg := cgroups.NewStats()
			cg.MemoryStats.Usage = cgroups.MemoryData{Usage: 1000, Limit: 2000}
			cg.MemoryStats.Stats = stats
			var st runcStats
			st.ReadMem(cg)
			if st.MemUsage != 600 {
				t.Errorf("usage = %d, want 600", st.MemUsage)
			}
		})
	}
}
