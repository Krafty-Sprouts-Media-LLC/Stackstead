#!/bin/sh
# Stackstead helper installer. The control server serves this at /install.sh with
# its own address filled in. Run it with the command from Servers, Add server:
#   curl -fsSL <control>/install.sh | sudo sh -s -- --control <helper address> --join <code> --ca-sha256 <fingerprint>
# It installs Docker Engine (which runs your apps) if it is missing, adds a swap
# file on small servers without one (skip with --no-swap), installs the helper,
# joins this server to the control server, and starts the helper service. Other
# options go to the helper's join command.
set -eu

STACKSTEAD_URL='{{.PublicURL}}'
STATE_DIR=/var/lib/stackstead-agent
BIN=/usr/local/bin/stackstead-agent
UNIT=/etc/systemd/system/stackstead-agent.service

fail() {
	printf '%s\n' "$*" >&2
	exit 1
}

# slow runs a command that prints nothing, and says every 20 seconds that it
# is still going, so it does not look stuck (#1655): slow "what it does" cmd…
slow() {
	what=$1
	shift
	began=$(date +%s)
	(
		while sleep "${SLOW_EVERY:-20}" >/dev/null 2>&1; do
			took=$(($(date +%s) - began))
			echo "  $what: still working, $((took / 60)) min $((took % 60)) s"
		done
	) &
	ticker=$!
	went=0
	"$@" >/dev/null || went=$?
	kill "$ticker" 2>/dev/null || true
	wait "$ticker" 2>/dev/null || true
	return "$went"
}

# Take this script's own options out; the rest are for the join command.
NO_SWAP=
NO_AUTO_UPDATES=
for a in "$@"; do
	shift
	case "$a" in
	--no-swap) NO_SWAP=1 ;;
	--no-auto-updates) NO_AUTO_UPDATES=1 ;;
	*) set -- "$@" "$a" ;;
	esac
done

# add_swap: small servers without swap stop apps when memory runs out (#51).
# Adds /swapfile (as large as memory, at most 4 GiB) on servers under 8 GiB
# with no swap, when the disk has 5 GiB to spare beyond it. --no-swap skips it.
add_swap() {
	[ -z "$NO_SWAP" ] || return 0
	[ -z "$(swapon --show --noheadings 2>/dev/null)" ] || return 0
	MEM_KB=$(awk '/^MemTotal:/ {print $2}' /proc/meminfo)
	[ "$MEM_KB" -lt 8388608 ] || return 0
	SWAP_MB=$((MEM_KB / 1024))
	[ "$SWAP_MB" -le 4096 ] || SWAP_MB=4096
	FREE_MB=$(df -Pm / | awk 'NR == 2 {print $4}')
	if [ "$FREE_MB" -lt $((SWAP_MB + 5120)) ]; then
		echo "Skipped adding a swap file: the disk has $FREE_MB MB free, and a swap file needs $((SWAP_MB + 5120)) MB to leave room for your apps."
		return 0
	fi
	if [ -e /swapfile ]; then
		echo "Skipped adding a swap file: /swapfile already exists but is not in use. Turn it on with: swapon /swapfile"
		return 0
	fi
	fallocate -l "${SWAP_MB}M" /swapfile 2>/dev/null || dd if=/dev/zero of=/swapfile bs=1M count="$SWAP_MB" status=none
	chmod 600 /swapfile
	mkswap /swapfile >/dev/null
	swapon /swapfile
	grep -q '^/swapfile ' /etc/fstab || echo '/swapfile none swap sw 0 0' >>/etc/fstab
	echo 'vm.swappiness=10' >/etc/sysctl.d/90-stackstead-swap.conf
	sysctl -q -w vm.swappiness=10
	SWAP_GB=$(((SWAP_MB + 512) / 1024))
	[ "$SWAP_GB" -ge 1 ] || SWAP_GB=1
	echo "Added a $SWAP_GB GB swap file: small servers without swap stop apps when memory runs out. (Skip this with --no-swap.)"
}

# allow_overcommit: Redis saves in the background by forking, which fails
# when memory is short unless vm.overcommit_memory is 1 (Redis's own docs ask
# for it, and it logs a warning at every start without it). Written to its
# own file and applied now (#888).
allow_overcommit() {
	printf '%s\n' '# Stackstead: Redis saves in the background (fork), which needs this.' 'vm.overcommit_memory = 1' >/etc/sysctl.d/60-stackstead.conf
	if sysctl -q -w vm.overcommit_memory=1 >/dev/null 2>&1; then
		echo "Set vm.overcommit_memory = 1 so Redis can save in the background."
	else
		echo "Could not apply vm.overcommit_memory = 1 now. It is saved in /etc/sysctl.d/60-stackstead.conf and applies at the next restart."
	fi
}

# update_system: bring the system up to date before installing, keeping
# existing configuration files, and turn on nightly security updates
# (issue #418). --no-auto-updates leaves the automatic updates as they were.
update_system() {
	export DEBIAN_FRONTEND=noninteractive
	export NEEDRESTART_SUSPEND=1
	# A server already running containers is left as it is: a full upgrade
	# can upgrade Docker itself, which restarts every container on it,
	# other software's too (#583).
	if command -v docker >/dev/null 2>&1 && [ -n "$(docker ps -q 2>/dev/null)" ]; then
		echo "This server already runs containers, so its packages are not upgraded now (upgrading Docker would restart them all). Update it at a time that suits you."
	else
		echo "Bringing the system up to date (security fixes included). This can take several minutes..."
		apt-get update -qq
		if ! slow "System updates" apt-get -y -qq -o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold upgrade; then
			echo "Some updates could not be installed now. The server works without them, and they are tried again later."
		fi
		if [ -f /var/run/reboot-required ]; then
			echo "The system asks for a restart to finish its updates (a new kernel, say). Everything keeps running until you restart it."
		fi
	fi
	[ -z "$NO_AUTO_UPDATES" ] || return 0
	# Automatic updates someone turned off stay off; Stackstead's setting is
	# its own file and never replaces the system's (#583).
	if grep -rqs 'Unattended-Upgrade "0"' /etc/apt/apt.conf.d/; then
		echo "Automatic updates are turned off on this server, and stay that way."
		return 0
	fi
	slow "Automatic updates" apt-get install -y -qq unattended-upgrades
	cat >/etc/apt/apt.conf.d/52stackstead-auto-upgrades <<'UPGRADES'
APT::Periodic::Update-Package-Lists "1";
APT::Periodic::Unattended-Upgrade "1";
UPGRADES
	echo "Security updates now install by themselves every night; the server is never restarted for them. (Skip this with --no-auto-updates.)"
}

if [ "$(id -u)" -ne 0 ]; then
	fail "This needs to run as root. Copy the full command from Servers, Add server: it includes sudo."
fi

if [ ! -r /etc/os-release ]; then
	fail "Cannot tell which system this server runs (/etc/os-release is missing). Supported: Ubuntu 26.04 or 24.04, Debian 13 or 12."
fi
# shellcheck disable=SC1091
. /etc/os-release
case "${ID:-}:${VERSION_ID:-}" in
ubuntu:26.04 | ubuntu:24.04 | debian:13 | debian:12) ;;
*) fail "This server runs ${PRETTY_NAME:-an unknown system}. Supported: Ubuntu 26.04 or 24.04, Debian 13 or 12." ;;
esac

MACHINE=$(uname -m)
case "$MACHINE" in
x86_64) ARCH=amd64 ;;
aarch64 | arm64) ARCH=arm64 ;;
*) fail "This server's processor ($MACHINE) is not supported. Supported: 64-bit Intel or AMD (x86_64) and 64-bit ARM (aarch64)." ;;
esac

if ! command -v systemctl >/dev/null 2>&1; then
	fail "This server does not use systemd, which keeps the helper running. Supported: Ubuntu 26.04 or 24.04, Debian 13 or 12."
fi

add_swap
allow_overcommit
update_system

if ! command -v docker >/dev/null 2>&1; then
	echo "Installing Docker (it runs your apps)..."
	export DEBIAN_FRONTEND=noninteractive
	# Ubuntu's needrestart would list services to restart; nothing here needs it.
	export NEEDRESTART_SUSPEND=1
	apt-get update -qq
	apt-get install -y -qq curl ca-certificates >/dev/null
	install -m 0755 -d /etc/apt/keyrings
	if ! curl -fsSL "https://download.docker.com/linux/$ID/gpg" -o /etc/apt/keyrings/docker.asc; then
		fail "Could not download Docker's signing key from download.docker.com. Check that this server can reach the internet, then run the command again."
	fi
	chmod a+r /etc/apt/keyrings/docker.asc
	echo "deb [arch=$ARCH signed-by=/etc/apt/keyrings/docker.asc] https://download.docker.com/linux/$ID ${VERSION_CODENAME:-} stable" >/etc/apt/sources.list.d/docker.list
	apt-get update -qq
	slow "Docker" apt-get install -y -qq docker-ce docker-ce-cli containerd.io
fi
systemctl enable --now docker >/dev/null 2>&1 || true
if ! docker info >/dev/null 2>&1; then
	fail "Docker is installed but not running. See why with: journalctl -u docker -n 50"
fi
# The helper talks to Docker Engine on its socket: Podman's docker command,
# the Snap package (confined) and engines older than 24 don't work with it,
# so say which it is, not fail later (#585).
case "$(command -v docker)" in
/snap/*) fail "Docker here is the Snap package, which the helper cannot use. Remove it (snap remove docker) and run the command again: Docker's own packages are installed instead." ;;
esac
if [ ! -S /var/run/docker.sock ]; then
	fail "Docker's socket /var/run/docker.sock is missing, so this is not Docker Engine (Podman, say). Install Docker Engine, then run the command again."
fi
ENGINE=$(docker --version 2>/dev/null || true)
case "$ENGINE" in
*odman*) fail "The docker command here is Podman's. The helper needs Docker Engine: install it, then run the command again." ;;
esac
DOCKER_V=$(docker info 2>/dev/null | awk -F': ' '/Server Version:/ {print $2; exit}')
if [ "${DOCKER_V%%.*}" -lt 24 ] 2>/dev/null; then
	fail "Docker $DOCKER_V is too old: Stackstead needs Docker Engine 24 or later. Update Docker, then run the command again."
fi

mkdir -p "$STATE_DIR"
chmod 0700 "$STATE_DIR"

# The control server's certificate comes first, and is checked against the
# fingerprint in the join command before anything else is trusted. A control
# server that uses its private certificate (TLS mode internal, or while the free
# one cannot be issued) fails the normal check, so the file is then fetched
# without the check, and is used only if its fingerprint matches: that
# fingerprint, not the connection, is what vouches for it (#48).
CA_SHA256=
prev=
for a in "$@"; do
	case "$prev" in --ca-sha256) CA_SHA256=$a ;; esac
	case "$a" in --ca-sha256=*) CA_SHA256=${a#--ca-sha256=} ;; esac
	prev=$a
done
[ -n "$CA_SHA256" ] || fail "The join command has no --ca-sha256. Copy the whole command again from Servers, Add server."

CA_FILE="$STATE_DIR/ca.crt"
ca_matches() {
	command -v openssl >/dev/null 2>&1 || apt-get install -y -qq openssl >/dev/null 2>&1 || return 1
	GOT=$(openssl x509 -in "$CA_FILE" -outform DER 2>/dev/null | sha256sum | awk '{print $1}')
	[ -n "$GOT" ] && [ "$GOT" = "$(printf '%s' "$CA_SHA256" | tr 'A-F' 'a-f')" ]
}
CA_PINNED=
if curl -fsSL "$STACKSTEAD_URL/ca.pem" -o "$CA_FILE" 2>/dev/null; then
	: # the address has a certificate this server already trusts
elif ! curl -fsSL --insecure "$STACKSTEAD_URL/ca.pem" -o "$CA_FILE"; then
	fail "Could not download the control server certificate from $STACKSTEAD_URL/ca.pem. Check that this server can reach the control server, then run the command again."
fi
if ca_matches; then
	CA_PINNED=1
else
	rm -f "$CA_FILE"
	fail "The control server's certificate does not match the join command, so nothing else was downloaded. Copy the command again from Servers, Add server."
fi

# fetch downloads one file from the control server: against its own
# certificate (checked above) first, then against the certificates this
# server already trusts.
fetch() {
	if [ -n "$CA_PINNED" ] && curl -fsSL --cacert "$CA_FILE" "$1" -o "$2" 2>/dev/null; then
		return 0
	fi
	curl -fsSL "$1" -o "$2"
}

echo "Downloading the Stackstead helper for $ARCH..."
TMP=$(mktemp)
trap 'rm -f "$TMP"' EXIT
if ! fetch "$STACKSTEAD_URL/downloads/agent/linux/$ARCH" "$TMP"; then
	fail "Could not download the helper from $STACKSTEAD_URL. Check that this server can reach the control server, then run the command again."
fi
install -m 0755 "$TMP" "$BIN"

echo "Joining the control server..."
"$BIN" join --ca-file "$STATE_DIR/ca.crt" --state "$STATE_DIR" "$@"

# Restart=on-failure, not always: when the control server says this server was
# removed, the helper exits cleanly and must stay stopped.
cat >"$UNIT" <<'EOF'
[Unit]
Description=Stackstead helper
Documentation=https://github.com/Krafty-Sprouts-Media-LLC/Stackstead
After=network-online.target docker.service
Wants=network-online.target docker.service

[Service]
ExecStart=/usr/local/bin/stackstead-agent run
Restart=on-failure
RestartSec=5

[Install]
WantedBy=multi-user.target
EOF

systemctl daemon-reload
systemctl enable --now stackstead-agent
echo "Connected. This server now appears in your dashboard."
