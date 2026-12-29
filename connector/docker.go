package connector

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/eqms/ctop/connector/collector"
	"github.com/eqms/ctop/connector/manager"
	"github.com/eqms/ctop/container"
	"github.com/eqms/ctop/redact"
	api "github.com/fsouza/go-dockerclient"
)

func init() { enabled["docker"] = NewDocker }

var actionToStatus = map[string]string{
	"start":   "running",
	"die":     "exited",
	"stop":    "exited",
	"pause":   "paused",
	"unpause": "running",
}

type StatusUpdate struct {
	Cid    string
	Field  string // "status" or "health"
	Status string
}

type Docker struct {
	client       *api.Client
	containers   map[string]*container.Container
	refreshLock  sync.Mutex
	refreshIDs   map[string]struct{} // container IDs requiring refresh
	needsRefresh chan struct{}       // signals new refreshIDs
	statuses     chan StatusUpdate
	closed       chan struct{}
	lock         sync.RWMutex
}

func NewDocker() (Connector, error) {
	// init docker client
	client, err := api.NewClientFromEnv()
	if err != nil {
		return nil, err
	}
	cm := &Docker{
		client:       client,
		containers:   make(map[string]*container.Container),
		refreshIDs:   make(map[string]struct{}),
		needsRefresh: make(chan struct{}, 1),
		statuses:     make(chan StatusUpdate, 60),
		closed:       make(chan struct{}),
		lock:         sync.RWMutex{},
	}

	// query info as pre-flight healthcheck
	info, err := client.Info()
	if err != nil {
		return nil, err
	}

	log.Debugf("docker-connector ID: %s", info.ID)
	log.Debugf("docker-connector Driver: %s", info.Driver)
	log.Debugf("docker-connector Images: %d", info.Images)
	log.Debugf("docker-connector Name: %s", info.Name)
	log.Debugf("docker-connector ServerVersion: %s", info.ServerVersion)

	go cm.Loop()
	go cm.LoopStatuses()
	cm.refreshAll()
	go cm.watchEvents()
	return cm, nil
}

// Docker implements Connector
func (cm *Docker) Wait() struct{} { return <-cm.closed }

// Docker events watcher
func (cm *Docker) watchEvents() {
	log.Info("docker event listener starting")
	// the client drops events that cannot be delivered at once
	events := make(chan *api.APIEvents, 1024)
	opts := api.EventsOptions{Filters: map[string][]string{
		"type":  {"container"},
		"event": {"create", "start", "health_status", "pause", "unpause", "stop", "die", "destroy"},
	},
	}
	if err := cm.client.AddEventListenerWithOptions(opts, events); err != nil {
		log.Errorf("failed to add event listener: %v", err)
		return
	}

	for e := range events {
		actionName := e.Action
		switch actionName {
		// most frequent event is a health checks
		case "health_status: healthy", "health_status: unhealthy":
			sepIdx := strings.Index(actionName, ": ")
			healthStatus := e.Action[sepIdx+2:]
			if log.IsDebugEnabled() {
				log.Debugf("handling docker event: action=health_status id=%s %s", e.ID, healthStatus)
			}
			cm.statuses <- StatusUpdate{e.ID, "health", healthStatus}
		case "create":
			if log.IsDebugEnabled() {
				log.Debugf("handling docker event: action=create id=%s", e.ID)
			}
			cm.MustGet(e.ID)
			cm.queueRefresh(e.ID)
		case "destroy":
			if log.IsDebugEnabled() {
				log.Debugf("handling docker event: action=destroy id=%s", e.ID)
			}
			cm.delByID(e.ID)
		default:
			// check if this action changes status e.g. start -> running
			status := actionToStatus[actionName]
			if status != "" {
				if log.IsDebugEnabled() {
					log.Debugf("handling docker event: action=%s id=%s %s", actionName, e.ID, status)
				}
				if actionName == "start" {
					cm.MustGet(e.ID)
				}
				cm.statuses <- StatusUpdate{e.ID, "status", status}
			}
		}
	}
	log.Info("docker event listener exited")
	close(cm.closed)
	for _, c := range cm.snapshot() {
		c.Close()
	}
}

func portsFormat(ports map[api.Port][]api.PortBinding) string {
	var exposed []string
	var published []string

	for _, k := range slices.Sorted(maps.Keys(ports)) {
		v := ports[k]
		if len(v) == 0 {
			exposed = append(exposed, string(k))
			continue
		}
		for _, binding := range v {
			s := fmt.Sprintf("%s:%s -> %s", binding.HostIP, binding.HostPort, k)
			published = append(published, s)
		}
	}

	return strings.Join(append(exposed, published...), "\n")
}

func webPort(ports map[api.Port][]api.PortBinding) string {
	for _, k := range slices.Sorted(maps.Keys(ports)) {
		for _, binding := range ports[k] {
			publishedIp := binding.HostIP
			if publishedIp == "0.0.0.0" {
				publishedIp = "localhost"
			}
			publishedWebPort := fmt.Sprintf("%s:%s", publishedIp, binding.HostPort)
			return publishedWebPort
		}
	}
	return ""
}

func ipsFormat(networks map[string]api.ContainerNetwork) string {
	var ips []string

	for _, k := range slices.Sorted(maps.Keys(networks)) {
		s := fmt.Sprintf("%s:%s", k, networks[k].IPAddress)
		ips = append(ips, s)
	}

	return strings.Join(ips, "\n")
}

func (cm *Docker) refresh(c *container.Container) {
	insp, found, failed := cm.inspect(c.Id)
	if failed {
		return
	}
	// remove container if no longer exists
	if !found {
		cm.delByID(c.Id)
		return
	}
	c.SetMeta("name", shortName(insp.Name))
	c.SetMeta("image", insp.Config.Image)
	c.SetMeta("IPs", ipsFormat(insp.NetworkSettings.Networks))
	c.SetMeta("ports", portsFormat(insp.NetworkSettings.Ports))
	c.SetMeta("Web Port", webPort(insp.NetworkSettings.Ports))
	c.SetMeta("created", insp.Created.Format("Mon Jan 02 15:04:05 2006"))
	finished := insp.State.FinishedAt // of the previous run, if running
	if insp.State.Running {
		finished = time.Time{}
	}
	c.SetRuntime(insp.State.StartedAt, finished)
	c.SetMeta("health", insp.State.Health.Status)
	c.SetMeta("restarts", fmt.Sprintf("%d", insp.RestartCount))
	c.SetMeta("[ENV-VAR]", redact.JoinEnv(insp.Config.Env))
	c.SetState(insp.State.Status)
}

func (cm *Docker) inspect(id string) (insp *api.Container, found bool, failed bool) {
	c, err := cm.client.InspectContainerWithOptions(api.InspectContainerOptions{ID: id})
	if err != nil {
		if _, notFound := err.(*api.NoSuchContainer); notFound {
			return c, false, false
		}
		// other error e.g. connection failed
		log.Errorf("%s (%T)", err.Error(), err)
		return c, false, true
	}
	return c, true, false
}

// Mark all container IDs for refresh
func (cm *Docker) refreshAll() {
	opts := api.ListContainersOptions{All: true}
	allContainers, err := cm.client.ListContainers(opts)
	if err != nil {
		log.Errorf("%s (%T)", err.Error(), err)
		return
	}

	for _, i := range allContainers {
		c := cm.MustGet(i.ID)
		c.SetMeta("name", shortName(i.Names[0]))
		c.SetState(i.State)
		cm.queueRefresh(c.Id)
	}
}

// queueRefresh marks a container ID for refresh without waiting for it
func (cm *Docker) queueRefresh(id string) {
	cm.refreshLock.Lock()
	cm.refreshIDs[id] = struct{}{}
	cm.refreshLock.Unlock()
	select {
	case cm.needsRefresh <- struct{}{}:
	default: // already signaled
	}
}

func (cm *Docker) Loop() {
	for {
		select {
		case <-cm.needsRefresh:
			cm.refreshLock.Lock()
			ids := cm.refreshIDs
			cm.refreshIDs = make(map[string]struct{})
			cm.refreshLock.Unlock()
			for id := range ids {
				if c, ok := cm.Get(id); ok { // else removed meanwhile
					cm.refresh(c)
				}
			}
		case <-cm.closed:
			return
		}
	}
}

func (cm *Docker) LoopStatuses() {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-tick.C:
			for _, c := range cm.snapshot() {
				c.RefreshUptime()
			}
		case statusUpdate := <-cm.statuses:
			c, _ := cm.Get(statusUpdate.Cid)
			if c != nil {
				if statusUpdate.Field == "health" {
					c.SetMeta("health", statusUpdate.Status)
				} else {
					c.SetState(statusUpdate.Status)
					// addresses, ports and times change with the state
					cm.queueRefresh(c.Id)
				}
			}
		case <-cm.closed:
			return
		}
	}
}

// MustGet gets a single container, creating one anew if not existing
func (cm *Docker) MustGet(id string) *container.Container {
	c, ok := cm.Get(id)
	// append container struct for new containers
	if !ok {
		// create collector
		collector := collector.NewDocker(cm.client, id)
		// create manager
		manager := manager.NewDocker(cm.client, id)
		// create container
		c = container.New(id, collector, manager)
		cm.lock.Lock()
		cm.containers[id] = c
		cm.lock.Unlock()
	}
	return c
}

// Docker implements Connector
func (cm *Docker) Get(id string) (*container.Container, bool) {
	cm.lock.RLock()
	c, ok := cm.containers[id]
	cm.lock.RUnlock()
	return c, ok
}

// Remove containers by ID
func (cm *Docker) delByID(id string) {
	cm.lock.Lock()
	c, ok := cm.containers[id]
	delete(cm.containers, id)
	cm.lock.Unlock()
	if ok {
		c.Close()
	}
	log.Infof("removed dead container: %s", id)
}

func (cm *Docker) snapshot() container.Containers {
	cm.lock.RLock()
	defer cm.lock.RUnlock()
	return slices.Collect(maps.Values(cm.containers))
}

// Docker implements Connector
func (cm *Docker) All() container.Containers {
	containers := cm.snapshot()
	containers.Sort()
	containers.Filter()
	return containers
}

// use primary container name
func shortName(name string) string {
	return strings.TrimPrefix(name, "/")
}
