package hostsys

import (
	"strings"
	"testing"
)

func TestValidatorsAndLogFilter(t *testing.T) {
	if err := validateUsername("ops_user"); err != nil {
		t.Fatalf("valid username rejected: %v", err)
	}
	if err := validateUsername("root;rm -rf /"); err == nil {
		t.Fatal("malicious username must be rejected")
	}
	if err := validateShell("/bin/bash"); err != nil {
		t.Fatalf("valid shell rejected: %v", err)
	}
	if err := validateShell("relative/shell;id"); err == nil {
		t.Fatal("invalid shell must be rejected")
	}
	if err := ValidatePackageAction("install", "htop"); err != nil {
		t.Fatalf("valid package action rejected: %v", err)
	}
	if err := ValidatePackageAction("install", "htop;id"); err == nil {
		t.Fatal("malicious package name must be rejected")
	}
	if !isArchiveOrBinaryLog("syslog.gz") || isArchiveOrBinaryLog("nginx/error.log") {
		t.Fatal("archive log filter mismatch")
	}
	filtered := filterTailLines("info ok\nerror disk full\nwarn slow\nerror timeout", 1, "error")
	if strings.TrimSpace(filtered) != "error timeout" {
		t.Fatalf("unexpected filterTailLines output: %q", filtered)
	}
}
