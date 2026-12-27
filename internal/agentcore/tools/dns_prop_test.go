package tools

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCheckDNSPropagationWithResolvers(t *testing.T) {
	s1 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"Status":0,"Answer":[{"data":"1.2.3.4","TTL":300}]}`))
	}))
	defer s1.Close()
	s2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"Status":0,"Answer":[{"data":"1.2.3.4","TTL":120}]}`))
	}))
	defer s2.Close()

	res := checkDNSPropagationWithResolvers(context.Background(), "example.com", "A", []DoHResolver{
		{Name: "R1", Region: "Global", URL: s1.URL},
		{Name: "R2", Region: "CN", URL: s2.URL},
	})
	if !res.Consistent || len(res.Results) != 2 || res.Results[0].Answers[0] != "1.2.3.4" {
		t.Fatalf("expected consistent 1.2.3.4, got %+v", res)
	}

	s3 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"Status":0,"Answer":[{"data":"5.6.7.8","TTL":60}]}`))
	}))
	defer s3.Close()
	res2 := checkDNSPropagationWithResolvers(context.Background(), "example.com", "A", []DoHResolver{
		{Name: "R1", Region: "Global", URL: s1.URL},
		{Name: "R3", Region: "CN", URL: s3.URL},
	})
	if res2.Consistent {
		t.Fatalf("expected inconsistent DNS response, got %+v", res2)
	}
}
