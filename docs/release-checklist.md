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
systemctl --user enable --now podman.socket
make container-dev-build
DEV_CONTAINER_SKIP_BUILD=1 ./scripts/in-container make test
DEV_CONTAINER_SKIP_BUILD=1 ./scripts/in-container ./hack/verify.sh
DEV_CONTAINER_SKIP_BUILD=1 ./scripts/in-container make build
DEV_CONTAINER_SKIP_BUILD=1 ./scripts/in-container go build -trimpath -o bin/issuer-direct ./cmd/issuer
DEV_CONTAINER_SKIP_BUILD=1 ./scripts/in-container make container-build
DEV_CONTAINER_SKIP_BUILD=1 ./scripts/in-container release-tools doctor
DEV_CONTAINER_SKIP_BUILD=1 ./scripts/in-container goreleaser check --config .goreleaser.yaml
DEV_CONTAINER_SKIP_BUILD=1 ./scripts/in-container env VERSION=0.0.0-test release-tools snapshot
CONTAINER_HOST=unix:///run/podman/podman.sock \
  DOCKER_HOST=unix:///run/podman/podman.sock \
  KIND_FACTORY_PODMAN_SOCKET=/run/podman/podman.sock \
  ./hack/kind-e2e.sh
KUBECONFIG=/path/to/staging.kubeconfig \
  KUBE_CONTEXT=staging \
  STAGING_BOOTSTRAP_API_SERVER=https://staging-api.example.com:6443 \
  DEV_CONTAINER_HOST_NETWORK=1 \
  DEV_CONTAINER_SKIP_BUILD=1 \
  ./scripts/in-container make staging-validate
```

## Release Artifacts

- published image repository: `codeberg.org/rch/bootstrap-token-issuer`
- Git tags use `vX.Y.Z`; image and chart versions use normalized `X.Y.Z`
- published chart repository: `oci://codeberg.org/rch/charts/bootstrap-token-issuer`
- Helm chart defaults to `image.repository=codeberg.org/rch/bootstrap-token-issuer`
- Helm chart uses `.Chart.AppVersion` when `image.tag` is empty
- runtime smoke tool: `kind-factory` https://codeberg.org/rch/kind-factory
- chart workflow tool: checksum-verified `platformctl` baked into `Containerfile.dev`
- release workflow tool: checksum-verified `release-tools` baked into `Containerfile.dev`
- image build and push: GoReleaser using Debian Trixie's packaged Podman exposed as `docker`
- chart package and push: release-tools using Helm OCI
- standalone binaries are built for the image but not uploaded as release assets
- optional Forgejo release example: `docs/examples/forgejo/release.yml.example`
- no active `.forgejo/workflows/` release automation is configured yet

## Publish Procedure

Move the `NEWS.md` `Unreleased` entries under an exact `## vX.Y.Z - YYYY-MM-DD` heading and commit the release preparation. Confirm the notes contain the intended release summary before tagging:

```bash
DEV_CONTAINER_SKIP_BUILD=1 ./scripts/in-container bash -lc '
  notes_file="$(release-tools notes vX.Y.Z)"
  test -s "$notes_file"
  cat "$notes_file"
'
git tag -a vX.Y.Z -m 'vX.Y.Z'
git push origin main vX.Y.Z
systemctl --user enable --now podman.socket
RELEASE_TOKEN_FILE="$HOME/.config/codeberg/token" make shell
```

Run `release-tools publish-tag vX.Y.Z` inside the development shell. The Codeberg token must be outside the repository and have `write:repository` and `write:package` permissions.

Expected outcomes:

- Go tests pass
- chart verification matrix passes
- `platformctl` chart and values verification passes
- maintained `make` build flows succeed
- direct local binary build succeeds
- container image build succeeds through the supported entrypoints
- image `codeberg.org/rch/bootstrap-token-issuer:X.Y.Z` is published for amd64
- chart `oci://codeberg.org/rch/charts/bootstrap-token-issuer:X.Y.Z` is published
- chart `appVersion` and default image tag both equal `X.Y.Z`
- Codeberg release contains notes and `release-manifest.json`, but no issuer binary attachment
- kind-factory-backed smoke test passes
- kind-factory-backed smoke test reaches the issuer through the Kubernetes API server service proxy contract
- kind-factory-backed smoke test authenticates with the returned bootstrap kubeconfig before revoke
- kind-factory-backed smoke test confirms the returned bootstrap kubeconfig no longer authenticates after revoke
- real staging validation passes against an installed non-production deployment before production rollout
- generated `bootstrapKubeconfig` contains the exact configured bootstrap API server value
- rendered manifests show the expected bastion service contract
- published image and chart can be pulled without release credentials

## Artifact Checks

- `Containerfile` builds a non-root image
- `Containerfile.release` packages the GoReleaser binary in the non-root runtime image
- `Containerfile.dev` builds a development toolbox image only and is not deployed
- `.dockerignore` excludes unnecessary local artifacts
- README and docs reference only the bastion contract
