# Release Checklist

## Release Criteria

- Kubernetes compatibility target is still `1.29`
- Kubernetes libraries remain on the `v0.29.x` line
- Helm chart installs the bastion contract into `bastion-system`
- Service name is `bastion-token-issuer`
- Service port name is `http`
- `bootstrap.apiServer` is required and wired to `ISSUER_BOOTSTRAP_API_SERVER`
- placeholder `bootstrap.apiServer`, `networkPolicy.apiServerCIDRs`, and `networkPolicy.apiServerProxyCIDRs` values fail rendering
- `networkPolicy.apiServerCIDRs` is required when NetworkPolicy is enabled
- `networkPolicy.apiServerProxyCIDRs` is required when NetworkPolicy is enabled
- Service type remains `ClusterIP`
- RBAC is limited to `create` and `delete` on `secrets` in `kube-system`
- readiness verifies Secret permissions through `SelfSubjectAccessReview`
- docs reflect the bastion-facing contract

## Verification Steps

```bash
make platformctl-install
make test
./hack/verify.sh
make build
go build -trimpath -o bin/issuer-direct ./cmd/issuer
make container-build
make container-dev-build
./hack/kind-e2e.sh
KUBECONFIG=/path/to/staging.kubeconfig \
  KUBE_CONTEXT=staging \
  STAGING_BOOTSTRAP_API_SERVER=https://staging-api.example.com:6443 \
  make staging-validate
```

## Release Image Inputs

- published image repository: `codeberg.org/rch/bootstrap-token-issuer`
- release tag should match pushed image tag, for example `v0.1.0`
- Helm chart defaults to `image.repository=codeberg.org/rch/bootstrap-token-issuer`
- Helm chart uses `.Chart.AppVersion` when `image.tag` is empty
- runtime smoke tool: `kind-factory` https://codeberg.org/rch/kind-factory
- chart workflow tool: `platformctl`, installed from pinned release via `make platformctl-install`
- current publish path is manual `make container-push`
- optional Forgejo release example: `docs/examples/forgejo/release.yml.example`
- no active `.forgejo/workflows/` release automation is configured yet

Manual publish path:

```bash
podman login codeberg.org
VERSION=v0.1.0 make container-push
```

Expected outcomes:

- Go tests pass
- chart verification matrix passes
- `platformctl` chart and values verification passes
- maintained `make` build flows succeed
- direct local binary build succeeds
- container image build succeeds through the supported entrypoints
- kind-factory-backed smoke test passes
- kind-factory-backed smoke test reaches the issuer through the Kubernetes API server service proxy contract
- kind-factory-backed smoke test authenticates with the returned bootstrap kubeconfig before revoke
- kind-factory-backed smoke test confirms the returned bootstrap kubeconfig no longer authenticates after revoke
- real staging validation passes against an installed non-production deployment before production rollout
- generated `bootstrapKubeconfig` contains the exact configured bootstrap API server value
- rendered manifests show the expected bastion service contract
- published release images are pushed manually to `codeberg.org/rch/bootstrap-token-issuer` until release automation is configured

## Artifact Checks

- `Containerfile` builds a non-root image
- `Containerfile.dev` builds a development toolbox image only and is not deployed
- `.dockerignore` excludes unnecessary local artifacts
- README and docs reference only the bastion contract
