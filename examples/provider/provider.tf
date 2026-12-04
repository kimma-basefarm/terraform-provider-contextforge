# Copyright IBM Corp. 2021, 2025
# SPDX-License-Identifier: MPL-2.0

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

  # A bearer token is the usual option. It can also be supplied through
  # CONTEXTFORGE_TOKEN.
  token = var.contextforge_token

  # Alternatively, log in with the break-glass local administrator:
  # email    = var.contextforge_email
  # password = var.contextforge_password

  # For an in-cluster service certificate issued by an internal CA:
  # ca_cert = file("${path.module}/ca.crt")
}
