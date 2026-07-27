#!/usr/bin/env bash
set -euo pipefail

podman_bin="${DOCKER_PODMAN_BIN:-/usr/bin/podman}"

if [[ "${1:-}" != "push" ]]; then
	exec "$podman_bin" "$@"
fi

shift
digest_file="$(mktemp "${TMPDIR:-/tmp}/docker-push-digest.XXXXXX")"
trap 'rm -f "$digest_file"' EXIT

status=0
"$podman_bin" push --digestfile "$digest_file" "$@" >&2 || status=$?
if [[ "$status" -ne 0 ]]; then
	exit "$status"
fi

if [[ ! -s "$digest_file" ]]; then
	printf 'podman push did not write an image digest\n' >&2
	exit 1
fi

digest="$(<"$digest_file")"
if [[ ! "$digest" =~ ^sha256:[0-9a-f]{64}$ ]]; then
	printf 'podman push wrote an invalid image digest\n' >&2
	exit 1
fi

printf '%s\n' "$digest"
