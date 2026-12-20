package monitors

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"panel/internal/server/notify"
	"panel/internal/store"
	"panel/internal/vault"
)

func TestSaveListProbeAndEvents(t *testing.T) {
	dir := t.TempDir()
	v, _ := vault.LoadOrInit(dir)
	st, err := store.Open(dir, v)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("panel-ok"))
	}))
	defer srv.Close()

	svc := NewService(st, notify.NewService(st))
	m, err := svc.SaveMonitor(UptimeMonitor{
		Name:          "local-test",
		MonitorType:   "http",
		Target:        srv.URL,
		IntervalSec:   60,
		TimeoutSec:    5,
		ExpectCode:    200,
		ExpectKeyword: "panel-ok",
		Enabled:       true,
	})
	if err != nil {
		t.Fatalf("save monitor: %v", err)
	}
	list, err := svc.ListMonitors()
	if err != nil || len(list) != 1 {
		t.Fatalf("list monitors: %+v err=%v", list, err)
	}
	res, err := svc.ProbeByID(m.ID)
	if err != nil {
		t.Fatalf("probe now: %v", err)
	}
	if res.LastStatus != "up" {
		t.Fatalf("expected monitor up, got %+v", res)
	}
	hist, err := svc.ListHistory(m.ID, 10)
	if err != nil || len(hist) != 1 {
		t.Fatalf("expected 1 check in history, got %d err=%v", len(hist), err)
	}
	st.RecordAlertEvent("local", "uptime", "critical", "Down", "timeout")
	evs, err := svc.ListAlertEvents(10)
	if err != nil || len(evs) != 1 {
		t.Fatalf("expected 1 alert event, got %d err=%v", len(evs), err)
	}
	if err := svc.ClearAlertEvents(); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteMonitor(m.ID); err != nil {
		t.Fatal(err)
	}
}
