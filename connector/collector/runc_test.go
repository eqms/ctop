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
