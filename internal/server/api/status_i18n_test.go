package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStatusAcceptLang(t *testing.T) {
	cases := map[string]string{
		"":                          "en",
		"zh-CN,zh;q=0.9,en;q=0.8":   "zh",
		"en-US,en;q=0.9,zh;q=0.8":   "en",
		"zh":                        "zh",
		"ja-JP,ja;q=0.9":            "en",
		"fr-FR, zh-TW;q=0.5":        "zh",
		"*":                         "en",
		";q=0.5, zh-Hant":           "zh",
		"EN-gb":                     "en",
		"de, es;q=0.8, zh-CN;q=0.5": "zh",
		"xx-ZH":                     "en",
		"zhx":                       "en",
	}
	for in, want := range cases {
		if got := statusAcceptLang(in); got != want {
			t.Errorf("statusAcceptLang(%q)=%q want %q", in, got, want)
		}
	}
}

func TestStatusTranslate(t *testing.T) {
	if statusT("en", "Nodes Online") != "Nodes Online" {
		t.Fatal("en should return the key")
	}
	if statusT("zh", "Nodes Online") != "在线节点" {
		t.Fatal("zh translation missing")
	}
	if statusT("zh", "no-such-key") != "no-such-key" {
		t.Fatal("unknown key should fall back to the key")
	}
	if statusOtherLangLabel("zh") != "EN" || statusOtherLangLabel("en") != "中文" {
		t.Fatal("unexpected language switch label")
	}
	for _, k := range []string{"operational", "degraded", "outage"} {
		if statusT("zh", k) == k {
			t.Fatalf("overall status %q must be translated", k)
		}
	}
}

func TestResolveStatusLang(t *testing.T) {
	// explicit query wins over Accept-Language and sets the cookie
	r := httptest.NewRequest(http.MethodGet, "/status/x?lang=zh", nil)
	r.Header.Set("Accept-Language", "en-US")
	w := httptest.NewRecorder()
	if got := resolveStatusLang(w, r); got != "zh" {
		t.Fatalf("query lang: %q", got)
	}
	if !strings.Contains(w.Header().Get("Set-Cookie"), statusLangCookie+"=zh") {
		t.Fatalf("cookie not set: %q", w.Header().Get("Set-Cookie"))
	}

	// cookie wins over Accept-Language
	r2 := httptest.NewRequest(http.MethodGet, "/status/x", nil)
	r2.Header.Set("Accept-Language", "en-US")
	r2.AddCookie(&http.Cookie{Name: statusLangCookie, Value: "zh"})
	if got := resolveStatusLang(httptest.NewRecorder(), r2); got != "zh" {
		t.Fatalf("cookie lang: %q", got)
	}

	// invalid values are ignored
	r3 := httptest.NewRequest(http.MethodGet, "/status/x?lang=fr", nil)
	r3.Header.Set("Accept-Language", "zh-CN")
	if got := resolveStatusLang(httptest.NewRecorder(), r3); got != "zh" {
		t.Fatalf("fallback lang: %q", got)
	}
}
