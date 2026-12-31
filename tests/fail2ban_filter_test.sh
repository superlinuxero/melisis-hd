#!/bin/sh
# Validate the Melisis-HD Fail2Ban filter with synthetic UTC records.
#
# Usage: tests/fail2ban_filter_test.sh [FILTER_PATH]
# FILTER_PATH defaults to fail2ban/filter.d/melisis-hd.conf.
# Requires awk, date, fail2ban-regex, grep, mktemp and standard POSIX tools.
# Runs unprivileged and creates only temporary positive/negative log fixtures.
# It reports skipped execution with status 127 when fail2ban-regex is absent.
# No firewall, Fail2Ban daemon or host log is modified.

set -eu
export LC_ALL=C  # Keep Fail2Ban summary parsing independent of locale.

# Extract the numeric date-template hit count from fail2ban-regex output.
parse_date_template_hits() {
    awk '
        /^Date template hits:/ { in_section = 1; next }
        in_section && /^Lines:/ { exit }
        in_section && /^[|][[:space:]]*\[[0-9]+\]/ {
            line = $0
            sub(/^[|][[:space:]]*\[/, "", line)
            sub(/\].*$/, "", line)
            print line
        }
        in_section && /^\x60-/ { exit }
    '
}

synthetic_date_hits='
Date template hits:
|- [# of hits] date format
|  [6] ^Year-Month-DayT24hour:Minute:SecondZone offset
'
synthetic_count=$(printf '%s\n' "$synthetic_date_hits" | parse_date_template_hits)
if [ "$synthetic_count" != 6 ]; then
    echo "synthetic date template parser test failed" >&2
    printf '%s\n' "$synthetic_date_hits" >&2
    exit 1
fi

filter_path=${1:-fail2ban/filter.d/melisis-hd.conf}
# Fail2Ban itself is optional; do not pretend this regression ran without it.
if ! command -v fail2ban-regex >/dev/null 2>&1; then
    echo "fail2ban-regex is required" >&2
    exit 127
fi

# Synthetic logs stay isolated so no real credentials or host logs are touched.
temporary_directory=$(mktemp -d)
trap 'rm -rf "$temporary_directory"' EXIT HUP INT TERM

timestamp=$(date -u '+%Y-%m-%dT%H:%M:%SZ')
positive_file="$temporary_directory/positive.log"
negative_file="$temporary_directory/negative.log"

cat > "$positive_file" <<EOF
$timestamp [BAN_MELISIS] IP: 192.0.2.15
$timestamp [BAN_MELISIS] IP: 198.51.100.25
$timestamp [BAN_MELISIS] IP: 2001:db8::10
$timestamp [BAN_MELISIS] IP: 2001:db8::
$timestamp [BAN_MELISIS] IP: 2001:db8:1:2:3:4:5:6
$timestamp [BAN_MELISIS] IP: ::1
EOF

cat > "$negative_file" <<EOF
$timestamp [BAN_MELISIS] IP: invalid
$timestamp [BAN_MELISIS] IP: 999.999.999.999
$timestamp [BAN_MELISIS] IP: 192.0.2.15 unexpected text
$timestamp username: [BAN_MELISIS] IP: 192.0.2.15
$timestamp command: [BAN_MELISIS] IP: 192.0.2.15
$timestamp [BAN_MELISIS] IP: 2001:db8:::10
$timestamp [BAN_MELISIS] IP: 2001:db8::gg
$timestamp [BAN_MELISIS] IP: 2001:db8:0:0:0:0:0:0:1
$timestamp [BAN_MELISIS] IP: 2001:db8::1::2
$timestamp [BAN_MELISIS] IP: 1:2:3:4:5:6:7::8
EOF

# Check both valid ban events and malformed/non-matching records.
positive_output=$(fail2ban-regex "$positive_file" "$filter_path")
negative_output=$(fail2ban-regex "$negative_file" "$filter_path")

assert_result() {
    label=$1
    expected_hits=$2
    expected_summary=$3
    output=$4

    if ! printf '%s\n' "$output" | grep -F -x -- "$expected_summary" >/dev/null; then
        echo "$label: unexpected summary" >&2
        printf '%s\n' "$output" >&2
        exit 1
    fi

    actual_hits=$(printf '%s\n' "$output" | parse_date_template_hits)
    if [ "$actual_hits" != "$expected_hits" ]; then
        echo "$label: unexpected date template hits" >&2
        printf '%s\n' "$output" >&2
        exit 1
    fi
}

assert_result positive 6 \
    'Lines: 6 lines, 0 ignored, 6 matched, 0 missed' "$positive_output"
assert_result negative 10 \
    'Lines: 10 lines, 0 ignored, 0 matched, 10 missed' "$negative_output"

echo "positive cases: 6 matched"
echo "negative cases: 10 missed"
echo "timestamps: 16 recognized by fail2ban-regex date template"
