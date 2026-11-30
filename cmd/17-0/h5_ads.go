package main

import (
	"encoding/json"
	"net"
	"net/http"
	"os"
	"regexp"
	"strings"
)

var adsenseClientID = regexp.MustCompile(`^ca-pub-[0-9]{16}$`)

type h5AdsConfig struct {
	Enabled bool   `json:"h5AdsEnabled"`
	Client  string `json:"adsenseClientId,omitempty"`
	Test    bool   `json:"h5AdsTestMode,omitempty"`
}

func configuredH5Ads() h5AdsConfig {
	client, testMode := os.Getenv("ADSENSE_CLIENT_ID"), os.Getenv("H5_ADS_TEST_MODE")
	if os.Getenv("H5_ADS_ENABLED") != "true" || !adsenseClientID.MatchString(client) {
		return h5AdsConfig{}
	}
	switch testMode {
	case "", "false":
		return h5AdsConfig{Enabled: true, Client: client}
	case "true":
		if os.Getenv("RAILWAY_ENVIRONMENT_ID") == "" && os.Getenv("RAILWAY_PUBLIC_DOMAIN") == "" {
			return h5AdsConfig{Enabled: true, Client: client, Test: true}
		}
	}
	return h5AdsConfig{}
}

func (cfg h5AdsConfig) forRequest(r *http.Request) h5AdsConfig {
	if cfg.Test {
		host := r.Host
		if name, _, err := net.SplitHostPort(host); err == nil {
			host = name
		}
		ip := net.ParseIP(strings.Trim(host, "[]"))
		if host != "localhost" && (ip == nil || !ip.IsLoopback()) {
			return h5AdsConfig{}
		}
	}
	return cfg
}

func (cfg h5AdsConfig) register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/config", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(cfg.forRequest(r))
	})
}

func h5AdsPagePolicy(nonce string) string {
	// Match Google's nonce-based script loading; keep eval blocked. The home
	// page only opts into these permissions when the operator enables the SDK.
	return "default-src 'none'; script-src 'nonce-" + nonce + "' 'strict-dynamic' 'self' https://pagead2.googlesyndication.com; " +
		"style-src 'self' 'unsafe-inline' https:; connect-src 'self' https:; img-src 'self' https: data:; " +
		"frame-src https:; media-src https: blob:; font-src 'self' https: data:; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"
}
