package api

import "testing"

func TestComputeHasUpdateSemver(t *testing.T) {
	cases := []struct {
		name        string
		currentVer  string
		buildTime   string
		latestTag   string
		publishedAt string
		want        bool
	}{
		{"newer_release_than_latest", "v1.0.16", "2026-12-27T14:00:00Z", "v1.0.15", "2026-12-27T13:00:00Z", false},
		{"dev_ahead_of_latest", "v1.0.16-dev", "2026-12-27T14:00:00Z", "v1.0.15", "2026-12-27T13:00:00Z", false},
		{"older_than_latest", "v1.0.15", "2026-12-27T13:00:00Z", "v1.0.16", "2026-12-27T14:00:00Z", true},
		{"rc_upgrades_to_ga", "v1.0.16-rc1", "2026-12-27T13:00:00Z", "v1.0.16", "2026-12-27T14:00:00Z", true},
		{"same_tag_republished_later", "v1.0.16", "2026-12-27T14:00:00Z", "v1.0.16", "2026-12-27T14:10:00Z", true},
		{"same_tag_same_time", "v1.0.16", "2026-12-27T14:00:00Z", "v1.0.16", "2026-12-27T14:00:00Z", false},
		{"ga_does_not_downgrade_to_rc", "v1.0.16", "2026-12-27T14:00:00Z", "v1.0.16-rc1", "2026-12-27T15:00:00Z", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := computeHasUpdate(tc.currentVer, tc.buildTime, tc.latestTag, tc.publishedAt); got != tc.want {
				t.Fatalf("computeHasUpdate(%q, %q, %q, %q) = %v, want %v",
					tc.currentVer, tc.buildTime, tc.latestTag, tc.publishedAt, got, tc.want)
			}
		})
	}
}
