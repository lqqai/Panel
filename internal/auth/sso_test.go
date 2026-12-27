package auth

import (
	"testing"
)

func TestLDAPBindCodecAndOIDCState(t *testing.T) {
	req := EncodeLDAPBindRequest(1, "uid=alice,ou=users,dc=example,dc=com", "s3cr3t")
	if len(req) < 15 || req[0] != 0x30 {
		t.Fatalf("unexpected encoded LDAP BindRequest: %x", req)
	}
	okResp := []byte{0x30, 0x0c, 0x02, 0x01, 0x01, 0x61, 0x07, 0x0a, 0x01, 0x00, 0x04, 0x00, 0x04, 0x00}
	if err := ParseLDAPBindResponse(okResp); err != nil {
		t.Fatalf("expected nil error for code=0, got %v", err)
	}
	failResp := []byte{0x30, 0x0c, 0x02, 0x01, 0x01, 0x61, 0x07, 0x0a, 0x01, 0x31, 0x04, 0x00, 0x04, 0x00}
	if err := ParseLDAPBindResponse(failResp); err == nil {
		t.Fatal("expected error for invalidCredentials (49)")
	}

	st := NewOIDCStateStore()
	state, nonce, challenge, err := st.Create("sso_1", "https://panel.example.com/api/v1/auth/sso/sso_1/callback")
	if err != nil || state == "" || nonce == "" || challenge == "" {
		t.Fatalf("state create failed: %v", err)
	}
	got, ok := st.Consume(state)
	if !ok || got.ProviderID != "sso_1" {
		t.Fatalf("expected valid consume, got %+v %v", got, ok)
	}
	if _, ok2 := st.Consume(state); ok2 {
		t.Fatal("state must be single-use")
	}
}
