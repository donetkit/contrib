package consul

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/donetkit/contrib/pkg/discovery"
	"github.com/donetkit/contrib/pkg/discovery/servicediscovery"
	"github.com/hashicorp/consul/api/v2"
	"github.com/hashicorp/consul/api/v2/watch"
)

func localClient(t *testing.T, handler http.Handler, opts ...discovery.Option) *Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	addr := server.Listener.Addr().(*net.TCPAddr)
	opts = append(opts, discovery.WithId("worker-1"), discovery.WithName("worker"),
		discovery.WithRegisterAddr(addr.IP.String()), discovery.WithRegisterPort(addr.Port),
		discovery.WithCheckAddr("::1"), discovery.WithCheckPort(9090))
	client, err := New(opts...)
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func TestConsulRegistration(t *testing.T) {
	for _, tc := range []struct {
		name            string
		opt             discovery.Option
		tcp, http, grpc string
	}{
		{"TCP", discovery.WithCheckTCP(), "[::1]:9090", "", ""},
		{"HTTP", discovery.WithCheckHTTP(nil, "/ready"), "", "http://[::1]:9090/ready", ""},
		{"GRPC", discovery.WithCheckGrpc(nil, "/worker"), "", "", "[::1]:9090/worker"},
		{"GRPC server", discovery.WithCheckGrpc(nil), "", "", "[::1]:9090"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mux := http.NewServeMux()
			mux.HandleFunc("PUT /v1/agent/service/register", func(w http.ResponseWriter, r *http.Request) {
				var reg api.AgentServiceRegistration
				if err := json.NewDecoder(r.Body).Decode(&reg); err != nil {
					t.Error(err)
					w.WriteHeader(400)
					return
				}
				c := reg.Check
				if reg.ID != "worker-1" || reg.Address != "::1" || reg.Port != 9090 || c == nil || c.HTTP != tc.http || c.TCP != tc.tcp || c.GRPC != tc.grpc {
					t.Errorf("unexpected registration %#v, check %#v", reg, c)
				}
			})
			mux.HandleFunc("PUT /v1/agent/service/deregister/worker-1", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
			client := localClient(t, mux, tc.opt)
			if err := client.Register(); err != nil {
				t.Fatal(err)
			}
			if err := client.Deregister(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestConsulKV(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("PUT /v1/kv/app/key", func(w http.ResponseWriter, r *http.Request) {
		value, err := io.ReadAll(r.Body)
		if err != nil || string(value) != "value" {
			t.Error(string(value), err)
		}
		_, _ = io.WriteString(w, "true")
	})
	get := func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode([]api.KVPair{{Key: "app/key", Value: []byte("value")}})
	}
	mux.HandleFunc("GET /v1/kv/app/key", get)
	mux.HandleFunc("GET /v1/kv/app/", get)
	mux.HandleFunc("DELETE /v1/kv/app/key", func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, "true") })
	c := localClient(t, mux)
	if err := c.Set("app/key", "value"); err != nil {
		t.Fatal(err)
	}
	if v, err := c.Get("app/key"); err != nil || string(v) != "value" {
		t.Fatal(v, err)
	}
	if entries, err := c.List("app/"); err != nil || string(entries["app/key"]) != "value" {
		t.Fatal(entries, err)
	}
	if err := c.Delete("app/key"); err != nil {
		t.Fatal(err)
	}
}

func TestConsulWatchEvents(t *testing.T) {
	plan, err := watch.Parse(map[string]any{"type": "service", "service": "worker"})
	if err != nil {
		t.Fatal(err)
	}
	w := &Watcher{watchers: map[string]*watch.Plan{"worker": plan}, exit: make(chan bool),
		next: make(chan *servicediscovery.Result, 8), services: make(map[string][]*servicediscovery.Service)}
	entry := &api.ServiceEntry{Service: &api.AgentService{ID: "worker-1", Service: "worker", Address: "127.0.0.1", Port: 9090}}
	for _, action := range []string{"create", "update", "delete"} {
		entries := []*api.ServiceEntry{entry}
		if action == "delete" {
			entries = nil
		}
		w.serviceHandler("worker", plan, entries)
		if len(w.next) != 1 {
			t.Fatalf("expected one %s event, got %d", action, len(w.next))
		}
		result, err := w.Next()
		if err != nil || result.Action != action || len(result.Service.Nodes) != 1 {
			t.Fatal(result, err)
		}
	}
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(w.Stop)
	}
	wg.Wait()
	w.serviceHandler("worker", plan, []*api.ServiceEntry{entry})
	if len(w.next) != 0 || len(w.watchers) != 0 {
		t.Fatal("event after stop")
	}
	if _, err := w.Next(); err == nil {
		t.Fatal("expected stopped watcher")
	}
}

func TestConsulHealthThresholdAndTags(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var reg api.AgentServiceRegistration
		if err := json.NewDecoder(r.Body).Decode(&reg); err != nil {
			t.Error(err)
			return
		}
		if reg.Check == nil || reg.Check.FailuresBeforeCritical != 3 {
			t.Errorf("health check: %+v", reg.Check)
		}
		if len(reg.Tags) != 1 || reg.Tags[0] != "original" {
			t.Errorf("changed tags %v", reg.Tags)
		}
	})
	c := localClient(t, handler, discovery.WithCheckGrpc(nil), discovery.WithEnableHealthyStatus())
	tags := []string{"original"}
	c.SetTags(tags...)
	tags[0] = "changed"
	if err := c.Register(); err != nil {
		t.Fatal(err)
	}
}
func TestConcurrentCheckResponse(t *testing.T) {
	var r discovery.CheckResponse
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() { r.SetHealthy("ok"); r.Result() })
	}
	wg.Wait()
	if r.GetOnTime() == 0 || r.Result() != "ok" {
		t.Fatal("missing heartbeat")
	}
}
