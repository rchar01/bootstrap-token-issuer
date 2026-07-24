#!/usr/bin/env bash
set -euo pipefail

repo_root="$(git rev-parse --show-toplevel 2>/dev/null || pwd)"
podman_socket="${PODMAN_SOCKET:-${XDG_RUNTIME_DIR:-/run/user/$(id -u)}/podman/podman.sock}"

if [[ ! -S "$podman_socket" ]]; then
	printf 'kind e2e ownership tests skipped: Podman socket is unavailable: %s\n' "$podman_socket"
	exit 0
fi

mkdir -p "$repo_root/.tmp"
tmpdir="$(mktemp -d "$repo_root/.tmp/kind-e2e-test.XXXXXX")"
trap 'rm -rf "$tmpdir"' EXIT
test_repo="$tmpdir/repo"
fake_bin="$tmpdir/bin"
kind_log="$tmpdir/kind-factory.log"
podman_log="$tmpdir/podman.log"
contract_log="$tmpdir/contract.log"
case_output="$tmpdir/case-output.log"

mkdir -p "$test_repo/hack" "$test_repo/scripts" "$fake_bin"
cp "$repo_root/hack/kind-e2e.sh" "$test_repo/hack/kind-e2e.sh"

cat >"$fake_bin/kind-factory" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
printf '%s\n' "$*" >>"$FAKE_KIND_FACTORY_LOG"
case "$1" in
up)
	exit "${FAKE_UP_STATUS:-0}"
	;;
env)
	printf '%s\n' \
		'export KIND_FACTORY_KUBECONFIG=/tmp/fake-kubeconfig' \
		'export KIND_FACTORY_CONTEXT=fake-context'
	;;
down)
	exit "${FAKE_DOWN_STATUS:-0}"
	;;
esac
EOF

cat >"$fake_bin/podman" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
printf '%s\n' "$*" >>"$FAKE_PODMAN_LOG"
EOF

cat >"$test_repo/scripts/in-container" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
printf '%s\n' "$*" >>"$FAKE_CONTRACT_LOG"
exit "${FAKE_CONTRACT_STATUS:-0}"
EOF

chmod 0755 "$fake_bin/kind-factory" "$fake_bin/podman" "$test_repo/scripts/in-container"

reset_logs() {
	: >"$kind_log"
	: >"$podman_log"
	: >"$contract_log"
}

run_e2e() {
	local expected_status="$1"
	shift
	local actual_status=0

	: >"$case_output"
	set +e
	(
		cd "$test_repo"
		env \
			PATH="$fake_bin:$PATH" \
			GIT_CEILING_DIRECTORIES="$repo_root" \
			FAKE_KIND_FACTORY_LOG="$kind_log" \
			FAKE_PODMAN_LOG="$podman_log" \
			FAKE_CONTRACT_LOG="$contract_log" \
			KIND_FACTORY_BIN=kind-factory \
			KIND_FACTORY_PODMAN_SOCKET="$podman_socket" \
			KIND_FACTORY_PROFILE=ownership-test \
			"$@" \
			./hack/kind-e2e.sh
	) >"$case_output" 2>&1
	actual_status=$?
	set -e

	if [[ "$actual_status" -ne "$expected_status" ]]; then
		printf 'kind e2e test expected status %s, got %s\n' "$expected_status" "$actual_status" >&2
		printf '%s\n' "$(<"$case_output")" >&2
		exit 1
	fi
}

assert_down_count() {
	local expected="$1"
	local actual
	actual="$(grep -c '^down ' "$kind_log" || true)"
	if [[ "$actual" -ne "$expected" ]]; then
		printf 'kind e2e test expected %s down calls, got %s\n' "$expected" "$actual" >&2
		exit 1
	fi
}

assert_generated_name_reused_for_down() {
	local up_line down_line
	local -a up_args down_args
	up_line="$(grep '^up ' "$kind_log")"
	down_line="$(grep '^down ' "$kind_log")"
	read -ra up_args <<<"$up_line"
	read -ra down_args <<<"$down_line"
	if [[ "${up_args[4]}" != "${down_args[4]}" || "${up_args[4]}" != bti-e2e-* ]]; then
		printf 'kind e2e test did not clean the generated cluster name\n' >&2
		exit 1
	fi
}

reset_logs
run_e2e 0 KIND_FACTORY_CLUSTER_NAME= KIND_FACTORY_MODE=reuse
assert_down_count 1
assert_generated_name_reused_for_down
grep -q '^image load ' "$kind_log"
grep -q ' image rm ' "$podman_log"
test -s "$contract_log"

reset_logs
run_e2e 0 KIND_FACTORY_CLUSTER_NAME=existing-cluster KIND_FACTORY_MODE=reuse
assert_down_count 0

reset_logs
run_e2e 42 KIND_FACTORY_CLUSTER_NAME=existing-cluster KIND_FACTORY_MODE=reuse FAKE_UP_STATUS=42
assert_down_count 0

reset_logs
run_e2e 42 KIND_FACTORY_CLUSTER_NAME= KIND_FACTORY_MODE=reuse FAKE_UP_STATUS=42
assert_down_count 1
assert_generated_name_reused_for_down

reset_logs
run_e2e 0 KIND_FACTORY_CLUSTER_NAME=existing-cluster KIND_FACTORY_MODE=ephemeral
assert_down_count 1

reset_logs
run_e2e 0 KIND_FACTORY_CLUSTER_NAME= KIND_FACTORY_MODE=reuse KEEP_KIND_CLUSTER=true
assert_down_count 0

reset_logs
run_e2e 1 KIND_FACTORY_CLUSTER_NAME= KIND_FACTORY_MODE=reuse FAKE_DOWN_STATUS=7
assert_down_count 1

printf 'kind e2e ownership tests passed\n'
