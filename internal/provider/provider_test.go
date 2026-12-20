package provider

import "testing"

func TestNormalizeSSHDConfigAndMock(t *testing.T) {
	cfg := &SSHDConfig{Port: 2222, AuthMode: "key_only"}
	if err := NormalizeSSHDConfig(cfg); err != nil {
		t.Fatalf("valid sshd config rejected: %v", err)
	}
	if !cfg.PubkeyAuth || cfg.PasswordAuth {
		t.Fatalf("key_only should enable pubkey and disable password: %+v", cfg)
	}
	bad := &SSHDConfig{AuthMode: "bogus"}
	if err := NormalizeSSHDConfig(bad); err == nil {
		t.Fatal("invalid auth mode should fail")
	}
	m := NewMock(t.TempDir())
	if m == nil {
		t.Fatal("expected non-nil mock provider")
	}
}
