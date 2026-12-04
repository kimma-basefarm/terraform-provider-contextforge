// Copyright IBM Corp. 2021, 2025
// SPDX-License-Identifier: MPL-2.0

package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
)

// SSOProviderSummary is the summary returned by the admin list endpoint.
// It intentionally does not include team_mapping or provider_metadata; use
// GetSSOProvider for the full record.
type SSOProviderSummary struct {
	ID                string   `json:"id"`
	Name              string   `json:"name"`
	DisplayName       string   `json:"display_name"`
	ProviderType      string   `json:"provider_type"`
	IsEnabled         bool     `json:"is_enabled"`
	TrustedDomains    []string `json:"trusted_domains"`
	AutoCreateUsers   bool     `json:"auto_create_users"`
	TrustedForAPIAuth bool     `json:"trusted_for_api_auth"`
	APIAudience       *string  `json:"api_audience"`
	CreatedAt         string   `json:"created_at"`
	UpdatedAt         string   `json:"updated_at"`
}

// SSOProvider is the full provider detail returned by the admin detail endpoint.
type SSOProvider struct {
	ID                string                     `json:"id"`
	Name              string                     `json:"name"`
	DisplayName       string                     `json:"display_name"`
	ProviderType      string                     `json:"provider_type"`
	ClientID          string                     `json:"client_id"`
	AuthorizationURL  string                     `json:"authorization_url"`
	TokenURL          string                     `json:"token_url"`
	UserinfoURL       string                     `json:"userinfo_url"`
	Issuer            *string                    `json:"issuer"`
	JWKSURI           *string                    `json:"jwks_uri"`
	CACertificate     *string                    `json:"ca_certificate"`
	Scope             string                     `json:"scope"`
	TrustedDomains    []string                   `json:"trusted_domains"`
	AutoCreateUsers   bool                       `json:"auto_create_users"`
	TrustedForAPIAuth bool                       `json:"trusted_for_api_auth"`
	APIAudience       *string                    `json:"api_audience"`
	TeamMapping       map[string]json.RawMessage `json:"team_mapping"`
	ProviderMetadata  json.RawMessage            `json:"provider_metadata"`
	IsEnabled         bool                       `json:"is_enabled"`
	CreatedAt         string                     `json:"created_at"`
	UpdatedAt         string                     `json:"updated_at"`
}

// ListSSOProviders returns every configured provider, including disabled ones.
func (c *Client) ListSSOProviders(ctx context.Context) ([]SSOProviderSummary, error) {
	body, statusCode, err := c.doRequest(ctx, http.MethodGet, "auth/sso/admin/providers", nil)
	if err != nil {
		return nil, err
	}
	if statusCode != http.StatusOK {
		return nil, newAPIError(statusCode, body)
	}

	var providers []SSOProviderSummary
	if err := json.Unmarshal(body, &providers); err != nil {
		return nil, fmt.Errorf("decoding SSO providers response: %w", err)
	}
	return providers, nil
}

// GetSSOProvider returns a provider by ID, or nil when it does not exist.
func (c *Client) GetSSOProvider(ctx context.Context, providerID string) (*SSOProvider, error) {
	path := fmt.Sprintf("auth/sso/admin/providers/%s", url.PathEscape(providerID))
	body, statusCode, err := c.doRequest(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}
	if statusCode == http.StatusNotFound {
		return nil, nil
	}
	if statusCode != http.StatusOK {
		return nil, newAPIError(statusCode, body)
	}

	var provider SSOProvider
	if err := json.Unmarshal(body, &provider); err != nil {
		return nil, fmt.Errorf("decoding SSO provider response: %w", err)
	}
	if provider.TeamMapping == nil {
		provider.TeamMapping = map[string]json.RawMessage{}
	}
	if len(provider.ProviderMetadata) == 0 || string(provider.ProviderMetadata) == "null" {
		provider.ProviderMetadata = json.RawMessage("{}")
	}
	return &provider, nil
}

// CreateSSOProvider creates a provider and returns its full detail.
func (c *Client) CreateSSOProvider(ctx context.Context, payload map[string]interface{}) (*SSOProvider, error) {
	body, statusCode, err := c.doRequest(ctx, http.MethodPost, "auth/sso/admin/providers", payload)
	if err != nil {
		return nil, err
	}
	if statusCode != http.StatusOK && statusCode != http.StatusCreated {
		return nil, newAPIError(statusCode, body)
	}

	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(body, &created); err != nil {
		return nil, fmt.Errorf("decoding create SSO provider response: %w", err)
	}
	providerID, _ := payload["id"].(string)
	if created.ID != "" {
		providerID = created.ID
	}
	if providerID == "" {
		return nil, fmt.Errorf("create SSO provider response did not include an id")
	}
	return c.GetSSOProvider(ctx, providerID)
}

// UpdateSSOProvider applies a partial update. The ContextForge API ignores
// null values, so callers must use empty strings/arrays/objects to clear fields.
func (c *Client) UpdateSSOProvider(ctx context.Context, providerID string, payload map[string]interface{}) error {
	path := fmt.Sprintf("auth/sso/admin/providers/%s", url.PathEscape(providerID))
	body, statusCode, err := c.doRequest(ctx, http.MethodPut, path, payload)
	if err != nil {
		return err
	}
	if statusCode != http.StatusOK {
		return newAPIError(statusCode, body)
	}
	return nil
}

// DeleteSSOProvider deletes a provider. A missing provider is treated as success.
func (c *Client) DeleteSSOProvider(ctx context.Context, providerID string) error {
	path := fmt.Sprintf("auth/sso/admin/providers/%s", url.PathEscape(providerID))
	body, statusCode, err := c.doRequest(ctx, http.MethodDelete, path, nil)
	if err != nil {
		return err
	}
	if statusCode == http.StatusNotFound {
		return nil
	}
	if statusCode != http.StatusOK && statusCode != http.StatusNoContent {
		return newAPIError(statusCode, body)
	}
	return nil
}
