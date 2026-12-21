#!/usr/bin/env bash

set -euo pipefail

profile="${1:-coverage.out}"
minimum="${2:-65.0}"

if [[ ! "$minimum" =~ ^([0-9]+([.][0-9]+)?|[.][0-9]+)$ ]]; then
  echo "coverage minimum must be a number between 0 and 100: $minimum" >&2
  exit 1
fi

if ! awk -v value="$minimum" 'BEGIN { exit !(value >= 0 && value <= 100) }'; then
  echo "coverage minimum must be a number between 0 and 100: $minimum" >&2
  exit 1
fi

if [[ ! -f "$profile" ]]; then
  echo "coverage profile not found: $profile" >&2
  exit 1
fi

overall="$(
  go tool cover -func="$profile" |
    awk '/^total:/ {
      gsub(/%/, "", $3)
      print $3
    }'
)"

if [[ -z "$overall" ]]; then
  echo "unable to determine overall coverage from $profile" >&2
  exit 1
fi

printf 'Overall coverage: %s%% (minimum: %s%%)\n' "$overall" "$minimum"
awk -v actual="$overall" -v minimum="$minimum" 'BEGIN {
  if (actual + 0 < minimum + 0) {
    exit 1
  }
}' || {
  echo "coverage regression: overall coverage is below the configured minimum" >&2
  exit 1
}

echo "Key package coverage:"
go test -cover \
  ./internal/providers/github \
  ./internal/core/install \
  ./internal/core/version \
  ./internal/core/config
