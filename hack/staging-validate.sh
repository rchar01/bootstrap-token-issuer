#!/usr/bin/env bash
set -euo pipefail

script_dir="$(CDPATH='' cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)"
# shellcheck source=auth-revocation.sh
source "$script_dir/auth-revocation.sh"

NAMESPACE="${STAGING_NAMESPACE:-bastion-system}"
kubectl_bin="${KUBECTL_BIN:-kubectl}"
SERVICE_NAME="${STAGING_SERVICE_NAME:-bastion-token-issuer}"
SERVICE_PORT_NAME="${STAGING_SERVICE_PORT_NAME:-http}"
CONFIGMAP_NAME="${STAGING_CONFIGMAP_NAME:-$SERVICE_NAME}"
ISSUE_USER="${STAGING_ISSUE_USER:-staging-validation}"
ISSUE_REASON="${STAGING_ISSUE_REASON:-manual-recovery}"
TTL_SECONDS="${STAGING_TTL_SECONDS:-60}"
EXPECTED_BOOTSTRAP_API_SERVER="${STAGING_BOOTSTRAP_API_SERVER:-}"
EXPECTED_BOOTSTRAP_GROUP="${STAGING_BOOTSTRAP_GROUP:-system:bootstrappers:platform-users}"
REQUEST_TIMEOUT_SECONDS="${STAGING_REQUEST_TIMEOUT_SECONDS:-30}"
REVOKE_PROPAGATION_SECONDS="${STAGING_REVOKE_PROPAGATION_SECONDS:-120}"

SERVICE_PROXY_RESOURCE="${SERVICE_NAME}:${SERVICE_PORT_NAME}"
SERVICE_PROXY_PATH="/api/v1/namespaces/${NAMESPACE}/services/${SERVICE_PROXY_RESOURCE}/proxy"

need_cmd() {
	if ! command -v "$1" >/dev/null 2>&1; then
		printf '%s is required\n' "$1" >&2
		exit 1
	fi
}

kctl() {
	local args=("$kubectl_bin")
	if [[ -n "${KUBECONFIG:-}" ]]; then
		args+=(--kubeconfig "$KUBECONFIG")
	fi
	if [[ -n "${KUBE_CONTEXT:-}" ]]; then
		args+=(--context "$KUBE_CONTEXT")
	fi
	"${args[@]}" "$@"
}

raw_post() {
	local path="$1"
	local body="$2"
	local attempts="${3:-5}"
	local args=("$kubectl_bin")
	local body_file=""
	local response=""
	local attempt

	if [[ -n "${KUBECONFIG:-}" ]]; then
		args+=(--kubeconfig "$KUBECONFIG")
	fi
	if [[ -n "${KUBE_CONTEXT:-}" ]]; then
		args+=(--context "$KUBE_CONTEXT")
	fi

	body_file="$(mktemp "$tmpdir/raw-post.XXXXXX")"
	printf '%s' "$body" >"$body_file"

	for attempt in $(seq 1 "$attempts"); do
		if response="$(timeout "${REQUEST_TIMEOUT_SECONDS}s" "${args[@]}" create --raw "$path" -f "$body_file" 2>/dev/null)"; then
			printf '%s' "$response"
			rm -f "$body_file"
			return 0
		fi
		if [[ "$attempt" -lt "$attempts" ]]; then
			sleep 2
		fi
	done

	rm -f "$body_file"
	return 1
}

contract_fail() {
	printf 'staging validation failed: exact Kubernetes service proxy path did not work: %s\n' "$1" >&2
	exit 1
}

need_cmd "$kubectl_bin"
need_cmd jq
need_cmd timeout

tmpdir="$(mktemp -d)"
issued_token_id=""
revoked="false"

cleanup() {
	if [[ -n "$issued_token_id" && "$revoked" != "true" ]]; then
		raw_post "${SERVICE_PROXY_PATH}/v1/bootstrap-token/revoke" "{\"tokenId\":\"$issued_token_id\"}" >/dev/null 2>&1 || true
	fi
	rm -rf "$tmpdir"
}
trap cleanup EXIT

if [[ -z "$EXPECTED_BOOTSTRAP_API_SERVER" ]]; then
	EXPECTED_BOOTSTRAP_API_SERVER="$(kctl -n "$NAMESPACE" get configmap "$CONFIGMAP_NAME" -o jsonpath='{.data.ISSUER_BOOTSTRAP_API_SERVER}' 2>/dev/null || true)"
fi
if [[ -z "$EXPECTED_BOOTSTRAP_API_SERVER" ]]; then
	printf 'STAGING_BOOTSTRAP_API_SERVER is required when ConfigMap %s/%s is unavailable or does not contain ISSUER_BOOTSTRAP_API_SERVER\n' "$NAMESPACE" "$CONFIGMAP_NAME" >&2
	exit 1
fi

kctl -n "$NAMESPACE" get service "$SERVICE_NAME" >/dev/null
if [[ -z "$(kctl -n "$NAMESPACE" get endpoints "$SERVICE_NAME" -o jsonpath='{.subsets[*].addresses[*].ip}' 2>/dev/null)" ]]; then
	printf 'service %s/%s has no ready endpoints\n' "$NAMESPACE" "$SERVICE_NAME" >&2
	exit 1
fi

if ! health_response="$(kctl get --raw "${SERVICE_PROXY_PATH}/healthz" 2>/dev/null)"; then
	contract_fail "${SERVICE_PROXY_PATH}/healthz"
fi
if [[ "$health_response" != *'"status":"ok"'* ]]; then
	printf 'unexpected healthz response for %s/%s\n' "$NAMESPACE" "$SERVICE_NAME" >&2
	exit 1
fi

if ! ready_response="$(kctl get --raw "${SERVICE_PROXY_PATH}/readyz" 2>/dev/null)"; then
	contract_fail "${SERVICE_PROXY_PATH}/readyz"
fi
if [[ "$ready_response" != *'"status":"ready"'* ]]; then
	printf 'unexpected readyz response for %s/%s\n' "$NAMESPACE" "$SERVICE_NAME" >&2
	exit 1
fi

issue_body="{\"user\":\"$ISSUE_USER\",\"reason\":\"$ISSUE_REASON\",\"ttlSeconds\":$TTL_SECONDS}"
if ! issue_response="$(raw_post "${SERVICE_PROXY_PATH}/v1/bootstrap-token/issue" "$issue_body")"; then
	contract_fail "${SERVICE_PROXY_PATH}/v1/bootstrap-token/issue"
fi

issued_token_id="$(printf '%s' "$issue_response" | tr -d '\n' | sed -n 's/.*"tokenId":"\([^"]*\)".*/\1/p')"
if [[ ! "$issued_token_id" =~ ^[a-z0-9]{6}$ ]]; then
	printf 'issue response did not contain a Kubernetes-format tokenId\n' >&2
	exit 1
fi

bootstrap_kubeconfig="$(printf '%s' "$issue_response" | tr -d '\n' | sed -n 's/.*"bootstrapKubeconfig":"\([^"]*\)".*/\1/p')"
if [[ -z "$bootstrap_kubeconfig" ]]; then
	printf 'issue response missing bootstrapKubeconfig\n' >&2
	exit 1
fi
if ! printf '%s' "$bootstrap_kubeconfig" | grep -Fq "server: $EXPECTED_BOOTSTRAP_API_SERVER"; then
	printf 'bootstrapKubeconfig missing expected bootstrap API server value\n' >&2
	exit 1
fi

bootstrap_kubeconfig_file="$tmpdir/bootstrap-kubeconfig.yaml"
printf '%b' "$bootstrap_kubeconfig" >"$bootstrap_kubeconfig_file"
if ! bootstrap_whoami_json="$("$kubectl_bin" --kubeconfig "$bootstrap_kubeconfig_file" auth whoami -o json 2>/dev/null)"; then
	printf 'bootstrap kubeconfig identity could not be inspected\n' >&2
	exit 1
fi
if ! bootstrap_username="$(jq -er '
	select(type == "object")
	| .status.userInfo.username
	| select(type == "string")
' <<<"$bootstrap_whoami_json" 2>/dev/null)"; then
	printf 'bootstrap kubeconfig authenticated as unexpected bootstrap identity\n' >&2
	exit 1
fi
if [[ "$bootstrap_username" != "system:bootstrap:$issued_token_id" ]]; then
	printf 'bootstrap kubeconfig authenticated as unexpected bootstrap identity\n' >&2
	exit 1
fi
if ! jq -e --arg expected_group "$EXPECTED_BOOTSTRAP_GROUP" '
	select(type == "object")
	| .status.userInfo.groups as $groups
	| if ($groups | type) != "array" then
		false
	  else
		all($groups[]; type == "string")
		and (($groups | index($expected_group)) != null)
	  end
' <<<"$bootstrap_whoami_json" >/dev/null 2>&1; then
	printf 'bootstrap kubeconfig missing expected bootstrap group %s\n' "$EXPECTED_BOOTSTRAP_GROUP" >&2
	exit 1
fi

kctl -n kube-system get secret "bootstrap-token-$issued_token_id" >/dev/null

if ! revoke_response="$(raw_post "${SERVICE_PROXY_PATH}/v1/bootstrap-token/revoke" "{\"tokenId\":\"$issued_token_id\"}")"; then
	contract_fail "${SERVICE_PROXY_PATH}/v1/bootstrap-token/revoke"
fi
if ! revoke_response_is_success "$revoke_response"; then
	printf 'revoke response must be valid JSON with revoked set to true\n' >&2
	exit 1
fi

if kctl -n kube-system get secret "bootstrap-token-$issued_token_id" >/dev/null 2>&1; then
	printf 'bootstrap token secret still exists after revoke\n' >&2
	exit 1
fi
revoked="true"

if wait_for_authentication_rejection "$kubectl_bin" "$bootstrap_kubeconfig_file" "$REVOKE_PROPAGATION_SECONDS" 5; then
	printf 'staging validation completed successfully\n'
	exit 0
fi

if [[ "$AUTH_REJECTION_RESULT" == "authenticated" ]]; then
	printf 'bootstrap kubeconfig still authenticated after revoke propagation wait\n' >&2
else
	printf 'bootstrap authentication did not return an expected rejection while administrative access remained healthy\n' >&2
fi
exit 1
