package webhooks

import (
	"net"
	"testing"
)

func TestOnlyPublicAddressesCount(t *testing.T) {
	for _, inside := range []string{
		"127.0.0.1", "10.0.0.8", "172.18.0.1", "192.168.1.4", "169.254.169.254", "100.100.100.200", "0.0.0.0", "0.1.2.3",
		"198.18.0.1", "255.255.255.255", "::1", "::", "fd00::1", "fe80::1", "::ffff:10.0.0.8", "::ffff:100.64.0.1", "64:ff9b::a00:8", "2002:a00:8::1",
	} {
		if public(net.ParseIP(inside)) {
			t.Errorf("%s counts as public", inside)
		}
	}

	for _, outside := range []string{"1.1.1.1", "93.184.215.14", "100.63.255.255", "100.128.0.1", "2606:4700:4700::1111"} {
		if !public(net.ParseIP(outside)) {
			t.Errorf("%s doesn't count as public", outside)
		}
	}
}
