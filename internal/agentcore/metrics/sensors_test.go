package metrics

import "testing"

func TestParseNvidiaSMI(t *testing.T) {
	raw := "0, NVIDIA RTX 4090, 35, 4096, 24564, 52, 120.5\n1, Tesla T4, 80, 12000, 15360, 66, 68.2\n"
	gpus := ParseNvidiaSMI(raw)
	if len(gpus) != 2 {
		t.Fatalf("expected 2 gpus, got %d", len(gpus))
	}
	if gpus[0].Name != "NVIDIA RTX 4090" || gpus[0].UtilPct != 35 || gpus[0].TempC != 52 || gpus[0].PowerW != 120.5 {
		t.Fatalf("unexpected gpu 0: %+v", gpus[0])
	}
	if gpus[1].MemUsedMB != 12000 || gpus[1].MemTotalMB != 15360 {
		t.Fatalf("unexpected gpu 1: %+v", gpus[1])
	}
}
