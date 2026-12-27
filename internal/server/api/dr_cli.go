package api

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"panel/internal/server/storage"
)

// CLIRestoreDR downloads (if s3URL is set), decrypts, and extracts a PNLMIG1 disaster recovery bundle into dataDir.
func CLIRestoreDR(dataDir, localFile, s3URL, region, accessKey, secretKey, passphrase string) error {
	if strings.TrimSpace(passphrase) == "" {
		return errors.New("passphrase is required")
	}
	bundlePath := strings.TrimSpace(localFile)
	if bundlePath == "" {
		if strings.TrimSpace(s3URL) == "" {
			return errors.New("either --file or --s3-url is required")
		}
		tmpF, err := os.CreateTemp("", "panel-dr-dl-*.pmig")
		if err != nil {
			return err
		}
		bundlePath = tmpF.Name()
		_ = tmpF.Close()
		defer os.Remove(bundlePath)
		if err := storage.DownloadURLToFile(nil, s3URL, bundlePath, region, accessKey, secretKey); err != nil {
			return err
		}
	}
	tarGzF, err := os.CreateTemp("", "panel-dr-plain-*.tar.gz")
	if err != nil {
		return err
	}
	tarGzPath := tarGzF.Name()
	_ = tarGzF.Close()
	defer os.Remove(tarGzPath)

	if err := DecryptDRBundle(bundlePath, passphrase, tarGzPath); err != nil {
		return err
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return err
	}
	f, err := os.Open(tarGzPath)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	allowed := map[string]bool{
		"panel.db":       true,
		"master.key":     true,
		"panel-acme.crt": true,
		"panel-acme.key": true,
		"panel-tls.crt":  true,
		"panel-tls.key":  true,
	}
	extracted := 0
	for {
		hdr, terr := tr.Next()
		if errors.Is(terr, io.EOF) {
			break
		}
		if terr != nil {
			return terr
		}
		base := filepath.Base(hdr.Name)
		if !allowed[base] || hdr.Typeflag != tar.TypeReg {
			continue
		}
		dst := filepath.Join(dataDir, base)
		out, oerr := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
		if oerr != nil {
			return oerr
		}
		if _, cerr := io.Copy(out, io.LimitReader(tr, 512<<20)); cerr != nil {
			_ = out.Close()
			return cerr
		}
		if cerr := out.Close(); cerr != nil {
			return cerr
		}
		extracted++
	}
	if extracted == 0 {
		return errors.New("no valid panel files found in DR archive")
	}
	return nil
}
