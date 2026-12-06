#!/bin/sh
# unit.sh - run gofmt, go vet, and go test inside a golang container.
# No host Go toolchain is used. Exits non-zero on any failure.
#
# Usage: sh test/unit.sh
set -u

IMAGE="${GOLANG_IMAGE:-golang:1.26-alpine}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"

timeout 300s docker run --rm \
	-v "$ROOT":/src \
	-w /src \
	-e GOCACHE=/tmp/gocache \
	-e GOFLAGS=-mod=mod \
	"$IMAGE" sh -c 'gofmt -l . && go vet ./... && go test -timeout=120s ./...'