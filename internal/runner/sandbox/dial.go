package sandbox

import (
	"context"
	"fmt"
	"net"
	"regexp"
	"strings"
)

// serviceName is a compose service name. Anything else, such as an IP
// address or a word starting with a dash, is never looked up.
var serviceName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// DialContext dials addr the way a container on the run network would, for
// the runner's HTTP tool. The runner does not use the network's name
// server, whether it runs on the host or in a container that joined the
// network, so the host is looked up as one of the app's compose services
// and dialled at its container's address there. Any other host is refused: there is no route
// from this dialer to anything but the app's own services.
func (s *Sandbox) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, fmt.Errorf("dial %s: %w", addr, err)
	}
	if !serviceName.MatchString(host) {
		return nil, fmt.Errorf("dial %s: %s is not a service of the app", addr, host)
	}
	if s.docker == nil || s.frozen == "" {
		return nil, fmt.Errorf("dial %s: the sandbox is not booted", addr)
	}
	id, err := s.Container(ctx, host)
	if err != nil {
		return nil, fmt.Errorf("dial %s: %s is not a service of the app: %w", addr, host, err)
	}
	ip, err := s.docker.output(ctx, "inspect", "--format",
		"{{with index .NetworkSettings.Networks \""+s.RunNetwork()+"\"}}{{.IPAddress}}{{end}}", id)
	if err != nil {
		return nil, fmt.Errorf("dial %s: find %s on the run network: %w", addr, host, err)
	}
	target, err := runNetworkAddr(ip, port)
	if err != nil {
		return nil, fmt.Errorf("dial %s: %s %w", addr, host, err)
	}
	var d net.Dialer
	conn, err := d.DialContext(ctx, network, target)
	if err != nil {
		return nil, fmt.Errorf("dial %s: %w", addr, err)
	}
	return conn, nil
}

// runNetworkAddr is the address to dial from docker inspect's answer for a
// container's run network IP. An empty answer means the container is not on
// that network; dialling ":port" would reach the runner's own machine, so it
// is refused.
func runNetworkAddr(inspected, port string) (string, error) {
	ip := net.ParseIP(strings.TrimSpace(inspected))
	if ip == nil || ip.IsUnspecified() || ip.IsLoopback() {
		return "", fmt.Errorf("is not on the run network (docker inspect gave %q)", strings.TrimSpace(inspected))
	}
	return net.JoinHostPort(ip.String(), port), nil
}
