# melisis-hd

melisis-hd is a defensive SSH honeypot and a security-hardened fork of
[Melisis](https://github.com/MrZkexe/Melisis). It prioritizes simplicity,
maintainability and least privilege. The original project and copyright
attribution are preserved; see LICENSE.

This branch documents the pre-release state. It does not claim that version
1.0.0 has been released. No automated installer, updater, uninstaller, package
or download script is provided. Administration is manual and must be reviewed
by the operator.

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

## Download and verification

The planned GitHub Release artifact is:

    melisis-hd-1.0.0-linux-amd64.tar.gz
    SHA256SUMS

Build the candidate archive from reviewed source (as an unprivileged user):

    scripts/build-release.sh 1.0.0
    tests/release_test.sh 1.0.0

For isolated builds and tests, pass a second output-directory argument. The
default output directory is `dist/`:

    scripts/build-release.sh 1.0.0 /tmp/melisis-release
    tests/release_test.sh 1.0.0 /tmp/melisis-release

When published, verify the archive with:

    sha256sum --check SHA256SUMS

Checksums verify integrity of the downloaded bytes. They do not independently
prove authenticity unless obtained through a trusted channel.

Inspect the archive before extraction. It contains only the executable,
documentation and configuration templates; it contains no active configuration
or logs. Extract manually with `tar --keep-old-files -C /` after backing up and
reviewing existing files. Never overwrite an active configuration or logs.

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

Additional files are installed manually at:

- /etc/systemd/system/melisis-hd.service
- /etc/fail2ban/filter.d/melisis-hd.conf
- /etc/fail2ban/jail.d/melisis-hd.conf
- /etc/logrotate.d/melisis-hd
- /usr/local/share/doc/melisis-hd/

## Manual installation

The primary method is a reviewed Linux AMD64 archive from
`https://github.com/superlinuxero/melisis-hd/releases`; v1.0.0 is not claimed
to be published. The static executable includes Go and its dependencies, so
the target needs neither Git, Go, a C compiler nor dynamic third-party
libraries. A compatible Linux kernel is still required.

### Fresh Debian 13 installation

Run these steps sequentially as an administrator. Every failed preflight check
is a stopping condition; review the conflict before continuing.

    sudo apt update
    sudo apt install systemd fail2ban logrotate iproute2 ca-certificates
    sudo ss -ltnp
    sudo systemctl status ssh

Protect administrative SSH access and ensure the honeypot does not bind the
same address and port as the real SSH service. Check every account, directory,
file and symlink, including broken symlinks:

    getent group melisis-hd && echo 'group exists; stop' && exit 1 || true
    getent passwd melisis-hd && echo 'user exists; stop' && exit 1 || true
    for path in /usr/local/bin/melisis-hd /etc/melisis-hd \
        /var/log/melisis-hd /etc/systemd/system/melisis-hd.service \
        /etc/fail2ban/filter.d/melisis-hd.conf \
        /etc/fail2ban/jail.d/melisis-hd.conf \
        /etc/fail2ban/jail.d/melisis-hd.local /etc/logrotate.d/melisis-hd; do
        if [ -e "$path" ] || [ -L "$path" ]; then
            echo "existing destination; stop and review: $path" >&2
            exit 1
        fi
    done

Download `melisis-hd-1.0.0-linux-amd64.tar.gz` and `SHA256SUMS` from the
reviewed release, then verify and inspect them:

    sha256sum --check SHA256SUMS
    tar -tzvf melisis-hd-1.0.0-linux-amd64.tar.gz

Checksums verify downloaded bytes, but do not authenticate the publisher
unless obtained through a trusted channel. Create the account, then extract
the archive exactly once:

    sudo groupadd --system melisis-hd
    sudo useradd --system --gid melisis-hd --home-dir /nonexistent \
        --no-create-home --shell /usr/sbin/nologin melisis-hd
    sudo tar --keep-old-files \
        -zxvf melisis-hd-1.0.0-linux-amd64.tar.gz -C /

`--keep-old-files` refuses existing files. Extraction is not transactional.
If it fails, stop and inspect the partially extracted paths.

Prepare runtime directories and files without overwriting anything:

    sudo install -d -o root -g melisis-hd -m 0750 /etc/melisis-hd
    sudo install -d -o root -g melisis-hd -m 0750 /var/log/melisis-hd
    sudo install -o root -g melisis-hd -m 0640 /etc/melisis-hd/melisis.conf.example \
        /etc/melisis-hd/melisis.conf
    sudo install -o root -g melisis-hd -m 0660 /dev/null /var/log/melisis-hd/ban.log
    sudo install -o root -g melisis-hd -m 0660 /dev/null /var/log/melisis-hd/commands.log
    sudo editor /etc/melisis-hd/melisis.conf

Review the bind IP, port and mode (only 0, 1 or 2), then validate and activate
systemd explicitly:

    sudo systemd-analyze verify /etc/systemd/system/melisis-hd.service
    sudo systemctl daemon-reload
    sudo systemctl enable --now melisis-hd.service
    sudo systemctl status melisis-hd.service

The unit grants only `CAP_NET_BIND_SERVICE`, so the service account can bind
port 22 without running the honeypot as root.

Fail2Ban is disabled by default. Set trusted `ignoreip` addresses in a local
override before enabling it; never copy real administrative addresses into
this repository. Validate before reload and verify the jail:

    sudo editor /etc/fail2ban/jail.d/melisis-hd.local
    sudo fail2ban-regex /var/log/melisis-hd/ban.log /etc/fail2ban/filter.d/melisis-hd.conf
    sudo fail2ban-client -t
    sudo systemctl reload fail2ban
    sudo fail2ban-client status melisis-hd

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

Then place the jail override in
`/etc/fail2ban/jail.d/melisis-hd.local`, after reviewing trusted `ignoreip`:

    [melisis-hd]
    action = melisis-hd-iptables[name=MelisisHD, chain=INPUT, protocol=all]

Fail2Ban 1.1.0 has family-specific parameter limitations; validate both IPv4
and IPv6 rules on the target host. This optional action is not shipped in the
release archive and the global `iptables.conf` files must remain untouched.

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

### Log rotation policy

Logrotate runs weekly, retains four rotations, compresses with delayed
compression, and rotates above 50 MiB when logrotate runs; no service restart
is intended.

### Secondary method: build from reviewed source (developers)

    cd melisis
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 GOAMD64=v1 \
        go build -trimpath -o melisis-hd .
    file melisis-hd
    readelf -d melisis-hd

Copy the reviewed result manually to /usr/local/bin/melisis-hd with owner
root:root and mode 0755. This source procedure does not implement an installer
or updater.

## Configuration and systemd

The configuration file contains:

- ip: valid IPv4 or IPv6 bind address.
- port: numeric TCP port from 1 through 65535.
- mode: exactly 0, 1 or 2.

Missing, empty or invalid values terminate startup with an error. Port 22 may
conflict with a legitimate SSH service; do not disable that service to make
the honeypot fit. Choose an available port or coordinate the network design.

The unit grants only CAP_NET_BIND_SERVICE, allowing a non-root service account
to bind privileged ports. It also applies filesystem, kernel, process,
namespace, memory, address-family and resource hardening. Review the unit
against the target Debian 13 kernel and systemd version.

After manual installation and review:

    sudo systemctl daemon-reload
    sudo systemd-analyze verify /etc/systemd/system/melisis-hd.service
    sudo systemctl enable melisis-hd.service
    sudo systemctl start melisis-hd.service
    sudo systemctl status melisis-hd.service
    sudo journalctl -u melisis-hd.service -n 50 -f

Stop it with:

    sudo systemctl stop melisis-hd.service

Never start melisis-hd as root.

## Fail2Ban

Ban records have this structure:

    2026-12-30T06:15:32Z [BAN_MELISIS] IP: 192.0.2.15

The default jail is disabled and uses maxretry = 3, findtime = 5m,
bantime = 24h, protocol = all, polling and usedns = no. maxretry counts
recorded ban events, not necessarily individual password attempts. The default
action blocks all ports for the source address, subject to the actual
iptables-nft or other supported backend.

Validate before enabling:

    sudo fail2ban-regex /var/log/melisis-hd/ban.log \
        /etc/fail2ban/filter.d/melisis-hd.conf
    sudo fail2ban-client -t

Enable the jail through a reviewed local override, then reload and inspect
only that jail:

Create a local override only after validation:

    sudo sh -c 'printf "%s\n" "[melisis-hd]" "enabled = true" \
        > /etc/fail2ban/jail.d/melisis-hd.local'
    sudo systemctl reload fail2ban

Then check the individual jail:

    sudo fail2ban-client status melisis-hd

To stop it temporarily:

    sudo fail2ban-client stop melisis-hd

Stopping a running jail does not permanently disable it in configuration;
remove or change the reviewed local override before the next Fail2Ban reload.

Configure trusted administrative addresses using ignoreip in the local
Fail2Ban policy. Failure to do so can lock out legitimate administration.
Native nftables installations may require a different locally supported
action; compatibility with every action implementation is not claimed.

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

Back up configuration and preserve logs, then stop only affected components:

    sudo cp -a /etc/melisis-hd /etc/melisis-hd.backup
    sudo systemctl stop melisis-hd.service
    sudo fail2ban-client stop melisis-hd

Verify the new archive, inspect its contents, and manually replace only the
reviewed executable and templates. Preserve the customized
/etc/melisis-hd/melisis.conf and all historical logs. Do not blindly extract
over an existing installation. Validate permissions, systemd and Fail2Ban
before controlled reactivation:

    sudo systemd-analyze verify /etc/systemd/system/melisis-hd.service
    sudo fail2ban-client -t
    sudo systemctl daemon-reload
    sudo systemctl start melisis-hd.service
    sudo systemctl reload fail2ban
    sudo fail2ban-client status melisis-hd

Do not stop the entire Fail2Ban service unnecessarily.

## Migration from original Melisis

Paths, executable, systemd unit, user/group, jail/filter names and action name
all change. Mode 3 is removed. Check for port conflicts with the original
installation and never execute the old binary to identify or migrate it.

Preserve original historical logs separately. Do not mix old timestamp-less
records into the new ban.log; old logs may contain sensitive information.

## Manual uninstallation

Stop and disable the unit, stop only its Fail2Ban jail, and inspect local
Fail2Ban overrides for orphaned references:

    sudo systemctl stop melisis-hd.service
    sudo systemctl disable melisis-hd.service
    sudo fail2ban-client stop melisis-hd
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
    sudo groupdel melisis-hd

Do not use wildcard or broad recursive deletion commands.

## Testing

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

## Security and license

See SECURITY.md for the threat model, security controls and limitations.
melisis-hd is GPL-3.0 software and preserves attribution to MrZkexe and the
original Melisis project.
