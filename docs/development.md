# Development

## Tooling

- Go `1.25`
- Helm
- helm-docs for chart README generation
- `platformctl` installed from pinned release through `make platformctl-install`
- `Containerfile.dev` for the local development toolbox image
- bash for helper scripts
- `kind-factory` for runtime-backed cluster lifecycle and access handoff: https://codeberg.org/rch/kind-factory
- optional Forgejo workflow examples under `docs/examples/forgejo/`

## Common Commands

```bash
make fmt
make lint
make test
make test-unit
make test-integration
make platformctl-install
make chart-docs
make check-chart-docs
make check-chart-schema
make helm-lint
make verify-values
make helm-template
make render-test
make staging-validate
make build
make container-build
make container-push
make container-dev-build
make shell
make in-container COMMAND="make verify"
```

By default, `make build`, `make container-build`, and `make container-push` derive `VERSION` from `git describe --tags --always --dirty`, falling back to `dev` only when git metadata is unavailable.

`make platformctl-install` downloads the pinned `platformctl` release archive, verifies it with `platformctl_checksums.txt`, and installs `.tmp/bin/platformctl`.

## Development Container

This repository separates runtime and development images:

- `Containerfile` builds the production image used by `make container-build` and the Helm chart.
- `Containerfile.dev` builds a local toolbox image used by `make shell` and `make in-container COMMAND=...`.

The runtime image stays minimal: it contains only the compiled `/issuer` binary in a distroless non-root image. It should not include shells, compilers, Helm, kubectl, jq, or development tools.

The development image contains Go, Make, Git, Helm, kubectl, helm-docs, curl, jq, and Podman-related tooling. It mounts the host checkout into `/workspace`; source files are not copied into the image for normal development.

Open an interactive shell:

```bash
make shell
```

Run a one-shot command:

```bash
make in-container COMMAND="make verify"
```

`COMMAND` is passed as shell-split arguments. If you need shell operators, wrap the command explicitly:

```bash
make in-container COMMAND='bash -lc "helm version --short && make test-unit"'
```

Use host networking for local cluster workflows when a kubeconfig points at host-local endpoints:

```bash
DEV_CONTAINER_HOST_NETWORK=1 make in-container COMMAND="make staging-validate"
```

If `KUBECONFIG` points to a host file, `scripts/in-container` mounts that file's directory read-only at the same path inside the dev container. When a rootless Podman socket exists under `XDG_RUNTIME_DIR`, the wrapper forwards `CONTAINER_HOST` so container commands can use the host Podman service.

Default image repository for publishable builds:

- `codeberg.org/rch/bootstrap-token-issuer`

Chart defaults in `charts/bootstrap-token-issuer/values.yaml` stay generic and documented.
Concrete repo-tested values for lint, render, and verification live in `deployments/bootstrap-token-issuer/`.

## Runtime-Backed Smoke Flow

This repository now treats `kind-factory` as the only supported cluster lifecycle owner for runtime-backed smoke tests: https://codeberg.org/rch/kind-factory

Defaults used by `./hack/kind-e2e.sh`:

- profile: `bootstrap-token-issuer-it`
- mode: `reuse`
- binary discovery:
  - `KIND_FACTORY_BIN`
  - default fallback: `kind-factory`
- profile discovery:
  - `KIND_FACTORY_PROFILES_DIR`
  - default fallback used by this repo: `./profiles`

The smoke script uses `kind-factory` for:

- cluster create or reuse
- kubeconfig and context handoff
- local image loading into the cluster
- optional cluster teardown

The authoritative runtime access values are:

- `KIND_FACTORY_KUBECONFIG`
- `KIND_FACTORY_CONTEXT`
- `KIND_FACTORY_CLUSTER_NAME`

Typical flow:

```bash
./hack/kind-e2e.sh
```

The script builds the local issuer image, loads it through `kind-factory image load`, installs the chart into the handed-off cluster, and validates the exact bastion API server proxy contract. It also uses the returned bootstrap kubeconfig to authenticate as `system:bootstrap:<tokenID>` before revoke and verifies the credential no longer authenticates after revoke.

`kind-factory` is sufficient for repository regression testing of chart install, service proxy access, issuer RBAC, Secret creation/deletion, and bootstrap-token authentication. A real staging cluster is still required before production rollout when CNI NetworkPolicy behavior, API server endpoint routing, control-plane flags, audit policy, or cloud/firewall behavior can differ from kind.

## Real-Cluster Staging Validation

Use `make staging-validate` against an already installed issuer in a non-production cluster before production rollout:

```bash
KUBECONFIG=/path/to/staging.kubeconfig \
KUBE_CONTEXT=staging \
STAGING_BOOTSTRAP_API_SERVER=https://staging-api.example.com:6443 \
make staging-validate
```

The script validates:

- the exact Kubernetes API server service proxy paths for `/healthz`, `/readyz`, issue, and revoke
- Service endpoints are ready
- the generated `bootstrapKubeconfig` embeds the expected API server URL
- the returned bootstrap kubeconfig authenticates as `system:bootstrap:<tokenID>`
- revocation deletes the bootstrap token Secret and authentication stops after propagation

The script creates and revokes one short-lived bootstrap token. It does not print full tokens or generated kubeconfigs.

Useful overrides:

- `STAGING_NAMESPACE`, default `bastion-system`
- `STAGING_SERVICE_NAME`, default `bastion-token-issuer`
- `STAGING_SERVICE_PORT_NAME`, default `http`
- `STAGING_BOOTSTRAP_API_SERVER`, required unless readable from the issuer ConfigMap
- `STAGING_TTL_SECONDS`, default `60`
- `STAGING_REVOKE_PROPAGATION_SECONDS`, default `120`

## CI

This repository does not currently have configured Forgejo CI or release automation. Use local verification commands and manual image publishing until active workflows are enabled.

Forgejo workflow examples are available under `docs/examples/forgejo/`:

- `ci.yml.example`
- `release.yml.example`

Do not copy these examples into `.forgejo/workflows/` until the runner and release setup exists:

- repository Actions enabled in Forgejo or Codeberg settings
- at least one compatible runner available to this repository
- runner label `podman`
- runner host has required tools available for the selected workflow
- release registry credentials configured if image publishing is enabled

The example CI flow covers the lightweight verification baseline:

- `make platformctl-install`
- `./hack/verify.sh`
- `make build`
- direct `go build`

The example CI workflow uses the published Go container directly rather than `Containerfile.dev`. The dev container is available for local reproducibility and can be adopted by CI later if the runner supports nested Podman or prebuilt toolbox images.

The heavier runtime-backed smoke flow should stay outside the default lightweight CI path unless a runner has the required cluster and container runtime capabilities.

If `go test` fails due to a `noexec` temp directory:

```bash
mkdir -p .tmp/go-build
GOTMPDIR="$PWD/.tmp/go-build" go test ./...
```

## Running Single Tests

```bash
GOTMPDIR="$PWD/.tmp/go-build" go test ./internal/issuer -run TestIssueCreatesBootstrapSecret
GOTMPDIR="$PWD/.tmp/go-build" go test ./internal/api -run 'Test(IssueBootstrapToken|RevokeBootstrapToken)'
```

## Project Conventions

- keep handlers thin
- keep bastion contract types in `internal/api`
- keep business logic and kubeconfig generation in `internal/issuer`
- keep Kubernetes object construction in `internal/kube`
- use `gofmt`
- preserve the `codeberg.org/rch/bootstrap-token-issuer` import path
- preserve Kubernetes `1.29` compatibility

## Chart Expectations

The chart now targets the bastion-side contract:

- install into `bastion-system`
- service name `bastion-token-issuer`
- service port name `http`
- required value: `bootstrap.apiServer`

Example render:

```bash
helm template bastion-token-issuer ./charts/bootstrap-token-issuer \
  --namespace bastion-system \
  -f deployments/bootstrap-token-issuer/values-common.yaml \
  -f deployments/bootstrap-token-issuer/values-test.yaml
```

The repository verification matrix also checks:

- missing `bootstrap.apiServer` fails fast
- placeholder `bootstrap.apiServer` fails fast
- missing `networkPolicy.apiServerCIDRs` fails fast when NetworkPolicy is enabled
- placeholder `networkPolicy.apiServerCIDRs` fails fast when NetworkPolicy is enabled
- missing `networkPolicy.apiServerProxyCIDRs` fails fast when NetworkPolicy is enabled
- placeholder `networkPolicy.apiServerProxyCIDRs` fails fast when NetworkPolicy is enabled
- non-`ClusterIP` service types fail fast
- platform-owned `serviceAccount` and `rbac` mode still renders correctly

Chart workflow ownership:

- `platformctl docs`: chart README generation
- `platformctl check-docs`: generated chart README diff checks
- `platformctl verify-values`: chart lint and render verification through deployment values

This repository uses `platformctl/v1beta1` config and pins `platformctl` with `PLATFORMCTL_VERSION` in the `Makefile`.
