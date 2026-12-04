# Copyright IBM Corp. 2021, 2025
# SPDX-License-Identifier: MPL-2.0

data "contextforge_sso_providers" "all" {
  enabled_only = true
}

output "provider_ids" {
  value = [for provider in data.contextforge_sso_providers.all.providers : provider.id]
}
