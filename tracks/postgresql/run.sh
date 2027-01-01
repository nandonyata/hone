#!/bin/sh
set -eu

initdb -D /work/data -U grader -A trust --no-sync --no-locale -E UTF8 > /work/init.log 2>&1 ||
	{ cat /work/init.log >&2; exit 11; }
pg_ctl -D /work/data -l /work/postgres.log -w -t 5 \
	-o "-k /work -c listen_addresses='' -c shared_buffers=16MB -c max_connections=8 -c dynamic_shared_memory_type=mmap -c fsync=off" start >/dev/null ||
	{ cat /work/postgres.log >&2; exit 11; }
exec /usr/bin/python3 /opt/hone/grade.py "$@"
