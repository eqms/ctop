package container

import (
	"maps"
	"sync"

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

	mu      sync.RWMutex // guards the fields below and assigning Widgets
	metrics models.Metrics
	meta    models.Meta
	updater cwidgets.WidgetUpdater
	stream  chan models.Metrics // the one metrics are taken from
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
	if s == running && !c.collector.Running() {
		c.collector.Start()
		c.Read(c.collector.Stream())
	}
	// stop collector, if needed
	if s != running && c.collector.Running() {
		c.collector.Stop()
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
