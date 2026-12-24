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
#   --upgrade       replace the control server and helper files of an existing
#                   install with this release, keeping all data and settings
#   --no-swap       do not add a swap file on a small server without one
#   --no-auto-updates  do not turn on nightly security updates
#   --enable-apps   let apps run on this machine beside the control server:
#                   Stackstead's web proxy takes ports 80 and 443 and passes
#                   the dashboard through (add this server in Servers first)
#   --restore-from KIT  rebuild a lost control server on this new one from
#                   Stackstead's own backup, with its recovery kit file; the
#                   storage's keys come in STACKSTEAD_RESTORE_ACCESS_KEY_ID and
#                   STACKSTEAD_RESTORE_SECRET_KEY (asked for when not set). Give
#                   --domain the old domain, then move its DNS record here.
#   --rehearse-from KIT  rehearse that rebuild on a spare machine, changing
#                   nothing outside it (#1307): the backup's version is
#                   installed, the backup restored and checked, a report kept
#                   in /var/lib/stackstead-rehearsal, then the copy removed.
#                   The storage's keys come as for --restore-from.
#   --remove-rehearsal  remove a rehearsal that was stopped part way
# It adds a swap file on small servers without one, installs PostgreSQL 18, the
# control server and its service, then prints a
# one-time link to create the first account. Every file is checked against the
# release's SHA256SUMS before it is used.
set -eu

REPO=Krafty-Sprouts-Media-LLC/Stackstead
DATA_DIR=/var/lib/stackstead
ENV_DIR=/etc/stackstead
ENV_FILE=$ENV_DIR/brain.env
BIN=/usr/local/bin/stackstead-brain
# CADDY_IMAGE is the web proxy's image; keep it equal to agent.CaddyImage.
CADDY_IMAGE=caddy:2.11.7
UNIT=/etc/systemd/system/stackstead-brain.service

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

DOMAIN=
IP=
EMAIL=
VERSION=
FROM=
STAGING=
UPGRADE=
NO_SWAP=
NO_AUTO_UPDATES=
ENABLE_APPS=
RESTORE_FROM=
REHEARSE_FROM=
REMOVE_REHEARSAL=
while [ $# -gt 0 ]; do
	case "$1" in
	--domain) DOMAIN=${2:-} && shift 2 ;;
	--ip) IP=${2:-} && shift 2 ;;
	--email) EMAIL=${2:-} && shift 2 ;;
	--version) VERSION=${2:-} && shift 2 ;;
	--from) FROM=${2:-} && shift 2 ;;
	--staging) STAGING=1 && shift ;;
	--upgrade) UPGRADE=1 && shift ;;
	--no-swap) NO_SWAP=1 && shift ;;
	--no-auto-updates) NO_AUTO_UPDATES=1 && shift ;;
	--enable-apps) ENABLE_APPS=1 && shift ;;
	--restore-from) RESTORE_FROM=${2:-} && shift 2 ;;
	--rehearse-from) REHEARSE_FROM=${2:-} && shift 2 ;;
	--remove-rehearsal) REMOVE_REHEARSAL=1 && shift ;;
	*) fail "Unknown option $1. Options: --domain, --ip, --email, --version, --from, --staging, --upgrade, --no-swap, --no-auto-updates, --enable-apps, --restore-from, --rehearse-from, --remove-rehearsal." ;;
	esac
done

# A domain or an email with a space or a quote would break the settings file
# written later, so both are checked now, before anything is installed (#49).
case "$DOMAIN" in
*[!A-Za-z0-9.-]* | .* | -*) fail "--domain \"$DOMAIN\" is not a domain name. Use letters, numbers, dots and dashes only, for example panel.example.com." ;;
esac
case "$EMAIL" in
'') ;;
*[!A-Za-z0-9._%+@-]* | *@*@* | @* | *@) fail "--email \"$EMAIL\" is not an email address. Use one like you@example.com, or leave --email out." ;;
*@*) ;;
*) fail "--email \"$EMAIL\" is not an email address. Use one like you@example.com, or leave --email out." ;;
esac

# A rebuild from Stackstead's own backup (#782), or a rehearsal of one
# (#1307): checked before anything is installed, so a wrong kit or missing
# keys change nothing on this server.
if [ -n "$RESTORE_FROM" ] && [ -n "$REHEARSE_FROM" ]; then
	fail "Use --restore-from to rebuild, or --rehearse-from to rehearse on a spare machine, not both."
fi
if [ -n "$REMOVE_REHEARSAL" ] && [ -n "$RESTORE_FROM$REHEARSE_FROM$UPGRADE$ENABLE_APPS" ]; then
	fail "--remove-rehearsal only removes a rehearsal; run it on its own."
fi
KIT=$RESTORE_FROM$REHEARSE_FROM
if [ -n "$KIT" ]; then
	if [ -n "$UPGRADE" ] || [ -n "$ENABLE_APPS" ]; then
		fail "--restore-from and --rehearse-from need a new server; they can't be used with --upgrade or --enable-apps."
	fi
	[ -r "$KIT" ] || fail "Could not read the recovery kit $KIT."
	grep -q "Stackstead platform recovery kit" "$KIT" || fail "$KIT is not a Stackstead recovery kit (Settings, Stackstead's own backup, Show the recovery kit)."
	if [ -z "${STACKSTEAD_RESTORE_ACCESS_KEY_ID:-}" ] || [ -z "${STACKSTEAD_RESTORE_SECRET_KEY:-}" ]; then
		( : >/dev/tty ) 2>/dev/null || fail "Run this in a terminal on the server, or give the backup storage's keys in STACKSTEAD_RESTORE_ACCESS_KEY_ID and STACKSTEAD_RESTORE_SECRET_KEY (with sudo -E so they reach the installer)."
		printf "The backup storage's access key ID: " >/dev/tty
		read -r STACKSTEAD_RESTORE_ACCESS_KEY_ID </dev/tty || fail "No access key ID was given."
		printf "Its secret key (not shown): " >/dev/tty
		# Echo comes back whatever happens, Ctrl-C included.
		trap 'stty echo </dev/tty 2>/dev/null || true' EXIT INT TERM
		stty -echo </dev/tty 2>/dev/null || true
		read -r STACKSTEAD_RESTORE_SECRET_KEY </dev/tty || fail "No secret key was given."
		stty echo </dev/tty 2>/dev/null || true
		trap - EXIT INT TERM
		echo >/dev/tty
		if [ -z "${STACKSTEAD_RESTORE_REGION:-}" ]; then
			printf "Its region, if the storage needs one (Enter if not): " >/dev/tty
			read -r STACKSTEAD_RESTORE_REGION </dev/tty || STACKSTEAD_RESTORE_REGION=
		fi
	fi
	if [ -z "$STACKSTEAD_RESTORE_ACCESS_KEY_ID" ] || [ -z "$STACKSTEAD_RESTORE_SECRET_KEY" ]; then
		fail "The backup storage's keys are needed to read its backup."
	fi
	STACKSTEAD_RESTORE_REGION=${STACKSTEAD_RESTORE_REGION:-}
	export STACKSTEAD_RESTORE_ACCESS_KEY_ID STACKSTEAD_RESTORE_SECRET_KEY STACKSTEAD_RESTORE_REGION
fi

# add_swap: small servers without swap stop apps when memory runs out (#51).
# Adds /swapfile (as large as memory, at most 4 GiB) on servers under 8 GiB
# with no swap, when the disk has 5 GiB to spare beyond it. --no-swap skips it.
# The same function is in install.sh; keep the two alike.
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
	fail "This needs to run as root. Put sudo in front of sh, as in the install command."
fi

if [ ! -r /etc/os-release ]; then
	fail "Cannot tell which system this server runs (/etc/os-release is missing). Supported: Ubuntu 26.04 or 24.04, Debian 13 or 12."
fi
# os-release sets VERSION too ("26.04 (Resolute Raccoon)"): the release
# asked for with --version is kept, or the download address is that text.
WANT_VERSION=$VERSION
# shellcheck disable=SC1091
. /etc/os-release
VERSION=$WANT_VERSION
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
# fetch NAME DEST: copy from --from, or download from the release, then check
# it against SHA256SUMS.
SUMS=
fetch() {
	if [ -n "$FROM" ]; then
		[ -f "$FROM/$1" ] || fail "$FROM/$1 is missing. Build the release files with: make release"
		cp "$FROM/$1" "$2"
	else
		if [ -n "$VERSION" ]; then
			url="https://github.com/$REPO/releases/download/$VERSION/$1"
		else
			url="https://github.com/$REPO/releases/latest/download/$1"
		fi
		curl -fsSL "$url" -o "$2" || fail "Could not download $1 from $url. Check the version, or use --from with locally built files."
	fi
	if [ -n "$SUMS" ]; then
		want=$(awk -v n="$1" '$2 == n { print $1 }' "$SUMS")
		got=$(sha256sum "$2" | cut -d' ' -f1)
		if [ -z "$want" ] || [ "$want" != "$got" ]; then
			fail "$1 does not match the release's SHA256SUMS. The file is damaged or was changed; nothing was installed from it."
		fi
	fi
}

# load_sums: find SHA256SUMS next to the files, or download it.
load_sums() {
	if [ -n "$FROM" ]; then
		if [ -f "$FROM/SHA256SUMS" ]; then
			SUMS="$FROM/SHA256SUMS"
		else
			echo "Note: $FROM has no SHA256SUMS, so the files are not checked. make release creates it."
		fi
		return
	fi
	# Download it unchecked (SUMS is still empty), then check everything else.
	t=$(mktemp)
	fetch SHA256SUMS "$t"
	SUMS=$t
}

# run_brain BINARY ARGS: run a control server binary with the installed settings.
# update_units: the control server updates itself from the dashboard
# (design 2026-11-20-control-server-updates). The service account downloads
# a release into $DATA_DIR/updates and writes a request into
# $DATA_DIR/update-requests; stackstead-update.path then starts
# stackstead-update.service, a root one-shot that checks the release again in
# a root-only folder and runs this installer with --upgrade from it.
update_units() {
	# Made as the service account: root never chowns where it could plant a link.
	runuser -u stackstead -- mkdir -p -m 0750 "$DATA_DIR/updates" "$DATA_DIR/update-requests"
	install -d -o root -g root -m 0700 /var/lib/stackstead-update
	install -d -o root -g root -m 0755 /var/lib/stackstead-update-result
	cat >/etc/systemd/system/stackstead-update.path <<'EOF'
[Unit]
Description=Stackstead: start a requested update

[Path]
PathExists=/var/lib/stackstead/update-requests/request.json

[Install]
WantedBy=multi-user.target
EOF
	cat >/etc/systemd/system/stackstead-update.service <<'EOF'
[Unit]
Description=Stackstead: carry out a requested update

[Service]
Type=oneshot
User=root
ExecStart=/usr/local/bin/stackstead-brain update-apply
EOF
	systemctl daemon-reload
	systemctl enable --now stackstead-update.path >/dev/null 2>&1 || true
}

run_brain() {
	(
		set -a
		# shellcheck source=/dev/null
		. "$ENV_FILE"
		set +a
		"$@"
	)
}

# wait_ready HOST: wait up to a minute for the dashboard to answer. Prints
# "public" or "private" (which certificate it serves), or nothing.
wait_ready() {
	i=0
	while [ $i -lt 30 ]; do
		if curl -fsS --max-time 3 --resolve "$1:443:127.0.0.1" "https://$1/api/v1/setup/status" >/dev/null 2>&1; then
			echo public
			return
		fi
		# The private certificate counts only after 20 s, giving the free
		# one time to arrive first.
		if [ $i -ge 10 ] && curl -fsS --max-time 3 --cacert "$DATA_DIR/ca.pem" --resolve "$1:443:127.0.0.1" "https://$1/api/v1/setup/status" >/dev/null 2>&1; then
			echo private
			return
		fi
		i=$((i + 1))
		sleep 2
	done
}

# wait_https HOST: the dashboard answers over HTTPS with a trusted
# certificate, through the shared web proxy, within 90 seconds.
wait_https() {
	i=0
	while [ $i -lt 30 ]; do
		if curl -fsS --max-time 5 --resolve "$1:443:127.0.0.1" "https://$1/api/v1/setup/status" >/dev/null 2>&1; then
			return 0
		fi
		i=$((i + 1))
		sleep 3
	done
	return 1
}

# enable_apps moves the dashboard behind Stackstead's own web proxy (Caddy),
# so apps can run on this machine beside the control server. Caddy takes
# ports 80 and 443 and passes the dashboard's addresses to the control
# server, which then listens on 127.0.0.1:8080 only. If the dashboard does
# not answer over HTTPS through the proxy in time, everything goes back.
enable_apps() {
	[ -f "$ENV_FILE" ] || fail "Stackstead is not installed on this server yet ($ENV_FILE is missing). Install it first, then run this again with --enable-apps."
	AGENT_STATE=/var/lib/stackstead-agent/state.json
	if [ ! -f "$AGENT_STATE" ] || ! systemctl is-active --quiet stackstead-agent; then
		fail "This machine's helper is not set up. Add this server in Servers, Add server first, then run this again with --enable-apps."
	fi
	SERVER_ID=$(sed -n 's/.*"serverId": *"\([0-9a-f-]*\)".*/\1/p' "$AGENT_STATE")
	[ -n "$SERVER_ID" ] || fail "Could not read this server's id from $AGENT_STATE. Add this server in Servers, Add server first, then run this again with --enable-apps."
	if grep -q '^STACKSTEAD_TLS=proxy' "$ENV_FILE"; then
		echo "Apps can already run on this server beside the control server."
		return 0
	fi
	command -v docker >/dev/null 2>&1 || fail "Docker is missing on this server. Run the Add server command again (it installs Docker), then run this again."
	HOST=$(sed -n 's#^STACKSTEAD_PUBLIC_URL=https://##p' "$ENV_FILE")
	echo "Downloading the web proxy (Caddy)..."
	slow "The web proxy" docker pull -q "$CADDY_IMAGE" || fail "Could not download $CADDY_IMAGE. Check that this server can reach Docker Hub, then run this again."
	cp -p "$ENV_FILE" "$ENV_FILE.before-apps"
	sed -i -e 's/^STACKSTEAD_TLS=/# before --enable-apps: STACKSTEAD_TLS=/' -e 's/^STACKSTEAD_HTTP_ADDR=/# before --enable-apps: STACKSTEAD_HTTP_ADDR=/' "$ENV_FILE"
	printf 'STACKSTEAD_TLS=proxy\nSTACKSTEAD_HTTP_ADDR=127.0.0.1:8080\nSTACKSTEAD_LOCAL_SERVER_ID=%s\n' "$SERVER_ID" >>"$ENV_FILE"
	echo "Moving the dashboard behind the shared web proxy (it may be unreachable for up to a minute)..."
	systemctl restart stackstead-brain
	if wait_https "$HOST"; then
		rm -f "$ENV_FILE.before-apps"
		echo "Done. Apps can now run on this server beside the control server. The dashboard keeps its address: https://$HOST"
		return 0
	fi
	echo "The dashboard did not answer through the shared proxy in time. Going back..." >&2
	mv "$ENV_FILE.before-apps" "$ENV_FILE"
	docker stop stackstead-proxy >/dev/null 2>&1 || true
	systemctl restart stackstead-brain
	fail "Could not switch the dashboard behind the shared proxy. The dashboard is back as it was. See: journalctl -u stackstead-brain -n 50"
}

# The data folder belongs to the service account. Root never writes, reads or
# changes ownership inside it directly: that account could swap any path there
# for a link to a system file. These run as the account instead, so a planted
# link reaches nothing the account could not already reach.
#
# put_download SRC NAME: write SRC (a root-only staged file) as
# $DATA_DIR/downloads/NAME, replacing it whole.
put_download() {
	# shellcheck disable=SC2016 # $1 is expanded by the inner shell, on purpose: the path is passed as an argument, never spliced into the command.
	runuser -u stackstead -- sh -c 'umask 022; cat >"$1.tmp" && chmod 0755 "$1.tmp" && mv -f "$1.tmp" "$1"' _ "$DATA_DIR/downloads/$2" <"$1"
}

# save_download NAME DEST: copy $DATA_DIR/downloads/NAME to DEST, reading it
# as the service account. Returns non-zero if it does not exist.
save_download() {
	runuser -u stackstead -- cat "$DATA_DIR/downloads/$1" >"$2" 2>/dev/null
}

# put_cli puts the command-line tool (stackstead login, deploy, db connect)
# where the control server hands it out, at /downloads/cli/<os>/<arch>.
# Builds a release does not list are skipped (releases before the tool).
put_cli() {
	stage=$(mktemp -d)
	for f in linux-amd64 linux-arm64 darwin-amd64 darwin-arm64 windows-amd64.exe windows-arm64.exe; do
		if [ -n "$SUMS" ] && ! awk -v n="stackstead-cli-$f" '$2 == n { found = 1 } END { exit !found }' "$SUMS"; then
			continue
		fi
		fetch "stackstead-cli-$f" "$stage/cli-$f"
		put_download "$stage/cli-$f" "cli-$f"
	done
	rm -rf "$stage"
}

# install_postgres installs PostgreSQL 18 from its own repository.
install_postgres() {
	echo "Installing PostgreSQL 18..."
	export DEBIAN_FRONTEND=noninteractive
	apt-get update -qq
	apt-get install -y -qq curl ca-certificates >/dev/null
	install -d /usr/share/postgresql-common/pgdg
	curl -fsSL -o /usr/share/postgresql-common/pgdg/apt.postgresql.org.asc https://www.postgresql.org/media/keys/ACCC4CF8.asc
	echo "deb [signed-by=/usr/share/postgresql-common/pgdg/apt.postgresql.org.asc] https://apt.postgresql.org/pub/repos/apt ${VERSION_CODENAME}-pgdg main" >/etc/apt/sources.list.d/pgdg.list
	apt-get update -qq
	slow "PostgreSQL" apt-get install -y -qq postgresql-18
}

# make_database makes the stackstead role and database, with a new password
# in DB_PASS.
make_database() {
	DB_PASS=$(tr -dc 'A-Za-z0-9' </dev/urandom | head -c 32)
	# Safe to run again after a part-done install: the role and database are made
	# only if missing, and the password is set to the new one, because
	# brain.env, which would hold the old one, is not written yet (#49).
	runuser -u postgres -- psql -v ON_ERROR_STOP=1 -q <<SQL
select 'create role stackstead login' where not exists (select from pg_roles where rolname = 'stackstead') \\gexec
alter role stackstead login password '$DB_PASS';
select 'create database stackstead owner stackstead' where not exists (select from pg_database where datname = 'stackstead') \\gexec
SQL
	# A database that already has tables belongs to an earlier install; reusing it
	# would quietly bring its data back.
	TABLES=$(runuser -u postgres -- psql -tA -d stackstead -c "select count(*) from pg_tables where schemaname = 'public'" 2>/dev/null || echo 0)
	if [ "${TABLES:-0}" != 0 ]; then
		fail "A stackstead database with data in it is already on this server, left by an earlier install. To start over, remove it: sudo -u postgres dropdb stackstead; sudo -u postgres dropuser stackstead. Then run the installer again."
	fi
}

# The rehearsal of a rebuild (#1307, docs/decisions/0014-rehearse-a-rebuild.md)
# runs as root on a spare machine. It never makes a systemd unit or starts
# the control server: stackstead-brain rehearse restores, checks and reports.
REHEARSAL_DIR=/var/lib/stackstead-rehearsal
MARKER=$DATA_DIR/rehearsal.json

# remove_rehearsal removes what a rehearsal set up: its database and database
# user, the data folder, the settings file and the control server program.
# It refuses on a machine without the marker, or with a control server.
remove_rehearsal() {
	[ -f "$MARKER" ] || fail "This machine holds no rehearsal ($MARKER is missing), so nothing was removed. A control server is never removed this way."
	[ ! -f "$UNIT" ] || fail "This machine runs a control server ($UNIT exists), so nothing was removed."
	dropped=yes
	if command -v psql >/dev/null 2>&1 && id postgres >/dev/null 2>&1; then
		runuser -u postgres -- psql -q -c 'drop database if exists stackstead' >/dev/null 2>&1 || dropped=
		runuser -u postgres -- psql -q -c 'drop role if exists stackstead' >/dev/null 2>&1 || dropped=
	fi
	# The files go even when the database could not be dropped: the master
	# key and the settings are the secrets.
	rm -rf "$DATA_DIR" "$ENV_FILE" "$BIN"
	rmdir "$ENV_DIR" 2>/dev/null || true
	if [ -n "$dropped" ]; then
		say "The rehearsal was removed: its database and database user, $DATA_DIR, $ENV_FILE and $BIN. PostgreSQL itself stays installed."
	else
		say "The rehearsal's files were removed ($DATA_DIR, $ENV_FILE, $BIN), but not its database. Remove it with: sudo -u postgres dropdb stackstead; sudo -u postgres dropuser stackstead"
		return 1
	fi
}

# say prints a line, never stopping the script when the terminal is gone.
say() {
	printf '%s\n' "$*" 2>/dev/null || true
}

# shred_kit shreds the kit, only when it is a plain file on the same
# filesystem as / : through a link, or on a USB stick, another disk or a
# network share, it may be the operator's only copy, and is left.
shred_kit() {
	k=$REHEARSE_FROM
	if [ -f "$k" ] && [ ! -L "$k" ] && [ "$(stat -c %h -- "$k" 2>/dev/null)" = 1 ] &&
		[ "$(stat -c %d -- "$k" 2>/dev/null)" = "$(stat -c %d / 2>/dev/null)" ]; then
		shred -u -- "$k" 2>/dev/null || rm -f -- "$k"
		say "The recovery kit $k was shredded on this machine. To rehearse again, copy it back from your own copy."
	elif [ -e "$k" ]; then
		say "The recovery kit $k was not shredded: it is a link, or on another disk or a USB stick, so it may be your own copy. Delete it yourself if it is not."
	fi
}

# end_rehearsal runs however a rehearsal ends: done, failed, Ctrl-C or the
# connection dropped (#1316). It removes what was set up first, then shreds
# the kit, so no secret of the live installation is left on this machine,
# even when the terminal is gone.
end_rehearsal() {
	trap - EXIT INT TERM HUP
	trap '' PIPE
	set +e
	if [ -f "$MARKER" ]; then
		remove_rehearsal
	fi
	shred_kit
	say "Delete this spare machine now (or wipe its disk): the restored backup was on it."
}

rehearse() {
	if [ -f "$UNIT" ] || [ -f "$ENV_FILE" ]; then
		fail "Stackstead is installed on this server. Rehearse a rebuild on a spare machine, never on a control server."
	fi
	[ ! -e "$DATA_DIR" ] || fail "$DATA_DIR already exists. If a rehearsal was stopped part way, remove it first with --remove-rehearsal."
	# A stackstead database left by an earlier install is never the
	# rehearsal's to change or drop.
	if command -v psql >/dev/null 2>&1 && id postgres >/dev/null 2>&1; then
		FOUND=$(runuser -u postgres -- psql -tA -c "select 1 from pg_database where datname = 'stackstead'" 2>/dev/null) ||
			fail "PostgreSQL is installed here but does not answer, so it can't be checked for an earlier install's database. Start it, or rehearse on a spare machine without it."
		[ -z "$FOUND" ] || fail "A stackstead database is already on this server, left by an earlier install. Rehearse on a spare machine without one."
	fi
	# The marker first, then the traps: whatever happens next is removed.
	install -d -m 0750 "$DATA_DIR"
	printf '{"rehearsal": true}\n' >"$MARKER"
	trap end_rehearsal EXIT
	trap 'end_rehearsal; exit 130' INT
	trap 'end_rehearsal; exit 143' TERM
	trap 'end_rehearsal; exit 129' HUP
	install -d -m 0700 "$REHEARSAL_DIR"
	echo "Rehearsing a rebuild of the control server on this machine. Nothing outside it is changed:"
	echo "the backups are only read, and no dashboard, helper port or background work is started."
	echo "However it ends, what it sets up is removed and the kit shredded."
	load_sums
	install_postgres
	make_database
	echo "Installing the control server program (it is not started)..."
	fetch "stackstead-brain-linux-$ARCH" "$BIN"
	chmod 0755 "$BIN"
	install -d -m 0755 "$ENV_DIR"
	umask 077
	cat >"$ENV_FILE" <<ENV
STACKSTEAD_DATABASE_URL=postgres://stackstead:$DB_PASS@127.0.0.1:5432/stackstead?sslmode=disable
STACKSTEAD_PUBLIC_URL=https://rehearsal.invalid
STACKSTEAD_DATA_DIR=$DATA_DIR
STACKSTEAD_TLS=off
ENV
	umask 022
	# The version that made the backup, unless --version says otherwise.
	if [ -z "$VERSION" ]; then
		WANT=$(run_brain "$BIN" rehearse version --kit "$REHEARSE_FROM") ||
			fail "Could not read the backups; the rehearsal is removed. See the message above."
		HAVE=$("$BIN" version)
		case "$WANT" in
		"$HAVE") ;;
		v[0-9]*.[0-9]*.[0-9]*)
			if [ -n "$FROM" ]; then
				fail "The backup was made by $WANT, but $FROM holds $HAVE. Copy release $WANT to this machine and run again, or add --version $HAVE to rehearse with $HAVE anyway."
			fi
			echo "The backup was made by $WANT: rehearsing with that version."
			VERSION=$WANT
			load_sums
			fetch "stackstead-brain-linux-$ARCH" "$BIN"
			chmod 0755 "$BIN"
			;;
		'') echo "The backup does not say which version made it (it was made before 1.7.0): rehearsing with $HAVE." ;;
		*) echo "The backup was made by $WANT, which is not a release: rehearsing with $HAVE." ;;
		esac
	fi
	REPORT=$REHEARSAL_DIR/report-$(date -u +%Y%m%d-%H%M%S).txt
	RESULT=0
	run_brain "$BIN" rehearse start --kit "$REHEARSE_FROM" --report "$REPORT" || RESULT=1
	end_rehearsal
	if [ ! -f "$REPORT" ]; then
		fail "The rehearsal stopped before its checks; everything it set up was removed. See the message above."
	fi
	if [ "$RESULT" != 0 ]; then
		fail "The rehearsal failed: see the report above, kept in $REPORT."
	fi
	echo "The rehearsal passed. The report is kept in $REPORT."
}

if [ -n "$REMOVE_REHEARSAL" ]; then
	remove_rehearsal || exit 1
	exit 0
fi
if [ -n "$REHEARSE_FROM" ]; then
	rehearse
	exit 0
fi
# Nothing else runs on a machine that holds a rehearsal: the control server
# would refuse to start there.
if [ -f "$MARKER" ]; then
	fail "This machine holds a rehearsal of a rebuild ($MARKER). Remove it first with: install-control.sh --remove-rehearsal"
fi

if [ -n "$ENABLE_APPS" ] && [ -z "$UPGRADE" ]; then
	allow_overcommit
	enable_apps
	exit 0
fi

if [ -n "$UPGRADE" ]; then
	[ -f "$ENV_FILE" ] || fail "Stackstead is not installed on this server yet ($ENV_FILE is missing). Run the installer without --upgrade."
	# One update at a time, whoever starts it: the dashboard, the automatic
	# window or the deploy command.
	# The lock is in /run, which only root writes.
	exec 9>>/run/stackstead-update.lock
	flock -n 9 || fail "An update is already running."
	load_sums
	OLD=$("$BIN" version 2>/dev/null || echo unknown)
	fetch "stackstead-brain-linux-$ARCH" "$BIN.new"
	chmod 0755 "$BIN.new"
	NEW=$("$BIN.new" version) || {
		rm -f "$BIN.new"
		fail "The downloaded control server did not run, so it cannot be installed. Nothing was changed; $OLD keeps running. Run the update again; if it fails again, the download may be damaged or built for another kind of server."
	}
	echo "Upgrading the control server from $OLD to $NEW..."
	# Helper files are staged in a root-only folder, then put in place by the
	# service account (put_download), never by root.
	STAGE=$(mktemp -d)
	for a in amd64 arm64; do
		fetch "stackstead-agent-linux-$a" "$STAGE/agent-linux-$a.new"
	done
	# Bring the database up to date while the old version keeps serving.
	# Database changes only ever add, so the old version keeps working on them.
	run_brain "$BIN.new" migrate >/dev/null || {
		rm -rf "$BIN.new" "$STAGE"
		fail "Could not update the database for $NEW. Nothing was changed; $OLD keeps running. See the message above."
	}
	cp -p "$BIN" "$BIN.previous"
	mv "$BIN.new" "$BIN"
	for a in amd64 arm64; do
		save_download "agent-linux-$a" "$STAGE/agent-linux-$a.previous" || rm -f "$STAGE/agent-linux-$a.previous"
		put_download "$STAGE/agent-linux-$a.new" "agent-linux-$a"
	done
	systemctl restart stackstead-brain
	HOST=$(sed -n 's#^STACKSTEAD_PUBLIC_URL=https://##p' "$ENV_FILE")
	if [ -z "$(wait_ready "$HOST")" ]; then
		echo "$NEW did not start. Going back to $OLD..." >&2
		mv "$BIN.previous" "$BIN"
		for a in amd64 arm64; do
			if [ -s "$STAGE/agent-linux-$a.previous" ]; then
				put_download "$STAGE/agent-linux-$a.previous" "agent-linux-$a"
			fi
		done
		rm -rf "$STAGE"
		systemctl restart stackstead-brain
		fail "The upgrade to $NEW was undone and $OLD is running again. See what happened with: journalctl -u stackstead-brain -n 50"
	fi
	rm -rf "$BIN.previous" "$STAGE"
	put_cli
	update_units
	echo
	echo "Upgraded the control server from $OLD to $NEW. Your data and settings are unchanged."
	echo "Servers added from now on get helper $NEW; existing helpers keep their version until they update."
	if [ -n "$ENABLE_APPS" ]; then
		enable_apps
	fi
	exit 0
fi

if [ -f "$ENV_FILE" ]; then
	fail "Stackstead is already installed on this server ($ENV_FILE exists). To update it, run the installer with --upgrade. To start over, remove it, the data folder $DATA_DIR and the database: sudo -u postgres dropdb stackstead; sudo -u postgres dropuser stackstead"
fi
load_sums

add_swap
update_system
install_postgres
make_database

echo "Installing the control server..."
id stackstead >/dev/null 2>&1 || useradd --system --home-dir "$DATA_DIR" --shell /usr/sbin/nologin stackstead
install -d -o stackstead -g stackstead -m 0750 "$DATA_DIR" "$DATA_DIR/downloads"

fetch "stackstead-brain-linux-$ARCH" "$BIN"
chmod 0755 "$BIN"
STAGE=$(mktemp -d)
for a in amd64 arm64; do
	fetch "stackstead-agent-linux-$a" "$STAGE/agent-linux-$a"
	put_download "$STAGE/agent-linux-$a" "agent-linux-$a"
done
rm -rf "$STAGE"
put_cli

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

if [ -n "$RESTORE_FROM" ]; then
	echo "Rebuilding from Stackstead's own backup..."
	# The data folder and the database come back as they were; the new
	# database password and this server's address stay as made above.
	run_brain "$BIN" restore-platform --kit "$RESTORE_FROM" || fail "The rebuild stopped; nothing was started. See the message above. To try again on this server, remove $ENV_FILE and $DATA_DIR, then the database: sudo -u postgres dropdb stackstead; sudo -u postgres dropuser stackstead"
	chown -R stackstead:stackstead "$DATA_DIR"
fi

run_brain "$BIN" migrate >/dev/null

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
update_units

echo "Starting and getting an HTTPS certificate (up to a minute)..."
CERT=$(wait_ready "$HOST")
if [ -z "$CERT" ]; then
	fail "The control server did not start. See what happened with: journalctl -u stackstead-brain -n 50"
fi

if [ -n "$RESTORE_FROM" ]; then
	echo
	echo "Your control server is rebuilt: sign in as before at $PUBLIC_URL"
	if [ -z "$DOMAIN" ]; then
		echo "It has a new address from this server's IP. The lines above say what your servers"
		echo "need: join each again (Servers, Add a server), or add the old domain back."
	else
		echo "Move $DOMAIN's DNS record to this server ($IP) if you haven't: servers"
		echo "reconnect by themselves once it points here."
	fi
	exit 0
fi

LINK=$(run_brain "$BIN" setup-link)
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
