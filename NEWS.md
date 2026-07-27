# News

This file gives a short, release-oriented view of what changed between versions.

## Unreleased

## v0.3.1 - 2026-07-27

- real-cluster staging validation now parses bootstrap identity and group data from kubectl JSON, avoiding an empty ranged JSONPath result with kubectl 1.35
- release publishing now adapts Podman's pushed-image digest output to the format required by GoReleaser

## v0.3.0 - 2026-07-25

- the pinned Linux amd64 toolbox now uses Go 1.26.5, Helm 4.2.3, GoReleaser 2.17.0, and matching Kubernetes 1.29 and 1.35 clients for development and release work
- source and GoReleaser image builds now share one digest-pinned distroless runtime definition
- runtime-backed release verification now covers the explicitly supported Kubernetes 1.29 and 1.35 lanes
- Kind and staging release checks now preserve caller-managed clusters and require explicit revoke success plus healthy administrative access when confirming credential rejection

## v0.2.0 - 2026-07-18

- releases now use pinned `release-tools` and GoReleaser to publish an amd64 image and matching OCI Helm chart to Codeberg
- release credentials are mounted from an external token file and kept out of build contexts and repository artifacts

## v0.1.0 - 2026-04-13

First tagged release.

- issued bootstrap tokens now authenticate with `system:bootstrappers:platform-users`
- bootstrap token Secrets no longer depend on kubeadm discovery signing usage
- audit output now redacts raw token IDs
- platformctl workflow now uses the `v2.1.0` release and `platformctl/v1beta1` config
- development tooling now has a separate `Containerfile.dev` toolbox image; the production `Containerfile` remains minimal
- Forgejo workflows are documented examples only; this repo does not have active CI or release automation configured
- bastion-only contract finalized around Kubernetes API server service proxy access
- runtime-backed smoke test moved to `kind-factory` and now validates issue/revoke through real proxied bastion paths
- release gate expanded to cover repository verification, builds, container builds, and runtime smoke
- Forgejo Actions examples added for future lightweight verification and release publishing
- chart defaults now target published image repository `codeberg.org/rch/bootstrap-token-issuer`
- docs aligned to bastion access and recovery scope, published image flow, and current release process
