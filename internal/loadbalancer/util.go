package loadbalancer

import (
	"context"
	"fmt"
	"net"

	"github.com/lxc/cluster-api-provider-incus/internal/lxc"
)

func filterClusterControlPlaneInstances(clusterName string, clusterNamespace string) lxc.ListInstanceFilter {
	return lxc.WithConfig(map[string]string{
		"user.cluster-name":      clusterName,
		"user.cluster-namespace": clusterNamespace,
		"user.cluster-role":      "control-plane",
	})
}

// isIPv6 returns true if the given IP address string is an IPv6 address.
func isIPv6(address string) bool {
	ip := net.ParseIP(address)
	return ip != nil && ip.To4() == nil
}

func getLoadBalancerConfiguration(ctx context.Context, lxcClient *lxc.Client, filters ...lxc.ListInstanceFilter) (*configData, error) {
	instances, err := lxcClient.ListInstances(ctx, filters...)
	if err != nil {
		return nil, fmt.Errorf("failed to retrieve cluster control plane instances: %w", err)
	}

	config := &configData{
		FrontendControlPlanePort: "6443",
		BackendControlPlanePort:  "6443",
		BackendServers:           make(map[string]backendServer, len(instances)),
		IPv4:                     false,
		IPv6:                     false,
	}

	hasIPv4 := false
	hasIPv6 := false

	for _, instance := range instances {
		if addresses := lxc.ParseHostAddresses(instance.State); len(addresses) > 0 {
			// TODO(neoaggelos): care about the instance weight (e.g. for deleted machines)
			// Use the first address for the backend server
			firstAddress := addresses[0]
			config.BackendServers[instance.Name] = backendServer{Address: firstAddress, Weight: 100}

			// Detect if we have IPv4 and/or IPv6 addresses across all instances
			for _, addr := range addresses {
				if isIPv6(addr) {
					hasIPv6 = true
				} else {
					hasIPv4 = true
				}
			}
		}
	}

	// Configure HAProxy to bind to the appropriate IP families based on what we detected
	// In dual-stack environments, this will make HAProxy listen on both IPv4 and IPv6
	config.IPv4 = hasIPv4
	config.IPv6 = hasIPv6

	return config, nil
}

func GenerateHaproxyLoadBalancerConfiguration(ctx context.Context, lxcClient *lxc.Client, filters ...lxc.ListInstanceFilter) ([]byte, error) {
	config, err := getLoadBalancerConfiguration(ctx, lxcClient, filters...)
	if err != nil {
		return nil, fmt.Errorf("failed to retrieve load balancer config: %w", err)
	}

	return renderHaproxyConfiguration(config, DefaultHaproxyTemplate)
}
