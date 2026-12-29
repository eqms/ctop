//go:build linux
// +build linux

package collector

import (
	"time"

	"github.com/opencontainers/cgroups"
	"github.com/opencontainers/runc/libcontainer"
	"github.com/opencontainers/runc/types"

	"github.com/eqms/ctop/models"
)

// Runc collector
type Runc struct {
	lifecycle
	id       string
	libc     *libcontainer.Container
	interval int // collection interval, in seconds
}

func NewRunc(libc *libcontainer.Container) *Runc {
	c := &Runc{
		id:       libc.ID(),
		libc:     libc,
		interval: 1,
	}
	return c
}

func (c *Runc) Start() {
	if r := c.begin(); r != nil {
		go c.collect(r)
	}
}

func (c *Runc) Logs() LogCollector {
	return nil
}

func (c *Runc) collect(r *run) {
	defer r.finish()
	log.Debugf("collector started for container: %s", c.id)

	var st runcStats
	for {
		stats, err := c.libc.Stats()
		if err != nil {
			log.Errorf("failed to collect stats for container %s:\n%s", c.id, err)
			return
		}

		st.Read(stats)
		if !r.send(st.Metrics) {
			return
		}
		select {
		case <-r.stop:
			return
		case <-time.After(time.Duration(c.interval) * time.Second):
		}
	}
}

// runcStats converts the samples of one run into metrics
type runcStats struct {
	models.Metrics
	lastCpu    float64
	lastSysCpu float64
}

func (c *runcStats) Read(stats *libcontainer.Stats) {
	c.ReadCPU(stats.CgroupStats)
	c.ReadMem(stats.CgroupStats)
	c.ReadNet(stats.Interfaces)
	c.ReadIO(stats.CgroupStats)
}

func (c *runcStats) ReadCPU(stats *cgroups.Stats) {
	u := stats.CpuStats.CpuUsage
	ncpus := uint8(len(u.PercpuUsage))
	total := float64(u.TotalUsage)
	system := float64(getSysCPUUsage())

	cpudiff := total - c.lastCpu
	syscpudiff := system - c.lastSysCpu

	c.NCpus = ncpus
	c.CPUUtil = percent(cpudiff, syscpudiff)
	c.lastCpu = total
	c.lastSysCpu = system
	c.Pids = int(stats.PidsStats.Current)
}

func (c *runcStats) ReadMem(stats *cgroups.Stats) {
	mem := stats.MemoryStats
	c.MemUsage = memUsage(mem.Usage.Usage, mem.Stats["total_inactive_file"], mem.Stats["inactive_file"])
	c.MemLimit = int64(stats.MemoryStats.Usage.Limit)
	if sysMemTotal > 0 && (c.MemLimit < 0 || c.MemLimit > sysMemTotal) { // no limit
		c.MemLimit = sysMemTotal
	}
	c.MemPercent = percent(float64(c.MemUsage), float64(c.MemLimit))
}

func (c *runcStats) ReadNet(interfaces []*types.NetworkInterface) {
	var rx, tx int64
	for _, network := range interfaces {
		rx += int64(network.RxBytes)
		tx += int64(network.TxBytes)
	}
	c.NetRx, c.NetTx = rx, tx
}

func (c *runcStats) ReadIO(stats *cgroups.Stats) {
	var read, write int64
	for _, blk := range stats.BlkioStats.IoServiceBytesRecursive {
		if blk.Op == "Read" {
			read += int64(blk.Value)
		}
		if blk.Op == "Write" {
			write += int64(blk.Value)
		}
	}
	c.IOBytesRead, c.IOBytesWrite = read, write
}
