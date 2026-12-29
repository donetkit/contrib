package consul

import (
	"errors"
	"sync"

	"github.com/donetkit/contrib/pkg/discovery/servicediscovery"
	"github.com/hashicorp/consul/api/v2"
	"github.com/hashicorp/consul/api/v2/watch"
)

type Watcher struct {
	client   *api.Client
	option   servicediscovery.WatchOptions
	wp       *watch.Plan
	watchers map[string]*watch.Plan
	exit     chan bool
	locker   sync.Mutex
	stopOnce sync.Once

	next     chan *servicediscovery.Result
	services map[string][]*servicediscovery.Service
}

func newWatcher(client *api.Client, opts ...servicediscovery.WatchOption) (servicediscovery.Watcher, error) {
	var wo servicediscovery.WatchOptions
	for _, o := range opts {
		o(&wo)
	}

	cw := &Watcher{
		option:   wo,
		client:   client,
		exit:     make(chan bool),
		next:     make(chan *servicediscovery.Result, 10),
		watchers: make(map[string]*watch.Plan),
		services: make(map[string][]*servicediscovery.Service),
	}

	wp, err := watch.Parse(map[string]interface{}{"type": "services"})
	if err != nil {
		return nil, err
	}

	wp.Handler = cw.handle
	cw.wp = wp
	go wp.RunWithClientAndHclog(client, nil)

	return cw, nil
}

func (cw *Watcher) Next() (*servicediscovery.Result, error) {
	select {
	case <-cw.exit:
		return nil, errors.New("watcher stopped")
	case r, ok := <-cw.next:
		if !ok {
			return nil, errors.New("watcher stopped")
		}
		return r, nil
	}
}

func (cw *Watcher) Stop() {
	cw.stopOnce.Do(func() {
		// Wake blocked publishers before taking the lock they use for event ordering.
		close(cw.exit)
		cw.locker.Lock()
		defer cw.locker.Unlock()
		if cw.wp != nil {
			cw.wp.Stop()
		}
		for _, plan := range cw.watchers {
			plan.Stop()
		}
		clear(cw.watchers)
		clear(cw.services)
		for len(cw.next) > 0 {
			select {
			case <-cw.next:
			default:
				return
			}
		}
	})
}

func (cw *Watcher) emit(action string, svc *servicediscovery.Service) {
	select {
	case <-cw.exit:
	case cw.next <- &servicediscovery.Result{Action: action, Service: svc}:
	}
}

func (cw *Watcher) handle(_ uint64, data any) {
	services, ok := data.(map[string][]string)
	if !ok {
		return
	}
	cw.locker.Lock()
	defer cw.locker.Unlock()
	select {
	case <-cw.exit:
		return
	default:
	}
	for name := range services {
		if cw.option.Service != "" && name != cw.option.Service {
			continue
		}
		if cw.watchers[name] != nil {
			continue
		}
		plan, err := watch.Parse(map[string]any{"type": "service", "service": name})
		if err != nil {
			continue
		}
		plan.Handler = func(_ uint64, data any) { cw.serviceHandler(name, plan, data) }
		cw.watchers[name] = plan
		cw.emit("create", &servicediscovery.Service{Name: name})
		go plan.RunWithClientAndHclog(cw.client, nil)
	}
	for name, plan := range cw.watchers {
		if _, ok := services[name]; ok {
			continue
		}
		plan.Stop()
		delete(cw.watchers, name)
		for _, svc := range cw.services[name] {
			cw.emit("delete", svc)
		}
		delete(cw.services, name)
		cw.emit("delete", &servicediscovery.Service{Name: name})
	}
}

func (cw *Watcher) serviceHandler(name string, plan *watch.Plan, data any) {
	entries, ok := data.([]*api.ServiceEntry)
	if !ok {
		return
	}
	current := &servicediscovery.Service{Name: name}
	ids := make(map[string]struct{}, len(entries))
	for _, entry := range entries {
		if entry == nil || entry.Service == nil || entry.Service.Service != name {
			continue
		}
		healthy := true
		for _, check := range entry.Checks {
			if check != nil && check.Status == api.HealthCritical {
				healthy = false
				break
			}
		}
		if !healthy {
			continue
		}
		svc := entry.Service
		addr := svc.Address
		if addr == "" && entry.Node != nil {
			addr = entry.Node.Address
		}
		ids[svc.ID] = struct{}{}
		current.Nodes = append(current.Nodes, &servicediscovery.DefaultServiceInstance{
			Id: svc.ID, ServiceName: name, Host: addr, Port: uint64(svc.Port), Enable: true, Weight: 10, Healthy: true,
		})
	}
	cw.locker.Lock()
	defer cw.locker.Unlock()
	// Ignore a late callback after deregistration or replacement of this plan.
	if cw.watchers[name] != plan {
		return
	}
	previous := cw.services[name]
	action := "create"
	for _, old := range previous {
		action = "update"
		var removed []servicediscovery.ServiceInstance
		for _, node := range old.Nodes {
			if _, exists := ids[node.GetId()]; !exists {
				removed = append(removed, node)
			}
		}
		if len(removed) > 0 {
			cw.emit("delete", &servicediscovery.Service{Name: name, Version: old.Version, Nodes: removed})
		}
	}
	if len(current.Nodes) == 0 {
		delete(cw.services, name)
		return
	}
	cw.services[name] = []*servicediscovery.Service{CopyService(current)}
	cw.emit(action, current)
}

func CopyService(service *servicediscovery.Service) *servicediscovery.Service {
	// copy service
	s := new(servicediscovery.Service)
	*s = *service

	// copy nodes
	nodes := make([]servicediscovery.ServiceInstance, len(service.Nodes))
	for j, node := range service.Nodes {
		n := new(servicediscovery.DefaultServiceInstance)
		srcNode := node.(*servicediscovery.DefaultServiceInstance)
		*n = *srcNode
		nodes[j] = n
	}
	s.Nodes = nodes

	return s
}
