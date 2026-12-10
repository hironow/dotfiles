#!/bin/sh
set -eu
cd /tmp
release=$(uname -r)
test -n "$release" && test "$(cat /proc/sys/kernel/osrelease)" = "$release"
status=0
./subject --source=/tmp > report || status=$?
test "$status" -le 1
grep -F "kernel-scope - running kernel $release (" report | grep -q '^OK[[:space:]]'
