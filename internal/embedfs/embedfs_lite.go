//go:build agent_lite

package embedfs

import "net/http"

// LiteBuild reports whether this binary was compiled without embedded frontend assets.
const LiteBuild = true

// Handler returns 404 in agent_lite builds because frontend assets are not embedded.
func Handler() http.Handler {
	return http.NotFoundHandler()
}
