#!/bin/sh
set -eu

mkdir -p "$GOCACHE"
cp -a /opt/gocache/. "$GOCACHE/"

if [ "$1" = test ]; then
	cat > solution_test.go
	printf '%s' "$3" > implementation.go
	go test -c -o suite . || exit 10
	if ./suite -test.run '^TestClamp$' -test.v > results; then
		if ! grep -q '^--- PASS: TestClamp ' results; then
			echo 'Define and run a test named TestClamp.' >&2
			exit 10
		fi
		printf 'PASS\n'
	else
		if ! grep -q '^--- FAIL: TestClamp ' results; then
			echo 'TestClamp did not complete normally.' >&2
			exit 10
		fi
		printf 'FAIL\n'
	fi
else
	cat > main.go
	go build -o solution main.go || exit 10
	printf '%s' "$2" | ./solution || exit 10
fi
