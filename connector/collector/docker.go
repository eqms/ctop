package collector

import (
	"strings"

	"github.com/eqms/ctop/models"
	api "github.com/fsouza/go-dockerclient"
)

// Docker collector
type Docker struct {
	lifecycle
	id     string
	client *api.Client
}

func NewDocker(client *api.Client, id string) *Docker {
	return &Docker{id: id, client: client}
}

func (c *Docker) Start() {
	r := c.begin()
	if r == nil {
		return
	}
	stats := make(chan *api.Stats) // closed by the client when the stream ends

	go func() {
		opts := api.StatsOptions{
			ID:     c.id,
			Stats:  stats,
			Stream: true,
			Done:   r.stop,
		}
		if err := c.client.Stats(opts); err != nil {
			log.Warningf("collecting stats for container %s: %s", c.id, err)
		}
	}()

	go func() {
		defer r.finish()
		var st dockerStats
		for s := range stats {
			st.ReadCPU(s)
			st.ReadMem(s)
			st.ReadNet(s)
			st.ReadIO(s)
			r.send(st.Metrics) // keep draining stats when stopped
		}
		log.Infof("collector stopped for container: %s", c.id)
	}()

	log.Infof("collector started for container: %s", c.id)
}

func (c *Docker) Logs() LogCollector {
	return NewDockerLogs(c.id, c.client)
}

// dockerStats converts the samples of one run into metrics
type dockerStats struct {
	models.Metrics
	lastCpu    float64
	lastSysCpu float64
}

func (c *dockerStats) ReadCPU(stats *api.Stats) {
	ncpus := uint8(stats.CPUStats.OnlineCPUs)
	if ncpus == 0 {
		ncpus = uint8(len(stats.CPUStats.CPUUsage.PercpuUsage))
	}
	total := float64(stats.CPUStats.CPUUsage.TotalUsage)
	system := float64(stats.CPUStats.SystemCPUUsage)

	cpudiff := total - c.lastCpu
	syscpudiff := system - c.lastSysCpu

	c.NCpus = ncpus
	c.CPUUtil = percent(cpudiff, syscpudiff)
	c.lastCpu = total
	c.lastSysCpu = system
	c.Pids = int(stats.PidsStats.Current)
}

func (c *dockerStats) ReadMem(stats *api.Stats) {
	c.MemUsage = int64(stats.MemoryStats.Usage - stats.MemoryStats.Stats.Cache)
	c.MemLimit = int64(stats.MemoryStats.Limit)
	c.MemPercent = percent(float64(c.MemUsage), float64(c.MemLimit))
}

func (c *dockerStats) ReadNet(stats *api.Stats) {
	var rx, tx int64
	for _, network := range stats.Networks {
		rx += int64(network.RxBytes)
		tx += int64(network.TxBytes)
	}
	c.NetRx, c.NetTx = rx, tx
}

func (c *dockerStats) ReadIO(stats *api.Stats) {
	var read, write int64
	for _, blk := range stats.BlkioStats.IOServiceBytesRecursive {
		switch strings.ToLower(blk.Op) { // capitalized with cgroup v1 only
		case "read":
			read += int64(blk.Value)
		case "write":
			write += int64(blk.Value)
		}
	}
	c.IOBytesRead, c.IOBytesWrite = read, write
}
