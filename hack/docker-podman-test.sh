#!/usr/bin/env bash
set -euo pipefail

repo_root="$(git rev-parse --show-toplevel 2>/dev/null || pwd)"
mkdir -p "$repo_root/.tmp"
tmpdir="$(mktemp -d "$repo_root/.tmp/docker-podman-test.XXXXXX")"
trap 'rm -rf "$tmpdir"' EXIT
mkdir -p "$tmpdir/tmp"

fake_podman="$tmpdir/podman"
fake_log="$tmpdir/podman.log"
stdout_file="$tmpdir/stdout"
stderr_file="$tmpdir/stderr"
wrapper_status=0

cat >"$fake_podman" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail

printf '%s\n' "$@" >"$FAKE_PODMAN_LOG"

if [[ "$FAKE_PODMAN_MODE" == "delegate" ]]; then
	printf 'delegated stdout\n'
	printf 'delegated stderr\n' >&2
	exit "$FAKE_PODMAN_STATUS"
fi

if [[ "${1:-}" != "push" ]]; then
	printf 'expected push command, got: %s\n' "${1:-<empty>}" >&2
	exit 90
fi
shift

digest_file=""
while [[ "$#" -gt 0 ]]; do
	case "$1" in
	--digestfile)
		if [[ "$#" -lt 2 ]]; then
			printf 'missing --digestfile value\n' >&2
			exit 91
		fi
		digest_file="$2"
		shift 2
		;;
	*)
		shift
		;;
	esac
done

if [[ -z "$digest_file" ]]; then
	printf 'missing --digestfile argument\n' >&2
	exit 92
fi

printf 'podman stdout progress\n'
printf 'podman stderr progress\n' >&2

case "$FAKE_PODMAN_MODE" in
push-success)
	printf '%s\n' 'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa' >"$digest_file"
	;;
push-failure)
	printf 'podman push failed\n' >&2
	exit 42
	;;
push-missing-digest)
	: >"$digest_file"
	;;
push-malformed-digest)
	printf '%s\n' 'sha256:not-a-digest' >"$digest_file"
	;;
*)
	printf 'unexpected fake Podman mode: %s\n' "$FAKE_PODMAN_MODE" >&2
	exit 93
	;;
esac
EOF
chmod 0755 "$fake_podman"

fail() {
	printf '%s\n' "$1" >&2
	exit 1
}

run_wrapper() {
	local mode="$1"
	local podman_status="$2"
	shift 2

	: >"$fake_log"
	: >"$stdout_file"
	: >"$stderr_file"
	set +e
	TMPDIR="$tmpdir/tmp" \
		DOCKER_PODMAN_BIN="$fake_podman" \
		FAKE_PODMAN_LOG="$fake_log" \
		FAKE_PODMAN_MODE="$mode" \
		FAKE_PODMAN_STATUS="$podman_status" \
		"$repo_root/hack/docker-podman.sh" "$@" >"$stdout_file" 2>"$stderr_file"
	wrapper_status=$?
	set -e
}

assert_status() {
	local expected="$1"
	local label="$2"

	if [[ "$wrapper_status" -ne "$expected" ]]; then
		printf '%s returned %s, expected %s\nstdout:\n%s\nstderr:\n%s\n' \
			"$label" "$wrapper_status" "$expected" "$(<"$stdout_file")" "$(<"$stderr_file")" >&2
		exit 1
	fi
}

assert_output() {
	local file="$1"
	local expected="$2"
	local label="$3"
	local actual

	actual="$(<"$file")"
	if [[ "$actual" != "$expected" ]]; then
		printf '%s output was %q, expected %q\n' "$label" "$actual" "$expected" >&2
		exit 1
	fi
}

assert_contains() {
	local file="$1"
	local expected="$2"
	local label="$3"

	if ! grep -Fq "$expected" "$file"; then
		printf '%s did not contain %q:\n%s\n' "$label" "$expected" "$(<"$file")" >&2
		exit 1
	fi
}

assert_digest_file_removed() {
	if compgen -G "$tmpdir/tmp/docker-push-digest.*" >/dev/null; then
		fail 'temporary digest file was not removed'
	fi
}

run_wrapper delegate 17 build --pull .
assert_status 17 'delegated command'
assert_output "$stdout_file" 'delegated stdout' 'delegated stdout'
assert_output "$stderr_file" 'delegated stderr' 'delegated stderr'
mapfile -t delegated_args <"$fake_log"
if [[ "${delegated_args[*]}" != 'build --pull .' ]]; then
	fail "delegated arguments changed: ${delegated_args[*]}"
fi

run_wrapper push-success 0 push codeberg.org/rch/bootstrap-token-issuer:0.3.1
assert_status 0 'successful push'
assert_output "$stdout_file" 'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa' 'successful push stdout'
assert_contains "$stderr_file" 'podman stdout progress' 'successful push stderr'
assert_contains "$stderr_file" 'podman stderr progress' 'successful push stderr'
mapfile -t push_args <"$fake_log"
if [[ "${#push_args[@]}" -ne 4 || "${push_args[0]}" != 'push' || "${push_args[1]}" != '--digestfile' || "${push_args[3]}" != 'codeberg.org/rch/bootstrap-token-issuer:0.3.1' ]]; then
	fail "push arguments were not adapted as expected: ${push_args[*]}"
fi
assert_digest_file_removed

run_wrapper push-failure 0 push codeberg.org/rch/bootstrap-token-issuer:0.3.1
assert_status 42 'failed push'
assert_output "$stdout_file" '' 'failed push stdout'
assert_contains "$stderr_file" 'podman push failed' 'failed push stderr'
assert_digest_file_removed

run_wrapper push-missing-digest 0 push codeberg.org/rch/bootstrap-token-issuer:0.3.1
assert_status 1 'missing digest push'
assert_output "$stdout_file" '' 'missing digest stdout'
assert_contains "$stderr_file" 'podman push did not write an image digest' 'missing digest stderr'
assert_digest_file_removed

run_wrapper push-malformed-digest 0 push codeberg.org/rch/bootstrap-token-issuer:0.3.1
assert_status 1 'malformed digest push'
assert_output "$stdout_file" '' 'malformed digest stdout'
assert_contains "$stderr_file" 'podman push wrote an invalid image digest' 'malformed digest stderr'
assert_digest_file_removed

printf 'Docker Podman compatibility tests passed\n'
