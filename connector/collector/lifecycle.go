package collector

import (
	"sync"

	"github.com/eqms/ctop/models"
)

// run is one collection period, from Start until Stop or the end of the data.
type run struct {
	stream   chan models.Metrics
	stop     chan bool // closed by Stop
	finished chan struct{}
}

// send delivers metrics to the reader, returning false once stopped
func (r *run) send(m models.Metrics) bool {
	select {
	case r.stream <- m:
		return true
	case <-r.stop:
		return false
	}
}

// finish marks the run as ended and releases the reader
func (r *run) finish() {
	close(r.finished)
	close(r.stream)
}

// lifecycle tracks the current run of a collector. It is safe for concurrent
// use; every run has its own channels, so a run that is still winding down
// cannot affect the one that follows.
type lifecycle struct {
	mu      sync.Mutex
	current *run
	stopped bool
}

// begin starts a new run, or returns nil if one is active
func (l *lifecycle) begin() *run {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.active() {
		return nil
	}
	l.stopped = false
	l.current = &run{
		stream:   make(chan models.Metrics),
		stop:     make(chan bool),
		finished: make(chan struct{}),
	}
	return l.current
}

func (l *lifecycle) active() bool {
	if l.current == nil || l.stopped {
		return false
	}
	select {
	case <-l.current.finished:
		return false
	default:
		return true
	}
}

func (l *lifecycle) Running() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.active()
}

// Stream returns the metrics of the most recent run
func (l *lifecycle) Stream() chan models.Metrics {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.current == nil {
		return nil
	}
	return l.current.stream
}

// Stop ends the current run without waiting for it
func (l *lifecycle) Stop() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.current == nil || l.stopped {
		return
	}
	l.stopped = true
	close(l.current.stop)
}
