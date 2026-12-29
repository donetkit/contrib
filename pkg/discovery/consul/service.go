package consul

import (
	"fmt"
	"net"
	"slices"
	"strconv"
	"sync"

	discovery2 "github.com/donetkit/contrib/pkg/discovery"
	"github.com/donetkit/contrib/utils/host"
	"github.com/donetkit/contrib/utils/uuid"
	consulApi "github.com/hashicorp/consul/api/v2"
)

/*
GRPC

["trace.enable=true",
"prometheus.enable=true",
"traefik.enable=true",
"traefik.http.routers.[ServiceName].middlewares=request-retry@file",
"traefik.http.routers.[ServiceName].rule=PathPrefix(`/[ApiVersion]`)",
"traefik.http.routers.[ServiceName].entryPoints=web",
"traefik.http.services.[ServiceName].loadbalancer.server.scheme=h2c"
]

HTTP

["trace.enable=true",
"prometheus.enable=true",
"traefik.enable=true",
"traefik.http.routers.[ServiceName].middlewares=request-retry@file",
"traefik.http.routers.[ServiceName].rule=PathPrefix(`/[ApiVersion]/`)",
"traefik.http.routers.[ServiceName].entryPoints=web",
"traefik.http.routers.[ServiceName].priority=[ServiceTimeStamp]"
]

*/

type Client struct {
	tagsMu  sync.RWMutex
	client  *consulApi.Client
	options *discovery2.Config
}

func New(opts ...discovery2.Option) (*Client, error) {
	cfg := &discovery2.Config{
		Id:             uuid.NewUUID(),
		Name:           "Service",
		RegisterAddr:   "127.0.0.1",
		RegisterPort:   8500,
		CheckAddr:      host.GetOutBoundIp(),
		CheckPort:      80,
		Tags:           []string{"v0.0.1"},
		IntervalTime:   15,
		DeregisterTime: 15,
		TimeOut:        3,
		CheckResponse:  &discovery2.CheckResponse{RetryCount: 3},
		CheckType:      "TCP",
	}
	cfg.CheckResponse.SetHealthy("Healthy")
	cfg.HttpRouter = func(r *discovery2.CheckResponse) {}
	for _, opt := range opts {
		opt(cfg)
	}
	consulCli, err := consulApi.NewClient(&consulApi.Config{Address: net.JoinHostPort(cfg.RegisterAddr, strconv.Itoa(cfg.RegisterPort))})
	if err != nil {
		return nil, fmt.Errorf("create consul client error: %w", err)
	}
	consulClient := &Client{
		options: cfg,
		client:  consulCli,
	}

	return consulClient, nil
}

// SetTags set tags []string
func (s *Client) SetTags(tags ...string) {
	s.tagsMu.Lock()
	defer s.tagsMu.Unlock()
	s.options.Tags = slices.Clone(tags)
}

func (s *Client) tags() []string {
	s.tagsMu.RLock()
	defer s.tagsMu.RUnlock()
	return slices.Clone(s.options.Tags)
}
