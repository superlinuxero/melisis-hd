#!/bin/sh
# Build the reviewed Melisis-HD Linux AMD64 release archive.
#
# Usage: scripts/build-release.sh VERSION [OUTPUT_DIRECTORY]
# VERSION defaults to no value (and is required); OUTPUT_DIRECTORY defaults to dist/.
# Required tools: go, file, readelf, tar, sha256sum, mktemp, ln and stat.
# Privileges: must run unprivileged; it never installs files or starts services.
# Creates only the archive and SHA256SUMS in the selected output directory.
# Safety: builds and verifies in destination-local staging, refuses existing files,
# and rolls back only files published by this invocation. The two files are not
# published as one atomic transaction, and an external actor can still race an
# untrusted output directory.
set -eu
export LC_ALL=C
umask 022

created_archive=0
created_checksums=0
staging_directory=
archive_path=
checksum_path=
archive_inode=
checksum_inode=

# Remove staging and, after an inode check, only artifacts created by this run.
cleanup() {
    status=$?

    if [ "$created_checksums" -eq 1 ] &&
        [ -n "$checksum_inode" ] &&
        [ "$(stat -c '%i' "$checksum_path")" = "$checksum_inode" ]; then
        rm -f "$checksum_path"
    fi

    if [ "$created_archive" -eq 1 ] &&
        [ -n "$archive_inode" ] &&
        [ "$(stat -c '%i' "$archive_path")" = "$archive_inode" ]; then
        rm -f "$archive_path"
    fi

    if [ -n "$staging_directory" ]; then
        rm -rf "$staging_directory"
    fi

    exit "$status"
}

fail() {
    echo "build-release.sh: $*" >&2
    exit 1
}

########################################################################
# Validate identity and command-line arguments.
########################################################################

#
# Root execution is forbidden because release generation must be unprivileged.
#

if [ "$(id -u)" -eq 0 ]; then
    fail "refusing to build as root"
fi

version=${1:-}
output_directory=${2:-}

if [ "$#" -gt 2 ]; then
    fail "usage: $0 VERSION [OUTPUT_DIRECTORY]"
fi

#
# Reject unexpected characters before checking the numeric dotted version.
#

case "$version" in
    *[!0-9.]*|'')
        fail "version contains unexpected characters"
        ;;
esac

if ! printf '%s' "$version" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$'; then
    fail "version must have the form MAJOR.MINOR.PATCH"
fi

project_root=$(cd "$(dirname -- "$0")/.." && pwd)

if [ -n "$output_directory" ]; then
    output_directory=$(cd "$output_directory" 2>/dev/null && pwd) ||
        fail "output directory does not exist: $output_directory"
else
    output_directory=$project_root/dist
fi

mkdir -p "$output_directory"

archive_name="melisis-hd-$version-linux-amd64.tar.gz"
archive_path=$output_directory/$archive_name
checksum_path=$output_directory/SHA256SUMS

#
# Check regular paths and symlinks, including broken symlinks, before building.
#

if [ -e "$archive_path" ] || [ -L "$archive_path" ]; then
    fail "refusing to overwrite archive: $archive_path"
fi
if [ -e "$checksum_path" ] || [ -L "$checksum_path" ]; then
    fail "refusing to overwrite checksums: $checksum_path"
fi

#
# Fail early when a required inspection or archive tool is unavailable.
#

for tool in go file readelf tar sha256sum mktemp ln stat; do
    if ! command -v "$tool" >/dev/null 2>&1; then
        fail "required tool unavailable: $tool"
    fi
done

#
# Keep staging on the destination filesystem so ln -T can publish atomically.
#

staging_directory=$(mktemp -d "$output_directory/.melisis-hd-release.XXXXXX")
trap cleanup EXIT HUP INT TERM

package_root=$staging_directory/package
temporary_archive=$staging_directory/$archive_name
temporary_checksums=$staging_directory/SHA256SUMS

mkdir -p "$package_root/usr/local/bin"
mkdir -p "$package_root/usr/local/share/doc/melisis-hd"
mkdir -p "$package_root/etc/melisis-hd"
mkdir -p "$package_root/etc/systemd/system"
mkdir -p "$package_root/etc/fail2ban/filter.d"
mkdir -p "$package_root/etc/fail2ban/jail.d"
mkdir -p "$package_root/etc/logrotate.d"

#
# Verify module integrity before compiling reviewed source.
#

(
    cd "$project_root/melisis"
    go mod verify
)

#
# CGO is disabled and GOAMD64=v1 maximizes portability; symbols remain intact.
#

(
    cd "$project_root/melisis"
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 GOAMD64=v1 \
        go build -mod=readonly -trimpath \
        -o "$package_root/usr/local/bin/melisis-hd" .
)

chmod 0755 "$package_root/usr/local/bin/melisis-hd"

#
# Inspect architecture and linkage explicitly before packaging the executable.
#

binary_information=$(file -b "$package_root/usr/local/bin/melisis-hd")
if ! printf '%s' "$binary_information" | grep -Eq 'ELF 64-bit.*x86-64'; then
    fail "built binary is not a Linux AMD64 ELF"
fi
if ! printf '%s' "$binary_information" | grep -F 'statically linked' >/dev/null; then
    fail "built binary is not statically linked"
fi
if ! readelf -d "$package_root/usr/local/bin/melisis-hd" |
    grep -F 'There is no dynamic section' >/dev/null; then
    fail "built binary has a dynamic section"
fi

#
# Copy the explicit allowlist; runtime configuration and logs are excluded.
#

cp "$project_root/README.md"     "$package_root/usr/local/share/doc/melisis-hd/README.md"
cp "$project_root/LICENSE"     "$package_root/usr/local/share/doc/melisis-hd/LICENSE"
cp "$project_root/CHANGELOG.md"     "$package_root/usr/local/share/doc/melisis-hd/CHANGELOG.md"
cp "$project_root/SECURITY.md"     "$package_root/usr/local/share/doc/melisis-hd/SECURITY.md"
cp "$project_root/melisis/melisis.conf.example"     "$package_root/etc/melisis-hd/melisis.conf.example"
cp "$project_root/systemd/melisis-hd.service"     "$package_root/etc/systemd/system/melisis-hd.service"
cp "$project_root/fail2ban/filter.d/melisis-hd.conf"     "$package_root/etc/fail2ban/filter.d/melisis-hd.conf"
cp "$project_root/fail2ban/jail.d/melisis-hd.conf"     "$package_root/etc/fail2ban/jail.d/melisis-hd.conf"
cp "$project_root/logrotate/melisis-hd"     "$package_root/etc/logrotate.d/melisis-hd"

#
# Archive metadata carries root ownership; file modes are least privilege.
#

find "$package_root" -type f ! -path "$package_root/usr/local/bin/melisis-hd" \
    -exec chmod 0644 {} +

#
# The explicit tar list preserves the audited ten-file archive layout.
#

(
    cd "$package_root"
    tar --format=posix --owner=0 --group=0 --numeric-owner \
        --mode='u=rwX,go=rX' -czf "$temporary_archive" \
        usr/local/bin/melisis-hd \
        usr/local/share/doc/melisis-hd/README.md \
        usr/local/share/doc/melisis-hd/LICENSE \
        usr/local/share/doc/melisis-hd/CHANGELOG.md \
        usr/local/share/doc/melisis-hd/SECURITY.md \
        etc/melisis-hd/melisis.conf.example \
        etc/systemd/system/melisis-hd.service \
        etc/fail2ban/filter.d/melisis-hd.conf \
        etc/fail2ban/jail.d/melisis-hd.conf \
        etc/logrotate.d/melisis-hd
)

#
# Generate and verify the checksum while both files remain in staging.
#

(
    cd "$staging_directory"
    sha256sum "$archive_name" > "$temporary_checksums"
    sha256sum --check "$temporary_checksums"
)

#
# Recheck destinations immediately before each no-clobber publication.
#

if [ -e "$archive_path" ] || [ -L "$archive_path" ]; then
    fail "refusing to overwrite archive: $archive_path"
fi
if [ -e "$checksum_path" ] || [ -L "$checksum_path" ]; then
    fail "refusing to overwrite checksums: $checksum_path"
fi

#
# These are separate atomic no-clobber operations, not one atomic transaction.
#
if ! ln -T "$temporary_archive" "$archive_path"; then
    fail "could not publish archive without overwriting"
fi
created_archive=1
archive_inode=$(stat -c '%i' "$archive_path")

if ! ln -T "$temporary_checksums" "$checksum_path"; then
    fail "could not publish checksums; archive was rolled back"
fi
created_checksums=1
checksum_inode=$(stat -c '%i' "$checksum_path")

rm "$temporary_archive" "$temporary_checksums"
created_archive=0
created_checksums=0

echo "created $archive_path"
echo "created $checksum_path"
