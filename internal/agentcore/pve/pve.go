package pve

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Cluster represents connection metadata for a Proxmox VE API endpoint.
type Cluster struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	APIURL      string `json:"api_url"`
	TokenID     string `json:"token_id"`
	TokenSecret string `json:"-"`
	InsecureTLS bool   `json:"insecure_tls"`
	Enabled     bool   `json:"enabled"`
}

// Guest summarizes a PVE LXC container or QEMU virtual machine.
type Guest struct {
	VMID    int     `json:"vmid"`
	Name    string  `json:"name"`
	Node    string  `json:"node"`
	Type    string  `json:"type"` // lxc | qemu
	Status  string  `json:"status"`
	CPUPct  float64 `json:"cpu_pct"`
	MemUsed int64   `json:"mem_used"`
	MemMax  int64   `json:"mem_max"`
}

func makeClient(insecure bool) *http.Client {
	return &http.Client{
		Timeout: 12 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12, InsecureSkipVerify: insecure},
		},
	}
}

func (c Cluster) authHeader() string {
	return fmt.Sprintf("PVEAPIToken=%s=%s", strings.TrimSpace(c.TokenID), strings.TrimSpace(c.TokenSecret))
}

// ListGuests fetches all LXC/QEMU guests from /api2/json/cluster/resources?type=vm.
func ListGuests(ctx context.Context, c Cluster) ([]Guest, error) {
	u := strings.TrimRight(strings.TrimSpace(c.APIURL), "/") + "/api2/json/cluster/resources?type=vm"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", c.authHeader())
	resp, err := makeClient(c.InsecureTLS).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("pve HTTP %d: %s", resp.StatusCode, string(body))
	}
	var env struct {
		Data []struct {
			VMID   int     `json:"vmid"`
			Name   string  `json:"name"`
			Node   string  `json:"node"`
			Type   string  `json:"type"`
			Status string  `json:"status"`
			CPU    float64 `json:"cpu"`
			Mem    int64   `json:"mem"`
			MaxMem int64   `json:"maxmem"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		return nil, err
	}
	out := make([]Guest, 0, len(env.Data))
	for _, g := range env.Data {
		out = append(out, Guest{
			VMID: g.VMID, Name: g.Name, Node: g.Node, Type: g.Type,
			Status: g.Status, CPUPct: float64(int(g.CPU*1000+0.5)) / 10,
			MemUsed: g.Mem, MemMax: g.MaxMem,
		})
	}
	return out, nil
}

// GuestAction triggers start, stop, or reboot on a PVE guest.
func GuestAction(ctx context.Context, c Cluster, node, guestType string, vmid int, action string) error {
	switch action {
	case "start", "stop", "reboot":
	default:
		return fmt.Errorf("unsupported pve action: %s", action)
	}
	if guestType != "lxc" && guestType != "qemu" {
		guestType = "lxc"
	}
	u := fmt.Sprintf("%s/api2/json/nodes/%s/%s/%d/status/%s", strings.TrimRight(c.APIURL, "/"), node, guestType, vmid, action)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", c.authHeader())
	resp, err := makeClient(c.InsecureTLS).Do(req)
	if err != nil {
		return err
	}
	_ = resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("pve action HTTP %d", resp.StatusCode)
	}
	return nil
}
