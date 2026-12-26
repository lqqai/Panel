package version

import "strings"

const DefaultRepo = "lqqai/Panel"

var (
	Version   = "v1.0.11"
	Commit    = "dev"
	BuildTime = "dev"
)

// ShortCommit returns a normalized short git commit SHA (max 7 chars), or "dev".
func ShortCommit() string {
	c := strings.TrimSpace(Commit)
	if c == "" {
		return "dev"
	}
	if len(c) > 7 {
		return c[:7]
	}
	return c
}

// FullDisplay returns Version with short commit suffix when available.
func FullDisplay() string {
	sc := ShortCommit()
	if sc == "" || sc == "dev" {
		return Version
	}
	return Version + " (" + sc + ")"
}

// IsOutdated reports whether a node's agent version/commit lags behind the master.
func IsOutdated(nodeVer, nodeCommit, masterVer, masterCommit string) bool {
	nv := strings.TrimSpace(nodeVer)
	mv := strings.TrimSpace(masterVer)
	if nv == "" || nv != mv {
		return true
	}
	nc := strings.TrimSpace(nodeCommit)
	mc := strings.TrimSpace(masterCommit)
	if mc != "" && mc != "dev" && nc != "" && nc != "dev" {
		if len(nc) > 7 {
			nc = nc[:7]
		}
		if len(mc) > 7 {
			mc = mc[:7]
		}
		return nc != mc
	}
	return false
}
