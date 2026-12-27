package pve

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPVEListAndAction(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "PVEAPIToken=root@pam!panel=sec123" {
			http.Error(w, "unauthorized", 401)
			return
		}
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(`{"data":[{"vmid":101,"name":"web-lxc","node":"pve1","type":"lxc","status":"running","cpu":0.123,"mem":536870912,"maxmem":2147483648}]}`))
			return
		}
		w.WriteHeader(200)
	}))
	defer ts.Close()

	cl := Cluster{APIURL: ts.URL, TokenID: "root@pam!panel", TokenSecret: "sec123"}
	guests, err := ListGuests(context.Background(), cl)
	if err != nil || len(guests) != 1 || guests[0].VMID != 101 || guests[0].CPUPct != 12.3 {
		t.Fatalf("unexpected guests: %v %+v", err, guests)
	}
	if err := GuestAction(context.Background(), cl, "pve1", "lxc", 101, "reboot"); err != nil {
		t.Fatalf("guest action failed: %v", err)
	}
}
