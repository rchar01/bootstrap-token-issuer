#!/usr/bin/env bash
set -euo pipefail

gofmt -l ./cmd ./internal ./test
