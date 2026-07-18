# Development

## Tooling

- Go `1.25`
- Helm
- helm-docs for chart README generation
- `platformctl` installed from pinned release through `make platformctl-install`
- `release-tools` installed from pinned release through `make release-tools-install`
- GoReleaser installed in `Containerfile.dev`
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
make release-tools-install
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

The development image contains Go, Make, Git, Helm, kubectl, helm-docs, GoReleaser, curl, jq, and Podman-related tooling. Its checksum-pinned Podman remote client communicates with the forwarded host service and is also exposed as the GoReleaser-compatible `docker` command. It mounts the host checkout into `/workspace`; source files are not copied into the image for normal development.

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

If `KUBECONFIG` points to a host file, `scripts/in-container` mounts that file's directory read-only at the same path inside the dev container. When a rootless Podman socket exists under `XDG_RUNTIME_DIR`, the wrapper forwards `CONTAINER_HOST` so the pinned remote client can use the host Podman service. Start `podman.socket` before running container builds or release commands in the development container.

Use an explicitly built sibling checkout to test unreleased `release-tools` changes:

```bash
make -C ../release-tools build
RELEASE_TOOLS_DIR=../release-tools make shell
```

Do not use the mutable sibling override for production publication. The pinned CLI from `make release-tools-install` is the supported release path.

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

## Release Tooling

The release contract is owned by `.release-tools.env` and `.goreleaser.yaml`:

- Git release tag: `vX.Y.Z`
- amd64 image: `codeberg.org/rch/bootstrap-token-issuer:X.Y.Z`
- OCI chart: `oci://codeberg.org/rch/charts/bootstrap-token-issuer:X.Y.Z`
- Codeberg release body: notes generated from `NEWS.md`
- Codeberg release asset: `release-manifest.json`
- standalone issuer binaries: not uploaded

Start the rootless Podman API socket before snapshot or publish commands:

```bash
systemctl --user start podman.socket
```

Run the local release preflight:

```bash
make release-tools-install
make verify
make container-dev-build
DEV_CONTAINER_SKIP_BUILD=1 ./scripts/in-container release-tools doctor
DEV_CONTAINER_SKIP_BUILD=1 ./scripts/in-container goreleaser check --config .goreleaser.yaml
DEV_CONTAINER_SKIP_BUILD=1 ./scripts/in-container env VERSION=0.0.0-test release-tools snapshot
```

Plain `release-tools check` invokes `helm lint` without this chart's required environment-specific values. Use `make verify` for chart validation and `goreleaser check` for release configuration validation; `release-tools snapshot` then verifies combined image and chart packaging.

For production publication, move the `NEWS.md` `Unreleased` entries under an exact `## vX.Y.Z - YYYY-MM-DD` heading, commit that release preparation, and review the generated notes before creating the tag:

```bash
DEV_CONTAINER_SKIP_BUILD=1 ./scripts/in-container bash -lc '
  notes_file="$(release-tools notes vX.Y.Z)"
  test -s "$notes_file"
  cat "$notes_file"
'
git tag -a vX.Y.Z -m 'vX.Y.Z'
git push origin main vX.Y.Z
RELEASE_TOKEN_FILE="$HOME/.config/codeberg/token" make shell
```

Inside the shell:

```bash
release-tools publish-tag vX.Y.Z
```

The token needs Codeberg `write:repository` and `write:package` permissions. The container wrapper copies it into an external temporary directory, mounts it read-only, authenticates Podman with `--password-stdin`, and supplies the same secret file to release-tools and Helm. The temporary registry auth file exists only in the ephemeral development container.

GoReleaser output uses `.tmp/goreleaser` because release-tools `v3.5.0` treats Docker image references in `dist/artifacts.json` as filesystem paths. `dist/release-manifest.json` therefore records the chart artifact and OCI destination; GoReleaser remains responsible for the image.

## CI

This repository does not currently have configured Forgejo CI or release automation. Local releases use the pinned `release-tools` workflow above.

Forgejo workflow examples are available under `docs/examples/forgejo/`:

- `ci.yml.example`
- `release.yml.example`

Do not copy these examples into `.forgejo/workflows/` until the runner and release setup exists:

- repository Actions enabled in Forgejo or Codeberg settings
- a Linux amd64 host runner with user systemd available
- runner label `podman`
- runner host has required tools available for the selected workflow
- a Codeberg token with repository and package write access
- a rootless Podman socket available to the development container

The example CI flow covers the lightweight verification baseline:

- `make platformctl-install`
- `./hack/verify.sh`
- `make build`
- direct `go build`

The lightweight `ci.yml.example` workflow uses the published Go container directly. The release workflow builds `Containerfile.dev`, uses its pinned release toolchain, and forwards the host's rootless Podman socket for image builds and pushes.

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
