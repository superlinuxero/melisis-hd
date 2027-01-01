# Security policy

## Purpose and threat model

melisis-hd is a defensive SSH honeypot for controlled collection of
connection, authentication and fake-shell activity. It is not a firewall, an
intrusion-prevention guarantee, or a replacement for secure SSH administration.
It must be deployed on an isolated, reviewed host with a deliberate firewall
policy.

The application never executes commands received from clients and does not
store authentication passwords. It still processes hostile network input and
must be treated as exposed security-sensitive software.

## Least privilege

The application refuses to start when either its real or effective UID is 0.
The systemd template uses the dedicated melisis-hd account and grants only
CAP_NET_BIND_SERVICE. It uses NoNewPrivileges, a restrictive umask, protected
filesystem paths, private temporary/device namespaces, kernel and process
hardening, AF_INET/AF_INET6 restrictions and resource limits.

The service unit does not comprehensively block outbound connections. Network
egress must be controlled by the host firewall or an additional deployment
policy.

## Files and configuration

Configuration and logs must already exist as regular non-symlink files.
Opening uses no-follow, close-on-exec and non-blocking flags, followed by
descriptor validation. The runtime does not create, rename or delete log
files. These checks do not make a writable or compromised parent filesystem
safe.

The application opens logs for each operation, so external rename-based
rotation can race with a write. The replacement is validated on the next
operation, but rotation is not claimed to be lossless. Log files are not
tamper-proof or cryptographically immutable.

## Logging and privacy

Usernames and fake-shell commands are sanitized and length-limited before
logging. Authentication passwords are not stored. Commands entered into the
fake shell may nevertheless contain passwords, tokens or other sensitive
text; operators must protect command logs and define retention.

Ban events use RFC3339 UTC timestamps and the validated BAN_MELISIS marker.
Writing a ban event does not itself block an IP. Fail2Ban and the selected
firewall action are separate components.

## Resource limits

Production application limits are compile-time constants, not configuration
values: 100 global connections, 5 connections per source IP, a 15-second SSH
handshake, 60 seconds of session inactivity, a 5-minute absolute session,
3 authentication attempts, 1 accepted SSH session channel, 1 shell emulator
per channel and a 4096-byte command buffer. An inactive fake shell is closed;
the absolute timeout still applies while commands continue. Timeout-related
termination follows the applicable ban-event handling, while admission-limit
rejection alone does not create a ban event.

The systemd unit adds memory, CPU, task and file-descriptor limits. These
application limits complement, but do not replace, kernel, firewall and
systemd controls or eliminate denial-of-service risk.

## Dependencies and validation

Dependencies are reviewed and updated conservatively. Maintainers should run
go vet, go test, the race detector, govulncheck on source and binary, and the
isolated Fail2Ban and logrotate regression scripts before release.

Terminal-color dependencies are intentionally not used by the systemd-managed
runtime. Removing them reduces the dependency graph and the amount of third-
party code requiring supply-chain review without changing security controls.

The maintainer validated service installation and runtime behavior on Debian
13. Isolated Fail2Ban 1.1.0 tests using iptables with the nf_tables backend
confirmed IPv4 and IPv6 rule installation and removal for the default REJECT
action and the optional administrator-managed DROP override. Actual packet
traversal was outside those isolated tests. Automatic 24-hour expiry remains
untested. The maintainer verified production migration and boot enablement
on Debian 13. A complete server reboot remains untested.

A honeypot is not a guarantee against compromise.

## Firewall and Fail2Ban

Melisis-HD never invokes firewall commands and never receives CAP_NET_ADMIN.
Fail2Ban owns ban actions. The default jail is disabled and administrators
must explicitly review and enable it. iptables-nft, legacy iptables and native
nftables actions can differ; compatibility with every backend is not claimed.

Review the effective ignoreip list for trusted administrative addresses.
The jail inherits the [DEFAULT] setting unless a jail override replaces it. Do not publish those addresses in repository configuration.

## Responsible reporting

Do not disclose vulnerabilities, credentials or sensitive logs in public
issues. Until a dedicated security contact is published, report privately to
the repository maintainer through a trusted GitHub channel and include the
affected commit, impact, reproduction and mitigation. Do not invent or use an
unlisted security email address.

## License and attribution

melisis-hd is GPL-3.0 software and preserves attribution to the original
Melisis project and MrZkexe.
