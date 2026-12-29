package collector

import (
	"math"

	"github.com/eqms/ctop/logging"
	"github.com/eqms/ctop/models"
)

var log = logging.Init()

type LogCollector interface {
	Stream() chan models.Log
	Stop()
}

type Collector interface {
	Stream() chan models.Metrics
	Logs() LogCollector
	Running() bool
	Start()
	Stop()
}

func round(num float64) int {
	return int(num + math.Copysign(0.5, num))
}

// return rounded percentage
func percent(val float64, total float64) int {
	if total <= 0 {
		return 0
	}
	return round((val / total) * 100)
}

// memUsage returns the used memory as shown by "docker stats", i.e. without
// file cache that can be reclaimed. Only cgroup v1 has a total for that.
func memUsage(usage, totalInactiveFile, inactiveFile uint64) int64 {
	cache := totalInactiveFile
	if cache == 0 {
		cache = inactiveFile
	}
	if cache < usage {
		usage -= cache
	}
	return int64(usage)
}
