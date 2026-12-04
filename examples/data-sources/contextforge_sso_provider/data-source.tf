# Copyright IBM Corp. 2021, 2025
# SPDX-License-Identifier: MPL-2.0

data "contextforge_sso_provider" "coreidp" {
  id = "coreidp"
}

output "coreidp_team_mapping" {
  value = data.contextforge_sso_provider.coreidp.team_mapping
}
