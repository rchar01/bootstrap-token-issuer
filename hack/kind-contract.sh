#!/usr/bin/env bash
set -euo pipefail

kubectl_bin="${KUBECTL_BIN:-kubectl}"
KUBE_CONTEXT="${KUBE_CONTEXT:?KUBE_CONTEXT is required}"
NAMESPACE="${KIND_NAMESPACE:-bastion-system}"
RELEASE_NAME="${KIND_RELEASE_NAME:-bastion-token-issuer}"
IMAGE_REPOSITORY="${KIND_IMAGE_REPOSITORY:-localhost/bootstrap-token-issuer}"
IMAGE_TAG="${KIND_IMAGE_TAG:-e2e}"
BOOTSTRAP_API_SERVER="${KIND_BOOTSTRAP_API_SERVER:-}"
NETWORK_POLICY_ENABLED="${KIND_NETWORK_POLICY_ENABLED:-false}"

SERVICE_NAME="bastion-token-issuer"
SERVICE_PORT_NAME="http"
SERVICE_PROXY_RESOURCE="${SERVICE_NAME}:${SERVICE_PORT_NAME}"
SERVICE_PROXY_PATH="/api/v1/namespaces/${NAMESPACE}/services/${SERVICE_PROXY_RESOURCE}/proxy"

need_cmd() {
	if ! command -v "$1" >/dev/null 2>&1; then
		printf '%s is required\n' "$1" >&2
		exit 1
	fi
}

need_cmd "$kubectl_bin"
need_cmd helm
need_cmd jq
need_cmd timeout

kctl() {
	"$kubectl_bin" --kubeconfig "$KUBECONFIG" --context "$KUBE_CONTEXT" "$@"
}

helmf() {
	helm --kubeconfig "$KUBECONFIG" --kube-context "$KUBE_CONTEXT" "$@"
}

raw_post() {
	local path="$1"
	local body="$2"
	local attempts="${3:-5}"
	local request_timeout="${RAW_REQUEST_TIMEOUT_SECONDS:-30}"
	local response=""
	local body_file=""
	local attempt

	body_file="$(mktemp "$tmpdir/raw-post.XXXXXX")"
	printf '%s' "$body" >"$body_file"
	trap 'rm -f "$body_file"' RETURN

	for attempt in $(seq 1 "$attempts"); do
		if response="$(timeout "${request_timeout}s" "$kubectl_bin" --kubeconfig "$KUBECONFIG" --context "$KUBE_CONTEXT" create --raw "$path" -f "$body_file" 2>/dev/null)"; then
			printf '%s' "$response"
			return 0
		fi
		if [[ "$attempt" -lt "$attempts" ]]; then
			sleep 2
		fi
	done

	return 1
}

contract_fail() {
	printf 'bastion contract failure: exact Kubernetes service proxy path did not work: %s\n' "$1" >&2
	printf 'release blocked: Kubernetes 1.29 and 1.35 are the tested contract targets\n' >&2
	exit 1
}

tmpdir="$(mktemp -d)"
trap 'rm -rf "$tmpdir"' EXIT

if [[ -z "$BOOTSTRAP_API_SERVER" ]]; then
	BOOTSTRAP_API_SERVER="$(kctl config view --minify -o jsonpath='{.clusters[0].cluster.server}')"
	printf 'KIND_BOOTSTRAP_API_SERVER not set; using discovered kind API server %s\n' "$BOOTSTRAP_API_SERVER" >&2
fi
if [[ -z "$BOOTSTRAP_API_SERVER" ]]; then
	printf 'failed to determine bootstrap API server URL\n' >&2
	exit 1
fi

kctl create namespace "$NAMESPACE" --dry-run=client -o yaml | kctl apply -f - >/dev/null

helmf upgrade --install "$RELEASE_NAME" ./charts/bootstrap-token-issuer \
	--namespace "$NAMESPACE" \
	--set image.repository="$IMAGE_REPOSITORY" \
	--set image.tag="$IMAGE_TAG" \
	--set image.pullPolicy=IfNotPresent \
	--set bootstrap.apiServer="$BOOTSTRAP_API_SERVER" \
	--set networkPolicy.enabled="$NETWORK_POLICY_ENABLED" >/dev/null

kctl -n "$NAMESPACE" rollout status deployment/bastion-token-issuer --timeout=180s

for attempt in 1 2 3 4 5 6; do
	if [[ -n "$(kctl -n "$NAMESPACE" get endpoints "$SERVICE_NAME" -o jsonpath='{.subsets[*].addresses[*].ip}' 2>/dev/null)" ]]; then
		break
	fi
	if [[ "$attempt" -eq 6 ]]; then
		printf 'service %s has no ready endpoints\n' "$SERVICE_NAME" >&2
		exit 1
	fi
	sleep 2
done

if ! health_response="$(kctl get --raw "${SERVICE_PROXY_PATH}/healthz" 2>/dev/null)"; then
	contract_fail "${SERVICE_PROXY_PATH}/healthz"
fi
printf 'healthz: %s\n' "$health_response"

if ! create_response="$(raw_post "${SERVICE_PROXY_PATH}/v1/bootstrap-token/issue" '{"user":"alice","reason":"initial-enrollment","ttlSeconds":600}')"; then
	contract_fail "${SERVICE_PROXY_PATH}/v1/bootstrap-token/issue"
fi

token_id="$(printf '%s' "$create_response" | tr -d '\n' | sed -n 's/.*"tokenId":"\([^"]*\)".*/\1/p')"
if [[ -z "$token_id" ]]; then
	printf 'failed to parse tokenId from issue response\n' >&2
	exit 1
fi

if ! printf '%s' "$create_response" | grep -q 'bootstrapKubeconfig'; then
	printf 'issue response missing bootstrapKubeconfig\n' >&2
	exit 1
fi

bootstrap_kubeconfig="$(printf '%s' "$create_response" | tr -d '\n' | sed -n 's/.*"bootstrapKubeconfig":"\([^"]*\)".*/\1/p')"
if [[ -z "$bootstrap_kubeconfig" ]]; then
	printf 'failed to parse bootstrapKubeconfig from issue response\n' >&2
	exit 1
fi

if ! printf '%s' "$bootstrap_kubeconfig" | grep -Fq "server: $BOOTSTRAP_API_SERVER"; then
	printf 'bootstrapKubeconfig missing configured bootstrap api server value\n' >&2
	exit 1
fi

bootstrap_kubeconfig_file="$tmpdir/bootstrap-kubeconfig.yaml"
printf '%b' "$bootstrap_kubeconfig" >"$bootstrap_kubeconfig_file"
bootstrap_username="$("$kubectl_bin" --kubeconfig "$bootstrap_kubeconfig_file" auth whoami -o jsonpath='{.status.userInfo.username}')"
if [[ "$bootstrap_username" != "system:bootstrap:$token_id" ]]; then
	printf 'bootstrap kubeconfig authenticated as an unexpected identity\n' >&2
	exit 1
fi

kctl -n kube-system get secret "bootstrap-token-$token_id" >/dev/null

if ! delete_response="$(raw_post "${SERVICE_PROXY_PATH}/v1/bootstrap-token/revoke" "{\"tokenId\":\"$token_id\"}")"; then
	contract_fail "${SERVICE_PROXY_PATH}/v1/bootstrap-token/revoke"
fi
if ! printf '%s' "$delete_response" | jq -e '.revoked == true' >/dev/null; then
	printf 'revoke response must be valid JSON with revoked set to true\n' >&2
	exit 1
fi

if kctl -n kube-system get secret "bootstrap-token-$token_id" >/dev/null 2>&1; then
	printf 'bootstrap token secret still exists after revoke\n' >&2
	exit 1
fi

last_auth_state=authenticated
for attempt in 1 2 3 4 5 6 7 8 9 10 11 12; do
	auth_error=""
	if auth_error="$("$kubectl_bin" --kubeconfig "$bootstrap_kubeconfig_file" auth whoami 2>&1)"; then
		last_auth_state=authenticated
	else
		last_auth_state=unexpected_failure
		case "$auth_error" in
		*Unauthorized* | *"provide credentials"*)
			if kctl auth whoami >/dev/null 2>&1; then
				printf 'kind-factory-backed API server proxy smoke flow completed successfully\n'
				exit 0
			fi
			last_auth_state=admin_unavailable
			;;
		esac
	fi
	if [[ "$attempt" -lt 12 ]]; then
		sleep 5
	fi
done

if [[ "$last_auth_state" == "authenticated" ]]; then
	printf 'bootstrap kubeconfig still authenticated after revoke propagation wait\n' >&2
else
	printf 'bootstrap authentication did not return an expected rejection while administrative access remained healthy\n' >&2
fi
exit 1
