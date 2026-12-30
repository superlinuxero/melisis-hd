# melisis-hd

melisis-hd is a security-hardened SSH honeypot derived from Melisis. It
simulates an SSH service, records selected activity safely, and integrates with
Fail2Ban. It never executes client commands and never records authentication
passwords.

This repository contains source code and configuration templates only. It does
not provide an automated installer, updater, uninstaller, package, download
helper, or service deployment script. Administration is manual and must be
reviewed by the operator.

## Build

Build a static Linux AMD64 executable from the reviewed source:

    cd melisis
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 GOAMD64=v1 go build -trimpath -o melisis-hd .

Verify the resulting ELF with file and readelf -d. Do not run the honeypot as
root during testing.

## Manual installation layout

The operator must install and review these files manually:

- Executable: /usr/local/bin/melisis-hd, root:root, 0755.
- Configuration directory: /etc/melisis-hd, root:melisis-hd, 0750.
- Configuration: /etc/melisis-hd/melisis.conf, root:melisis-hd, 0640.
- Log directory: /var/log/melisis-hd, root:melisis-hd, 0750.
- Ban log: /var/log/melisis-hd/ban.log, root:melisis-hd, 0660.
- Command log: /var/log/melisis-hd/commands.log, root:melisis-hd, 0660.

Start from melisis/melisis.conf.example; it contains no active credentials or
administrator-specific settings. The configured port must not conflict with
the system SSH service. Port 22 is commonly already occupied.

The unit template is systemd/melisis-hd.service. The Fail2Ban templates are
fail2ban/filter.d/melisis-hd.conf and fail2ban/jail.d/melisis-hd.conf. The
logrotate template is logrotate/melisis-hd. None of these files are installed
or activated by the repository.

## Runtime paths and security

The application refuses real or effective UID 0, requires an existing valid
configuration, rejects symlinks and non-regular files, and uses bounded
connection, authentication, session, command and memory-related limits.

The exact Fail2Ban marker remains:

    [BAN_MELISIS]

Ban records use RFC3339 UTC timestamps. Fail2Ban owns firewall operations;
melisis-hd does not invoke firewall commands or require CAP_NET_ADMIN.

Log rotation is external and rename-based. Active logs remain in
/var/log/melisis-hd; rotated files use numbered suffixes and are restricted
by the logrotate postrotate hook. Concurrent operation has not been proven
lossless and requires Debian 13 VM validation.

## Manual operation and removal

Before activation, review the configuration, port ownership, systemd unit,
Fail2Ban policy, firewall action, ownership and permissions. Enable and start
the service only through the operator's normal systemd workflow.

Removal is also manual: stop and disable the service, remove only files
belonging to this installation after preserving required logs, and remove the
corresponding Fail2Ban and logrotate templates. Do not delete historical logs
without an explicit retention decision.

## Testing

The repository includes Go unit and SSH integration tests plus isolated
Fail2Ban and logrotate regression scripts. Use synthetic credentials and
temporary directories. Loopback and Debian 13 system validation are separate
requirements.

## Attribution and license

melisis-hd is a hardened fork of the original Melisis project by MrZkexe.
Original copyright notices and attribution are preserved. The project is
licensed under GPL-3.0; see LICENSE.
