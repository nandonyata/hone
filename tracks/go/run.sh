#!/bin/sh
set -eu

mkdir -p "$GOCACHE" "$TMPDIR"
# Reuse precompiled archives from the read-only image without filling /work.
cp -as /opt/gocache/. "$GOCACHE/"

case "$1" in
test)
	target=${2:-TestClamp}
	case "$target" in
		TestClamp|FuzzLabel) ;;
		*) exit 11 ;;
	esac
	cat > solution_test.go
	printf '%s' "$3" > implementation.go
	go test -c -o suite . || exit 10
	if ./suite -test.run "^${target}$" -test.v > results; then
		if ! grep -q "^--- PASS: $target " results; then
			echo "Define and run a test named $target." >&2
			exit 10
		fi
		printf 'PASS\n'
	else
		if ! grep -q "^--- FAIL: $target " results; then
			echo "$target did not complete normally." >&2
			exit 10
		fi
		printf 'FAIL\n'
	fi
	;;
check|gin)
	case "$2" in
		TestExample|TestEdge) ;;
		*) exit 11 ;;
	esac
	cat > solution.go
	[ -n "$3" ] || exit 11
	printf '%s' "$3" > grading_test.go
	export GO111MODULE=on
	if [ "$1" = gin ]; then
		cp /opt/hone/gin/go.mod /opt/hone/gin/go.sum . || exit 11
		export GOFLAGS='-mod=readonly -tags=nomsgpack'
	else
		printf 'module hone-challenge\n\ngo 1.26.0\n' > go.mod
	fi
	go test -c -vet=off -ldflags=-s -o suite . || exit 10
	if ./suite -test.run "^$2$" -test.v -test.timeout=5s > results 2>&1 && grep -q "^--- PASS: $2 " results; then
		printf 'PASS\n'
	else
		head -c 4096 results
	fi
	;;
"")
	cat > main.go
	go build -o solution main.go || exit 10
	printf '%s' "$2" | ./solution || exit 10
	;;
*) exit 11 ;;
esac
