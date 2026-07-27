# Runbook

## Revoke a Token

Use the revoke API:

```text
POST /v1/bootstrap-token/revoke
```

Request body:

```json
{
  "tokenId": "abcdef"
}
```

Expected result:

- `revoked=true` if the Secret existed and was deleted
- `revoked=false` if it was already absent

## Change Bootstrap API Server Endpoint

- update `ISSUER_BOOTSTRAP_API_SERVER`
- roll the deployment
- issue a fresh bootstrap credential
- confirm the returned kubeconfig contains the new exact API server URL

## Change TTL Bounds

- update min/default/max TTL settings
- verify startup succeeds
- verify issue requests outside the bounds are rejected with `400`

## Check Readiness Failures

If `/readyz` fails:

1. confirm the ServiceAccount, Role, and RoleBinding are installed
2. confirm the Kubernetes API is reachable from the Pod
3. confirm the ServiceAccount can `create` and `delete` Secrets in `kube-system`
4. check NetworkPolicy rules for blocked egress
5. confirm the Secret namespace is still `kube-system`

Readiness uses `SelfSubjectAccessReview`; it does not create or delete a bootstrap token Secret.

## Helm Render Failures

The chart intentionally fails rendering when production-critical placeholder values are left unchanged.

- set `bootstrap.apiServer` to the real bastion-reachable Kubernetes API server URL
- set `networkPolicy.apiServerCIDRs` to the real Kubernetes API server destination CIDR ranges
- set `networkPolicy.apiServerProxyCIDRs` to the real API-server or control-plane source CIDR ranges for service proxy ingress
- keep `service.type=ClusterIP`

## Validate Staging Before Production

Run the `platform-config` staging workflow described in
`staging-validation.md`. Production rollout remains blocked until it passes.
The workflow owns the private kubeconfig, deployment values, candidate rollout,
evidence collection, and rollback.

The underlying application validator is:

```bash
KUBECONFIG=/path/to/staging.kubeconfig \
KUBE_CONTEXT=staging \
STAGING_BOOTSTRAP_API_SERVER=https://staging-api.example.com:6443 \
make staging-validate
```

If validation fails after revoke because the bootstrap kubeconfig still authenticates, increase `STAGING_REVOKE_PROPAGATION_SECONDS` once to account for API server cache propagation. Treat repeated failures as a release blocker.

## Check Metrics Availability

If `/metrics` is missing:

1. confirm `ISSUER_METRICS_ENABLED=true`
2. confirm `ISSUER_METRICS_BIND_ADDR` is distinct from `ISSUER_BIND_ADDR`
3. confirm the caller routes to the metrics listener rather than the bastion API port
4. confirm any ServiceMonitor points at `/metrics`

Do not expose the bastion API listener to monitoring networks as a substitute for routing the separate metrics listener. `/metrics` intentionally returns `404` on the API listener, while health, readiness, issue, and revoke return `404` on the metrics listener.

The application listener is implemented before the chart metrics-isolation phase. Until that separately reviewed chart work provides a metrics Service, leave the chart ServiceMonitor disabled.

`serviceMonitor.enabled=true` intentionally fails chart rendering in Phase 1. Do not bypass the guard or point monitoring at `bastion-token-issuer:http`; Phase 2 must provide the separate metrics Service first.

## Ambiguous Issue Delivery

If a caller disconnects or reports an issue-response transport error, do not assume it received no credential and do not delete a Secret based only on that transport outcome. Response delivery may have started after the issue operation committed. Let the short TTL expire or revoke only when the exact token ID is available through the normal caller workflow; never log or paste the issue response while investigating.

If issue returns `503` with `credential creation outcome uncertain`, Kubernetes may have committed the Secret even though the issuer did not receive the create response. Do not infer non-creation or attempt name-only cleanup. Correlate the redacted `result=uncertain` audit event by request ID and allow the undisclosed candidate to expire; a new issue request uses a new random candidate.

## Incident Notes

- do not paste bootstrap kubeconfigs into tickets or chat
- do not log full bootstrap tokens
- do not log raw token IDs
- use request IDs and `token_id_redacted=true` audit markers to correlate access and audit events
