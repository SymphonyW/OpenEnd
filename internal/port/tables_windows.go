//go:build windows

package port

import (
	"context"
	"encoding/binary"
	"fmt"
	"runtime"
	"unsafe"

	gopsnet "github.com/shirou/gopsutil/v3/net"
	"golang.org/x/sys/windows"
)

var (
	ipHelper            = windows.NewLazySystemDLL("iphlpapi.dll")
	getExtendedTCPTable = ipHelper.NewProc("GetExtendedTcpTable")
	getExtendedUDPTable = ipHelper.NewProc("GetExtendedUdpTable")
)

type connectionTable struct {
	family                                      uint32
	rowSize, portOffset, pidOffset, stateOffset int
}

// The table starts with a DWORD row count followed by the Windows SDK
// MIB_TCP[6]ROW_OWNER_PID or MIB_UDP[6]ROW_OWNER_PID records.
var tcpTables = []connectionTable{
	{windows.AF_INET, 24, 8, 20, 0},
	{windows.AF_INET6, 56, 20, 52, 48},
}
var udpTables = []connectionTable{
	{windows.AF_INET, 12, 4, 8, -1},
	{windows.AF_INET6, 28, 20, 24, -1},
}

var tcpStates = [...]string{
	"UNKNOWN", "CLOSED", "LISTEN", "SYN_SENT", "SYN_RECEIVED", "ESTABLISHED",
	"FIN_WAIT_1", "FIN_WAIT_2", "CLOSE_WAIT", "CLOSING", "LAST_ACK", "TIME_WAIT", "DELETE",
}

// Read both address families before reporting results. A failed table leaves
// ownership unknown, including when its other address family was readable.
func readConnections(ctx context.Context, protocol string) ([]gopsnet.ConnectionStat, error) {
	switch protocol {
	case "tcp":
		return readConnectionTables(ctx, tcpTables, func(table connectionTable) ([]byte, error) {
			return queryConnectionTable(ctx, getExtendedTCPTable, table.family, 5) // TCP_TABLE_OWNER_PID_ALL
		})
	case "udp":
		return readConnectionTables(ctx, udpTables, func(table connectionTable) ([]byte, error) {
			return queryConnectionTable(ctx, getExtendedUDPTable, table.family, 1) // UDP_TABLE_OWNER_PID
		})
	default:
		return nil, fmt.Errorf("unsupported connection protocol %q", protocol)
	}
}

func readConnectionTables(ctx context.Context, tables []connectionTable, query func(connectionTable) ([]byte, error)) ([]gopsnet.ConnectionStat, error) {
	var connections []gopsnet.ConnectionStat
	for _, table := range tables {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		data, err := query(table)
		if err == nil {
			connections, err = appendTableRows(connections, data, table)
		}
		if err != nil {
			version := "IPv4"
			if table.family == windows.AF_INET6 {
				version = "IPv6"
			}
			return nil, fmt.Errorf("read %s connection table: %w", version, err)
		}
	}
	return connections, nil
}

func queryConnectionTable(ctx context.Context, query *windows.LazyProc, family, class uint32) ([]byte, error) {
	var size uint32
	var buf []byte
	for attempt := 0; attempt < 5; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		status, _, _ := query.Call(uintptr(unsafe.Pointer(unsafe.SliceData(buf))), uintptr(unsafe.Pointer(&size)), 0, uintptr(family), uintptr(class), 0)
		runtime.KeepAlive(buf)
		switch windows.Errno(status) {
		case windows.ERROR_SUCCESS:
			return buf, nil
		case windows.ERROR_INSUFFICIENT_BUFFER:
			if size <= uint32(len(buf)) || uint64(size) > uint64(^uint(0)>>1) {
				return nil, fmt.Errorf("invalid connection table buffer size: %d", size)
			}
			buf = make([]byte, size)
		default:
			return nil, windows.Errno(status)
		}
	}
	return nil, fmt.Errorf("connection table kept growing while it was being read")
}

func appendTableRows(connections []gopsnet.ConnectionStat, data []byte, table connectionTable) ([]gopsnet.ConnectionStat, error) {
	if len(data) < 4 {
		return nil, fmt.Errorf("missing connection table header")
	}
	count := uint64(binary.LittleEndian.Uint32(data))
	if count > uint64((len(data)-4)/table.rowSize) {
		return nil, fmt.Errorf("connection table is truncated")
	}
	for i := 0; i < int(count); i++ {
		row := data[4+i*table.rowSize:][:table.rowSize]
		connection := gopsnet.ConnectionStat{
			Pid:   int32(binary.LittleEndian.Uint32(row[table.pidOffset:])),
			Laddr: gopsnet.Addr{Port: uint32(binary.BigEndian.Uint16(row[table.portOffset:]))},
		}
		if table.stateOffset >= 0 {
			state := binary.LittleEndian.Uint32(row[table.stateOffset:])
			connection.Status = tcpStates[0]
			if state < uint32(len(tcpStates)) {
				connection.Status = tcpStates[state]
			}
		}
		connections = append(connections, connection)
	}
	return connections, nil
}

// Count returns the number of distinct nonzero local port numbers.
func Count(ctx context.Context) (int, error) {
	unique := make(map[uint32]struct{})
	for _, protocol := range []string{"tcp", "udp"} {
		connections, err := readConnections(ctx, protocol)
		if err != nil {
			return 0, fmt.Errorf("count %s ports: %w", protocol, err)
		}
		for _, connection := range connections {
			if connection.Laddr.Port > 0 {
				unique[connection.Laddr.Port] = struct{}{}
			}
		}
	}
	return len(unique), nil
}
