If you're curious to see the development process behind this tool, [click here](https://zksec.xyz/post/?postuuid=ad9872c5-1fd9-45a7-b3d5-1fcfe7a3286c).

*Note: this is written in Brazilian Portuguese.*
<center>
<img src="icone.png">
</center>

> Icon generated with AI. - **Temporary**
---
# What is Melisis?

**Melisis** is an open-source honeypot that simulates an SSH service in order to detect, deceive, and block access from potential malicious actors.

> Installation is temporarily disabled. The current setup.sh exits immediately
> and does not download, install, configure, or start anything. Do not execute
> the honeypot as root. A reviewed installer will be documented in a future
> task.

---

> The name **Melisis** is a wordplay involving **honey (mel)**, the song **Melissa** from **Fullmetal Alchemist**, and the name **Isis**, referencing the pianist **Isis Vasconcellos**, [reference](https://www.youtube.com/watch?v=VZ9tSbb1RiQ).
---

## Dependencies

The runtime does not install, configure, check, or execute Fail2Ban. The future
installer will document the required system packages and systemd integration
separately.

To run the honeypot, you need:

- `fail2ban`
- `wget`
- `curl`
- A Linux system with **systemd**

> This project was developed with Debian-based systems in mind, but it works on other distributions with minor adjustments.

---

## Installation

### Debian / Ubuntu
```bash
sudo apt update
sudo apt install fail2ban wget curl -y
```
Then run the installer:
```bash
 ./setup.sh
```
Or, if you prefer to clone manually:
```bash
git clone https://github.com/MrZkexe/Melisis.git
cd pasta    
chmod +x setup.sh    
sudo ./setup.sh
```
---
### Red Hat / CentOS / Fedora
```bash
sudo dnf install epel-release -y      
sudo dnf install fail2ban wget curl -y
```
> In some CentOS/RHEL versions, `fail2ban` is available via the EPEL repository.

Then:
```bash
./setup.sh
```
Or:
```bash
git clone https://github.com/MrZkexe/Melisis.git  
cd pasta      
chmod +x setup.sh      
sudo ./setup.sh
```
---

### Arch Linux
```bash
sudo pacman -Syu fail2ban wget curl
```
Then:
```bash
./setup.sh
```
Or:
```bash
git clone https://github.com/MrZkexe/Melisis.git  
cd pasta      
chmod +x setup.sh      
sudo ./setup.sh
```
---

## Enabling the Service

Service installation and startup are currently disabled. Do not enable or start
a service from this repository until the reviewed installer and systemd unit
are implemented.

### Proposed systemd hardening

The repository contains a proposed unit at systemd/melisis.service; it is not
installed or activated by this project. It runs /usr/bin/melisis as
melisis:melisis, with only CAP_NET_BIND_SERVICE, NoNewPrivileges, strict
filesystem protection, IPv4/IPv6-only networking, and initial limits of 128 MiB
soft memory, 256 MiB hard memory, 50% CPU, 128 tasks and 1024 file descriptors.

Expected ownership and modes are:

- executable: root:root, 0755;
+ /etc/melisis: root:melisis, 0750;
+ /etc/melisis/melisis.conf: root:melisis, 0640;
- both log files: root:melisis, 0660.

The parent directories must not be writable by melisis. The file-specific
ReadWritePaths rules do not make log rotation automatically safe: replacing a
log inode can interact with systemd's path restrictions, and the rotated file
must preserve ownership, mode and regular-file/non-symlink requirements. Future
rotation must be tested in an isolated Debian VM.

The unit also applies RestrictNamespaces, ProtectHostname, invisible process
visibility, RemoveIPC and MemoryDenyWriteExecute, and uses UMask 0077.
MemoryDenyWriteExecute and ProtectProc require validation on Debian 13 with the
target kernel and Go binary. Output is explicitly sent to journald.

After installation, you must enable and start the Melisis service using **systemd**:
```bash
sudo systemctl enable melisis    
sudo systemctl start melisis
```
### Check status
```bash
sudo systemctl status melisis
```
---

### Restart the service (after configuration changes)
```bash
sudo systemctl restart melisis
```
---

### Stop the service
```bash
sudo systemctl stop melisis
```
---

## Post-installation

After installation, the following files will be created:

+ `/etc/melisis/melisis.conf` → **Honeypot configuration**
+ `/var/log/melisis/ban.log` → **Block logs**
+ `/var/log/melisis/commands.log` -> **Command log from the fake shell**
- `/etc/fail2ban/jail.d/melisis.conf` → **Ban rules**
- `/etc/fail2ban/filter.d/melisis.conf` → **Filter used by fail2ban**

> The most important files for the user are the **configuration** and **ban rules**.

---

## Melisis Configuration

### File: `/etc/melisis/melisis.conf`
```yaml
[conf]  
# Set the IP address of the network interface where you want to run the honeypot  
ip = 0.0.0.0  
  
# Port where the honeypot will run; default is 22 since it simulates SSH  
port = 22  
  
# Supported modes: 0, 1 and 2
# mode 0: extreme mode; bans the IP at any sign of connection  
# mode 1: deceives scanners by behaving like a legitimate SSH server  
# mode 2: allows access to a fake shell and blocks the IP after disconnection  
mode = 0
```
### Parameters

#### `ip`

Defines the IP address of the interface where the honeypot will run.

- `0.0.0.0` → listens on all interfaces (recommended)
- `127.0.0.1` → local only (for testing)
- specific `IP` → listens only on that interface

---

#### `port`

> Defines the port where the honeypot will run.

- `22` (default) → more realistic (simulates real SSH)
- Other ports can be used for testing

> **Warning:** if you already use SSH on port 22, you must change one of them.

---

#### `mode`

Defines the honeypot behavior.

##### Mode 0 — Aggressive

- Immediately bans the IP upon any connection attempt
- Fully focused on protection
- Collects minimal data

---

##### Mode 1 — Scanner deception

- Simulates a legitimate SSH server
- Tricks automated tools (e.g., nmap, bots)
- Blocks after suspicious behavior

---

##### Mode 2 — Interactive with blocking

- Allows access to a fake shell
- Bans after disconnection

> Best balance between security and data collection

---

---

## Fail2Ban Configuration

### File: `/etc/fail2ban/jail.d/melisis.conf`
```yaml
[melisis]
enabled = false
filter = melisis
logpath = /var/log/melisis/ban.log
backend = polling
usedns = no
maxretry = 3
findtime = 5m
bantime = 24h
action = iptables-allports[name=MelisisHoneypot, chain=INPUT, protocol=all]
```
---

### Explanation

- `enabled` → enables monitoring
- `filter` → defines the filter used
- `logpath` → log file being analyzed
- `maxretry` → number of attempts before banning
- `findtime` → time window for counting attempts
- `bantime` → duration of the ban
- `action` → type of block (all ports)

---

## Fail2Ban deployment notes

The repository jail template is disabled by default. It uses backend=polling,
usedns=no, maxretry=3, findtime=5m, bantime=24h and the INPUT-chain
iptables-allports action with protocol=all.

The filter was validated with Fail2Ban 1.1.0 on Debian 13 and requires its
explicit RFC3339 UTC datepattern for compatibility. Configure ignoreip locally
for trusted administrative addresses.

Melisis writes UTC RFC3339 records:

2026-12-30T06:15:32Z [BAN_MELISIS] IP: 192.0.2.15

maxretry counts logged ban events, not individual SSH password attempts.
Historical undated logs are preserved and are not treated as new events; no
automatic migration is performed. Debian 13 commonly uses iptables-nft with
nf_tables. Native nftables administrators may override the action with a
locally supported Fail2Ban action; protocol=all behavior depends on that
action. Melisis never executes firewall commands and never receives
CAP_NET_ADMIN.

Log rotation must preserve ownership, modes and regular-file/non-symlink
properties. Replacing an inode may interact with systemd ReadWritePaths.

## Monitoring

Follow logs in real time:

Banned IPs

```
tail -f /var/log/melisis/ban.log
```

View currently banned IPs

```
sudo fail2ban-client status melisis
```

View command attempts

```
tail -f /var/log/melisis/commands.log
```

All logs in real time

```
sudo journalctl -u melisis -n 50 -f
```

---

## Final considerations

Melisis is a simple and effective tool to:

- Detect automated attacks
- Deceive scanners and bots
- Protect real services
