# Using this provider with Crossplane / provider-opentofu

This provider is not published on a public registry yet. `provider-opentofu` runs
the `tofu` binary inside its controller pod, so the provider must be available
through one of OpenTofu's installation methods:

- a network mirror served over HTTPS, or
- a filesystem mirror mounted into the controller pod, or
- the public OpenTofu Registry after the provider is accepted there.

The provider source address is:

```hcl
source = "registry.opentofu.org/odse/contextforge"
```

## Build the release artifacts

```sh
VERSION=0.2.0
for target in linux_amd64 linux_arm64 darwin_amd64 darwin_arm64; do
  os=${target%_*}
  arch=${target#*_}
  mkdir -p "dist/${target}"
  GOOS="$os" GOARCH="$arch" CGO_ENABLED=0 \
    go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" \
    -o "dist/${target}/terraform-provider-contextforge_v${VERSION}" .
done
```

The unpacked filesystem-mirror layout is:

```text
dist/mirror/registry.opentofu.org/odse/contextforge/0.2.0/<target>/terraform-provider-contextforge_v0.2.0
```

The `dist/` directory is already ignored by git. The release zips and
`SHA256SUMS` are also produced there for an internal artifact store or GitHub
release.

## Option A: filesystem mirror in the controller pod

Mount the unpacked mirror into the `provider-opentofu` controller at an absolute
path such as `/plugins` using a Crossplane `DeploymentRuntimeConfig`. Then use:

```hcl
provider_installation {
  filesystem_mirror {
    path    = "/plugins"
    include = ["registry.opentofu.org/odse/contextforge"]
  }

  direct {
    exclude = ["registry.opentofu.org/odse/contextforge"]
  }
}
```

Store that file as a `.tofurc` credential in the `ProviderConfig`:

```yaml
apiVersion: opentofu.upbound.io/v1beta1
kind: ProviderConfig
metadata:
  name: default
spec:
  credentials:
    - filename: .tofurc
      source: Secret
      secretRef:
        namespace: crossplane-system
        name: contextforge-tofurc
        key: .tofurc
```

The volume must be mounted at the same absolute path in the pod that runs `tofu`.
The tarball `dist/contextforge-provider-mirror-0.2.0.tar.gz` contains this
unpacked filesystem-mirror layout.

## Option B: network mirror

A network mirror is also possible, and this repository's build produces that
layout for you:

```text
dist/network-mirror/registry.opentofu.org/odse/contextforge/index.json
dist/network-mirror/registry.opentofu.org/odse/contextforge/0.2.0.json
dist/network-mirror/registry.opentofu.org/odse/contextforge/terraform-provider-contextforge_0.2.0_*.zip
```

Upload the contents of `dist/network-mirror/` to an HTTPS nginx/static server,
preserving the `registry.opentofu.org/...` paths. The tarball
`dist/contextforge-provider-network-mirror-0.2.0.tar.gz` contains the same tree.
Then configure:

```hcl
provider_installation {
  network_mirror {
    url     = "https://providers.example.internal/"
    include = ["registry.opentofu.org/odse/contextforge"]
  }

  direct {
    exclude = ["registry.opentofu.org/odse/contextforge"]
  }
}
```

Do not point `network_mirror` at the unpacked filesystem directory; it will not
be understood as a network mirror.

## Option C: publish to the OpenTofu Registry

Publishing is not done by pushing code to the OpenTofu Registry repository. The
provider stays in its GitHub repository; the registry reads GitHub releases.

Prerequisites:

- The repository must be public and named `terraform-provider-<name>`.
- The OpenTofu registry namespace is derived from the GitHub owner. To publish as
  `odse/contextforge`, the repository must live under a GitHub organization named
  `odse`. The current fork is under `kimma-basefarm`; publishing from there would
  produce `kimma-basefarm/contextforge` unless the repository is moved or a
  different source address is used.
- Create a GitHub release with a semantic version tag such as `v0.2.0`.
- Attach provider zips, `SHA256SUMS`, and the registry manifest.
- GPG-sign `SHA256SUMS` for integrity. The existing release workflow expects the
  `GPG_PRIVATE_KEY` and `PASSPHRASE` GitHub secrets.

Then:

1. In `github.com/opentofu/registry`, use the **Submit new Provider** issue form
   with the repository name.
2. After the provider is accepted, use **Submit new Provider Signing Key** with
   the public GPG key.
3. Future GitHub releases are discovered automatically.

An OpenTofu team member reviews and merges the registry submission. There is no
way to bypass that review for the public registry.

For an internal-only deployment, use a private mirror instead; no registry review
is required.
