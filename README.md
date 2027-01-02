# melisis-hd

melisis-hd is a defensive SSH honeypot and a security-hardened fork of
[Melisis](https://github.com/MrZkexe/Melisis). It prioritizes simplicity,
maintainability and least privilege. The original project and copyright
attribution are preserved; see LICENSE.

Installation and maintenance of version 1.0.0 are manual. The Linux AMD64
archive includes the executable, service templates and documentation.

## Differences from the original Melisis

melisis-hd removes Troll Mode (mode 3) and its social-engineering
counterattack functionality. It also removes authentication-password logging,
rejects real or effective UID 0, separates firewall actions from the
honeypot, updates dependencies, validates configuration and log files,
sanitizes and bounds logged input, limits connections and sessions, hardens
systemd, adds timestamped Fail2Ban integration, and uses external secure
logrotate rotation.

The runtime deliberately uses plain standard-library logging rather than
terminal-color support. This keeps the systemd-oriented executable smaller and
reduces unnecessary dependency and supply-chain maintenance.

### Removal of Troll Mode (mode 3)

Mode 3 was deliberately removed because melisis-hd is exclusively a defensive
security tool. Only modes 0, 1 and 2 are supported. A configuration containing
mode 3 is rejected at startup; it is never silently converted to another
mode. The removed counterattack payload and instructions are not reproduced.

## Operating modes

- Mode 0 (high protection) records one validated ban event immediately for
  the accepted TCP peer and closes the connection.
- Mode 1 (fake SSH) performs the SSH handshake but rejects password
  authentication, so no client is authenticated and no shell channel is
  provided. An incomplete handshake or rejected authentication follows the
  connection failure path, which records its validated ban event.
- Mode 2 (fake shell) accepts the bounded fake-shell session after the
  application callback accepts the synthetic password. This is not
  authentication against a real system account. On session termination the
  emulator records a validated ban event and closes the session.

The exact event format is timestamp followed by [BAN_MELISIS] IP: address.
Writing an event is not the same as blocking an address: Fail2Ban must read
ban.log and successfully apply its configured firewall action. No real shell
is provided, client input is never executed as a host command, and
authentication passwords are not stored.

## Connection and session limits

Production limits are compile-time constants and cannot be changed through
`melisis.conf`:

| Resource | Limit |
|---|---:|
| Global concurrent connections | 100 |
| Concurrent connections per source IP | 5 |
| SSH handshake timeout | 15 seconds |
| Session inactivity timeout | 60 seconds |
| Absolute session duration | 5 minutes |
| Authentication attempts | 3 |
| Accepted SSH session channels | 1 |
| Shell emulators per channel | 1 |
| Maximum command buffer | 4096 bytes |

An inactive fake shell is disconnected automatically after its inactivity
timeout. The absolute session timeout applies even while the client continues
sending commands. Timeout-related termination follows the applicable
connection or session ban-event handling logic; admission-limit rejection by
itself does not generate a ban event. These application limits complement, but
do not replace, kernel, firewall and systemd resource controls.

## Requirements and compatibility

The primary validation target is Debian 13 on Linux AMD64. Runtime operation
uses the statically linked Go executable, systemd, and existing regular
configuration and log files. Fail2Ban and logrotate are optional integrations
but required for the documented ban and rotation workflow. The selected
Fail2Ban firewall action must be supported by the host firewall backend.

Compatibility with every Linux distribution, kernel, systemd version or
firewall implementation is not claimed.

The binary installation below requires GNU tar, gzip and sha256sum. Go and
Git are needed only for development.

## Filesystem layout

| Path | Owner | Mode |
|---|---|---|
| /usr/local/bin/melisis-hd | root:root | 0755 |
| /usr/local/share/doc/melisis-hd/README.md | root:root | 0644 |
| /usr/local/share/doc/melisis-hd/LICENSE | root:root | 0644 |
| /usr/local/share/doc/melisis-hd/CHANGELOG.md | root:root | 0644 |
| /usr/local/share/doc/melisis-hd/SECURITY.md | root:root | 0644 |
| /etc/melisis-hd/ | root:melisis-hd | 0750 |
| /etc/melisis-hd/melisis.conf.example | root:root | 0644 |
| /etc/melisis-hd/melisis.conf | root:melisis-hd | 0640 |
| /var/log/melisis-hd/ | root:melisis-hd | 0750 |
| /var/log/melisis-hd/ban.log | root:melisis-hd | 0660 |
| /var/log/melisis-hd/commands.log | root:melisis-hd | 0660 |
| /etc/systemd/system/melisis-hd.service | root:root | 0644 |
| /etc/fail2ban/filter.d/melisis-hd.conf | root:root | 0644 |
| /etc/fail2ban/jail.d/melisis-hd.conf | root:root | 0644 |
| /etc/logrotate.d/melisis-hd | root:root | 0644 |
| rotated logs | root:root | 0600 |

## Fresh installation from the binary archive

Use this procedure on Debian 13 AMD64 with systemd. For an existing
installation, follow the upgrade or migration section instead. Stop on any
unexpected result. Keep an independent administrative SSH
session available throughout setup.

### 1. Prepare the host

    sudo apt update
    sudo apt install systemd fail2ban iptables logrotate iproute2 ca-certificates tar gzip coreutils
    sudo ss -ltnp
    sudo systemctl status ssh

Protect administrative SSH access and ensure the honeypot does not bind the
same address and port as the real SSH service.

### 2. Check fresh-install destinations

Check that both account lookups return exit status 2 (name absent) and the
path check prints nothing. Stop and review any conflict or lookup error:

    getent group melisis-hd; echo "Group lookup status: $?"
    getent passwd melisis-hd; echo "User lookup status: $?"
    for path in /usr/local/share/doc/melisis-hd /usr/local/bin/melisis-hd /etc/melisis-hd \
        /var/log/melisis-hd /etc/systemd/system/melisis-hd.service \
        /etc/fail2ban/filter.d/melisis-hd.conf \
        /etc/fail2ban/jail.d/melisis-hd.conf \
        /etc/fail2ban/jail.d/melisis-hd.local /etc/fail2ban/action.d/melisis-hd-iptables.conf \
        /etc/logrotate.d/melisis-hd; do
        if [ -e "$path" ] || [ -L "$path" ]; then
            echo "existing destination; stop and review: $path" >&2
        fi
    done

### 3. Verify and extract the archive

When available, obtain `melisis-hd-1.0.0-linux-amd64.tar.gz` and `SHA256SUMS` from the
project release page through a trusted channel. In a private working directory,
verify that the manifest names the archive and that its check reports OK.
Inspect the listing before extracting anything as root.

[Project release page](https://github.com/superlinuxero/melisis-hd/releases)

    sha256sum --check SHA256SUMS
    tar -tzvf melisis-hd-1.0.0-linux-amd64.tar.gz

Checksums verify downloaded bytes, but do not authenticate the publisher
unless obtained through a trusted channel. Expect ten regular files with
relative paths matching the executable, four documents and five templates
in the filesystem table. Reject links, unexpected members and unsafe paths.
Create the account, then extract the archive exactly once:

    sudo groupadd --system melisis-hd
    sudo useradd --system --gid melisis-hd --home-dir /nonexistent \
        --no-create-home --shell /usr/sbin/nologin melisis-hd
    sudo tar --keep-old-files \
        -zxvf melisis-hd-1.0.0-linux-amd64.tar.gz -C /

`--keep-old-files` refuses existing files. Extraction is not transactional.
If it fails, stop and inspect the partially extracted paths before proceeding.

### 4. Initialize configuration and logs

Run this block once. It checks all three destinations as root before creating
any runtime file. Stop if the block reports an error.

    sudo sh -eu <<'INIT'
    install -d -o root -g melisis-hd -m 0750 /etc/melisis-hd /var/log/melisis-hd
    for path in /etc/melisis-hd/melisis.conf /var/log/melisis-hd/ban.log /var/log/melisis-hd/commands.log; do
        if [ -e "$path" ] || [ -L "$path" ]; then
            printf 'Initialization stopped: %s already exists\n' "$path" >&2
            exit 1
        fi
    done
    install -o root -g melisis-hd -m 0640 /etc/melisis-hd/melisis.conf.example \
        /etc/melisis-hd/melisis.conf
    install -o root -g melisis-hd -m 0660 /dev/null /var/log/melisis-hd/ban.log
    install -o root -g melisis-hd -m 0660 /dev/null /var/log/melisis-hd/commands.log
    INIT

After successful initialization, edit the active configuration:

    sudo editor /etc/melisis-hd/melisis.conf

### 5. Activate the service

The example sets `ip = 0.0.0.0`, `port = 22` and `mode = 0`. Review the bind address, port and
mode before starting. Confirm a separate administrative SSH login succeeds.

    sudo systemd-analyze verify /etc/systemd/system/melisis-hd.service
    sudo systemctl daemon-reload
    sudo systemctl enable --now melisis-hd.service
    sudo systemctl status melisis-hd.service

The unit grants only `CAP_NET_BIND_SERVICE`, so the service account can bind
port 22 without running the honeypot as root.

### 6. Configure Fail2Ban

The distributed jail is disabled. Review trusted administrative addresses
before enabling it. An `ignoreip` setting in Fail2Ban's `[DEFAULT]` section
is inherited unless the jail overrides it. Leave it inherited when it already
covers your management addresses. A jail-specific value replaces the list,
so include every exclusion the jail should keep. To maintain shared exclusions,
edit `ignoreip` under `[DEFAULT]` in a local file such as
`/etc/fail2ban/jail.local`. Review the effect on all inheriting jails.

Edit `/etc/fail2ban/jail.d/melisis-hd.local` and enable the jail:

    [melisis-hd]
    enabled = true

The defaults are `maxretry=3`, `findtime=5m`, `bantime=24h`, all ports and all
protocols. The counter counts ban events, not individual password attempts.

Fail2Ban 1.1.0's standard `iptables` action uses REJECT by default for IPv4
and IPv6. Administrators may prefer DROP, but hardened kernels can lack the
modules required by the default REJECT action. Counters alone do not prove that
firewall rules were installed; inspect Fail2Ban logs and the actual IPv4 and
IPv6 rules. Do not weaken kernel hardening to work around a missing module.

For an intentional DROP policy, create this optional local action as
`/etc/fail2ban/action.d/melisis-hd-iptables.conf`:

    [INCLUDES]
    before = iptables.conf

    [Definition]
    type = allports

    [Init]
    blocktype = DROP

    [Init?family=inet6]
    blocktype = DROP

For DROP, add this line to the existing `[melisis-hd]` section of the local jail:

    action = melisis-hd-iptables[name=MelisisHD, chain=INPUT, protocol=all]

Fail2Ban 1.1.0 has family-specific parameter limitations; validate both IPv4
and IPv6 rules on the target host. This optional action is not shipped in the
release archive and the global `iptables.conf` files must remain untouched.

Check actual ban log records against the installed filter. A fresh, empty log
produces no matches. Repeat the check after the honeypot records a ban event.

    sudo fail2ban-regex /var/log/melisis-hd/ban.log /etc/fail2ban/filter.d/melisis-hd.conf

After choosing the action, validate the configuration and apply it:

    sudo fail2ban-client -t
    sudo systemctl enable --now fail2ban
    sudo systemctl reload fail2ban
    sudo fail2ban-client status melisis-hd
    sudo fail2ban-client get melisis-hd ignoreip

Confirm the effective exclusions before testing from a separate, non-trusted
test address. While a ban is active, inspect the matching address family:

    sudo iptables -S INPUT
    sudo iptables -S f2b-MelisisHD
    sudo ip6tables -S INPUT
    sudo ip6tables -S f2b-MelisisHD

Look for the INPUT jump and a source rule for the banned address with the
selected target. Chains can be created on the first ban for each family.
After a controlled test, use `fail2ban-client set melisis-hd unbanip ADDRESS`
as an administrator with the test address and check that its rule disappears.

### 7. Check log rotation

The archive installs the logrotate policy. Check configuration parsing without
rotating logs and confirm that the host schedules logrotate:

    sudo logrotate --debug /etc/logrotate.conf
    systemctl list-timers --all logrotate.timer

## Logging and rotation

ban.log contains timestamped ban events. commands.log contains sanitized,
bounded fake-shell command records. Commands may still contain sensitive
information even though authentication passwords are not logged.

logrotate performs weekly rename-based rotation with rotate 4, maxsize 50M,
compression, delayed compression and numbered historical files. Four retained
rotations do not necessarily represent four weeks because maxsize is checked
when logrotate runs. No service restart is intended. Rotation is not claimed
to be lossless while Melisis-HD and Fail2Ban are simultaneously active.

## Manual upgrade

Verify the new checksum and inspect the ten members as for a fresh install.
Extract to an empty staging directory as an unprivileged user. Save private
copies of the current executable, configuration, integration files and local
overrides with their ownership and modes. Record which service and jail are
enabled. Stop the affected service and its jail if active, then preserve the
logs. Leave other jails running.

Install the reviewed executable as root:root, mode 0755. Compare the staged
templates with the installed versions and merge only intended changes. Keep
the active configuration, local overrides and existing logs. Validate the
unit and Fail2Ban configuration, reload systemd, then start the service and
reload Fail2Ban as applicable. Verify service status, the listener, new log
entries, effective exclusions and administrative SSH access.

## Migration from original Melisis

Keep the original installation and private backups available for rollback.
Install Melisis-HD under its own account and paths on an unused listener.
Translate the configuration to a supported mode and keep historical logs
separate. Test the new listener and administrative SSH independently.

At cutover, stop and disable the original unit and disable its jail in local
configuration. Validate and reload Fail2Ban. Confirm the intended port is
free, update the Melisis-HD bind settings and restart its unit. Check the
listener for each intended address family, ban-event logging and jail status.
Verify an independent administrative login before closing the original session.

## Rollback

Stop the replacement service and disable its jail before reusing the listener.
For an upgrade, restore the saved executable, configuration and integration
files with their original permissions. For a migration, disable the replacement unit at boot and restore the previous
listener and the original service and jail enablement. Preserve logs from
both installations. Validate the restored configuration, reload systemd and
Fail2Ban, start the intended service and verify its listener and administrative
SSH access.

## Manual uninstallation

Stop and disable the unit, stop only its Fail2Ban jail, and inspect local
Fail2Ban overrides for orphaned references:

    sudo systemctl stop melisis-hd.service
    sudo systemctl disable melisis-hd.service

If the jail is active, run `sudo fail2ban-client stop melisis-hd`.
After preserving backups, remove the four packaged documents listed above if
no longer needed. Remove a local DROP action only if no other jail uses it.
Check shared Fail2Ban files and local overrides for references before removing
the filter, jail or logs. Do not automatically edit or delete shared files.
Remove mandatory software and service integration files individually:

    sudo rm /usr/local/bin/melisis-hd
    sudo rm /etc/systemd/system/melisis-hd.service
    sudo rm /etc/fail2ban/filter.d/melisis-hd.conf
    sudo rm /etc/fail2ban/jail.d/melisis-hd.conf
    sudo rm /etc/fail2ban/jail.d/melisis-hd.local
    sudo rm /etc/logrotate.d/melisis-hd
    sudo systemctl daemon-reload

Keep /etc/melisis-hd and /var/log/melisis-hd unless deletion is explicitly
approved. If approved, remove only named files after a final backup:

    sudo rm /etc/melisis-hd/melisis.conf
    sudo rm /etc/melisis-hd/melisis.conf.example
    sudo rm /var/log/melisis-hd/ban.log
    sudo rm /var/log/melisis-hd/commands.log

Validate Fail2Ban before reloading it. Remove the dedicated account and group
only after checking that no other resource uses them:

    sudo fail2ban-client -t
    sudo systemctl reload fail2ban
    sudo userdel melisis-hd

Check whether the dedicated group still exists after account removal. If it
remains unused, remove it with `sudo groupdel melisis-hd`. Retain the account
and group while preserved files depend on their numeric IDs.

Do not use wildcard or broad recursive deletion commands.

## Build and test from the source repository

Build the candidate archive from reviewed source (as an unprivileged user):

    scripts/build-release.sh 1.0.0
    tests/release_test.sh 1.0.0

To use an output directory other than `dist/`, create it first:

    RELEASE_DIR=$(mktemp -d /tmp/melisis-release.XXXXXX)
    scripts/build-release.sh 1.0.0 "$RELEASE_DIR"
    tests/release_test.sh 1.0.0 "$RELEASE_DIR"


The minimum Go version is 1.26.2, as declared by melisis/go.mod. Run these
commands from the repository root unless noted:

    cd melisis
    go vet ./...
    go test -v -count=1 -timeout=90s ./...
    go test -race -count=10 -timeout=180s ./...
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 GOAMD64=v1 \
        go build -trimpath -o melisis-hd .
    file melisis-hd
    readelf -d melisis-hd
    govulncheck ./...
    govulncheck -mode=binary ./melisis-hd

From the repository root, run the integration scripts:

    bash tests/fail2ban_filter_test.sh
    bash tests/logrotate_test.sh

The Fail2Ban script requires fail2ban-regex. The logrotate script uses only
temporary directories and an isolated state file. Optionally run Gitleaks
locally before publication; do not upload repository data to an external
service.

### Optional privileged Fail2Ban integration test

The source repository includes `tests/fail2ban_integration_test.sh`.
The binary release archive omits this script.

In a controlled Linux validation environment, an administrator can run the
isolated firewall test independently of build, installation and Go tests:

    sudo tests/fail2ban_integration_test.sh reject
    sudo tests/fail2ban_integration_test.sh drop

The maintainer ran both modes successfully on Debian 13 with Fail2Ban 1.1.0
and iptables using the nf_tables backend. Both runs verified IPv4 and IPv6
rule installation, manual unban and chain removal.

The test requires root, `unshare`, Fail2Ban 1.1.0, `iptables`, `ip6tables` and
the corresponding kernel support. It creates one private network namespace,
private Fail2Ban state and synthetic IPv4/IPv6 events, then verifies counters,
actual INPUT-chain rules, unban behavior and temporary-chain cleanup. It does
not invoke sudo internally, touch production Fail2Ban or firewall state, test
packet traversal, or wait for the 24-hour expiry. Network namespaces do not
isolate kernel modules, so ordinary firewall operations may trigger module
autoloading; the test does not bypass kernel restrictions.

## AI Disclaimer

Due to my limited experience with the Go programming language,
several artificial intelligence (AI) models have been used
throughout the development of Melisis-HD to assist with coding,
debugging, security hardening, documentation, testing, and
validation.

AI assistance was used as a development tool, not as a substitute
for human judgment, technical review, or real-world testing.

All final decisions regarding the project's design, security,
functionality, and published releases remain my responsibility
as the project maintainer.

## Security and license

See SECURITY.md for the threat model, security controls and limitations.
melisis-hd is GPL-3.0 software and preserves attribution to MrZkexe and the
original Melisis project: [https://github.com/MrZkexe/Melisis](https://github.com/MrZkexe/Melisis).
