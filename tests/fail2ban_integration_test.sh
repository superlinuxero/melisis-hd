#!/bin/bash
# Exercise the packaged Melisis filter and the Fail2Ban 1.1.0 iptables action
# with synthetic log records. Run as root on a controlled Debian 13 system:
#   tests/fail2ban_integration_test.sh reject|drop
#
# Requires util-linux unshare, GNU core utilities, awk, Fail2Ban, iptables
# and ip6tables. Firewall tools can trigger normal kernel module autoloading.
# This tests rule installation and removal, not packet delivery or ban expiry.

set -euo pipefail
export LC_ALL=C
export PATH=/usr/sbin:/usr/bin:/sbin:/bin
umask 077

if [[ $# != 1 || ( $1 != reject && $1 != drop ) ]]; then
    echo "Usage: $0 reject|drop" >&2
    exit 2
fi
if (( EUID != 0 )); then
    echo "Run this test explicitly as root in a controlled environment." >&2
    exit 1
fi

mode=$1
project=$(cd -- "$(dirname -- "$0")/.." && pwd)
host_net=$(readlink /proc/self/ns/net)
if [[ ! $host_net =~ ^net:\[[0-9]+\]$ ]]; then
    echo "Unknown parent network namespace" >&2
    exit 1
fi

# Only the parent owns the directory. It removes it after the namespace
# process exits, including when a client, firewall inspection or assertion fails.
work=$(mktemp -d /tmp/melisis-f2b.XXXXXXXX)
trap 'rm -rf -- "$work"' EXIT
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM

# The shell is PID 1 in a fresh PID namespace. Its exit also ends any daemon
# left by a partial start or failed stop. Bound the entire run, including IPC.
timeout -k 5s 180s unshare --net --pid --fork --mount-proc --kill-child \
    /bin/bash -s -- "$host_net" "$work" "$project" "$mode" <<'NAMESPACE'
set -euo pipefail

die() {
    echo "Fail2Ban integration test: $*" >&2
    exit 1
}

child_net=$(readlink /proc/self/ns/net)
[[ $child_net =~ ^net:\[[0-9]+\]$ && $child_net != "$1" && $$ == 1 ]] ||
    die "independent network and PID namespaces required"

work=$2
project=$3
mode=$4
config=$work/config
socket=$work/fail2ban.sock
pidfile=$work/fail2ban.pid
log=$work/ban.log
jail=melisis-hd-lab
chain=f2b-MelisisHDLab
ipv4=192.0.2.15
ipv6=2001:db8::15
export XTABLES_LOCKFILE=$work/xtables.lock

mkdir -p "$config/filter.d" "$config/action.d"
cp -- "$project/fail2ban/filter.d/melisis-hd.conf" "$config/filter.d/"
cp -- /etc/fail2ban/action.d/iptables.conf "$config/action.d/"
: > "$log"

action=iptables
if [[ $mode == drop ]]; then
    # Fail2Ban 1.1.0 has a separate IPv6 blocktype in the standard action.
    action=melisis-drop
    cat > "$config/action.d/$action.conf" <<'ACTION'
[INCLUDES]
before = iptables.conf

[Init]
blocktype = DROP

[Init?family=inet6]
blocktype = DROP
ACTION
fi

cat > "$config/fail2ban.conf" <<CONFIG
[Definition]
socket = $socket
pidfile = $pidfile
logtarget = $work/fail2ban.log
dbfile = :memory:
allowipv6 = yes
CONFIG

cat > "$config/jail.conf" <<JAIL
[$jail]
enabled = true
filter = melisis-hd
logpath = $log
backend = polling
usedns = no
maxretry = 3
findtime = 5m
bantime = 24h
action = ${action}[type=allports, name=MelisisHDLab, chain=INPUT, protocol=all]
JAIL

client() {
    timeout -k 2s 20s fail2ban-client -c "$config" -s "$socket" -p "$pidfile" "$@"
}

# Try a graceful stop even on a partial start. Preserve the original failure
# and show the private log before the parent removes the working directory.
on_exit() {
    local status=$?
    if (( status != 0 )); then
        if [[ -S $socket ]]; then
            client stop >&2 || echo "Private server cleanup failed" >&2
        fi
        if [[ -f $work/fail2ban.log ]]; then
            tail -n 40 -- "$work/fail2ban.log" >&2 || :
        fi
    fi
    exit "$status"
}
trap on_exit EXIT
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM

# Retry only successful observations with a different value. A failed
# command, including a failed producer in a pipeline, terminates the test.
wait_for_output() {
    local expected=$1 actual deadline=$((SECONDS + 30))
    shift
    while :; do
        actual=$("$@")
        [[ $actual != "$expected" ]] || return 0
        (( SECONDS < deadline )) || die "$* returned '$actual', expected '$expected'"
        sleep 0.2
    done
}

# Extract both values from one status response. Missing or duplicate fields
# are malformed output, even when the expected number of bans is zero.
jail_counts() {
    client status "$jail" | awk '
        /Total failed:/ { failed = $NF; nf++ }
        /Currently banned:/ { banned = $NF; nb++ }
        END {
            if (nf != 1 || nb != 1 || failed !~ /^[0-9]+$/ || banned !~ /^[0-9]+$/) exit 1
            print failed, banned
        }'
}

append_event() {
    local timestamp
    timestamp=$(date -u +%Y-%m-%dT%H:%M:%SZ)
    printf '%s [BAN_MELISIS] IP: %s\n' "$timestamp" "$1" >> "$log"
}

# A successful full listing works before on-demand chain creation as well.
# Count only rules appended to our chain, excluding declarations and jumps.
chain_rule_count() {
    "$1" -w 5 -S | awk -v chain="$chain" '
        $1 == "-A" && $2 == chain { rules++ }
        END { print rules + 0 }'
}

check_ban() {
    local tool=$1 address=$2
    shift 2
    wait_for_output 2 chain_rule_count "$tool"
    "$tool" -w 5 -C INPUT -j "$chain"
    "$tool" -w 5 -C "$chain" -s "$address" -j "$@"
}

check_unban() {
    # Exactly one rule remains, and it is RETURN. An inaccessible or missing
    # chain, a stale ban or a failed listing cannot satisfy both checks.
    wait_for_output 1 chain_rule_count "$1"
    "$1" -w 5 -C "$chain" -j RETURN
}

check_shutdown() {
    local table
    table=$("$1" -w 5 -S)
    [[ $'\n'$table == *$'\n-P INPUT '* ]] || die "$1 returned no INPUT policy"
    [[ $table != *"$chain"* ]] || die "$1 still lists $chain after shutdown"
}

client -t
client start
[[ -S $socket && -s $pidfile ]] || die "missing private server socket or PID file"

append_event "$ipv4"
append_event "$ipv6"
append_event "$ipv4"
append_event "$ipv6"
wait_for_output '4 0' jail_counts

# Only the replacement inode receives the third event for each address.
mv -- "$log" "$log.1"
: > "$log"
append_event "$ipv4"
append_event "$ipv6"
wait_for_output '6 2' jail_counts

if [[ $mode == reject ]]; then
    check_ban iptables "$ipv4" REJECT --reject-with icmp-port-unreachable
    check_ban ip6tables "$ipv6" REJECT --reject-with icmp6-port-unreachable
else
    check_ban iptables "$ipv4" DROP
    check_ban ip6tables "$ipv6" DROP
fi

for address in "$ipv4" "$ipv6"; do
    removed=$(client set "$jail" unbanip "$address")
    [[ $removed == 1 ]] || die "expected one manual unban for $address, got '$removed'"
done
wait_for_output '6 0' jail_counts
check_unban iptables
check_unban ip6tables

client stop
deadline=$((SECONDS + 30))
while [[ -e $socket || -e $pidfile ]]; do
    (( SECONDS < deadline )) || die "private server did not finish shutting down"
    sleep 0.2
done
check_shutdown iptables
check_shutdown ip6tables
NAMESPACE

# Report success only after the child and filesystem cleanup both succeed.
rm -rf -- "$work"
trap - EXIT
printf 'Fail2Ban %s integration test passed\n' "$mode"
