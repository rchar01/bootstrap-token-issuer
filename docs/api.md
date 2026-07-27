# API

## Endpoints

- `POST /v1/bootstrap-token/issue`
- `POST /v1/bootstrap-token/revoke`
- `GET /healthz`
- `GET /readyz`
- `GET /metrics` on the separate metrics listener when enabled

The bastion-facing API listener serves health, readiness, issue, and revoke only. It does not serve `/metrics`. The metrics listener serves only `/metrics`; API and probe paths return `404` there.

## POST /v1/bootstrap-token/issue

Request:

```json
{
  "user": "alice",
  "reason": "initial-enrollment",
  "ttlSeconds": 900
}
```

Validation rules:

- `user` is required
- `reason` must be one of:
  - `initial-enrollment`
  - `login-recovery`
  - `manual-recovery`
- `ttlSeconds` may be `0` to use the configured default TTL
- TTL must remain within configured bounds

Success response:

```json
{
  "tokenId": "abcdef",
  "expiresAt": "2026-04-02T12:34:56Z",
  "bootstrapKubeconfig": "apiVersion: v1\n..."
}
```

The generated kubeconfig embeds the full bootstrap token and the exact configured `ISSUER_BOOTSTRAP_API_SERVER` value.

Bootstrap tokens use the Kubernetes-required format `[a-z0-9]{6}\.[a-z0-9]{16}`. The response exposes only the six-character token ID separately; the token secret is present only inside `bootstrapKubeconfig`.

The returned kubeconfig authenticates as `system:bootstrap:<tokenId>` and includes the group `system:bootstrappers:platform-users`. Tokens are rendered for Kubernetes bootstrap-token bearer authentication only; the issuer does not require kubeadm discovery or `cluster-info` signing.

The complete credential response is constructed and serialized before its Secret is created. Secret creation is the operation commit point. Writing the already-serialized bytes starts the HTTP response commit boundary; a disconnect or write failure after that point is ambiguous and does not revoke the credential because the caller may have received it.

A timeout, cancellation, lost Kubernetes API response, or other non-definitive Secret-create failure returns `503` with `credential creation outcome uncertain`. The issuer cannot safely determine whether Kubernetes committed that Secret because its RBAC intentionally excludes `get`. It therefore does not retry that token ID or delete by name without the UID and resource version. The candidate, if committed, remains undisclosed and expires normally.

## POST /v1/bootstrap-token/revoke

Request:

```json
{
  "tokenId": "abcdef"
}
```

Success response:

```json
{
  "revoked": true
}
```

`revoked=false` means the Secret was already absent.

Concurrent revokes may return any mix of `revoked=true` and `revoked=false`. The supported guarantee is that successful racing requests leave the Secret absent. Concurrent issue requests arbitrate token-ID collisions through atomic Secret creation; a losing request generates a new token and retries.

## Health

`GET /healthz`:

```json
{
  "status": "ok"
}
```

`GET /readyz`:

```json
{
  "status": "ready"
}
```

## Error Responses

Errors are returned as JSON:

```json
{
  "error": "user is required"
}
```

Status mapping:

- `400`: invalid request
- `409`: token ID collision exhaustion
- `503`: Kubernetes dependency unavailable
- `503`: Kubernetes Secret creation outcome uncertain
- `500`: internal failure
