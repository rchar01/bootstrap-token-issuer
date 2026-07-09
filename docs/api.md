# API

## Endpoints

- `POST /v1/bootstrap-token/issue`
- `POST /v1/bootstrap-token/revoke`
- `GET /healthz`
- `GET /readyz`
- `GET /metrics` when enabled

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
- `500`: internal failure
