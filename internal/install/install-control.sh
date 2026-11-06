#!/bin/sh
# Stackstead control server installer. Run it as root on a fresh server:
#   curl -fsSL <url>/install-control.sh | sudo sh -s -- [options]
# Options:
#   --domain NAME   use your own domain (its A record must point here); without
#                   it the dashboard gets a free address from this server's IP
#   --ip ADDRESS    this server's public IP, if it cannot be found automatically
#   --email ADDRESS contact for HTTPS certificate expiry notices (optional)
#   --version TAG   install this release instead of the latest
#   --from DIR      install binaries from DIR instead of downloading them
#   --staging       use Let's Encrypt's test service (certificates browsers do not trust)
# It installs PostgreSQL 18, the control server and its service, then prints a
# one-time link to create the first account.
set -eu

REPO=Krafty-Sprouts-Media-LLC/Stackstead
DATA_DIR=/var/lib/stackstead
ENV_DIR=/etc/stackstead
ENV_FILE=$ENV_DIR/brain.env
BIN=/usr/local/bin/stackstead-brain
UNIT=/etc/systemd/system/stackstead-brain.service

fail() {
	printf '%s\n' "$*" >&2
	exit 1
}

DOMAIN=
IP=
EMAIL=
VERSION=
FROM=
STAGING=
while [ $# -gt 0 ]; do
	case "$1" in
	--domain) DOMAIN=${2:-} && shift 2 ;;
	--ip) IP=${2:-} && shift 2 ;;
	--email) EMAIL=${2:-} && shift 2 ;;
	--version) VERSION=${2:-} && shift 2 ;;
	--from) FROM=${2:-} && shift 2 ;;
	--staging) STAGING=1 && shift ;;
	*) fail "Unknown option $1. Options: --domain, --ip, --email, --version, --from, --staging." ;;
	esac
done

if [ "$(id -u)" -ne 0 ]; then
	fail "This needs to run as root. Put sudo in front of sh, as in the install command."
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
	fail "This server does not use systemd, which keeps the control server running. Supported: Ubuntu 26.04 or 24.04, Debian 13 or 12."
fi
if [ -f "$ENV_FILE" ]; then
	fail "Stackstead is already installed on this server ($ENV_FILE exists). To start over, remove it and the stackstead database first."
fi

echo "Installing PostgreSQL 18..."
export DEBIAN_FRONTEND=noninteractive
apt-get update -qq
apt-get install -y -qq curl ca-certificates >/dev/null
install -d /usr/share/postgresql-common/pgdg
curl -fsSL -o /usr/share/postgresql-common/pgdg/apt.postgresql.org.asc https://www.postgresql.org/media/keys/ACCC4CF8.asc
echo "deb [signed-by=/usr/share/postgresql-common/pgdg/apt.postgresql.org.asc] https://apt.postgresql.org/pub/repos/apt ${VERSION_CODENAME}-pgdg main" >/etc/apt/sources.list.d/pgdg.list
apt-get update -qq
apt-get install -y -qq postgresql-18 >/dev/null

DB_PASS=$(tr -dc 'A-Za-z0-9' </dev/urandom | head -c 32)
runuser -u postgres -- psql -v ON_ERROR_STOP=1 -q <<SQL
create role stackstead login password '$DB_PASS';
create database stackstead owner stackstead;
SQL

echo "Installing the control server..."
id stackstead >/dev/null 2>&1 || useradd --system --home-dir "$DATA_DIR" --shell /usr/sbin/nologin stackstead
install -d -o stackstead -g stackstead -m 0750 "$DATA_DIR" "$DATA_DIR/downloads"

# fetch NAME DEST: copy from --from, or download from the release.
fetch() {
	if [ -n "$FROM" ]; then
		[ -f "$FROM/$1" ] || fail "$FROM/$1 is missing. Build the release files with: make release"
		cp "$FROM/$1" "$2"
		return
	fi
	if [ -n "$VERSION" ]; then
		url="https://github.com/$REPO/releases/download/$VERSION/$1"
	else
		url="https://github.com/$REPO/releases/latest/download/$1"
	fi
	curl -fsSL "$url" -o "$2" || fail "Could not download $1 from $url. Check the version, or use --from with locally built files."
}
fetch "stackstead-brain-linux-$ARCH" "$BIN"
chmod 0755 "$BIN"
for a in amd64 arm64; do
	fetch "stackstead-agent-linux-$a" "$DATA_DIR/downloads/agent-linux-$a"
done
chown -R stackstead:stackstead "$DATA_DIR/downloads"

if [ -z "$IP" ]; then
	IP=$(curl -fsS --max-time 5 https://api.ipify.org || true)
fi
if [ -z "$IP" ]; then
	IP=$(ip -4 -o addr show scope global | awk '{print $4}' | cut -d/ -f1 | head -n 1)
fi
case "$IP" in
'' | *[!0-9a-fA-F.:]*) fail "Could not find this server's public IP address. Run the command again with --ip followed by the address." ;;
esac
if [ -n "$DOMAIN" ]; then
	PUBLIC_URL="https://$DOMAIN"
else
	case "$IP" in
	*:*) SLUG=$(echo "$IP" | tr ':' '-') ;;
	*) SLUG=$(echo "$IP" | tr '.' '-') ;;
	esac
	PUBLIC_URL="https://$SLUG.sslip.io"
fi
HOST=${PUBLIC_URL#https://}

install -d -m 0755 "$ENV_DIR"
umask 077
cat >"$ENV_FILE" <<EOF
STACKSTEAD_DATABASE_URL=postgres://stackstead:$DB_PASS@127.0.0.1:5432/stackstead?sslmode=disable
STACKSTEAD_PUBLIC_URL=$PUBLIC_URL
STACKSTEAD_PUBLIC_IP=$IP
STACKSTEAD_DATA_DIR=$DATA_DIR
STACKSTEAD_TLS=auto
STACKSTEAD_ACME_EMAIL=$EMAIL
STACKSTEAD_ACME_STAGING=$STAGING
EOF
chmod 600 "$ENV_FILE"
umask 022

# run_brain ARGS: run the control server binary with its settings.
run_brain() {
	(
		set -a
		# shellcheck source=/dev/null
		. "$ENV_FILE"
		set +a
		"$BIN" "$@"
	)
}
run_brain migrate >/dev/null

cat >"$UNIT" <<'EOF'
[Unit]
Description=Stackstead control server
Documentation=https://github.com/Krafty-Sprouts-Media-LLC/Stackstead
After=network-online.target postgresql.service
Wants=network-online.target

[Service]
User=stackstead
Group=stackstead
EnvironmentFile=/etc/stackstead/brain.env
ExecStart=/usr/local/bin/stackstead-brain serve
Restart=always
RestartSec=5
AmbientCapabilities=CAP_NET_BIND_SERVICE
NoNewPrivileges=true

[Install]
WantedBy=multi-user.target
EOF
systemctl daemon-reload
systemctl enable --now stackstead-brain >/dev/null

echo "Starting and getting an HTTPS certificate (up to a minute)..."
CERT=
i=0
while [ $i -lt 30 ]; do
	if curl -fsS --max-time 3 --resolve "$HOST:443:127.0.0.1" "https://$HOST/api/v1/setup/status" >/dev/null 2>&1; then
		CERT=public
		break
	fi
	i=$((i + 1))
	sleep 2
done
if [ -z "$CERT" ]; then
	if curl -fsS --max-time 3 --cacert "$DATA_DIR/ca.pem" --resolve "$HOST:443:127.0.0.1" "https://$HOST/api/v1/setup/status" >/dev/null 2>&1; then
		CERT=private
	else
		fail "The control server did not start. See what happened with: journalctl -u stackstead-brain -n 50"
	fi
fi

LINK=$(run_brain setup-link)
echo
echo "Your control server is ready."
echo "Open this link to create your account (it works once):"
echo "  $LINK"
if [ "$CERT" = private ]; then
	echo
	echo "Could not get a free HTTPS certificate yet (port 80 seems blocked). Using a private"
	echo "certificate for now: your browser will warn until the free one arrives."
	echo "Open ports 80 and 443 to the internet; Stackstead keeps trying on its own."
fi
echo
echo "Helpers on other servers connect on port 7443: keep it open too."
if [ -z "$DOMAIN" ]; then
	echo "Later you can switch to your own domain in Settings, Control server."
fi
