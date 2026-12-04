# Copyright IBM Corp. 2021, 2025
# SPDX-License-Identifier: MPL-2.0

locals {
  team_mappings = {
    "platform-engineers" = { team = "platform-engineers", role = "member" }
    "mcp-admins"         = { team = "mcp-admins", role = "owner" }
  }
}

data "contextforge_team" "this" {
  for_each = local.team_mappings
  name     = each.value.team
}

resource "contextforge_sso_team_mapping" "this" {
  for_each = local.team_mappings

  provider_id = "coreidp"
  group       = each.key
  team_id     = data.contextforge_team.this[each.key].id
  role        = each.value.role
}
