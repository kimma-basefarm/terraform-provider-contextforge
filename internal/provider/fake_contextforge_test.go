// Copyright IBM Corp. 2021, 2025
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
)

type fakeContextForge struct {
	mu       sync.Mutex
	provider map[string]interface{}
}

func newFakeContextForge() *fakeContextForge {
	return &fakeContextForge{}
}

func (f *fakeContextForge) server() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(f.handle))
}

func (f *fakeContextForge) handle(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()

	const providerPath = "/auth/sso/admin/providers"
	const providerIDPath = "/auth/sso/admin/providers/coreidp"

	switch {
	case r.URL.Path == providerPath && r.Method == http.MethodPost:
		var payload map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		f.provider = payload
		f.applyDefaults()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"id":            "coreidp",
			"name":          f.provider["name"],
			"display_name":  f.provider["display_name"],
			"provider_type": f.provider["provider_type"],
			"is_enabled":    f.provider["is_enabled"],
		})
	case r.URL.Path == providerPath && r.Method == http.MethodGet:
		w.Header().Set("Content-Type", "application/json")
		if f.provider == nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(f.provider)
	case r.URL.Path == providerIDPath && r.Method == http.MethodGet:
		w.Header().Set("Content-Type", "application/json")
		if f.provider == nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(f.provider)
	case r.URL.Path == providerIDPath && r.Method == http.MethodPut:
		var payload map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if f.provider == nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		for k, v := range payload {
			f.provider[k] = v
		}
		f.applyDefaults()
		w.WriteHeader(http.StatusOK)
	case r.URL.Path == providerIDPath && r.Method == http.MethodDelete:
		f.provider = nil
		w.WriteHeader(http.StatusOK)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (f *fakeContextForge) applyDefaults() {
	if f.provider == nil {
		return
	}
	defaults := map[string]interface{}{
		"id":                   "coreidp",
		"name":                 "coreidp",
		"display_name":         "CoreIDP",
		"provider_type":        "oidc",
		"client_id":            "client",
		"authorization_url":    "https://idp.example.com/auth",
		"token_url":            "https://idp.example.com/token",
		"userinfo_url":         "https://idp.example.com/userinfo",
		"issuer":               "https://idp.example.com/",
		"jwks_uri":             "https://idp.example.com/jwks",
		"scope":                "openid profile email",
		"trusted_domains":      []interface{}{"example.com"},
		"auto_create_users":    true,
		"trusted_for_api_auth": false,
		"is_enabled":           true,
		"team_mapping":         map[string]interface{}{},
		"provider_metadata":    map[string]interface{}{},
		"created_at":           "2025-01-01T00:00:00Z",
		"updated_at":           "2025-01-01T00:00:00Z",
	}
	for k, v := range defaults {
		if _, ok := f.provider[k]; !ok || f.provider[k] == nil {
			f.provider[k] = v
		}
	}
}
