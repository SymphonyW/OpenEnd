//go:build !windows

package port

import (
	"context"
	"fmt"
	"runtime"

	processscanner "openend/internal/process"

	gopsnet "github.com/shirou/gopsutil/v3/net"
)

// List is implemented only for Windows because this app currently targets Windows port management.
func List(ctx context.Context) ([]Info, error) {
	return nil, fmt.Errorf("port scanning is not supported on %s", runtime.GOOS)
}

// ListWithProtector is implemented only for Windows because this app currently targets Windows port management.
func ListWithProtector(ctx context.Context, protector processscanner.Protector) ([]Info, error) {
	return nil, fmt.Errorf("port scanning is not supported on %s", runtime.GOOS)
}

func Count(ctx context.Context) (int, error) {
	connections, err := gopsnet.ConnectionsWithContext(ctx, "inet")
	if err != nil {
		return 0, err
	}
	ports := make(map[uint32]struct{})
	for _, connection := range connections {
		if connection.Laddr.Port > 0 {
			ports[connection.Laddr.Port] = struct{}{}
		}
	}
	return len(ports), nil
}
