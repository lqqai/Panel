package version

import "testing"

func TestShortCommit(t *testing.T) {
	orig := Commit
	t.Cleanup(func() { Commit = orig })

	cases := []struct {
		in   string
		want string
	}{
		{"", "dev"},
		{"   ", "dev"},
		{"dev", "dev"},
		{"abc1234", "abc1234"},
		{"abcdef0123456789", "abcdef0"},
		{"  1234567890 ", "1234567"},
	}
	for _, tc := range cases {
		Commit = tc.in
		if got := ShortCommit(); got != tc.want {
			t.Fatalf("ShortCommit(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestFullDisplay(t *testing.T) {
	origV, origC := Version, Commit
	t.Cleanup(func() { Version, Commit = origV, origC })

	Version = "v1.0.1"
	Commit = "dev"
	if got := FullDisplay(); got != "v1.0.1" {
		t.Fatalf("FullDisplay(dev) = %q, want v1.0.1", got)
	}
	Commit = "a1b2c3d4e5"
	if got := FullDisplay(); got != "v1.0.1 (a1b2c3d)" {
		t.Fatalf("FullDisplay(sha) = %q, want v1.0.1 (a1b2c3d)", got)
	}
}

func TestIsOutdated(t *testing.T) {
	cases := []struct {
		name                             string
		nv, nc, mv, mc                   string
		want                             bool
	}{
		{"empty_node_ver", "", "", "v1.0.1", "abc1234", true},
		{"older_ver", "v1.0.0", "1111111", "v1.0.1", "abc1234", true},
		{"same_ver_same_commit", "v1.0.1", "abc1234", "v1.0.1", "abc1234", false},
		{"same_ver_diff_commit", "v1.0.1", "1111111", "v1.0.1", "abc1234", true},
		{"same_ver_full_vs_short", "v1.0.1", "abc123456789", "v1.0.1", "abc1234", false},
		{"same_ver_dev_master", "v1.0.1", "1111111", "v1.0.1", "dev", false},
		{"same_ver_empty_node_commit", "v1.0.1", "", "v1.0.1", "abc1234", false},
	}
	for _, tc := range cases {
		if got := IsOutdated(tc.nv, tc.nc, tc.mv, tc.mc); got != tc.want {
			t.Fatalf("%s: IsOutdated(%q,%q,%q,%q) = %v, want %v", tc.name, tc.nv, tc.nc, tc.mv, tc.mc, got, tc.want)
		}
	}
}
