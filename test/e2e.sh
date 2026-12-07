#!/bin/sh
# e2e.sh - end-to-end tests for the cft CLI (go-conftext).
#
# Builds ./cmd/cft inside a golang container (no host Go toolchain) and
# exercises the CLI against fixtures in test/e2e/fixtures, comparing exact
# bytes. Exits 0 only if every check passes.
#
# Usage: sh test/e2e.sh
set -u

IMAGE="${GOLANG_IMAGE:-golang:1.26-alpine}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
FIX="$ROOT/test/e2e/fixtures"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT

fail=0
pass=0

# run <name> <expected-file> <actual-file>
check_bytes() {
	name="$1"; want="$2"; got="$3"
	if cmp -s "$want" "$got"; then
		pass=$((pass + 1))
		printf 'ok   %s\n' "$name"
	else
		fail=$((fail + 1))
		printf 'FAIL %s\n' "$name"
		printf '  --- want ---\n'; sed 's/^/  /' "$want"
		printf '  --- got ----\n'; sed 's/^/  /' "$got"
	fi
}

# run_status <name> <expected-code> <actual-code>
check_status() {
	name="$1"; want="$2"; got="$3"
	if [ "$want" = "$got" ]; then
		pass=$((pass + 1))
		printf 'ok   %s (exit %s)\n' "$name" "$got"
	else
		fail=$((fail + 1))
		printf 'FAIL %s (want exit %s, got %s)\n' "$name" "$want" "$got"
	fi
}

# Build the binary inside the container once, then run all checks against it.
timeout 300s docker run --rm \
	-v "$ROOT":/src \
	-v "$WORK":/work \
	-w /src \
	-e GOCACHE=/tmp/gocache \
	-e GOFLAGS=-mod=mod \
	"$IMAGE" sh -c '
set -u
go build -o /work/cft ./cmd/cft || exit 99

FIX=/src/test/e2e/fixtures
W=/work
fail=0; pass=0

ck() { # name want got
	if cmp -s "$2" "$3"; then pass=$((pass+1)); printf "ok   %s\n" "$1";
	else fail=$((fail+1)); printf "FAIL %s\n" "$1"; echo "  want:"; sed "s/^/    /" "$2"; echo "  got:"; sed "s/^/    /" "$3"; fi
}
cks() { # name want got
	if [ "$2" = "$3" ]; then pass=$((pass+1)); printf "ok   %s (exit %s)\n" "$1" "$3";
	else fail=$((fail+1)); printf "FAIL %s (want %s got %s)\n" "$1" "$2" "$3"; fi
}

# --- global ---
$W/cft --version >$W/o 2>$W/e; cks version 0 $?
printf "cft 0.1.0\n" >$W/x; ck version-text $W/x $W/o

$W/cft --help >$W/o 2>$W/e; cks help 0 $?
grep -q "usage: cft" $W/e; cks help-usage 0 $?

$W/cft bogus >$W/o 2>$W/e; cks unknown-cmd 2 $?
printf "cft: unknown command \"bogus\"\n" >$W/x; ck unknown-msg $W/x $W/e

# --- fmt stdin -> stdout ---
$W/cft fmt <$FIX/article.cft >$W/o 2>$W/e; cks fmt-stdin 0 $?
printf -- "---\ncount: 7500\nmeta:\n  author: Alex\npublished: true\ntags: [ozarks, \"karst, limestone\"]\ntemplate: article\ntitle: Missouri Caves\n---\nMissouri is known as the Cave State, with over 7,500 recorded caves.\n\n-- #map:mermaid\ngraph LR\n    Rolla --> Meramec\n    Rolla --> Onondaga\n\n-- #talk\nVerify latest survey count before publishing v2.\n" >$W/x
ck fmt-article $W/x $W/o

# --- fmt file in place ---
cp $FIX/plain.cft $W/p.cft
$W/cft fmt $W/p.cft >$W/o 2>$W/e; cks fmt-file 0 $?
printf "no frontmatter here\njust text\n" >$W/x; ck fmt-file-bytes $W/x $W/p.cft

# --- fmt file with untyped text body in place (text is ordinary) ---
cp $FIX/text.cft $W/m.cft
$W/cft fmt $W/m.cft >$W/o 2>$W/e; cks fmt-text 0 $?
printf -- "---\ntitle: T\n---\nbody line\n" >$W/x; ck fmt-text-bytes $W/x $W/m.cft

# --- check ok / bad ---
$W/cft check $FIX/plain.cft >$W/o 2>$W/e; cks check-ok 0 $?
printf "%s: ok\n" "$FIX/plain.cft" >$W/x; ck check-ok-msg $W/x $W/o

$W/cft check $FIX/dup.cft >$W/o 2>$W/e; cks check-dup 1 $?

# check stdin ok
$W/cft check <$FIX/plain.cft >$W/o 2>$W/e; cks check-stdin 0 $?

# --- get ---
$W/cft get $FIX/article.cft title >$W/o 2>$W/e; cks get-title 0 $?
printf -- "---\ntitle: Missouri Caves\n---\n" >$W/x; ck get-title-bytes $W/x $W/o

$W/cft get $FIX/article.cft missing >$W/o 2>$W/e; cks get-missing 1 $?
printf "cft: key \"missing\" not found\n" >$W/x; ck get-missing-msg $W/x $W/e

# --- section ---
$W/cft section $FIX/article.cft map >$W/o 2>$W/e; cks section-map 0 $?
printf "graph LR\n    Rolla --> Meramec\n    Rolla --> Onondaga\n" >$W/x; ck section-map-bytes $W/x $W/o

$W/cft section $FIX/article.cft nope >$W/o 2>$W/e; cks section-missing 1 $?
printf "cft: section \"nope\" not found\n" >$W/x; ck section-missing-msg $W/x $W/e

echo "----"
echo "pass=$pass fail=$fail"
[ "$fail" = 0 ]
'
rc=$?
if [ "$rc" = 99 ]; then
	echo "FAIL build" >&2
	exit 1
fi
exit "$rc"