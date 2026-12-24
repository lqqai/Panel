package api

import (
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"panel/internal/auth"
	"panel/internal/server/proxyhttp"
)

//go:embed data/zstatic_nodes.json
var bundledZstaticNodes []byte

const (
	zstaticCatalogURL = "https://www.zstaticcdn.com/api/v1/DescribeAllNodes"
	zstaticCacheTTL   = 30 * time.Minute
)

type ZstaticProvinceNode struct {
	Province string            `json:"province"`
	Carriers map[string]string `json:"carriers"`
}

type ZstaticCityNode struct {
	City     string `json:"city"`
	Province string `json:"province"`
	Carrier  string `json:"carrier"`
	Endpoint string `json:"endpoint"`
}

type ZstaticCatalog struct {
	UpdatedAt     string                `json:"updated_at"`
	Source        string                `json:"source"`
	ProvinceNodes []ZstaticProvinceNode `json:"province_nodes"`
	CityNodes     []ZstaticCityNode     `json:"city_nodes"`
}

type zstaticRawPayload struct {
	UpdatedAt     string                `json:"UpdatedAt"`
	ProvinceNodes []ZstaticProvinceNode `json:"ProvinceNodes"`
	CityNodes     []ZstaticCityNode     `json:"CityNodes"`
}

var (
	zstaticCacheMu  sync.RWMutex
	zstaticCacheVal ZstaticCatalog
	zstaticCacheAt  time.Time
)

func isValidZstaticCarrier(c string) bool {
	return c == "telecom" || c == "unicom" || c == "mobile"
}

func parseZstaticRaw(raw []byte, source string) (ZstaticCatalog, error) {
	var p zstaticRawPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return ZstaticCatalog{}, err
	}
	provs := make([]ZstaticProvinceNode, 0, len(p.ProvinceNodes))
	for _, pn := range p.ProvinceNodes {
		name := strings.TrimSpace(pn.Province)
		if name == "" || len(pn.Carriers) == 0 {
			continue
		}
		clean := make(map[string]string, len(pn.Carriers))
		for k, v := range pn.Carriers {
			ck := strings.ToLower(strings.TrimSpace(k))
			cv := strings.TrimSpace(v)
			if isValidZstaticCarrier(ck) && cv != "" {
				clean[ck] = cv
			}
		}
		if len(clean) > 0 {
			provs = append(provs, ZstaticProvinceNode{Province: name, Carriers: clean})
		}
	}
	cities := make([]ZstaticCityNode, 0, len(p.CityNodes))
	for _, cn := range p.CityNodes {
		city := strings.TrimSpace(cn.City)
		prov := strings.TrimSpace(cn.Province)
		car := strings.ToLower(strings.TrimSpace(cn.Carrier))
		ep := strings.TrimSpace(cn.Endpoint)
		if city == "" || prov == "" || !isValidZstaticCarrier(car) || ep == "" {
			continue
		}
		cities = append(cities, ZstaticCityNode{
			City:     city,
			Province: prov,
			Carrier:  car,
			Endpoint: ep,
		})
	}
	if len(provs) == 0 && len(cities) == 0 {
		return ZstaticCatalog{}, errors.New("empty zstatic node catalog")
	}
	return ZstaticCatalog{
		UpdatedAt:     strings.TrimSpace(p.UpdatedAt),
		Source:        source,
		ProvinceNodes: provs,
		CityNodes:     cities,
	}, nil
}

func (s *Server) getZstaticCatalog(r *http.Request, forceRefresh bool) ZstaticCatalog {
	if !forceRefresh {
		zstaticCacheMu.RLock()
		if len(zstaticCacheVal.ProvinceNodes) > 0 && time.Since(zstaticCacheAt) < zstaticCacheTTL {
			out := zstaticCacheVal
			out.Source = "cache"
			zstaticCacheMu.RUnlock()
			return out
		}
		zstaticCacheMu.RUnlock()
	}

	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, zstaticCatalogURL, nil)
	if err == nil {
		resp, doErr := proxyhttp.SafeClient(s.st, 10*time.Second).Do(req)
		if doErr == nil {
			body, rerr := io.ReadAll(io.LimitReader(resp.Body, 512<<10))
			_ = resp.Body.Close()
			if rerr == nil && resp.StatusCode == http.StatusOK {
				if parsed, perr := parseZstaticRaw(body, "live"); perr == nil {
					zstaticCacheMu.Lock()
					zstaticCacheVal = parsed
					zstaticCacheAt = time.Now()
					zstaticCacheMu.Unlock()
					return parsed
				}
			}
		}
	}

	zstaticCacheMu.RLock()
	if len(zstaticCacheVal.ProvinceNodes) > 0 {
		out := zstaticCacheVal
		out.Source = "cache"
		zstaticCacheMu.RUnlock()
		return out
	}
	zstaticCacheMu.RUnlock()

	if fallback, perr := parseZstaticRaw(bundledZstaticNodes, "bundled"); perr == nil {
		return fallback
	}
	return ZstaticCatalog{
		Source:        "bundled",
		ProvinceNodes: []ZstaticProvinceNode{},
		CityNodes:     []ZstaticCityNode{},
	}
}

func (s *Server) handleListZstaticNodes(w http.ResponseWriter, r *http.Request) {
	refresh := r.URL.Query().Get("refresh") == "1" || r.URL.Query().Get("refresh") == "true"
	cat := s.getZstaticCatalog(r, refresh)
	auth.WriteJSON(w, 200, 0, cat, "ok")
}
