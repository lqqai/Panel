package disk

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestAnalyzePath(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "logs")
	_ = os.MkdirAll(sub, 0o700)
	_ = os.WriteFile(filepath.Join(sub, "a.log"), make([]byte, 2048), 0o600)
	_ = os.WriteFile(filepath.Join(dir, "small.txt"), make([]byte, 128), 0o600)

	res, err := AnalyzePath(context.Background(), dir, 10)
	if err != nil {
		t.Fatalf("AnalyzePath failed: %v", err)
	}
	if len(res.Entries) != 2 || res.Entries[0].Name != "logs" || res.TotalBytes != 2176 {
		t.Fatalf("unexpected analyze result: %+v", res)
	}
}
