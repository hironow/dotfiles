#!/bin/sh
set -eu
cd /tmp
address=127.0.0.1:8080
refused() {
    status=0
    ./subject "$address" 2> diagnostic || status=$?
    test "$status" -eq 1 && grep -q 'connection refused' diagnostic
}
refused
nc -l -p 8080 </dev/null > /dev/null &
listener=$!
# The first successful probe consumes nc's single connection.
i=0
until ./subject "$address" 2>diagnostic; do
    kill -0 "$listener"
    i=$((i + 1))
    test "$i" -lt 100
    sleep 0.05
done
wait "$listener"
refused
