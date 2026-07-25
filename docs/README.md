# Docs Index

This directory contains the repository's operator, contract, and development documentation.

- `api.md`: HTTP endpoint reference for issue, revoke, health, readiness, and metrics behavior.
- `architecture.md`: Service overview, request flow, package responsibilities, and main runtime dependencies.
- `bootstrap-token-issuer-contract.md`: bastion-facing integration contract for reachability, API paths, request and response schema, RBAC, and compatibility rules.
- `charts.md`: chart naming, ownership, RBAC naming, and upstream chart conventions.
- `development.md`: local development workflow, required tools, common commands, and kind-factory-backed smoke-test guidance.
- `helm-chart-contract.md`: required Helm chart behavior, wiring, RBAC, and bastion deployment expectations.
- `operations.md`: runtime configuration, deployment expectations, service-proxy reachability, and operational checks.
- `plans/`: public roadmap and readiness plans for work that is not yet production-complete.
- `release-checklist.md`: release criteria and verification commands required before publishing.
- `runbook.md`: operational procedures for revoke flow, bootstrap API server changes, TTL changes, and readiness troubleshooting.
- `security.md`: trust boundary, secret handling, kubeconfig sensitivity, logging rules, and Kubernetes security expectations.
- `staging-validation.md`: platform-config handoff, real-cluster assertions, redaction rules, and required release evidence.
- `staging-validation-result.schema.json`: machine-readable result contract for the external staging release gate.
