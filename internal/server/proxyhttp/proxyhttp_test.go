package proxyhttp

import (
	"net"
	"testing"
)

func TestSSRFIPClassification(t *testing.T) {
	if !IsBlockedMetadataIP(net.ParseIP("169.254.169.254")) {
		t.Fatal("AWS metadata IP must be blocked")
	}
	if IsBlockedMetadataIP(net.ParseIP("1.1.1.1")) {
		t.Fatal("public IP must not be blocked as metadata")
	}
	for _, priv := range []string{"127.0.0.1", "10.0.0.5", "192.168.1.10", "172.16.0.2", "::1"} {
		if !IsPrivateOrLoopbackIP(net.ParseIP(priv)) {
			t.Fatalf("%s should be private/loopback", priv)
		}
	}
	if IsPrivateOrLoopbackIP(net.ParseIP("8.8.8.8")) {
		t.Fatal("8.8.8.8 must not be private")
	}
	if err := ValidateOutboundHost("169.254.169.254", false); err == nil {
		t.Fatal("metadata host must always be rejected")
	}
	if err := ValidateOutboundHost("127.0.0.1", true); err == nil {
		t.Fatal("loopback must be rejected when blockPrivate=true")
	}
	if err := ValidateOutboundHost("127.0.0.1", false); err != nil {
		t.Fatalf("loopback should be allowed when blockPrivate=false, got %v", err)
	}
}

func TestClientsNonNil(t *testing.T) {
	if ClientDirect(0) == nil || Client(nil, 0) == nil {
		t.Fatal("expected non-nil http clients")
	}
}
