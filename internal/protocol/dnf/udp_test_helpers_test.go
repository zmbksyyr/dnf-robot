package dnf

import (
	"net"
	"testing"
)

// listenUDP opens the loopback UDP socket used by the party tests. Callers do
// not close it: the test cleanup does, so a failing assertion cannot leak it.
func listenUDP(t *testing.T) *net.UDPConn {
	t.Helper()
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}
