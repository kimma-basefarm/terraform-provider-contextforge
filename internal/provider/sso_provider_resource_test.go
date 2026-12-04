// Copyright IBM Corp. 2021, 2025
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccSSOProviderResource(t *testing.T) {
	fake := newFakeContextForge()
	server := fake.server()
	defer server.Close()

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: map[string]func() (tfprotov6.ProviderServer, error){
			"contextforge": providerserver.NewProtocol6WithError(New("test")()),
		},
		Steps: []resource.TestStep{
			{
				Config: testAccSSOProviderConfig(server.URL, true),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("contextforge_sso_provider.coreidp", "id", "coreidp"),
					resource.TestCheckResourceAttr("contextforge_sso_provider.coreidp", "name", "coreidp"),
					resource.TestCheckResourceAttr("contextforge_sso_provider.coreidp", "trusted_for_api_auth", "true"),
					resource.TestCheckResourceAttr("contextforge_sso_provider.coreidp", "api_audience", "contextforge"),
				),
			},
			{
				ResourceName:            "contextforge_sso_provider.coreidp",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"client_secret", "deletion_protection", "adopt_existing"},
			},
		},
	})
}

func TestAccSSOProviderResourceAdoptExisting(t *testing.T) {
	fake := newFakeContextForge()
	fake.provider = map[string]interface{}{
		"id":                "coreidp",
		"name":              "coreidp",
		"display_name":      "CoreIDP",
		"provider_type":     "oidc",
		"client_id":         "client",
		"authorization_url": "https://idp.example.com/auth",
		"token_url":         "https://idp.example.com/token",
		"userinfo_url":      "https://idp.example.com/userinfo",
	}
	fake.applyDefaults()
	server := fake.server()
	defer server.Close()

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: map[string]func() (tfprotov6.ProviderServer, error){
			"contextforge": providerserver.NewProtocol6WithError(New("test")()),
		},
		Steps: []resource.TestStep{
			{
				Config: testAccSSOProviderConfig(server.URL, true),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("contextforge_sso_provider.coreidp", "trusted_for_api_auth", "true"),
				),
			},
		},
	})
}

func TestAccSSOProviderResourceExistingWithoutAdopt(t *testing.T) {
	fake := newFakeContextForge()
	fake.provider = map[string]interface{}{
		"id":                "coreidp",
		"name":              "coreidp",
		"display_name":      "CoreIDP",
		"provider_type":     "oidc",
		"client_id":         "client",
		"authorization_url": "https://idp.example.com/auth",
		"token_url":         "https://idp.example.com/token",
		"userinfo_url":      "https://idp.example.com/userinfo",
	}
	fake.applyDefaults()
	server := fake.server()
	defer server.Close()

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: map[string]func() (tfprotov6.ProviderServer, error){
			"contextforge": providerserver.NewProtocol6WithError(New("test")()),
		},
		Steps: []resource.TestStep{
			{
				Config:      testAccSSOProviderConfig(server.URL, false),
				ExpectError: regexp.MustCompile(`already exists`),
			},
		},
	})
}

func testAccSSOProviderConfig(endpoint string, adopt bool) string {
	return fmt.Sprintf(`
provider "contextforge" {
  endpoint     = %[1]q
  bearer_token = "test"
}

resource "contextforge_sso_provider" "coreidp" {
  id                  = "coreidp"
  name                = "coreidp"
  display_name        = "CoreIDP"
  provider_type       = "oidc"
  client_id           = "client"
  client_secret       = "secret"
  authorization_url   = "https://idp.example.com/auth"
  token_url           = "https://idp.example.com/token"
  userinfo_url        = "https://idp.example.com/userinfo"
  issuer              = "https://idp.example.com/"
  jwks_uri            = "https://idp.example.com/jwks"
  scope               = "openid profile email"
  trusted_domains     = ["example.com"]
  auto_create_users   = true
  trusted_for_api_auth = true
  api_audience        = "contextforge"
  is_enabled          = true
  adopt_existing      = %[2]t
  deletion_protection = false

  provider_metadata = jsonencode({
    groups_claim = "groups"
    role_mappings = {
      "admins" = "platform_admin"
    }
    default_role = "viewer"
    sync_roles   = true
  })
}
`, endpoint, adopt)
}
