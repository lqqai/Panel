package docker

import (
	"context"
	"fmt"
	"net/http"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"panel/internal/vault"
)

// ContainerUpgradeOpts controls rolling / blue_green container upgrades and health verification.
type ContainerUpgradeOpts struct {
	Strategy         string `json:"strategy"`           // rolling | blue_green
	HealthURL        string `json:"health_url"`         // optional HTTP(S) probe URL returning 2xx
	HealthTimeoutSec int    `json:"health_timeout_sec"` // default 30, max 180
	AutoRollback     bool   `json:"auto_rollback"`
}

func (m *Manager) inspectImagePrimaryDigest(ref string) string {
	digests := m.localImageDigests(ref)
	if len(digests) > 0 {
		return digests[0]
	}
	return ""
}

func (m *Manager) waitForContainerHealth(ctx context.Context, containerID, healthURL string, timeoutSec int) (bool, string) {
	if timeoutSec <= 0 {
		timeoutSec = 30
	}
	if timeoutSec > 180 {
		timeoutSec = 180
	}
	deadline := time.Now().Add(time.Duration(timeoutSec) * time.Second)
	client := &http.Client{Timeout: 4 * time.Second}
	healthURL = strings.TrimSpace(healthURL)

	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return false, "health check cancelled"
		default:
		}
		st, running, health := m.inspectContainerStateHealth(containerID)
		if st == "exited" || st == "dead" || st == "restarting" || !running {
			return false, fmt.Sprintf("container state became %q", st)
		}
		if health == "unhealthy" {
			return false, "docker healthcheck reported unhealthy"
		}
		if healthURL != "" && (strings.HasPrefix(healthURL, "http://") || strings.HasPrefix(healthURL, "https://")) {
			req, rerr := http.NewRequestWithContext(ctx, http.MethodGet, healthURL, nil)
			if rerr == nil {
				resp, derr := client.Do(req)
				if derr == nil {
					code := resp.StatusCode
					_ = resp.Body.Close()
					if code >= 200 && code < 300 {
						return true, fmt.Sprintf("http %d", code)
					}
				}
			}
			time.Sleep(1500 * time.Millisecond)
			continue
		}
		if health == "healthy" {
			return true, "healthy"
		}
		if health == "" && running && time.Now().Add(time.Duration(timeoutSec-5)*time.Second).After(deadline) {
			return true, "running"
		}
		time.Sleep(1 * time.Second)
	}
	if healthURL != "" {
		return false, fmt.Sprintf("health URL %s timed out after %ds", healthURL, timeoutSec)
	}
	st, running, health := m.inspectContainerStateHealth(containerID)
	if running && health != "unhealthy" {
		if health != "" {
			return true, health
		}
		return true, st
	}
	return false, fmt.Sprintf("container did not become healthy within %ds (state=%s)", timeoutSec, st)
}

var reRollbackSafe = regexp.MustCompile(`[^a-zA-Z0-9_.-]+`)

// UpgradeContainerAdvanced performs a rolling or blue_green upgrade with optional HTTP health check
// and automatic rollback to the previous image digest/tag on failure.
func (m *Manager) UpgradeContainerAdvanced(id string, opts ContainerUpgradeOpts) (ContainerUpgradeResult, error) {
	strategy := strings.ToLower(strings.TrimSpace(opts.Strategy))
	if strategy != "blue_green" {
		strategy = "rolling"
	}
	timeoutSec := opts.HealthTimeoutSec
	if timeoutSec <= 0 {
		timeoutSec = 30
	}

	info, err := m.InspectContainer(id)
	if err != nil {
		return ContainerUpgradeResult{}, err
	}
	origImageID := m.inspectContainerImageID(info.ID)
	prevDigest := m.inspectImagePrimaryDigest(origImageID)
	if prevDigest == "" {
		prevDigest = origImageID
	}

	res := ContainerUpgradeResult{
		Image:         info.Spec.Image,
		RollbackImage: origImageID,
		PrevDigest:    prevDigest,
		Strategy:      strategy,
	}

	rollbackTag := ""
	if origImageID != "" {
		safeName := reRollbackSafe.ReplaceAllString(info.Name, "-")
		rollbackTag = "panel-rollback/" + strings.ToLower(strings.Trim(safeName, "-")) + ":" + vault.RandomHex(4)
		if exec.Command("docker", "tag", origImageID, rollbackTag).Run() == nil {
			res.RollbackImage = rollbackTag
		}
	}

	origSpec := info.Spec
	origImage := origSpec.Image
	upgradeSpec := info.Spec
	upgradeSpec.ForcePull = true

	// Blue/Green pre-flight: pull new image and spin up a green probe container without disturbing the running blue container.
	if strategy == "blue_green" && info.Running {
		if err := m.PullImageStream(upgradeSpec.Image, nil); err != nil {
			res.Reason = "pull failed: " + err.Error()
			res.HealthStatus = "failed"
			return res, err
		}
		greenName := strings.TrimPrefix(info.Name, "/") + "-green-" + vault.RandomHex(3)
		greenSpec := upgradeSpec
		greenSpec.Name = greenName
		greenSpec.ForcePull = false
		greenSpec.Ports = nil // avoid colliding with live blue container port bindings during probe
		greenID, gerr := m.CreateContainer(greenSpec)
		if gerr != nil {
			res.Reason = "green preflight failed (live container untouched): " + gerr.Error()
			res.HealthStatus = "failed"
			return res, fmt.Errorf("%s", res.Reason)
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeoutSec+5)*time.Second)
		ok, hmsg := m.waitForContainerHealth(ctx, greenID, "", timeoutSec)
		cancel()
		_ = m.RemoveContainer(greenID, true, false)
		if !ok {
			res.Reason = "blue_green probe failed (live container untouched): " + hmsg
			res.HealthStatus = "unhealthy"
			res.RolledBack = false
			return res, fmt.Errorf("%s", res.Reason)
		}
	}

	newID, err := m.RecreateContainer(id, upgradeSpec)
	if err != nil {
		res.Reason = err.Error()
		res.HealthStatus = "failed"
		return res, err
	}
	res.NewID = newID
	if newImgID := m.inspectContainerImageID(newID); newImgID != "" {
		if nd := m.inspectImagePrimaryDigest(newImgID); nd != "" {
			res.NewDigest = nd
		} else {
			res.NewDigest = newImgID
		}
	}

	if !info.Running {
		res.HealthStatus = "stopped"
		return res, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeoutSec+10)*time.Second)
	ok, hmsg := m.waitForContainerHealth(ctx, newID, opts.HealthURL, timeoutSec)
	cancel()
	if ok {
		res.HealthStatus = hmsg
		return res, nil
	}

	res.HealthStatus = "unhealthy"
	if opts.AutoRollback && res.RollbackImage != "" {
		rbSpec := origSpec
		rbSpec.Image = res.RollbackImage
		rbSpec.ForcePull = false
		if rbID, rerr := m.RecreateContainer(newID, rbSpec); rerr == nil {
			res.NewID = rbID
			res.Image = origImage
			res.RolledBack = true
			res.Reason = hmsg
			return res, nil
		} else {
			return res, fmt.Errorf("%s; auto-rollback also failed: %w", hmsg, rerr)
		}
	}
	res.Reason = hmsg
	return res, fmt.Errorf("%s", hmsg)
}
