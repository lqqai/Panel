package disk

import "testing"

func TestParseZPoolList(t *testing.T) {
	raw := "tank\t1000000000\t250000000\t750000000\tONLINE\n"
	pools := ParseZPoolList(raw)
	if len(pools) != 1 || pools[0].Name != "tank" || pools[0].Health != "ONLINE" || pools[0].Free != 750000000 {
		t.Fatalf("unexpected zpool parse: %+v", pools)
	}
}
