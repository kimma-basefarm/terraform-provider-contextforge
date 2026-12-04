// Copyright IBM Corp. 2021, 2025
// SPDX-License-Identifier: MPL-2.0

package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestListSSOProviders(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/auth/sso/admin/providers" {
			t.Errorf("expected path /auth/sso/admin/providers, got %s", r.URL.Path)
		}
		if r.Method != http.MethodGet {
			t.Errorf("expected GET, got %s", r.Method)
		}
		if r.Header.Get("Authorization") != "Bearer test-token" {
			t.Errorf("expected bearer token, got %q", r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode([]SSOProviderSummary{
			{ID: "coreidp", Name: "coreidp", DisplayName: "CoreIDP", ProviderType: "oidc", IsEnabled: true, AutoCreateUsers: true},
		})
	}))
	defer server.Close()

	c := NewClient(server.URL, "test-token")
	providers, err := c.ListSSOProviders(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(providers) != 1 || providers[0].ID != "coreidp" {
		t.Fatalf("unexpected providers: %+v", providers)
	}
}

func TestGetSSOProviderFull(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/auth/sso/admin/providers/coreidp" {
			t.Errorf("expected provider path, got %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id":"coreidp","name":"coreidp","display_name":"CoreIDP","provider_type":"oidc",
			"client_id":"client","authorization_url":"https://idp/auth","token_url":"https://idp/token",
			"userinfo_url":"https://idp/userinfo","issuer":"https://idp/","jwks_uri":"https://idp/jwks",
			"scope":"openid profile email","trusted_domains":["example.com"],
			"auto_create_users":true,"trusted_for_api_auth":true,"api_audience":"contextforge",
			"team_mapping":{"platform-engineers":{"team_id":"team-1","role":"member"},"legacy":"team-2"},
			"provider_metadata":{"groups_claim":"groups","role_mappings":{"admins":"platform_admin"}},
			"is_enabled":true,"created_at":"2025-01-01T00:00:00Z","updated_at":"2025-01-02T00:00:00Z"
		}`))
	}))
	defer server.Close()

	c := NewClient(server.URL, "test-token")
	provider, err := c.GetSSOProvider(context.Background(), "coreidp")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if provider == nil {
		t.Fatal("expected provider, got nil")
	}
	if provider.APIAudience == nil || *provider.APIAudience != "contextforge" {
		t.Fatalf("unexpected audience: %+v", provider.APIAudience)
	}
	if len(provider.TeamMapping) != 2 {
		t.Fatalf("expected 2 mappings, got %d", len(provider.TeamMapping))
	}
	var entry struct {
		TeamID string `json:"team_id"`
		Role   string `json:"role"`
	}
	if err := json.Unmarshal(provider.TeamMapping["platform-engineers"], &entry); err != nil {
		t.Fatalf("unable to decode mapping: %v", err)
	}
	if entry.TeamID != "team-1" || entry.Role != "member" {
		t.Fatalf("unexpected mapping: %+v", entry)
	}
}

func TestGetSSOProviderNotFound(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	c := NewClient(server.URL, "test-token")
	provider, err := c.GetSSOProvider(context.Background(), "missing")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if provider != nil {
		t.Fatalf("expected nil provider, got %+v", provider)
	}
}

func TestCreateSSOProvider(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/auth/sso/admin/providers" && r.Method == http.MethodPost:
			var payload map[string]interface{}
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Errorf("unable to decode create payload: %v", err)
			}
			if payload["id"] != "coreidp" {
				t.Errorf("expected id coreidp, got %v", payload["id"])
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"coreidp","name":"coreidp","display_name":"CoreIDP","provider_type":"oidc","is_enabled":true}`))
		case r.URL.Path == "/auth/sso/admin/providers/coreidp" && r.Method == http.MethodGet:
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"coreidp","name":"coreidp","display_name":"CoreIDP","provider_type":"oidc","client_id":"client","authorization_url":"https://idp/auth","token_url":"https://idp/token","userinfo_url":"https://idp/userinfo","scope":"openid profile email","team_mapping":{},"provider_metadata":{},"is_enabled":true}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	c := NewClient(server.URL, "test-token")
	provider, err := c.CreateSSOProvider(context.Background(), map[string]interface{}{
		"id":            "coreidp",
		"name":          "coreidp",
		"display_name":  "CoreIDP",
		"provider_type": "oidc",
		"client_id":     "client",
		"client_secret": "secret",
		"scope":         "openid profile email",
		"is_enabled":    true,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if provider == nil || provider.ID != "coreidp" {
		t.Fatalf("unexpected provider: %+v", provider)
	}
}

func TestUpdateSSOProvider(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || r.URL.Path != "/auth/sso/admin/providers/coreidp" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		var payload map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("unable to decode update payload: %v", err)
		}
		if payload["trusted_for_api_auth"] != true {
			t.Errorf("expected trusted_for_api_auth true, got %v", payload["trusted_for_api_auth"])
		}
		if payload["api_audience"] != "contextforge" {
			t.Errorf("expected api_audience contextforge, got %v", payload["api_audience"])
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	c := NewClient(server.URL, "test-token")
	if err := c.UpdateSSOProvider(context.Background(), "coreidp", map[string]interface{}{
		"trusted_for_api_auth": true,
		"api_audience":         "contextforge",
	}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestDeleteSSOProvider(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != "/auth/sso/admin/providers/coreidp" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	c := NewClient(server.URL, "test-token")
	if err := c.DeleteSSOProvider(context.Background(), "coreidp"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestSSOProviderVersionedBaseURL(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/auth/sso/admin/providers" {
			t.Errorf("expected versioned path, got %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[]`))
	}))
	defer server.Close()

	c := NewClient(server.URL+"/v1", "test-token")
	if _, err := c.ListSSOProviders(context.Background()); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestSSOProviderLoginOnUnauthorized(t *testing.T) {
	var loginCalls int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/auth/login":
			atomic.AddInt32(&loginCalls, 1)
			if r.Method != http.MethodPost {
				t.Errorf("expected POST login, got %s", r.Method)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"access_token":"fresh-token"}`))
		case "/auth/sso/admin/providers":
			if r.Header.Get("Authorization") != "Bearer fresh-token" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`[]`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	c, err := NewClientWithConfig(Config{
		BaseURL:     server.URL,
		BearerToken: "expired-token",
		Email:       "admin@example.com",
		Password:    "password",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, err := c.ListSSOProviders(context.Background()); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if atomic.LoadInt32(&loginCalls) != 1 {
		t.Fatalf("expected 1 login call, got %d", loginCalls)
	}
}

func TestSSOProviderRetriesRateLimit(t *testing.T) {
	var calls int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&calls, 1) == 1 {
			http.Error(w, "rate limited", http.StatusTooManyRequests)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[]`))
	}))
	defer server.Close()

	c := NewClient(server.URL, "test-token")
	if _, err := c.ListSSOProviders(context.Background()); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := atomic.LoadInt32(&calls); got != 2 {
		t.Fatalf("expected 2 attempts, got %d", got)
	}
}
