#!/usr/bin/env bash
set -euo pipefail

unformatted="$(gofmt -l ./cmd ./internal ./test)"
if [[ -n "$unformatted" ]]; then
	printf 'gofmt check failed for:\n%s\n' "$unformatted" >&2
	exit 1
fi
