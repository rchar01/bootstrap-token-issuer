# News

This file gives a short, release-oriented view of what changed between versions.

## Unreleased

- the Linux amd64 development container now bundles the complete build and release toolchain on Debian Trixie and uses the host's rootless Podman service consistently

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
