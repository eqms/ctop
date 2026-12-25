package single

import (
	"strconv"
	"sync"
	"testing"

	"github.com/eqms/ctop/models"
)

// Metadata and metrics arrive from connector goroutines while the UI draws.
func TestConcurrentUpdateAndDraw(t *testing.T) {
	s := newSingle(200)
	var wg sync.WaitGroup
	for _, fn := range []func(i int){
		func(i int) { s.SetMeta(models.NewMeta("name", strconv.Itoa(i), "[ENV-VAR]", "A=1")) },
		func(i int) { s.SetMetrics(models.Metrics{CPUUtil: i, MemUsage: 1, MemLimit: 2}) },
		func(int) { s.mu.Lock(); s.align(50); s.mu.Unlock(); s.Buffer() },
	} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range 50 {
				fn(i)
			}
		}()
	}
	wg.Wait()
}
