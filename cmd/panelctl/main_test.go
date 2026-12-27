package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestPanelCTLVersionAndHelp(t *testing.T) {
	var buf bytes.Buffer
	if err := run([]string{"version"}, &buf); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "panelctl") {
		t.Fatalf("unexpected output: %s", buf.String())
	}
	buf.Reset()
	if err := run([]string{"help"}, &buf); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "Usage:") {
		t.Fatalf("expected usage line, got: %s", buf.String())
	}
}
