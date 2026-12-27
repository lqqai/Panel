package ai

import "testing"

func TestCheckGatewayQuota(t *testing.T) {
	if err := CheckGatewayQuota([]string{"*"}, "gpt-oss-20b", 10, 5); err != nil {
		t.Fatalf("expected allowed: %v", err)
	}
	if err := CheckGatewayQuota([]string{"llama3"}, "gpt-oss-20b", 10, 5); err == nil {
		t.Fatal("expected model denied")
	}
	if err := CheckGatewayQuota([]string{"*"}, "llama3", 5, 5); err == nil {
		t.Fatal("expected quota exceeded")
	}
}
