# bootstrap-token-issuer

`bootstrap-token-issuer` is a Go service for bastion-driven Kubernetes access and recovery workflows. It issues and revokes Kubernetes bootstrap tokens in `kube-system` and returns a short-lived bootstrap kubeconfig to bastion callers.

The tested runtime contract covers Kubernetes 1.29 and 1.35. Kubernetes 1.29 remains the client-library baseline for compatibility, despite being upstream end-of-life; intermediate Kubernetes minors are not currently claimed without dedicated runtime lanes.

## Contract

This repository now implements only the bastion-facing contract.

- issuer is reached through the Kubernetes API server service proxy
- no Ingress is required
- no issuer-specific mTLS or JWT is required from bastion
- bastion depends on these proxied paths:
  - `/api/v1/namespaces/bastion-system/services/bastion-token-issuer:http/proxy/v1/bootstrap-token/issue`
  - `/api/v1/namespaces/bastion-system/services/bastion-token-issuer:http/proxy/v1/bootstrap-token/revoke`

## API Summary

- `POST /v1/bootstrap-token/issue`
- `POST /v1/bootstrap-token/revoke`
- `GET /healthz`
- `GET /readyz`
- `GET /metrics` when enabled

Issue request:

```json
{
  "user": "alice",
  "reason": "initial-enrollment",
  "ttlSeconds": 900
}
```

Issue response:

```json
{
  "tokenId": "abcdef",
  "expiresAt": "2026-04-02T12:34:56Z",
  "bootstrapKubeconfig": "apiVersion: v1\n..."
}
```

Revoke request:

```json
{
  "tokenId": "abcdef"
}
```

## Required Config

The issuer requires an explicit bootstrap API server URL and writes that exact value into the generated kubeconfig.

- `ISSUER_BOOTSTRAP_API_SERVER`
- `ISSUER_BOOTSTRAP_CLUSTER_NAME` default: `kubernetes`
- `ISSUER_BOOTSTRAP_CA_FILE` default: `/var/run/secrets/kubernetes.io/serviceaccount/ca.crt`

Generated Kubernetes bootstrap tokens use the required upstream format `[a-z0-9]{6}\.[a-z0-9]{16}`.

Issued bootstrap tokens authenticate as `system:bootstrap:<tokenId>` and include the required bastion bootstrap group `system:bootstrappers:platform-users`. The issuer only sets bootstrap-token bearer authentication usage; it does not depend on kubeadm discovery or `cluster-info` signing behavior.

Other important settings:

- `ISSUER_BIND_ADDR`
- `ISSUER_NAMESPACE`
- `ISSUER_MIN_TTL_SECONDS`
- `ISSUER_DEFAULT_TTL_SECONDS`
- `ISSUER_MAX_TTL_SECONDS`
- `ISSUER_METRICS_ENABLED`

## Build Defaults

Local build and image commands derive `VERSION` from git by default:

- release tag when building from a tagged commit
- otherwise `git describe --tags --always --dirty`
- fallback to `dev` only when git metadata is unavailable

That derived `VERSION` is also used by local image commands unless you override `IMAGE`, `IMAGE_REPOSITORY`, `IMAGE_TAG`, or `VERSION`.

Default published image repository:

- `codeberg.org/rch/bootstrap-token-issuer`

Codeberg releases use a `vX.Y.Z` Git tag and publish normalized `X.Y.Z` image and chart versions. For example, `v0.2.0` publishes:

- image `codeberg.org/rch/bootstrap-token-issuer:0.2.0`
- chart `oci://codeberg.org/rch/charts/bootstrap-token-issuer` version `0.2.0`

Standalone issuer binaries are not attached to Codeberg releases.

## Helm Contract

The Helm chart is the only maintained deployment source.

Expected bastion-side service contract:

- namespace: `bastion-system`
- service name: `bastion-token-issuer`
- service port name: `http`
- ServiceAccount: `bastion-token-issuer`

Render plain manifests if needed:

```bash
helm template bastion-token-issuer ./charts/bootstrap-token-issuer \
  --namespace bastion-system \
  -f deployments/bootstrap-token-issuer/values-common.yaml \
  -f deployments/bootstrap-token-issuer/values-test.yaml
```

Install example:

```bash
helm upgrade --install bastion-token-issuer ./charts/bootstrap-token-issuer \
  --namespace bastion-system \
  --create-namespace \
  --set bootstrap.apiServer=https://10.0.0.1:6443 \
  --set networkPolicy.apiServerCIDRs[0]=10.0.0.1/32 \
  --set networkPolicy.apiServerProxyCIDRs[0]=10.0.0.2/32
```

The chart fails rendering if placeholder `bootstrap.apiServer`, `networkPolicy.apiServerCIDRs`, or `networkPolicy.apiServerProxyCIDRs` values are left in place, or if `service.type` is changed away from `ClusterIP`.

Install the published OCI chart:

```bash
helm upgrade --install bastion-token-issuer \
  oci://codeberg.org/rch/charts/bootstrap-token-issuer \
  --version 0.2.0 \
  --namespace bastion-system \
  --create-namespace \
  --set bootstrap.apiServer=https://10.0.0.1:6443 \
  --set networkPolicy.apiServerCIDRs[0]=10.0.0.1/32 \
  --set networkPolicy.apiServerProxyCIDRs[0]=10.0.0.2/32
```

## Local Commands

- `systemctl --user enable --now podman.socket`
- `make fmt`
- `make lint`
- `make build`
- `make test`
- `make test-unit`
- `make test-integration`
- `make chart-docs`
- `make check-chart-docs`
- `make check-chart-schema`
- `make helm-lint`
- `make verify-values`
- `make helm-template`
- `make render-test`
- `make staging-validate`
- `make container-build`
- `make container-push`
- `make container-dev-build`
- `make shell`
- `make in-container COMMAND="make verify"`

The canonical development and release toolchain is baked into the Linux amd64 development container. `make platformctl-install` and `make release-tools-install` remain available only for optional host-side workflows.

See `docs/release-checklist.md` for snapshot and Codeberg publication commands.

Validate an installed issuer against a real staging cluster before production rollout:

```bash
KUBECONFIG=/path/to/staging.kubeconfig \
KUBE_CONTEXT=staging \
STAGING_BOOTSTRAP_API_SERVER=https://staging-api.example.com:6443 \
make staging-validate
```

The staging validation creates one short-lived bootstrap token through the bastion service proxy, verifies the returned kubeconfig authenticates with the required bootstrap group, revokes it, and waits for authentication to stop. It does not print returned kubeconfigs, full tokens, or raw token IDs.

If `go test` needs a repo-local temp dir:

```bash
mkdir -p .tmp/go-build
GOTMPDIR="$PWD/.tmp/go-build" go test ./...
```

## Repository Layout

- `cmd/issuer`: process entrypoint
- `internal/app`: runtime wiring
- `internal/api`: bastion HTTP contract and handlers
- `internal/issuer`: token issue/revoke logic and kubeconfig generation
- `internal/kube`: Kubernetes Secret store and rendering
- `internal/config`: runtime config and validation
- `internal/version`: build metadata
- `charts/bootstrap-token-issuer`: Helm chart
- `deployments/bootstrap-token-issuer`: deployment values used for `platformctl` verification and test renders
- `platformctl.yaml`: mirrored chart/values workflow config for `platformctl`
- `docs`: operator and maintainer docs

## Container Images

`Containerfile` provides Linux amd64 source-build and GoReleaser targets that share the same distroless non-root runtime definition.

`Containerfile.dev` builds a Linux amd64 development and release toolbox from Go 1.26.5 on Debian Trixie. It includes Go, Make, Git, Helm 4, kubectl 1.29 and 1.35 clients, helm-docs, platformctl, release-tools, GoReleaser, curl, jq, and Podman 5.4.2. The `kubectl` command defaults to the Kubernetes 1.29 baseline client. The repository is mounted at `/workspace`; image operations use the host's rootless Podman service through its Unix socket. The toolbox is intended for local development and CI-like command execution, not Kubernetes deployment.

## Related Docs

- `docs/api.md`
- `docs/architecture.md`
- `docs/helm-chart-contract.md`
- `docs/charts.md`
- `docs/operations.md`
- `docs/security.md`
- `docs/runbook.md`
- `docs/development.md`
