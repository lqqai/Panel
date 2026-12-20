package wireguard

import (
	"testing"
)

func TestKeyPairAndIPAllocation(t *testing.T) {
	priv, pub, err := GenerateKeyPair()
	if err != nil || priv == "" || pub == "" || priv == pub {
		t.Fatalf("invalid keypair: err=%v", err)
	}
	base, _, prefix, err := parseIPv4CIDR("10.66.0.0/24")
	if err != nil || prefix != 24 || base.String() != "10.66.0.0" {
		t.Fatalf("parseIPv4CIDR failed: %v %d %v", base, prefix, err)
	}
	used := map[string]bool{"10.66.0.1": true}
	ip, p, err := allocateNextIPv4("10.66.0.0/24", used, 2)
	if err != nil || ip != "10.66.0.2" || p != 24 {
		t.Fatalf("allocateNextIPv4 got %s/%d err=%v", ip, p, err)
	}
	if uint32ToIP(ipToUint32(base)).String() != "10.66.0.0" {
		t.Fatal("ip roundtrip mismatch")
	}
}
