#!/bin/sh
# Validate a previously generated Melisis-HD release archive.
#
# Usage: tests/release_test.sh [VERSION] [ARCHIVE_DIRECTORY]
# VERSION defaults to 1.0.0; ARCHIVE_DIRECTORY defaults to repository dist/.
# Required tools include awk, cmp, diff, file, find, grep, mktemp, readelf,
# sha256sum and tar. Run unprivileged; all fixtures are created under /tmp.
# The script reads the selected archive but modifies only its private fixtures.
# It checks the ten-file allowlist, metadata, static ELF properties, checksums,
# invalid versions, links and rollback after a simulated publication failure.
set -eu
export LC_ALL=C  # Stable parsing keeps tool output locale-independent.
fail() { echo "release_test.sh: $*" >&2; exit 1; }
[ "$#" -le 2 ] || fail "usage: $0 [VERSION] [ARCHIVE_DIRECTORY]"
root=$(cd "$(dirname -- "$0")/.." && pwd)
version=${1:-1.0.0}
out=${2:-$root/dist}
out=$(cd "$out" 2>/dev/null && pwd) || fail "archive directory does not exist: $out"
name="melisis-hd-$version-linux-amd64.tar.gz"
archive=$out/$name
[ -f "$archive" ] || fail "archive does not exist: $archive"
[ -f "$out/SHA256SUMS" ] || fail "SHA256SUMS does not exist"
for tool in awk cmp diff file find grep mktemp readelf sha256sum tar; do command -v "$tool" >/dev/null 2>&1 || fail "required tool unavailable: $tool"; done
#
# All generated fixtures are temporary so existing release artifacts are never changed.
#

tmp=$(mktemp -d "${TMPDIR:-/tmp}/melisis-hd-release-test.XXXXXX")
trap 'rm -rf "$tmp"' EXIT HUP INT TERM
#
# This allowlist is intentionally exact: unexpected repository or runtime files
# must not enter a release archive.
#

cat > "$tmp/expected" <<'EOF'
etc/fail2ban/filter.d/melisis-hd.conf
etc/fail2ban/jail.d/melisis-hd.conf
etc/logrotate.d/melisis-hd
etc/melisis-hd/melisis.conf.example
etc/systemd/system/melisis-hd.service
usr/local/bin/melisis-hd
usr/local/share/doc/melisis-hd/CHANGELOG.md
usr/local/share/doc/melisis-hd/LICENSE
usr/local/share/doc/melisis-hd/README.md
usr/local/share/doc/melisis-hd/SECURITY.md
EOF
#
# Validate checksum syntax before sha256sum can open any referenced path.
#

checksum_line=$(cat "$out/SHA256SUMS")
checksum_fields=$(printf '%s\n' "$checksum_line" | awk 'NF != 2 { print "invalid" }')
[ -z "$checksum_fields" ] || fail "SHA256SUMS must contain exactly two fields"
checksum_hash=$(printf '%s\n' "$checksum_line" | awk '{print $1}')
checksum_name=$(printf '%s\n' "$checksum_line" | awk '{print $2}')
printf '%s' "$checksum_hash" | grep -Eq '^[[:xdigit:]]{64}$' || fail "SHA256SUMS has an invalid SHA-256 digest"
[ "$checksum_name" = "$name" ] || fail "SHA256SUMS refers to $checksum_name"
case $checksum_name in /*|*/*) fail "SHA256SUMS contains unsafe path";; esac
(cd "$out" && sha256sum --check SHA256SUMS) || fail "SHA256SUMS verification failed"
#
# Inspect names before extraction, rejecting traversal and absolute paths.
#

tar -tzf "$archive" | sort > "$tmp/list"
diff -u "$tmp/expected" "$tmp/list" || fail "archive contents differ from allowlist"
if grep -Eq '(^|/)\.\.?(/|$)|^/' "$tmp/list"; then fail "archive contains unsafe path"; fi
#
# Tar metadata must show root ownership and ordinary file modes only.
#

listing=$(tar -tvzf "$archive")
printf '%s\n' "$listing" | grep -Eq '^-rwxr-xr-x +0/0 +.* usr/local/bin/melisis-hd$' || fail "binary metadata invalid"
[ "$(printf '%s\n' "$listing" | grep -Ec '^-rw-r--r-- +0/0 ')" -eq 9 ] || fail "regular-file permissions invalid"
if printf '%s\n' "$listing" | grep -Eq ' -> |^.* [bcps] '; then fail "archive contains links or special files"; fi
#
# Extraction is confined to a temporary directory, never the host filesystem.
#

mkdir "$tmp/extracted"
tar -xzf "$archive" -C "$tmp/extracted"
binary=$tmp/extracted/usr/local/bin/melisis-hd
file -b "$binary" | grep -Eq 'ELF 64-bit.*x86-64.*statically linked' || fail "binary is not static Linux AMD64 ELF"
if readelf -l "$binary" | grep -q INTERP; then fail "binary has ELF interpreter"; fi
if readelf -d "$binary" | grep -q NEEDED; then fail "binary has dynamic dependencies"; fi
grep -Eq '^enabled[[:space:]]*=[[:space:]]*false' "$tmp/extracted/etc/fail2ban/jail.d/melisis-hd.conf" || fail "Fail2Ban jail is enabled"
if find "$tmp/extracted" -type f \( -name melisis.conf -o -name '*.log' -o -name '*.gz' -o -name AGENTS.md -o -name PROGRESS.md -o -name ROADMAP.md \) | grep -q .; then fail "private documents or runtime files found"; fi
#
# Existing files and broken links are tested in isolated conflict fixtures.
#

conflicts=$tmp/conflicts
mkdir "$conflicts"
conflict_name=melisis-hd-9.9.9-linux-amd64.tar.gz
printf archive > "$conflicts/$conflict_name"
cp "$conflicts/$conflict_name" "$tmp/archive.before"
if "$root/scripts/build-release.sh" 9.9.9 "$conflicts" >"$tmp/a.out" 2>"$tmp/a.err"; then fail "existing archive accepted"; fi
grep -F 'refusing to overwrite archive' "$tmp/a.err" >/dev/null || fail "wrong archive rejection reason"; cmp "$tmp/archive.before" "$conflicts/$conflict_name" || fail "archive changed"
rm "$conflicts/$conflict_name"; printf checksums > "$conflicts/SHA256SUMS"; cp "$conflicts/SHA256SUMS" "$tmp/sums.before"
if "$root/scripts/build-release.sh" 9.9.9 "$conflicts" >"$tmp/s.out" 2>"$tmp/s.err"; then fail "existing checksums accepted"; fi
grep -F 'refusing to overwrite checksums' "$tmp/s.err" >/dev/null || fail "wrong checksum rejection reason"; cmp "$tmp/sums.before" "$conflicts/SHA256SUMS" || fail "checksums changed"
invalid_newline_version=$(printf '1.0.0\n2.0.0')
for invalid_version in '1.0' '1.0.0/evil' 'v1.0.0'; do
    if "$root/scripts/build-release.sh" "$invalid_version" "$tmp" >"$tmp/v.out" 2>"$tmp/v.err"; then
        fail "invalid version was accepted: $invalid_version"
    fi
    grep -F 'version' "$tmp/v.err" >/dev/null || fail "invalid version had an unexpected error"
done
if "$root/scripts/build-release.sh" "$invalid_newline_version" "$tmp" >"$tmp/n.out" 2>"$tmp/n.err"; then fail "real newline version was accepted"; fi
grep -F 'version' "$tmp/n.err" >/dev/null || fail "real newline had an unexpected error"
archive_link=$conflicts/melisis-hd-9.9.9-linux-amd64.tar.gz
ln -s "$tmp/missing-archive" "$archive_link"
archive_link_target=$(readlink "$archive_link")
if "$root/scripts/build-release.sh" 9.9.9 "$conflicts" >"$tmp/l.out" 2>"$tmp/l.err"; then fail "broken archive link was accepted"; fi
grep -F 'refusing to overwrite archive' "$tmp/l.err" >/dev/null || fail "broken archive link had wrong reason"
[ "$(readlink "$archive_link")" = "$archive_link_target" ] || fail "archive link target changed"
rm "$archive_link"
rm "$conflicts/SHA256SUMS"
ln -s "$tmp/missing-checksums" "$conflicts/SHA256SUMS"
checksum_link_target=$(readlink "$conflicts/SHA256SUMS")
if "$root/scripts/build-release.sh" 9.9.9 "$conflicts" >"$tmp/l2.out" 2>"$tmp/l2.err"; then fail "broken checksum link was accepted"; fi
grep -F 'refusing to overwrite checksums' "$tmp/l2.err" >/dev/null || fail "broken checksum link had wrong reason"
[ "$(readlink "$conflicts/SHA256SUMS")" = "$checksum_link_target" ] || fail "checksum link target changed"
rm "$conflicts/SHA256SUMS"

#
# Replace ln only for this isolated test so the second publication fails.
# The test verifies rollback removes only the archive created by this run.
#

publication_bin=$tmp/publication-bin
mkdir "$publication_bin"
cat > "$publication_bin/ln" <<'EOF'
#!/bin/sh
count_file=${MELISIS_LN_COUNT_FILE:?}
count=0
if [ -f "$count_file" ]; then count=$(cat "$count_file"); fi
count=$((count + 1))
printf '%s\n' "$count" > "$count_file"
if [ "$count" -eq 2 ]; then
    echo 'simulated second publication failure' >&2
    exit 73
fi
exec /usr/bin/ln "$@"
EOF
chmod 0755 "$publication_bin/ln"
publication_output=$tmp/publication-output
mkdir "$publication_output"
count_file=$tmp/ln-count
if PATH="$publication_bin:$PATH" MELISIS_LN_COUNT_FILE="$count_file" "$root/scripts/build-release.sh" 9.9.9 "$publication_output" >"$tmp/p.out" 2>"$tmp/p.err"; then
    fail "simulated publication failure was accepted"
fi
[ ! -e "$publication_output/melisis-hd-9.9.9-linux-amd64.tar.gz" ] || fail "archive remained after rollback"
[ ! -e "$publication_output/SHA256SUMS" ] || fail "checksums remained after rollback"
[ ! -L "$publication_output/melisis-hd-9.9.9-linux-amd64.tar.gz" ] || fail "archive link remained after rollback"
[ ! -L "$publication_output/SHA256SUMS" ] || fail "checksum link remained after rollback"
echo "release archive tests passed"
