#!/bin/sh
# Stackstead helper installer. The control server serves this at /install.sh with
# its own address filled in. Run it with the command from Servers, Add server:
#   curl -fsSL <control>/install.sh | sudo sh -s -- --control <helper address> --join <code> --ca-sha256 <fingerprint>
# It installs the helper, joins this server to the control server, and starts
# the helper service. Docker is installed in a later version, not by this script.
set -eu

STACKSTEAD_URL='{{.PublicURL}}'
STATE_DIR=/var/lib/stackstead-agent
BIN=/usr/local/bin/stackstead-agent
UNIT=/etc/systemd/system/stackstead-agent.service

fail() {
	printf '%s\n' "$*" >&2
	exit 1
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

mkdir -p "$STATE_DIR"
chmod 0700 "$STATE_DIR"

echo "Downloading the Stackstead helper for $ARCH..."
TMP=$(mktemp)
trap 'rm -f "$TMP"' EXIT
if ! curl -fsSL "$STACKSTEAD_URL/downloads/agent/linux/$ARCH" -o "$TMP"; then
	fail "Could not download the helper from $STACKSTEAD_URL. Check that this server can reach the control server, then run the command again."
fi
install -m 0755 "$TMP" "$BIN"

# The join command checks this certificate against the fingerprint it was given
# before it sends the join code, so a wrong download stops here.
if ! curl -fsSL "$STACKSTEAD_URL/ca.pem" -o "$STATE_DIR/ca.crt"; then
	fail "Could not download the control server certificate from $STACKSTEAD_URL/ca.pem. Check that this server can reach the control server, then run the command again."
fi

echo "Joining the control server..."
"$BIN" join --ca-file "$STATE_DIR/ca.crt" --state "$STATE_DIR" "$@"

# Restart=on-failure, not always: when the control server says this server was
# removed, the helper exits cleanly and must stay stopped.
cat >"$UNIT" <<'EOF'
[Unit]
Description=Stackstead helper
Documentation=https://github.com/Krafty-Sprouts-Media-LLC/Stackstead
After=network-online.target
Wants=network-online.target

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
