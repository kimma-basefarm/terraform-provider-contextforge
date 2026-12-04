# Terraform/OpenTofu Provider for ContextForge

This provider manages [IBM MCP ContextForge](https://ibm.github.io/mcp-context-forge/) resources through its Admin API. It is a fork of [`nkbud/terraform-provider-contextforge`](https://github.com/nkbud/terraform-provider-contextforge), maintained by ODSE / Basefarm.

The primary additions in this fork are:

- `contextforge_sso_provider` — manage an SSO provider, including API-auth trust and provider metadata.
- `contextforge_sso_team_mapping` — map one IdP group to a ContextForge team and role.
- `contextforge_sso_provider` / `contextforge_sso_providers` data sources.
- `contextforge_team` data source for resolving team names/slugs to UUIDs.
- Provider configuration for internal CAs, bearer tokens, or break-glass email/password login.

## Requirements

- OpenTofu >= 1.6 or Terraform >= 1.5
- Go >= 1.25.5 (only for development)

## Using the provider

```hcl
terraform {
  required_providers {
    contextforge = {
      source  = "registry.opentofu.org/odse/contextforge"
      version = "~> 0.1"
    }
  }
}

provider "contextforge" {
  endpoint = "https://mcp-gw.example.com"
  token    = var.contextforge_token
}
```

The endpoint may include a path, for example `https://mcp-gw.example.com/v1`.

Authentication options:

- `token` (or `CONTEXTFORGE_TOKEN`) — admin JWT. This is the usual option.
- `email` / `password` (or `CONTEXTFORGE_EMAIL` / `CONTEXTFORGE_PASSWORD`) — log in through `POST /auth/login` and refresh on `401`.
- `ca_cert` — extra PEM roots for an internal CA.
- `insecure_skip_verify` — opt-in only; prefer `ca_cert`.

## SSO provider management

```hcl
resource "contextforge_sso_provider" "coreidp" {
  id = "coreidp"

  name              = "coreidp"
  display_name      = "CoreIDP"
  provider_type     = "oidc"
  client_id         = var.coreidp_client_id
  client_secret     = var.coreidp_client_secret
  authorization_url = "https://idp.example.com/authorize/"
  token_url         = "https://idp.example.com/token/"
  userinfo_url      = "https://idp.example.com/userinfo/"
  issuer            = "https://idp.example.com/"
  jwks_uri          = "https://idp.example.com/jwks/"

  scope             = "openid profile email"
  trusted_domains   = ["example.com"]
  auto_create_users = true

  trusted_for_api_auth = true
  api_audience         = var.contextforge_api_audience

  provider_metadata = jsonencode({
    groups_claim = "groups"
    role_mappings = {
      "platform-admins" = "platform_admin"
    }
    default_role = "viewer"
    sync_roles   = true
  })

  # `deletion_protection` defaults to true.
  # Set `adopt_existing = true` when the provider already exists in Postgres
  # (for example because it was created by SSO_GENERIC_* environment bootstrap).
}
```

Important semantics:

- `client_secret` is write-only. ContextForge never returns it. After `terraform import`, it is null unless supplied in configuration.
- `deletion_protection` defaults to `true`, so `terraform destroy` fails unless it is explicitly disabled.
- `adopt_existing = true` makes `Create` adopt a provider with the same ID instead of failing with `409`.
- `team_mapping` is intentionally managed by separate resources.

## Team mappings

```hcl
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

  provider_id = contextforge_sso_provider.coreidp.id
  group       = each.key
  team_id     = data.contextforge_team.this[each.key].id
  role        = each.value.role
}
```

The mapping resource performs a serialized read-modify-write of the provider's
`team_mapping` object. It preserves other mappings and unknown fields (for example
a future `conditions` object). Concurrent mappings for the same provider are
serialized by an in-process mutex.

Import a mapping with:

```sh
terraform import 'contextforge_sso_team_mapping.this["platform-engineers"]' coreidp/platform-engineers
```

## Migrating an env-bootstrapped provider

ContextForge's `sso_bootstrap` re-applies `SSO_GENERIC_*` values on every gateway
startup. To let Terraform own the provider:

1. Import or adopt the existing provider.
2. Apply the Terraform configuration so the desired state is stored.
3. Remove the `SSO_GENERIC_*` variables for that provider.
4. Restart the gateway.
5. Run `terraform plan` and confirm no drift.

Keep the global settings that are still required:

- `SSO_ENABLED=true`
- `SSO_PRESERVE_ADMIN_AUTH=true` (for break-glass local admin login)
- `SSO_API_TOKEN_AUTH_ENABLED=true` (if accepting external IdP bearer tokens)
- `AUTH_ENCRYPTION_SECRET` unchanged (otherwise stored client secrets cannot be decrypted)
- `SSO_AUTO_DISABLE_UNCONFIGURED_PROVIDERS` unset or `false`

## Crossplane / provider-opentofu

See [`CROSSPLANE.md`](CROSSPLANE.md) for the mirror layout and `ProviderConfig`/`.tofurc` setup.

## Development

```sh
make build
make test
TF_ACC=1 make testacc
make generate
```

`make generate` runs `terraform fmt` and `tfplugindocs`.
Set `TF_ACC_TERRAFORM_PATH` to a Terraform binary if it is not on `PATH`.

## License

MPL-2.0. This repository is a fork of the MPL-2.0 licensed
[`nkbud/terraform-provider-contextforge`](https://github.com/nkbud/terraform-provider-contextforge);
original copyright notices are retained.
