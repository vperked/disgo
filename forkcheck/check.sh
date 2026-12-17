#!/bin/sh
# Decodes frames.jsonl with this fork and with upstream disgo (from the Go
# module cache or proxy) and compares every field of every result.
# Run from anywhere: sh forkcheck/check.sh
set -eu
here=$(cd "$(dirname "$0")" && pwd)
root=$(dirname "$here")
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
upstream=$(sed -n 's/^\(v[0-9.]*\).*/\1/p' "$root/UPSTREAM")
snowflake=$(sed -n 's/^snowflake \(v[0-9.]*\).*/\1/p' "$root/UPSTREAM")

(cd "$root" && GOWORK=off GOFLAGS=-mod=mod go run ./forkcheck "$here/frames.jsonl") > "$work/fork.txt"

mkdir "$work/up"
cp "$here/main.go" "$work/up/"
cat > "$work/up/go.mod" <<MOD
module forkcheck
go 1.27.0
require (
	github.com/disgoorg/disgo $upstream
	github.com/disgoorg/snowflake/v2 $snowflake
)
MOD
(cd "$work/up" && GOWORK=off GOFLAGS=-mod=mod go mod tidy >/dev/null 2>&1 && GOWORK=off GOFLAGS=-mod=mod go run . "$here/frames.jsonl") > "$work/upstream.txt"

if cmp -s "$work/fork.txt" "$work/upstream.txt"; then
	echo "same as upstream disgo $upstream: $(grep -c '^frame' "$work/fork.txt") frames, $(wc -l < "$work/fork.txt") lines"
else
	diff "$work/upstream.txt" "$work/fork.txt" | head -60
	exit 1
fi
