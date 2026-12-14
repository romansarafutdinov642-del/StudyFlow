#!/bin/sh
set -eu
cd "$(dirname "$0")/.."

packages=$(go list ./...)
packages=$(printf '%s\n' "$packages" | awk '!/^studyflow\/gen\//')
coverpkg=$(printf '%s\n' "$packages" | paste -sd ',' -)

profile=$(mktemp)
trap 'rm -f "$profile"' EXIT
go test -coverpkg="$coverpkg" -coverprofile="$profile" $packages
summary=$(go tool cover -func="$profile")
printf '%s\n' "$summary" | awk '/^total:/ { print; if ($NF+0 < 50) exit 1 }'
