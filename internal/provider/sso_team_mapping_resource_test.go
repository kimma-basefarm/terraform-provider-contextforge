// Copyright IBM Corp. 2021, 2025
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"encoding/json"
	"fmt"
	"sort"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestAccSSOTeamMappingConcurrent(t *testing.T) {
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

	mappings := map[string]string{
		"platform-engineers": "team-1",
		"mcp-admins":         "team-2",
		"observability":      "team-3",
		"data-platform":      "team-4",
		"security":           "team-5",
		"network":            "team-6",
		"storage":            "team-7",
		"compute":            "team-8",
		"ml-platform":        "team-9",
		"support":            "team-10",
	}
	checkMappings := func(_ *terraform.State) error {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		rawMapping, ok := fake.provider["team_mapping"].(map[string]interface{})
		if !ok {
			return fmt.Errorf("team_mapping has unexpected type %T", fake.provider["team_mapping"])
		}
		if len(rawMapping) != len(mappings) {
			return fmt.Errorf("expected %d mappings, got %d: %#v", len(mappings), len(rawMapping), rawMapping)
		}
		for group, teamID := range mappings {
			value, ok := rawMapping[group].(map[string]interface{})
			if !ok {
				return fmt.Errorf("mapping %q has unexpected type %T", group, rawMapping[group])
			}
			if value["team_id"] != teamID {
				return fmt.Errorf("mapping %q: expected team %q, got %#v", group, teamID, value["team_id"])
			}
			if value["role"] != "member" {
				return fmt.Errorf("mapping %q: expected member role, got %#v", group, value["role"])
			}
		}
		return nil
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: map[string]func() (tfprotov6.ProviderServer, error){
			"contextforge": providerserver.NewProtocol6WithError(New("test")()),
		},
		Steps: []resource.TestStep{
			{
				Config: testAccSSOTeamMappingsConfig(server.URL, mappings),
				Check:  checkMappings,
			},
		},
	})
}

func testAccSSOTeamMappingsConfig(endpoint string, mappings map[string]string) string {
	groups := make([]string, 0, len(mappings))
	for group := range mappings {
		groups = append(groups, group)
	}
	sort.Strings(groups)

	entries := ""
	for i, group := range groups {
		entries += fmt.Sprintf(`
resource "contextforge_sso_team_mapping" "m%d" {
  provider_id = "coreidp"
  group       = %q
  team_id     = %q
}
`, i, group, mappings[group])
	}
	return fmt.Sprintf(`
provider "contextforge" {
  endpoint     = %[1]q
  bearer_token = "test"
}
%[2]s
`, endpoint, entries)
}

func TestEncodeTeamMappingValuePreservesExtraKeys(t *testing.T) {
	existing := json.RawMessage(`{"team_id":"old","role":"member","conditions":{"email_domain":"example.com"}}`)
	encoded, err := encodeTeamMappingValue(existing, "new-team", "owner")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &fields); err != nil {
		t.Fatalf("unable to decode encoded mapping: %v", err)
	}
	if string(fields["team_id"]) != `"new-team"` {
		t.Errorf("expected new team id, got %s", fields["team_id"])
	}
	if string(fields["role"]) != `"owner"` {
		t.Errorf("expected owner role, got %s", fields["role"])
	}
	if _, ok := fields["conditions"]; !ok {
		t.Errorf("expected conditions to be preserved, got %s", encoded)
	}
}

func TestDecodeTeamMappingLegacy(t *testing.T) {
	teamID, role := decodeTeamMapping(json.RawMessage(`"team-legacy"`))
	if teamID != "team-legacy" || role != "member" {
		t.Fatalf("unexpected legacy mapping: %q %q", teamID, role)
	}
}
