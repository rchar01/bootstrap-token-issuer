#!/usr/bin/env bash
set -euo pipefail

repo_root="$(git rev-parse --show-toplevel 2>/dev/null || pwd)"
KIND_FACTORY_BIN="${KIND_FACTORY_BIN:-kind-factory}"
KIND_FACTORY_PROFILE="${KIND_FACTORY_PROFILE:-bootstrap-token-issuer-it}"
KIND_FACTORY_MODE="${KIND_FACTORY_MODE:-reuse}"
KIND_FACTORY_PROFILES_DIR="${KIND_FACTORY_PROFILES_DIR:-$repo_root/profiles}"
IMAGE_REPOSITORY="${KIND_IMAGE_REPOSITORY:-localhost/bootstrap-token-issuer}"
if [[ -n "${KIND_IMAGE_TAG:-}" ]]; then
	IMAGE_TAG="$KIND_IMAGE_TAG"
	generated_image_tag=false
else
	IMAGE_TAG="e2e-$(date -u +%Y%m%d%H%M%S)-$$"
	generated_image_tag=true
fi
KEEP_CLUSTER="${KEEP_KIND_CLUSTER:-false}"
TOOLBOX_KUBECTL_BIN="${TOOLBOX_KUBECTL_BIN:-/usr/local/bin/kubectl-1.29}"
kind_factory_podman_socket="${KIND_FACTORY_PODMAN_SOCKET:-/run/podman/podman.sock}"
podman_url="unix://$kind_factory_podman_socket"
podman_command=(podman --url "$podman_url")

if [[ -n "${KIND_FACTORY_CLUSTER_NAME:-}" ]]; then
	cluster_name="$KIND_FACTORY_CLUSTER_NAME"
	cluster_owned=false
else
	cluster_name="bti-e2e-$(date -u +%s)-$$"
	cluster_owned=true
fi
if [[ "$KIND_FACTORY_MODE" == "ephemeral" ]]; then
	cluster_owned=true
fi

export KIND_FACTORY_PROFILES_DIR
export KIND_FACTORY_PODMAN_SOCKET="$kind_factory_podman_socket"
export CONTAINER_HOST="$podman_url"
export DOCKER_HOST="$podman_url"

cluster_attempted=false
image_built=false

need_cmd() {
	if ! command -v "$1" >/dev/null 2>&1; then
		printf '%s is required\n' "$1" >&2
		exit 1
	fi
}

need_cmd "$KIND_FACTORY_BIN"
need_cmd podman

if [[ ! -S "$kind_factory_podman_socket" ]]; then
	printf 'rootful Podman socket is unavailable: %s\n' "$kind_factory_podman_socket" >&2
	exit 1
fi

cleanup() {
	local status=$?
	local cleanup_failed=false
	trap - EXIT

	if [[ "$KEEP_CLUSTER" != "true" && "$cluster_attempted" == "true" && "$cluster_owned" == "true" ]]; then
		if ! "$KIND_FACTORY_BIN" down --profile "$KIND_FACTORY_PROFILE" --name "$cluster_name" >/dev/null 2>&1; then
			printf 'failed to remove Kind cluster %s\n' "$cluster_name" >&2
			cleanup_failed=true
		fi
	fi
	if [[ "$generated_image_tag" == "true" && "$image_built" == "true" ]]; then
		if ! "${podman_command[@]}" image rm "$IMAGE_REPOSITORY:$IMAGE_TAG" >/dev/null 2>&1; then
			printf 'failed to remove temporary image %s:%s\n' "$IMAGE_REPOSITORY" "$IMAGE_TAG" >&2
			cleanup_failed=true
		fi
	fi
	if [[ "$status" -eq 0 && "$cleanup_failed" == "true" ]]; then
		status=1
	fi
	exit "$status"
}
trap cleanup EXIT

cluster_attempted=true
"$KIND_FACTORY_BIN" up --profile "$KIND_FACTORY_PROFILE" --name "$cluster_name" --mode "$KIND_FACTORY_MODE" >/dev/null
eval "$("$KIND_FACTORY_BIN" env --profile "$KIND_FACTORY_PROFILE" --name "$cluster_name" --mode "$KIND_FACTORY_MODE")"

if [[ -z "${KIND_FACTORY_KUBECONFIG:-}" || -z "${KIND_FACTORY_CONTEXT:-}" ]]; then
	printf 'kind-factory did not export KIND_FACTORY_KUBECONFIG and KIND_FACTORY_CONTEXT\n' >&2
	exit 1
fi

"${podman_command[@]}" build --platform linux/amd64 --target source-runtime \
	-t "$IMAGE_REPOSITORY:$IMAGE_TAG" -f "$repo_root/Containerfile" "$repo_root"
image_built=true
"$KIND_FACTORY_BIN" image load --profile "$KIND_FACTORY_PROFILE" --name "$cluster_name" --image "$IMAGE_REPOSITORY:$IMAGE_TAG" >/dev/null

KUBECONFIG="$KIND_FACTORY_KUBECONFIG" \
	KUBE_CONTEXT="$KIND_FACTORY_CONTEXT" \
	KUBECTL_BIN="$TOOLBOX_KUBECTL_BIN" \
	KIND_IMAGE_REPOSITORY="$IMAGE_REPOSITORY" \
	KIND_IMAGE_TAG="$IMAGE_TAG" \
	DEV_CONTAINER_HOST_NETWORK=1 \
	DEV_CONTAINER_SKIP_BUILD=1 \
	"$repo_root/scripts/in-container" ./hack/kind-contract.sh
