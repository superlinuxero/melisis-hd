# Changelog

## 1.0.0

- The maintainer completed a Debian 13 migration from original Melisis,
  preserving configuration, logs and rollback materials.

- Removed terminal-color output and the `fatih/color`, `go-colorable` and
  `go-isatty` modules. Runtime messages remain available as plain text while
  reducing dependency and supply-chain maintenance.

- Removed the legacy Supla fake-shell welcome message; mode 2 now displays the
  existing prompt directly.
- Updated the default Fail2Ban action to the modern `iptables[type=allports]`
  syntax and documented an optional administrator-managed DROP override.
- The maintainer verified the default REJECT and optional DROP actions on
  Debian 13 with Fail2Ban 1.1.0 and iptables using nf_tables. Both automated
  runs passed IPv4 and IPv6 rule installation, log rotation, manual unban
  and temporary chain cleanup.

- Added an unprivileged, explicit-allowlist release build and archive test for
  the static Linux AMD64 distribution.

- Added public installation documentation and SECURITY.md for melisis-hd,
  including manual installation, upgrade, migration and removal procedures.

- Renamed the public project to melisis-hd and standardized runtime paths under
  /etc/melisis-hd and /var/log/melisis-hd.
- Added the logrotate/melisis-hd template with weekly rotation, four numbered
  rotations, 50 MiB size threshold, compression and secure rotated-file modes.

- Validated the timestamp-aware Fail2Ban filter against Fail2Ban 1.1.0 on
  Debian 13. The filter requires an explicit RFC3339 UTC datepattern.

- Removed the unsafe retired mode and its social-engineering response.
- Added strict validation for supported modes 0, 1 and 2.
- Removed plaintext password logging.
- Added unit tests for mode validation and credential-log absence.
- Updated golang.org/x/crypto to v0.62.0 to address the reported reachable
  vulnerabilities in v0.50.0.
- Updated indirect golang.org/x/sys to v0.51.0 and golang.org/x/term to v0.49.0.
- Separated runtime from installation: Melisis refuses real or effective root,
  requires an existing valid configuration, and no longer manages Fail2Ban.
- Retired the unsafe installer in favor of manual administration.
- Secured runtime configuration and log file handling against symlinks and
  non-regular files without creating missing files.
- Sanitized logged usernames and commands, bounded logged fields, validated ban
  IP addresses, and serialized concurrent log writes.
- Documented installation permissions: root:root 0755 for the executable,
  root:melisis-hd 0750 for configuration directories, root:melisis-hd 0640 for
  configuration files, and root:melisis-hd 0660 for log files.
- Added bounded connection admission, SSH/session deadlines, authentication and
  channel limits, and a 4096-byte shell command limit.
- Corrected SSH lifecycle handling for repeated shell requests, additional
  channels, request-draining goroutines and connection-slot release.
- Added explicit ssh.ServerConfig authentication limits and removed shared
  terminal color state from concurrent handlers.
- Added a hardened systemd unit with least privilege,
  filesystem isolation and initial resource limits.
- Added timestamped UTC RFC3339 ban records and repository Fail2Ban filter/jail
  templates with disabled-by-default policy.
- Added namespace, hostname, process-view, IPC and W^X systemd hardening;
  tightened the service umask and explicitly routed output to journald.
