//go:build windows

package port

import (
	"context"
	"encoding/binary"
	"errors"
	"net"
	"os"
	"strings"
	"testing"
)

func TestReadConnectionTablesRejectsPartialResults(t *testing.T) {
	readError := errors.New("test read failed")
	calls := 0
	rows, err := readConnectionTables(context.Background(), tcpTables, func(table connectionTable) ([]byte, error) {
		calls++
		if calls == 2 {
			return nil, readError
		}
		data := make([]byte, 4+table.rowSize)
		binary.LittleEndian.PutUint32(data, 1)
		row := data[4:]
		binary.BigEndian.PutUint16(row[table.portOffset:], 3000)
		binary.LittleEndian.PutUint32(row[table.pidOffset:], 100)
		return data, nil
	})
	if !errors.Is(err, readError) || !strings.Contains(err.Error(), "IPv6") || len(rows) != 0 {
		t.Fatalf("expected IPv6 error and no partial results, got %v, %v", rows, err)
	}
}

func TestReadConnectionTablesIncludesIPv6Owners(t *testing.T) {
	tcp, err := net.Listen("tcp6", "[::1]:0")
	if err != nil {
		t.Skipf("IPv6 unavailable: %v", err)
	}
	defer tcp.Close()
	udp, err := net.ListenPacket("udp6", "[::1]:0")
	if err != nil {
		t.Fatal(err)
	}
	defer udp.Close()
	for protocol, localPort := range map[string]int{"tcp": tcp.Addr().(*net.TCPAddr).Port, "udp": udp.LocalAddr().(*net.UDPAddr).Port} {
		rows, err := readConnections(context.Background(), protocol)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, row := range rows {
			if row.Laddr.Port == uint32(localPort) && row.Pid == int32(os.Getpid()) {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("%s6 socket on port %d missing from connection table", protocol, localPort)
		}
	}
}
