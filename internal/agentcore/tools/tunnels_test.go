package tools

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/x509"
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIsValidTunnelIDIncludesTsubasaAndHy2(t *testing.T) {
	for _, id := range []string{"tsubasa", "hysteria2", "cloudflared", "frpc", "frps", "realm", "gost"} {
		if !IsValidTunnelID(id) {
			t.Errorf("expected IsValidTunnelID(%q) = true", id)
		}
	}
	if IsValidTunnelID("unknown-tool") {
		t.Error("expected unknown-tool to be invalid")
	}
}

func TestDetectTsubasaBinary(t *testing.T) {
	binDir := "/usr/local/bin"
	cases := []struct {
		name string
		cfg  string
		want string
	}{
		{"exit tun default", "mode = \"server\"\ntun-addr = \"10.9.0.1/24\"\ngateway = true\n", filepath.Join(binDir, "tsubasa-tun")},
		{"udp server", "listen = \":15300\"\nupstream = \"127.0.0.1:51820\"\nfec = true\n", filepath.Join(binDir, "tsubasa-server")},
		{"middle relay", "listen = \":15300\"\nnext = \"landing.example:15300\"\n", filepath.Join(binDir, "tsubasa-middle")},
		{"commented upstream ignored", "# upstream = \"127.0.0.1:51820\"\nlisten = \":15300\"\n", filepath.Join(binDir, "tsubasa-tun")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := detectTsubasaBinary(tc.cfg, binDir); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestEnsureTunnelSecretInConfig(t *testing.T) {
	// Tsubasa empty password gets filled
	out, gen := ensureTunnelSecretInConfig("tsubasa", "listen = \":15300\"\npassword = \"\"\n")
	if gen == "" || !strings.Contains(out, `password = "`+gen+`"`) {
		t.Fatalf("expected generated tsubasa password, got gen=%q out=%q", gen, out)
	}
	// Tsubasa existing password preserved
	orig := "listen = \":15300\"\npassword = \"keep-me\"\n"
	out2, gen2 := ensureTunnelSecretInConfig("tsubasa", orig)
	if gen2 != "" || out2 != orig {
		t.Fatalf("existing tsubasa password must be preserved: gen=%q out=%q", gen2, out2)
	}

	// Hysteria 2 empty password gets filled
	hyEmpty := "listen: :8443\nauth:\n  type: password\n  password: \"\"\n"
	hyOut, hyGen := ensureTunnelSecretInConfig("hysteria2", hyEmpty)
	if hyGen == "" || !strings.Contains(hyOut, `password: "`+hyGen+`"`) {
		t.Fatalf("expected generated hy2 password, got gen=%q out=%q", hyGen, hyOut)
	}
	// Hysteria 2 existing password preserved
	hyKeep := "listen: :8443\nauth:\n  type: password\n  password: \"my-secret-pass\"\n"
	hyOut2, hyGen2 := ensureTunnelSecretInConfig("hysteria2", hyKeep)
	if hyGen2 != "" || hyOut2 != hyKeep {
		t.Fatalf("existing hy2 password must be preserved: gen=%q out=%q", hyGen2, hyOut2)
	}
}

func TestEnsureSelfSignedCert(t *testing.T) {
	dir := t.TempDir()
	certPath := filepath.Join(dir, "server.crt")
	keyPath := filepath.Join(dir, "server.key")

	if err := ensureSelfSignedCert(certPath, keyPath, "bing.com"); err != nil {
		t.Fatalf("ensureSelfSignedCert: %v", err)
	}
	certBytes, err := os.ReadFile(certPath)
	if err != nil {
		t.Fatal(err)
	}
	block, _ := pem.Decode(certBytes)
	if block == nil || block.Type != "CERTIFICATE" {
		t.Fatalf("invalid PEM certificate")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatalf("parse cert: %v", err)
	}
	if cert.Subject.CommonName != "bing.com" {
		t.Fatalf("unexpected CN: %q", cert.Subject.CommonName)
	}

	// Idempotent second call keeps the same cert bytes.
	if err := ensureSelfSignedCert(certPath, keyPath, "other.com"); err != nil {
		t.Fatal(err)
	}
	certBytes2, _ := os.ReadFile(certPath)
	if !bytes.Equal(certBytes, certBytes2) {
		t.Fatal("ensureSelfSignedCert should be idempotent")
	}
}

func TestExtractTarGzBinaries(t *testing.T) {
	dir := t.TempDir()
	tgz := filepath.Join(dir, "tsubasa.tar.gz")
	f, err := os.Create(tgz)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	for _, nm := range tsubasaBinaryNames {
		body := []byte("#!/bin/sh\necho " + nm + "\n")
		hdr := &tar.Header{
			Name: "tsubasa-300.07-linux-amd64/" + nm,
			Mode: 0o755,
			Size: int64(len(body)),
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(body); err != nil {
			t.Fatal(err)
		}
	}
	_ = tw.Close()
	_ = gz.Close()
	_ = f.Close()

	outDir := filepath.Join(dir, "bin")
	targets := map[string]string{}
	for _, nm := range tsubasaBinaryNames {
		targets[nm] = filepath.Join(outDir, nm)
	}
	n, err := extractTarGzBinaries(tgz, targets)
	if err != nil {
		t.Fatalf("extractTarGzBinaries: %v", err)
	}
	if n != len(tsubasaBinaryNames) {
		t.Fatalf("extracted %d binaries, want %d", n, len(tsubasaBinaryNames))
	}
	for _, nm := range tsubasaBinaryNames {
		if _, err := os.Stat(filepath.Join(outDir, nm)); err != nil {
			t.Fatalf("missing extracted %s: %v", nm, err)
		}
	}
}
