package api

import "testing"

func TestTGSplitArgsAndLockout(t *testing.T) {
	pos, node := tgSplitArgs([]string{"restart", "nginx", "@hk-1"})
	if len(pos) != 2 || pos[0] != "restart" || pos[1] != "nginx" || node != "hk-1" {
		t.Fatalf("unexpected split: %v %q", pos, node)
	}
	if tgNodeArg([]string{"x"}) != "" || tgNodeArg([]string{"@2"}) != "2" {
		t.Fatal("tgNodeArg mismatch")
	}
	for _, u := range []string{"sshd", "panel-server.service", "Docker", "panel-agent"} {
		if !isLockoutUnit(u) {
			t.Fatalf("%s must be protected from stop", u)
		}
	}
	if isLockoutUnit("nginx") {
		t.Fatal("nginx should not be protected")
	}
	s := &Server{}
	if _, _, _, err := s.tgServiceArgs([]string{"stop", "sshd"}); err == nil {
		t.Fatal("stopping sshd via bot must be rejected")
	}
	if _, _, _, err := s.tgServiceArgs([]string{"enable", "nginx"}); err == nil {
		t.Fatal("unsupported action must be rejected")
	}
	if _, _, _, err := s.tgServiceArgs([]string{"restart"}); err == nil {
		t.Fatal("missing unit must be rejected")
	}
}
