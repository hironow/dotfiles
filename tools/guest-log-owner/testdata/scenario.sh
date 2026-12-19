#!/bin/sh
set -eu
cd /tmp
export XDG_STATE_HOME=/tmp/state
logs="$XDG_STATE_HOME/dotfiles/agent-hooks/logs"
mkdir -p "$logs"
uid=$(id -u)
test "$uid" -eq 0
# Two UTC days keep the fixture in range if midnight passes during the test.
day=$(date -u +%F).jsonl
file="$logs/$day"
printf 'one deliberately unreadable line\n' > expected
cp expected "$file"
chmod 644 "$file"
chown 1 "$file"
test "$(stat -c '%u:%a' "$file")" = "1:644"
status=0
./subject log --summary --days 2 > result 2> diagnostic || status=$?
test "$status" -eq 1
grep -F "$day: file owner or type is unsafe" diagnostic
test ! -s result
test "$(stat -c '%u:%a' "$file")" = "1:644"
cmp expected "$file"

# Same file, permissions, directories and reader. Change only the guest UID
# on the file; the reader must now open it and count the fixture's one line.
chown "$uid" "$file"
./subject log --summary --days 2 > result
grep -Eq '"unreadable":1[,}]' result
grep -Eq '"lines":0[,}]' result
