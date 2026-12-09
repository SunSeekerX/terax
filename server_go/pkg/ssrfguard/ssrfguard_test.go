package ssrfguard

import (
	"context"
	"net"
	"testing"
)

func TestSecurityRejectsPrivateMappedAndReservedDestinations(t *testing.T) {
	for _, value := range []string{"127.0.0.1", "::ffff:127.0.0.1", "169.254.169.254", "192.0.0.8", "198.18.0.1", "240.0.0.1", "fc00::1", "2001:db8::1", "ff02::1"} {
		if !IsPrivateIP(net.ParseIP(value)) {
			t.Errorf("allowed reserved address %s", value)
		}
		connection, err := SSRFSafeDialContext(context.Background(), "tcp", net.JoinHostPort(value, "80"))
		if connection != nil {
			connection.Close()
		}
		if err == nil {
			t.Errorf("dial accepted reserved address %s", value)
		}
	}
	for _, value := range []string{"1.1.1.1", "8.8.8.8", "2606:4700:4700::1111"} {
		if IsPrivateIP(net.ParseIP(value)) {
			t.Errorf("rejected public address %s", value)
		}
	}
}
