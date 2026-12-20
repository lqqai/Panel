package ai

import (
	"testing"

	"panel/internal/store"
	"panel/internal/vault"
)

func TestValidateProviderURLAndCRUD(t *testing.T) {
	if err := validateProviderURL("https://api.openai.com/v1"); err != nil {
		t.Fatalf("valid url rejected: %v", err)
	}
	for _, bad := range []string{"ftp://x", "http://169.254.169.254/v1", "http://metadata.google.internal", "http://0.0.0.0:8080"} {
		if err := validateProviderURL(bad); err == nil {
			t.Fatalf("expected %s to be rejected", bad)
		}
	}

	dir := t.TempDir()
	v, _ := vault.LoadOrInit(dir)
	st, err := store.Open(dir, v)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	svc := NewService(st)
	p, err := svc.SaveProvider(Provider{
		Name:      "test-llm",
		BaseURL:   "https://api.example.com/v1/",
		APIKey:    "sk-test-secret-123456",
		Model:     "gpt-4o-mini",
		IsDefault: true,
		Enabled:   true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if p.BaseURL != "https://api.example.com/v1" {
		t.Fatalf("expected trailing slash stripped, got %q", p.BaseURL)
	}
	if p.APIKey == "sk-test-secret-123456" {
		t.Fatal("API key must be masked in response")
	}
	list, err := svc.ListProviders()
	if err != nil || len(list) != 1 {
		t.Fatalf("list providers: %+v err=%v", list, err)
	}
	if err := svc.DeleteProvider(p.ID); err != nil {
		t.Fatal(err)
	}
}
