# Copyright IBM Corp. 2021, 2025
# SPDX-License-Identifier: MPL-2.0

# Adopt an existing environment-bootstrapped provider (for example coreidp).
resource "contextforge_sso_provider" "coreidp" {
  id = "coreidp"

  name              = "coreidp"
  display_name      = "CoreIDP"
  provider_type     = "oidc"
  client_id         = var.coreidp_client_id
  client_secret     = var.coreidp_client_secret
  authorization_url = "https://core-auth-admin.example.com/application/o/authorize/"
  token_url         = "https://core-auth-admin.example.com/application/o/token/"
  userinfo_url      = "https://core-auth-admin.example.com/application/o/userinfo/"
  issuer            = "https://core-auth-admin.example.com/application/o/contextforge/"
  jwks_uri          = "https://core-auth-admin.example.com/application/o/contextforge/jwks/"

  scope             = "openid profile email"
  trusted_domains   = ["example.com"]
  auto_create_users = true

  trusted_for_api_auth = true
  api_audience         = var.coreidp_api_audience

  provider_metadata = jsonencode({
    groups_claim = "groups"
    role_mappings = {
      "platform-admins" = "platform_admin"
    }
    default_role = "viewer"
    sync_roles   = true
  })

  # Import the existing row instead of creating a duplicate:
  #   terraform import contextforge_sso_provider.coreidp coreidp
  #
  # Or let Create adopt it automatically:
  adopt_existing = true

  # Protect the provider from accidental `terraform destroy`.
  deletion_protection = true
}
