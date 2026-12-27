package mesh

import "testing"

func TestParseTailscaleStatus(t *testing.T) {
	raw := []byte(`{
		"BackendState": "Running",
		"Self": {"HostName": "vps-hk", "TailscaleIPs": ["100.64.0.1"]},
		"Peer": {"k1": {"ID": "p1", "HostName": "nas", "TailscaleIPs": ["100.64.0.2"], "OS": "linux", "Online": true, "Relay": "hkg"}}
	}`)
	st := ParseTailscaleStatus(raw)
	if !st.Running || st.Hostname != "vps-hk" || len(st.SelfIPs) != 1 || len(st.Peers) != 1 {
		t.Fatalf("unexpected status: %+v", st)
	}
	if st.Peers[0].Hostname != "nas" || !st.Peers[0].Online {
		t.Fatalf("unexpected peer: %+v", st.Peers[0])
	}
}
