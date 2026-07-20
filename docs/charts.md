# Chart Conventions

## Scope

This repository owns the upstream standalone Helm chart under `charts/bootstrap-token-issuer/`.

Deployment values used for local verification and `platformctl` workflows live under `deployments/bootstrap-token-issuer/`.

The chart `values.yaml` should keep generic documented defaults only. Concrete repo-tested values belong in `deployments/bootstrap-token-issuer/`.

Distribution wrappers live in downstream repositories such as `platform-deployments/`.

Published upstream charts use the Codeberg OCI repository `oci://codeberg.org/rch/charts/bootstrap-token-issuer`. A Git tag `vX.Y.Z` produces chart version and `appVersion` `X.Y.Z`, which matches the published image tag.

## Naming

Upstream chart naming:

* chart name: `bootstrap-token-issuer`
* release contract service name: `bastion-token-issuer`
* ServiceAccount name: `bastion-token-issuer`

Downstream distribution wrapper naming:

* wrapper chart name format: `dist-<upstream-name>`
* example: `dist-bootstrap-token-issuer`

## Capability Conventions

When the upstream chart creates RBAC, it follows the same capability-style naming model used by downstream platform policy charts.

Default RBAC names:

* Role: `capability-k8s-bootstrap-token-issuer`
* RoleBinding: `rb-bootstrap-token-issuer-kube-system`

Default RBAC labels:

* `rbac.platform/type: capability`
* `rbac.platform/domain: k8s`
* `rbac.platform/operation: bootstrap-token-issuer`
* `rbac.platform/risk: high`

The RoleBinding also carries binding-oriented labels, including the bound subject.

## Security Defaults

The chart ships with strict defaults for the bastion use case:

* no Ingress
* `ClusterIP` service only, enforced by schema and render guardrails
* non-root pod execution
* dropped Linux capabilities
* read-only root filesystem
* `allowPrivilegeEscalation: false`
* network policy enabled by default
* explicit API server CIDR egress, not broad outbound `443`
* explicit API-server proxy source CIDR ingress
* placeholder `bootstrap.apiServer`, API server CIDR, and proxy CIDR values fail rendering

## RBAC Limits

The issuer creates bootstrap token Secrets with names like `bootstrap-token-<token-id>`.

Kubernetes RBAC cannot safely constrain `create` to a dynamic future secret name or prefix. The bastion integration contract currently requires the issuer Secret capability to include:

* `create`
* `delete`

## Chart Docs Workflow

Use:

```bash
make shell
```

Inside the development toolbox:

```bash
make chart-docs
make check-chart-docs
make helm-lint
make verify-values
make check-chart-schema
```

These commands run in the development toolbox and use its baked platformctl for chart README generation, chart linting, and deployment-values verification.
