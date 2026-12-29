package consul

import (
	"fmt"
	"net"
	"strconv"
	"strings"

	consulApi "github.com/hashicorp/consul/api/v2"
)

func (s *Client) Register() error {
	check := &consulApi.AgentServiceCheck{
		Timeout:                        fmt.Sprintf("%ds", s.options.TimeOut),        // 超时时间
		Interval:                       fmt.Sprintf("%ds", s.options.IntervalTime),   // 健康检查间隔
		DeregisterCriticalServiceAfter: fmt.Sprintf("%ds", s.options.DeregisterTime), //check失败后多少秒删除本服务，注销时间，相当于过期时间
	}
	// Consul owns the check lifecycle, including retries and deregistration.
	if s.options.CheckHealthyStatus {
		check.FailuresBeforeCritical = max(1, s.options.CheckResponse.RetryCount)
	}
	endpoint := net.JoinHostPort(s.options.CheckAddr, strconv.Itoa(s.options.CheckPort))
	switch s.options.CheckType {
	case "HTTP":
		check.HTTP = s.options.CheckPath
		if path := s.options.CheckResponse.Url; path != "" {
			check.HTTP = "http://" + endpoint + "/" + strings.TrimLeft(path, "/")
		}
	case "TCP":
		check.TCP = endpoint
	case "GRPC":
		check.GRPC = endpoint
		if name := strings.TrimLeft(s.options.CheckResponse.Url, "/"); name != "" {
			check.GRPC += "/" + name
		}
	}

	svcReg := &consulApi.AgentServiceRegistration{
		ID:                s.options.Id,
		Name:              s.options.Name,
		Tags:              s.tags(),
		Port:              s.options.CheckPort,
		Address:           s.options.CheckAddr,
		EnableTagOverride: true,
		Check:             check,
		Checks:            nil,
	}
	err := s.client.Agent().ServiceRegister(svcReg)
	if err != nil {
		return fmt.Errorf("register service error: %w", err)
	}
	return nil
}

func (s *Client) Deregister() error {
	err := s.client.Agent().ServiceDeregister(s.options.Id)
	if err != nil {
		return fmt.Errorf("deregister service error[key=%s]: %w", s.options.Id, err)
	}
	return nil
}
