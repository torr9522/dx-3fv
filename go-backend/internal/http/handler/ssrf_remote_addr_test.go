package handler

import "testing"

func TestIsSafeRemoteAddrComprehensiveBlocks(t *testing.T) {
	prev := DisableSafeRemoteAddrCheckForTesting
	DisableSafeRemoteAddrCheckForTesting = false
	defer func() { DisableSafeRemoteAddrCheckForTesting = prev }()
	for _, bad := range []string{"0.0.0.0:80", "[::]:80", "169.254.169.254:80", "[fe80::1]:80", "100.64.0.1:443", "224.0.0.1:5353", "[::ffff:169.254.169.254]:80"} {
		if err := IsSafeRemoteAddr(bad); err == nil {
			t.Fatalf("expected %q to be blocked", bad)
		}
	}
	if err := IsSafeRemoteAddr("1.1.1.1:443"); err != nil {
		t.Fatalf("expected public IP allowed, got %v", err)
	}
}
