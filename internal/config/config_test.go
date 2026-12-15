package config

import "testing"

func TestCRUDServerRejectsPublicBindings(t *testing.T) {
	for _, addr := range []string{"0.0.0.0:8080", ":8080", "[::]:8080", "192.168.1.5:8080", "localhost:8080", "127.0.0.1:0", "127.0.0.1:65536"} {
		if err := ValidateAddr(addr); err == nil {
			t.Errorf("accepted unsafe or invalid address %q", addr)
		}
	}
	for _, addr := range []string{"127.0.0.1:8080", "[::1]:8080"} {
		if err := ValidateAddr(addr); err != nil {
			t.Errorf("rejected %q: %v", addr, err)
		}
	}
}
