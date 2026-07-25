# Development

## Tooling

- Go `1.26.5`
- Helm `v4.2.3`
- helm-docs `v1.14.2` for chart README generation
- kubectl `v1.29.15` as the baseline `kubectl` command
- kubectl `v1.35.7` as `kubectl-1.35` for the Kubernetes 1.35 test lane
- `platformctl v2.1.0`
- `release-tools v3.5.0`
- GoReleaser `2.17.0`
- Debian Trixie Podman `5.4.2`
- `Containerfile.dev` for the self-contained Linux amd64 development toolbox
- bash for helper scripts
- `kind-factory` for runtime-backed cluster lifecycle and access handoff: https://codeberg.org/rch/kind-factory
- optional Forgejo workflow examples under `docs/examples/forgejo/`

## Host Prerequisites

The host needs Bash, Git, Make, Podman 5.x, user systemd, and the repository checkout. Full runtime-backed checks additionally need kind-factory and the rootful Podman service; the repository installs pinned host Kind and kubectl clients, while Helm and contract validation run in the toolbox. Enable the rootless Podman API once:

```bash
systemctl --user enable --now podman.socket
```

Do not export `CONTAINER_HOST` or `DOCKER_HOST` globally. The repository wrapper selects the rootless user socket explicitly. Keep the rootful system socket only for host-managed kind-factory checks and scope it to that command as shown in `docs/release-checklist.md`. Keep the Codeberg token outside the repository and pass its path with `RELEASE_TOKEN_FILE`; do not export the token value globally.

## Common Commands

```bash
make fmt
make lint
make test
make test-unit
make test-integration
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

`make platformctl-install` and `make release-tools-install` remain available as optional host-side conveniences. Container workflows use the checksum-verified binaries baked into `Containerfile.dev`.

## Development Container

This repository separates runtime and development images:

- `Containerfile` builds the Linux amd64 production image used by `make container-build` and the Helm chart.
- `Containerfile.dev` builds a local toolbox image used by `make shell` and `make in-container COMMAND=...`.

The runtime image stays minimal: it contains only the compiled `/issuer` binary in a distroless non-root image. It should not include shells, compilers, Helm, kubectl, jq, or development tools.

The Linux amd64 development image contains the complete build and release toolchain, including platformctl and release-tools. It installs matching `kubectl-1.29` and `kubectl-1.35` clients and links the baseline 1.29 client as `kubectl`. Debian Trixie's Podman `5.4.2` package communicates with the host's rootless service and is also exposed as the GoReleaser-compatible `docker` command. The host checkout is mounted into `/workspace`; source files are not copied into the image for normal development.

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

If `KUBECONFIG` points to a host file, `scripts/in-container` mounts that file's directory read-only at the same path inside the dev container. The wrapper requires the rootless socket under `XDG_RUNTIME_DIR`, uses it for the outer development container, mounts it into the container, and sets `CONTAINER_HOST` for inner image operations. Enable it once with `systemctl --user enable --now podman.socket`.

Use an explicitly built sibling checkout to test unreleased `release-tools` changes:

```bash
make -C ../release-tools build
RELEASE_TOOLS_DIR=../release-tools make shell
```

Do not use the mutable sibling override for production publication. The checksum-verified CLI baked into `Containerfile.dev` is the supported release path.

Default image repository for publishable builds:

- `codeberg.org/rch/bootstrap-token-issuer`

Chart defaults in `charts/bootstrap-token-issuer/values.yaml` stay generic and documented.
Concrete repo-tested values for lint, render, and verification live in `deployments/bootstrap-token-issuer/`.

## Runtime-Backed Smoke Flow

This repository now treats `kind-factory` as the only supported cluster lifecycle owner for runtime-backed smoke tests: https://codeberg.org/rch/kind-factory

The runtime matrix uses these profiles:

- Kubernetes 1.29 baseline: `bootstrap-token-issuer-it`
- Kubernetes 1.35: `bootstrap-token-issuer-it-1-35`
- pinned host Kind: `v0.32.0`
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

Run both supported Kubernetes lanes:

```bash
make e2e-kind
```

Use `make e2e-kind-1.29` or `make e2e-kind-1.35` for a single lane. These targets install pinned repo-local Kind and kubectl clients, route host lifecycle operations through the rootful Podman socket, and run Helm plus API contract checks in the development toolbox.

By default, each invocation generates a unique cluster name and removes only that cluster. Set `KIND_FACTORY_CLUSTER_NAME` to use a stable cluster name; reuse-mode runs then preserve that caller-managed cluster. `KEEP_KIND_CLUSTER=true` also preserves an invocation-generated cluster for debugging.

The script builds the local issuer image, loads it through `kind-factory image load`, installs the chart into the handed-off cluster, and validates the exact bastion API server proxy contract. It also uses the returned bootstrap kubeconfig to authenticate as `system:bootstrap:<tokenID>` before revoke and verifies the credential no longer authenticates after revoke.

`kind-factory` is sufficient for repository regression testing of chart install, service proxy access, issuer RBAC, Secret creation/deletion, and bootstrap-token authentication. A real staging cluster is still required before production rollout when CNI NetworkPolicy behavior, API server endpoint routing, control-plane flags, audit policy, or cloud/firewall behavior can differ from kind.

## Real-Cluster Staging Validation

Real-cluster execution belongs to a planned `platform-config` Ansible workflow
because that repository owns staging deployment values, private inventory
integration, and credential access. The workflow is not implemented yet, so
production rollout remains blocked after publication. The complete handoff and evidence contract is documented in
`staging-validation.md`.

`make staging-validate` remains the reference validator for an already installed
issuer. The platform workflow may invoke it from an exact application source
commit:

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
- the required bootstrap group is present
- revoke returns valid JSON with `.revoked == true`
- revocation deletes the bootstrap token Secret and returns an expected
  authentication rejection while administrative authentication remains healthy

The script creates and revokes one short-lived bootstrap token. It does not print full tokens or generated kubeconfigs. Candidate provenance, running image digest, deployment rollback, and NetworkPolicy enforcement are platform workflow assertions rather than application-script assertions.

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

Enable the rootless Podman API socket before development-container, snapshot, or publish commands:

```bash
systemctl --user enable --now podman.socket
```

Run the local release preflight:

```bash
make container-dev-build
DEV_CONTAINER_SKIP_BUILD=1 ./scripts/in-container make verify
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

The token needs Codeberg `write:repository` and `write:package` permissions. Do not export it globally as `GITEA_TOKEN`. The container wrapper copies the external token file into an external temporary directory, mounts it read-only, authenticates Podman with `--password-stdin`, and supplies the same secret file to release-tools and Helm. The temporary registry auth file exists only in the ephemeral development container.

GoReleaser output uses `.tmp/goreleaser` because release-tools `v3.5.0` treats Docker image references in `dist/artifacts.json` as filesystem paths. `dist/release-manifest.json` therefore records the chart artifact and OCI destination; GoReleaser remains responsible for the image.

GoReleaser 2.17 warns that its `dockers` pipe is deprecated. The repository retains that supported GoReleaser 2 path because `dockers_v2` requires the full Docker Buildx interface, while the pinned Podman client provides only a partial compatibility command. A future GoReleaser 3 migration requires a separately verified image-build strategy.

## CI

This repository does not currently have configured Forgejo CI or release automation. Local releases use the pinned `release-tools` workflow above.

Forgejo workflow examples are available under `docs/examples/forgejo/`:

- `ci.yml.example`
- `release.yml.example`

Do not copy these examples into `.forgejo/workflows/` until the runner and release setup exists:

- repository Actions enabled in Forgejo or Codeberg settings
- a Linux amd64 host runner with user systemd available
- runner label `podman`
- runner host has Podman, Bash, Git, Make, and user systemd available
- a Codeberg token with repository and package write access
- a rootless Podman socket available to the development container

The example CI flow covers the lightweight verification baseline:

- `make container-dev-build`
- `DEV_CONTAINER_SKIP_BUILD=1 ./scripts/in-container make verify`
- `DEV_CONTAINER_SKIP_BUILD=1 ./scripts/in-container make build`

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
- preserve the explicitly tested Kubernetes `1.29` and `1.35` contracts without claiming intermediate minors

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
