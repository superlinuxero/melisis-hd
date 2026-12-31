#!/bin/bash
# Exercise logrotate retention, compression and permission behavior in isolation.
#
# Usage: tests/logrotate_test.sh
# Requires bash, logrotate, sed, stat, find, grep, zgrep and standard utilities.
# Runs without privilege; the temporary log directory and state file are the
# only modified paths. Missing logrotate is reported as an unexecuted test.
# It verifies weekly-style rotation, four retained files, compression and modes.
set -euo pipefail

# Do not report success when the host lacks the external rotation tool.
if ! command -v logrotate >/dev/null 2>&1; then
    echo "logrotate is unavailable; isolated rotation test not executed" >&2
    exit 127
fi

# All logs and generated configuration remain in a temporary directory.
temporary_directory=$(mktemp -d)
trap 'rm -rf "$temporary_directory"' EXIT HUP INT TERM
log_directory="$temporary_directory/log"
mkdir "$log_directory"
printf 'ban-record-1\n' > "$log_directory/ban.log"
: > "$log_directory/commands.log"

# Substitute only the temporary log path; production configuration is untouched.
configuration="$temporary_directory/melisis"
sed "s#/var/log/melisis-hd#$log_directory#g" logrotate/melisis-hd > "$configuration"
if [ "$(id -u)" -ne 0 ]; then
    current_uid=$(id -u)
    current_gid=$(id -g)
    sed -i \
        -e "s/create 0660 root melisis-hd/create 0660 $current_uid $current_gid/" \
        -e "s/chown root:root/chown $current_uid:$current_gid/" "$configuration"
fi

# Reuse one isolated state file for successive retention checks.
rotate() {
    logrotate -s "$temporary_directory/state" -f "$configuration"
}

rotate
test -f "$log_directory/ban.log.1"
test ! -e "$log_directory/commands.log.1"
test "$(stat -c '%a' "$log_directory/ban.log")" = 660
test "$(stat -c '%a' "$log_directory/ban.log.1")" = 600
grep -Fx 'ban-record-1' "$log_directory/ban.log.1" >/dev/null

for rotation in 2 3 4 5; do
    printf 'ban-record-%s\n' "$rotation" > "$log_directory/ban.log"
    printf 'command-record-%s\n' "$rotation" > "$log_directory/commands.log"
    rotate
done

test -f "$log_directory/ban.log.1"
test -f "$log_directory/ban.log.2.gz"
test -f "$log_directory/ban.log.3.gz"
test -f "$log_directory/ban.log.4.gz"
test ! -e "$log_directory/ban.log.5.gz"
test "$(find "$log_directory" -maxdepth 1 -name 'ban.log.[1-4]*' | wc -l)" -eq 4
test "$(stat -c '%a' "$log_directory/ban.log")" = 660
test "$(stat -c '%a' "$log_directory/ban.log.1")" = 600
test "$(stat -c '%a' "$log_directory/ban.log.2.gz")" = 600
test "$(stat -c '%a' "$log_directory/ban.log.3.gz")" = 600
test "$(stat -c '%a' "$log_directory/ban.log.4.gz")" = 600
grep -Fx 'ban-record-5' "$log_directory/ban.log.1" >/dev/null
zgrep -Fx 'ban-record-4' "$log_directory/ban.log.2.gz" >/dev/null
zgrep -Fx 'ban-record-3' "$log_directory/ban.log.3.gz" >/dev/null
zgrep -Fx 'ban-record-2' "$log_directory/ban.log.4.gz" >/dev/null
grep -Fx 'command-record-5' "$log_directory/commands.log.1" >/dev/null
zgrep -Fx 'command-record-4' "$log_directory/commands.log.2.gz" >/dev/null
echo "isolated logrotate regression test passed"
