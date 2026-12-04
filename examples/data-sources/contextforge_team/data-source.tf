# Copyright IBM Corp. 2021, 2025
# SPDX-License-Identifier: MPL-2.0

data "contextforge_team" "platform_engineers" {
  name = "platform-engineers"
}

output "platform_engineers_team_id" {
  value = data.contextforge_team.platform_engineers.id
}
