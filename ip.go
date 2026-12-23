package main

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// Public IP lookup for the Overview page. The server asks ipify.org for its public IPv4 and IPv6
// address and ipwho.is (fallback ipapi.co) for the country. Results are cached for 10 minutes.

type ipInfo struct {
	IP      string `json:"ip"`
	CC      string `json:"cc,omitempty"`
	Country string `json:"country,omitempty"`
	City    string `json:"city,omitempty"`
	ISP     string `json:"isp,omitempty"`
}

var ipCache struct {
	sync.Mutex
	at     time.Time
	v4, v6 *ipInfo
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func ipClient(network string) *http.Client {
	d := &net.Dialer{Timeout: 5 * time.Second}
	return &http.Client{
		Timeout: 7 * time.Second,
		Transport: &http.Transport{DialContext: func(ctx context.Context, _, addr string) (net.Conn, error) {
			return d.DialContext(ctx, network, addr) // force IPv4 or IPv6
		}},
	}
}

func httpGetString(c *http.Client, url string) (string, error) {
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("User-Agent", "GordanManagePanel/"+Version)
	resp, err := c.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	return strings.TrimSpace(string(b)), err
}

func geoLookup(ip string, info *ipInfo) {
	c := &http.Client{Timeout: 7 * time.Second}
	var w struct {
		Success     bool   `json:"success"`
		Country     string `json:"country"`
		CountryCode string `json:"country_code"`
		City        string `json:"city"`
		Connection  struct {
			ISP string `json:"isp"`
			Org string `json:"org"`
		} `json:"connection"`
	}
	if s, err := httpGetString(c, envOr("GORDAN_GEO_URL", "https://ipwho.is/")+ip); err == nil && json.Unmarshal([]byte(s), &w) == nil && w.Success && w.CountryCode != "" {
		info.CC, info.Country, info.City = strings.ToUpper(w.CountryCode), w.Country, w.City
		info.ISP = w.Connection.ISP
		if info.ISP == "" {
			info.ISP = w.Connection.Org
		}
		return
	}
	var p struct {
		CC      string `json:"country_code"`
		Country string `json:"country_name"`
		City    string `json:"city"`
		Org     string `json:"org"`
	}
	if s, err := httpGetString(c, envOr("GORDAN_GEO2_URL", "https://ipapi.co/")+ip+"/json/"); err == nil && json.Unmarshal([]byte(s), &p) == nil && p.CC != "" {
		info.CC, info.Country, info.City, info.ISP = strings.ToUpper(p.CC), p.Country, p.City, p.Org
	}
}

func lookupFamily(network, url string, want4 bool) *ipInfo {
	var c *http.Client
	if os.Getenv("GORDAN_IP_TEST") != "" {
		c = &http.Client{Timeout: 5 * time.Second}
	} else {
		c = ipClient(network)
	}
	s, err := httpGetString(c, url)
	if err != nil {
		return nil
	}
	ip := net.ParseIP(s)
	if ip == nil || (ip.To4() != nil) != want4 {
		return nil
	}
	info := &ipInfo{IP: ip.String()}
	geoLookup(info.IP, info)
	return info
}

func (a *App) publicIP(w http.ResponseWriter, r *http.Request) {
	ipCache.Lock()
	defer ipCache.Unlock()
	age := time.Since(ipCache.at)
	if ipCache.at.IsZero() || age > 10*time.Minute || (r.URL.Query().Get("refresh") == "1" && age > 20*time.Second) {
		var wg sync.WaitGroup
		var v4, v6 *ipInfo
		wg.Add(2)
		go func() {
			defer wg.Done()
			v4 = lookupFamily("tcp4", envOr("GORDAN_IP4_URL", "https://api.ipify.org"), true)
		}()
		go func() {
			defer wg.Done()
			v6 = lookupFamily("tcp6", envOr("GORDAN_IP6_URL", "https://api6.ipify.org"), false)
		}()
		wg.Wait()
		ipCache.v4, ipCache.v6, ipCache.at = v4, v6, time.Now()
	}
	writeJSON(w, 200, map[string]any{"v4": ipCache.v4, "v6": ipCache.v6, "at": ipCache.at.Unix()})
}
