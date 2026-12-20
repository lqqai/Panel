package runtime

import (
	"testing"
)

func TestValidateLangVersion(t *testing.T) {
	if err := validateLangVersion("node", "22.14.0"); err != nil {
		t.Fatalf("valid node version rejected: %v", err)
	}
	if err := validateLangVersion("python", "3.12"); err != nil {
		t.Fatalf("valid python version rejected: %v", err)
	}
	if err := validateLangVersion("go", "1.26.0"); err != nil {
		t.Fatalf("valid go version rejected: %v", err)
	}
	for _, tc := range [][2]string{
		{"ruby", "3.3"},
		{"node", "../22"},
		{"node", "-v"},
		{"go", "1.26;id"},
	} {
		if err := validateLangVersion(tc[0], tc[1]); err == nil {
			t.Fatalf("expected error for %s %s", tc[0], tc[1])
		}
	}
}
