package api

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveACMEHomeDir(t *testing.T) {
	t.Run("explicit absolute HOME", func(t *testing.T) {
		want := filepath.Join(t.TempDir(), "custom-home")
		t.Setenv("HOME", want+string(filepath.Separator))
		got := resolveACMEHomeDir()
		if got != filepath.Clean(want) {
			t.Fatalf("resolveACMEHomeDir() = %q, want %q", got, filepath.Clean(want))
		}
	})

	t.Run("empty HOME falls back to absolute path", func(t *testing.T) {
		t.Setenv("HOME", "")
		got := resolveACMEHomeDir()
		if got == "" || !filepath.IsAbs(got) {
			t.Fatalf("resolveACMEHomeDir() with empty HOME = %q, want non-empty absolute path", got)
		}
	})
}

func TestBuildACMEEnv(t *testing.T) {
	base := []string{
		"PATH=/usr/bin:/bin",
		"HOME=/old/home",
		"LE_WORKING_DIR=/old/acme",
		"LE_CONFIG_HOME=/old/cfg",
		"LANG=C.UTF-8",
	}
	got := buildACMEEnv(base, "/root", "/root/.acme.sh")

	counts := make(map[string]int)
	vals := make(map[string]string)
	for _, entry := range got {
		k, v, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		counts[k]++
		vals[k] = v
	}

	if vals["PATH"] != "/usr/bin:/bin" || vals["LANG"] != "C.UTF-8" {
		t.Fatalf("unrelated env vars were lost: %v", got)
	}
	want := map[string]string{
		"HOME":           "/root",
		"LE_WORKING_DIR": "/root/.acme.sh",
		"LE_CONFIG_HOME": "/root/.acme.sh",
	}
	for k, wv := range want {
		if counts[k] != 1 {
			t.Fatalf("env var %s count = %d, want 1 (env=%v)", k, counts[k], got)
		}
		if vals[k] != wv {
			t.Fatalf("env var %s = %q, want %q", k, vals[k], wv)
		}
	}
}

func TestBuildACMEInstallCmd(t *testing.T) {
	t.Run("without email", func(t *testing.T) {
		cmd := buildACMEInstallCmd("/tmp/panel-acme-1/acme.sh", "/root/.acme.sh", "")
		if strings.Contains(cmd, " | ") {
			t.Fatalf("install command must not use a pipe: %s", cmd)
		}
		if !strings.Contains(cmd, "curl -fsSL https://raw.githubusercontent.com/acmesh-official/acme.sh/master/acme.sh -o '/tmp/panel-acme-1/acme.sh' && ") {
			t.Fatalf("missing curl -o && guard: %s", cmd)
		}
		installIdx := strings.Index(cmd, "--install-online")
		nocronIdx := strings.Index(cmd, "--nocron")
		homeIdx := strings.Index(cmd, "--home '/root/.acme.sh'")
		if installIdx == -1 || nocronIdx == -1 || homeIdx == -1 {
			t.Fatalf("missing required flags in install command: %s", cmd)
		}
		if homeIdx <= installIdx || nocronIdx <= installIdx {
			t.Fatalf("--home and --nocron must appear after --install-online: %s", cmd)
		}
		if strings.Contains(cmd, "--accountemail") {
			t.Fatalf("unexpected --accountemail when email is empty: %s", cmd)
		}
	})

	t.Run("with email", func(t *testing.T) {
		cmd := buildACMEInstallCmd("/tmp/panel-acme-2/acme.sh", "/root/.acme.sh", "admin@example.com")
		if !strings.Contains(cmd, "--accountemail 'admin@example.com'") {
			t.Fatalf("expected single-quoted account email: %s", cmd)
		}
	})
}

func TestBuildACMEIssueCmd(t *testing.T) {
	t.Run("IP webroot without force", func(t *testing.T) {
		cmd := buildACMEIssueCmd("/root/.acme.sh/acme.sh", "/root/.acme.sh", "51.89.43.202", "webroot", "/usr/share/nginx/html", true, false)
		for _, want := range []string{
			"'/root/.acme.sh/acme.sh' --issue --home '/root/.acme.sh'",
			"--server letsencrypt",
			"--keylength ec-384",
			"-d '51.89.43.202'",
			"--certificate-profile shortlived --days 3",
			"-w '/usr/share/nginx/html'",
		} {
			if !strings.Contains(cmd, want) {
				t.Fatalf("missing %q in %s", want, cmd)
			}
		}
		if strings.Contains(cmd, "--force") || strings.Contains(cmd, "--standalone") {
			t.Fatalf("unexpected flag in %s", cmd)
		}
	})

	t.Run("domain standalone with force", func(t *testing.T) {
		cmd := buildACMEIssueCmd("/root/.acme.sh/acme.sh", "/root/.acme.sh", "panel.example.com", "standalone", "", false, true)
		for _, want := range []string{
			"--home '/root/.acme.sh'",
			"-d 'panel.example.com'",
			"--force",
			"--standalone",
		} {
			if !strings.Contains(cmd, want) {
				t.Fatalf("missing %q in %s", want, cmd)
			}
		}
		if strings.Contains(cmd, "shortlived") || strings.Contains(cmd, "--days") || strings.Contains(cmd, " -w ") {
			t.Fatalf("unexpected IP/webroot flag in %s", cmd)
		}
	})
}

func TestBuildACMEInstallCertRenewAndUnit(t *testing.T) {
	installCert := buildACMEInstallCertCmd("/root/.acme.sh/acme.sh", "/root/.acme.sh", "51.89.43.202", "/opt/panel/data/panel-acme.crt", "/opt/panel/data/panel-acme.key")
	for _, want := range []string{
		"'/root/.acme.sh/acme.sh' --install-cert --home '/root/.acme.sh' --ecc",
		"-d '51.89.43.202'",
		"--fullchain-file '/opt/panel/data/panel-acme.crt'",
		"--key-file '/opt/panel/data/panel-acme.key'",
		"--reloadcmd 'chmod 600 '\\''/opt/panel/data/panel-acme.key'\\'''",
	} {
		if !strings.Contains(installCert, want) {
			t.Fatalf("install-cert cmd missing %q: %s", want, installCert)
		}
	}

	renewCmd := buildACMERenewCmd("/root/.acme.sh/acme.sh", "/root/.acme.sh", false)
	if renewCmd != "'/root/.acme.sh/acme.sh' --cron --home '/root/.acme.sh'" {
		t.Fatalf("unexpected renew cmd: %s", renewCmd)
	}
	renewForce := buildACMERenewCmd("/root/.acme.sh/acme.sh", "/root/.acme.sh", true)
	if renewForce != "'/root/.acme.sh/acme.sh' --cron --home '/root/.acme.sh' --force" {
		t.Fatalf("unexpected forced renew cmd: %s", renewForce)
	}

	unit := buildACMERenewServiceUnit("/root", "/root/.acme.sh/acme.sh", "/root/.acme.sh", "/opt/panel/data/panel-acme.key")
	for _, want := range []string{
		"Environment=HOME=/root\n",
		"Environment=LE_WORKING_DIR=/root/.acme.sh\n",
		"ExecStart=/root/.acme.sh/acme.sh --cron --home /root/.acme.sh\n",
		"ExecStartPost=-/bin/chmod 600 '/opt/panel/data/panel-acme.key'\n",
	} {
		if !strings.Contains(unit, want) {
			t.Fatalf("systemd unit missing %q:\n%s", want, unit)
		}
	}
}
