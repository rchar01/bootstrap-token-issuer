#!/usr/bin/env bash
set -euo pipefail

install_dir="${INSTALL_DIR:-$PWD/.tmp/bin}"
kind_version=v0.32.0
kubectl_1_29_version=v1.29.15
kubectl_1_35_version=v1.35.7
kind_sha256=50030de23cf40a18505f20426f6a8506bedf13c6e509244bd1fa9463721b0f54
kubectl_1_29_sha256=3473e14c7b024a6e5403c6401b273b3faff8e5b1fed022d633815eb3168e4516
kubectl_1_35_sha256=12e97f9d23a9f6cbb87b89becd6bd291e1a858a3379a4e11e2c822c4c1530052

if [[ "$(uname -s)" != Linux || "$(uname -m)" != x86_64 ]]; then
	printf 'Kind test tools support Linux amd64 only\n' >&2
	exit 1
fi

mkdir -p "$install_dir"
tmpdir="$(mktemp -d)"
trap 'rm -rf "$tmpdir"' EXIT

install_pinned() {
	local name="$1"
	local url="$2"
	local checksum="$3"
	local destination="$install_dir/$name"
	local download="$tmpdir/$name"

	if [[ -x "$destination" ]] && printf '%s  %s\n' "$checksum" "$destination" | sha256sum -c - >/dev/null 2>&1; then
		return
	fi
	curl -fsSL "$url" -o "$download"
	printf '%s  %s\n' "$checksum" "$download" | sha256sum -c -
	install -m 0755 "$download" "$destination"
}

install_pinned "kind-${kind_version}" "https://kind.sigs.k8s.io/dl/${kind_version}/kind-linux-amd64" "$kind_sha256"
install_pinned "kubectl-${kubectl_1_29_version}" "https://dl.k8s.io/release/${kubectl_1_29_version}/bin/linux/amd64/kubectl" "$kubectl_1_29_sha256"
install_pinned "kubectl-${kubectl_1_35_version}" "https://dl.k8s.io/release/${kubectl_1_35_version}/bin/linux/amd64/kubectl" "$kubectl_1_35_sha256"
