# Forgejo Workflow Examples

These files are examples only. This repository does not currently have configured Forgejo CI or release automation.

Copy an example into `.forgejo/workflows/` only after Forgejo Actions, required runners, registry credentials, and branch or tag policies are configured.

The release example requires a Linux amd64 host runner with user systemd and a rootless Podman socket.

- `ci.yml.example`: lightweight repository verification and binary build workflow.
- `release.yml.example`: release-tools workflow for image and OCI chart publication from `v*` tags.
