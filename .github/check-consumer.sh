#!/bin/sh
# ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
# Use of this source code is governed by a MIT-style license in LICENSE.
set -eu

# Test a consumer against this checkout and any other unreleased modules.
consumer=${1:?usage: check-consumer.sh CONSUMER [DEPENDENCY ...]}
shift
export GOWORK=off CDPATH=
cove=$(cd "$(dirname "$0")/.." && pwd -P)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
mod=$(cd "$tmp" && pwd)/consumer.mod
cat "$consumer/go.mod" > "$mod"

for dir in "$cove" "$@"; do
    path=$(cd "$dir" && pwd -P)
    test -f "$path/go.mod" || { echo "missing $path/go.mod" >&2; exit 1; }
    # Read the checkout's own manifest even if GOFLAGS selects another one.
    name=$(go -C "$path" list -modfile=go.mod -mod=readonly -json=false -m)
    go -C "$consumer" mod edit -modfile="$mod" -json=false -replace="$name=$path"
    printf '%s %s\n' "$name" "$path" >> "$tmp/checkouts"
done

# Keep checksum records separate even when a go.sum lacks its final newline.
for dir in "$consumer" "$cove" "$@"; do
    if [ -f "$dir/go.sum" ]; then
        awk '{ print }' < "$dir/go.sum" >> "$tmp/consumer.sum"
    fi
done

go -C "$consumer" mod tidy -modfile="$mod"

# A replacement can go unused or be superseded by another checkout.
go -C "$consumer" list -modfile="$mod" -mod=readonly -buildvcs=false -deps -test \
    -json=false -f '{{with .Module}}{{.Path}} {{.Dir}}{{end}}' ./... > "$tmp/modules"
while IFS= read -r checkout; do
    if ! grep -Fxq -e "$checkout" "$tmp/modules"; then
        echo "$consumer test build does not include $checkout" >&2
        exit 1
    fi
done < "$tmp/checkouts"

go -C "$consumer" test -modfile="$mod" -mod=readonly -count=1 -p 1 -timeout=120s ./...
