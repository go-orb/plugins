// Package util provides utilities.
package util

import (
	"net"
	"strings"
)

// TrimDot is used to trim the dots from the start or end of a string.
func TrimDot(s string) string {
	return strings.Trim(s, ".")
}

// LoopbackInterface returns the first active loopback network interface, or nil if none is found.
func LoopbackInterface() *net.Interface {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}

	for _, iface := range ifaces {
		if iface.Flags&net.FlagLoopback != 0 && iface.Flags&net.FlagUp != 0 {
			lo := iface
			return &lo
		}
	}

	return nil
}
