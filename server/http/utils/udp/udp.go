// Package udp offers UDP utilities.
package udp

import (
	"context"
	"net"
)

// BuildListenerUDP creates a UDP listener.
func BuildListenerUDP(address string) (net.PacketConn, error) {
	return (&net.ListenConfig{}).ListenPacket(context.Background(), "udp", address)
}
