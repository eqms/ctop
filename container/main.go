package container

import (
	"maps"
	"sync"
	"time"

	"github.com/hako/durafmt"

	"github.com/eqms/ctop/connector/collector"
	"github.com/eqms/ctop/connector/manager"
	"github.com/eqms/ctop/cwidgets"
	"github.com/eqms/ctop/cwidgets/compact"
	"github.com/eqms/ctop/logging"
	"github.com/eqms/ctop/models"
)

var (
	log = logging.Init()
)

const (
	running = "running"
)

// retryDelay is the pause before collecting again after a stream has ended
// although the container is running, e.g. because a request failed.
const retryDelay = 2 * time.Second

// Metrics and metadata representing a container
//
// Connector goroutines update it while the UI goroutine reads it. Widgets and
// Display are only assigned by the UI goroutine.
type Container struct {
	Id        string
	Widgets   *compact.CompactRow
	Display   bool // display this container in compact view
	collector collector.Collector
	manager   manager.Manager

	stateMu sync.Mutex // serializes state changes with collector start/stop
	closed  bool       // guarded by stateMu

	mu       sync.RWMutex // guards the fields below and assigning Widgets
	metrics  models.Metrics
	meta     models.Meta
	updater  cwidgets.WidgetUpdater
	stream   chan models.Metrics // the one metrics are taken from
	started  time.Time           // zero if never started
	finished time.Time           // zero while running
}

func New(id string, collector collector.Collector, manager manager.Manager) *Container {
	widgets := compact.NewCompactRow()
	shortID := id
	if len(shortID) > 12 {
		shortID = shortID[0:12]
	}
	return &Container{
		metrics:   models.NewMetrics(),
		Id:        id,
		meta:      models.NewMeta("id", shortID),
		Widgets:   widgets,
		updater:   widgets,
		collector: collector,
		manager:   manager,
	}
}

func (c *Container) RecreateWidgets() {
	widgets := compact.NewCompactRow()

	c.mu.Lock()
	defer c.mu.Unlock()
	c.Widgets = widgets
	c.updater = widgets
	c.updater.SetMeta(c.meta)
}

func (c *Container) SetUpdater(u cwidgets.WidgetUpdater) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.updater = u
	c.updater.SetMeta(c.meta)
}

func (c *Container) SetMeta(k, v string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.meta[k] = v
	c.updater.SetMeta(c.meta)
}

func (c *Container) GetMeta(k string) string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.meta.Get(k)
}

// AllMeta returns a copy of all metadata
func (c *Container) AllMeta() models.Meta {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return maps.Clone(c.meta)
}

// Metrics returns the most recent metrics
func (c *Container) Metrics() models.Metrics {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.metrics
}

func (c *Container) SetState(s string) {
	c.stateMu.Lock()
	defer c.stateMu.Unlock()

	c.SetMeta("state", s)
	// start collector, if needed
	if s == running && !c.closed && !c.collector.Running() {
		c.collect()
	}
	// stop collector, if needed
	if s != running && c.collector.Running() {
		c.collector.Stop()
	}
}

// collect starts the collector, and again if its stream ends while the
// container is running. The caller must hold stateMu.
func (c *Container) collect() {
	c.collector.Start()
	ended := c.Read(c.collector.Stream())
	go func() {
		<-ended
		time.Sleep(retryDelay)

		c.stateMu.Lock()
		defer c.stateMu.Unlock()
		if !c.closed && c.GetMeta("state") == running && !c.collector.Running() {
			log.Infof("collecting again for container: %s", c.Id)
			c.collect()
		}
	}()
}

// Close ends collecting for good, once the container or its connector is gone
func (c *Container) Close() {
	c.stateMu.Lock()
	defer c.stateMu.Unlock()
	c.closed = true
	c.collector.Stop()
}

// SetRuntime sets when the container was started and has finished, the latter
// being zero while it is running.
func (c *Container) SetRuntime(started, finished time.Time) {
	c.mu.Lock()
	c.started, c.finished = started, finished
	c.mu.Unlock()
	c.RefreshUptime()
}

// Uptime returns how long the container has been or was running
func (c *Container) Uptime(now time.Time) time.Duration {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.uptime(now)
}

func (c *Container) uptime(now time.Time) time.Duration {
	if c.started.IsZero() {
		return 0
	}
	end := c.finished
	if end.IsZero() {
		end = now
	}
	return max(0, end.Sub(c.started)) // the clock of a remote host may be ahead
}

// RefreshUptime updates the displayed uptime
func (c *Container) RefreshUptime() {
	c.mu.Lock()
	defer c.mu.Unlock()
	var text string
	if !c.started.IsZero() {
		text = durafmt.Parse(c.uptime(time.Now()).Truncate(time.Second)).LimitFirstN(1).String()
	}
	if text != c.meta.Get("uptime") {
		c.meta["uptime"] = text
		c.updater.SetMeta(c.meta)
	}
}

// Logs returns container log collector
func (c *Container) Logs() collector.LogCollector {
	return c.collector.Logs()
}

// Read metric stream, updating widgets. The returned channel is closed when
// the stream has ended.
func (c *Container) Read(stream chan models.Metrics) <-chan struct{} {
	c.mu.Lock()
	c.stream = stream
	c.mu.Unlock()

	done := make(chan struct{})
	go func() {
		defer close(done)
		for metrics := range stream {
			c.mu.Lock()
			if c.stream == stream {
				c.metrics = metrics
				c.updater.SetMetrics(metrics)
			}
			c.mu.Unlock()
		}
		log.Infof("reader stopped for container: %s", c.Id)
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.stream == stream {
			c.metrics = models.NewMetrics()
			c.Widgets.Reset()
			c.Widgets.SetMeta(c.meta) // still valid, but cleared as well
		}
	}()
	log.Infof("reader started for container: %s", c.Id)
	return done
}

func (c *Container) Start() {
	if c.GetMeta("state") != running {
		if err := c.manager.Start(); err != nil {
			log.Warningf("container %s: %v", c.Id, err)
			log.StatusErr(err)
			return
		}
		c.SetState(running)
	}
}

func (c *Container) Stop() {
	if c.GetMeta("state") == running {
		if err := c.manager.Stop(); err != nil {
			log.Warningf("container %s: %v", c.Id, err)
			log.StatusErr(err)
			return
		}
		c.SetState("exited")
	}
}

func (c *Container) Remove() {
	if err := c.manager.Remove(); err != nil {
		log.Warningf("container %s: %v", c.Id, err)
		log.StatusErr(err)
	}
}

func (c *Container) Pause() {
	if c.GetMeta("state") == running {
		if err := c.manager.Pause(); err != nil {
			log.Warningf("container %s: %v", c.Id, err)
			log.StatusErr(err)
			return
		}
		c.SetState("paused")
	}
}

func (c *Container) Unpause() {
	if c.GetMeta("state") == "paused" {
		if err := c.manager.Unpause(); err != nil {
			log.Warningf("container %s: %v", c.Id, err)
			log.StatusErr(err)
			return
		}
		c.SetState(running)
	}
}

func (c *Container) Restart() {
	if c.GetMeta("state") == running {
		if err := c.manager.Restart(); err != nil {
			log.Warningf("container %s: %v", c.Id, err)
			log.StatusErr(err)
			return
		}
	}
}

func (c *Container) Commit(repo, tag string) {
	if err := c.manager.Commit(repo, tag); err != nil {
		log.Warningf("container %s: %v", c.Id, err)
		log.StatusErr(err)
		return
	}
	log.Statusf("committed %s as %s:%s", c.GetMeta("name"), repo, tag)
}

func (c *Container) StopAndRemove() {
	if c.GetMeta("state") == running {
		if err := c.manager.Stop(); err != nil {
			log.Warningf("container %s: %v", c.Id, err)
			log.StatusErr(err)
			return
		}
		c.SetState("exited")
	}
	if err := c.manager.Remove(); err != nil {
		log.Warningf("container %s: %v", c.Id, err)
		log.StatusErr(err)
	}
}

func (c *Container) Exec(cmd []string) error {
	return c.manager.Exec(cmd)
}
