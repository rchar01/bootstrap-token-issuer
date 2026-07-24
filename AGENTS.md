# AGENTS.md

## Repository Summary

- Language: Go
- Module path: `codeberg.org/rch/bootstrap-token-issuer`
- Binary entrypoint: `./cmd/issuer`
- Kubernetes deployment packaging is maintained only under `charts/bootstrap-token-issuer/`
- Bastion-facing service contract:
  - namespace `bastion-system`
  - service `bastion-token-issuer`
  - service port name `http`

## Build And Test Commands

- Format Go code: `make fmt`
- Build the binary: `make build`
- Run all tests: `make test`
- Run unit tests only: `make test-unit`
- Run integration tests only: `make test-integration`
- Build the self-contained development and release toolbox: `make container-dev-build`
- Run repository verification in the toolbox: `DEV_CONTAINER_SKIP_BUILD=1 ./scripts/in-container make verify`
- Validate release config: `DEV_CONTAINER_SKIP_BUILD=1 ./scripts/in-container goreleaser check --config .goreleaser.yaml`
- Build release snapshot: `DEV_CONTAINER_SKIP_BUILD=1 ./scripts/in-container env VERSION=0.0.0-test release-tools snapshot`
- Run Kubernetes 1.29 and 1.35 runtime lanes: `make e2e-kind`
- Lint the chart: `helm lint ./charts/bootstrap-token-issuer --set bootstrap.apiServer=https://10.0.0.1:6443`
- Render the chart: `helm template bastion-token-issuer ./charts/bootstrap-token-issuer --namespace bastion-system --set bootstrap.apiServer=https://10.0.0.1:6443`

## Package Boundaries

- `cmd/issuer`: process entrypoint only
- `internal/app`: application bootstrap and lifecycle wiring
- `internal/api`: bastion HTTP handlers, request validation, response mapping
- `internal/issuer`: issue/revoke logic and bootstrap kubeconfig generation
- `internal/kube`: Kubernetes client wrapper and Secret rendering
- `internal/config`, `internal/audit`, `internal/observability`, `internal/version`: support packages

## Contract Rules

- Only implement the bastion contract.
- Do not reintroduce the old `/v1/tokens` API.
- Do not reintroduce issuer-specific mTLS or JWT request requirements.
- Keep Kubernetes Go modules on the `v0.29.15` baseline and claim runtime support only for the tested Kubernetes 1.29 and 1.35 lanes.
- `ISSUER_BOOTSTRAP_API_SERVER` is required and must be written exactly into the generated bootstrap kubeconfig.
- Bastion request contract:
  - issue: `user`, `reason`, `ttlSeconds`
  - revoke: `tokenId`
- Allowed reasons are:
  - `initial-enrollment`
  - `login-recovery`
  - `manual-recovery`

## Coding Rules

- Keep handlers thin.
- Keep Kubernetes Secret operations in `internal/kube`.
- Keep bootstrap kubeconfig generation in `internal/issuer`.
- Never log full bootstrap tokens or returned bootstrap kubeconfigs.
- Never print full issue API responses in scripts or tests.
- Keep RBAC least privilege on `secrets` in `kube-system`.
- Never commit or print release tokens; pass `RELEASE_TOKEN_FILE` from outside the repository.
- Release tags use `vX.Y.Z`; published image and chart versions use `X.Y.Z`.
- Add the exact `NEWS.md` release heading and review `release-tools notes vX.Y.Z` before tagging.

## Agent Workflow Expectations

- Read relevant code before editing
- Prefer minimal changes that match existing patterns
- Use a verification-focused subagent for non-trivial test runs or runtime-backed checks
- Use a review-focused subagent after substantial edits to catch regressions and doc/code drift
- Use a research-focused subagent when behavior depends on external tooling or upstream docs
- Summarize any subagent findings you rely on
- Do not revert unrelated worktree changes
