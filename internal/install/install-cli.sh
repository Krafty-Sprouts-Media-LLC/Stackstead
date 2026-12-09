#!/bin/sh
# The stackstead command (stackstead login, deploy, db connect) for the
# computer you work on, macOS or Linux. The control server serves this at
# /install-cli.sh with its own address filled in. Run it with:
#   curl -fsSL <control>/install-cli.sh | sh
# It downloads the command this control server built for your system and
# puts it in /usr/local/bin when that can be written, otherwise in
# ~/.local/bin (or in STACKSTEAD_BIN_DIR when set). It runs as you and
# changes nothing else. On Windows,
# download stackstead.exe from <control>/downloads/cli/windows/amd64.
set -eu

STACKSTEAD_URL='{{.PublicURL}}'
# The SHA-256 of each build this control server has, as os-arch=sum (#1494
# item 8): what is downloaded must match.
STACKSTEAD_SUMS='{{.Sums}}'

fail() {
	printf '%s\n' "$*" >&2
	exit 1
}

# sha256 prints a file's SHA-256: sha256sum on Linux, shasum on macOS.
sha256() {
	if command -v sha256sum >/dev/null 2>&1; then
		sha256sum "$1" | cut -d' ' -f1
	elif command -v shasum >/dev/null 2>&1; then
		shasum -a 256 "$1" | cut -d' ' -f1
	else
		return 1
	fi
}

# Everything runs inside main, called on the last line: a download cut off
# part way (curl | sh) reaches no call and so installs nothing (#1494 item 9).
main() {
	case "$(uname -s)" in
	Linux) OS=linux ;;
	Darwin) OS=darwin ;;
	*) fail "The stackstead command is offered for macOS, Linux and Windows. On Windows, download it from $STACKSTEAD_URL/downloads/cli/windows/amd64" ;;
	esac
	case "$(uname -m)" in
	x86_64 | amd64) ARCH=amd64 ;;
	aarch64 | arm64) ARCH=arm64 ;;
	*) fail "The stackstead command is built for amd64 and arm64; this computer is $(uname -m)." ;;
	esac
	command -v curl >/dev/null 2>&1 || fail "This needs curl. Install it, then run this again."
	# Over plain http anything on the way could swap the command. Allowed
	# only for this computer itself, or when asked for by name.
	case "$STACKSTEAD_URL" in
	https://*) ;;
	http://localhost:* | http://localhost | http://127.0.0.1:* | http://127.0.0.1 | http://\[::1\]:* | http://\[::1\]) ;;
	*)
		[ "${STACKSTEAD_ALLOW_HTTP:-}" = "1" ] || fail "This control server's address is not https ($STACKSTEAD_URL), so the download could be changed on the way. Give the control server an https address first (Settings, Control server), or, if you trust the network between you, run this again with STACKSTEAD_ALLOW_HTTP=1."
		;;
	esac
	WANT=""
	for pair in $STACKSTEAD_SUMS; do
		case "$pair" in "$OS-$ARCH="*) WANT=${pair#*=} ;; esac
	done
	[ -n "$WANT" ] || fail "This control server has no stackstead command for $OS/$ARCH yet. Whoever runs the control server gets it with the next upgrade."

	DIR=${STACKSTEAD_BIN_DIR:-/usr/local/bin}
	if [ -n "${STACKSTEAD_BIN_DIR:-}" ]; then
		mkdir -p "$DIR"
	elif [ ! -w "$DIR" ]; then
		DIR="$HOME/.local/bin"
		mkdir -p "$DIR"
	fi
	TMP=$(mktemp)
	trap 'rm -f "$TMP"' EXIT
	echo "Downloading the stackstead command for $OS/$ARCH from $STACKSTEAD_URL"
	curl -fsSL -o "$TMP" "$STACKSTEAD_URL/downloads/cli/$OS/$ARCH" || fail "Could not download it from $STACKSTEAD_URL/downloads/cli/$OS/$ARCH"
	GOT=$(sha256 "$TMP") || fail "This needs sha256sum or shasum to check the download. Install one, then run this again."
	[ "$GOT" = "$WANT" ] || fail "The downloaded command does not match the one this control server has (its SHA-256 is $GOT, not $WANT). Nothing was installed. Run this again; if it happens again, something between you and the control server changes the download."
	chmod 755 "$TMP"
	mv "$TMP" "$DIR/stackstead"
	trap - EXIT
	echo "Installed $DIR/stackstead"
	case ":$PATH:" in
	*":$DIR:"*) ;;
	*) echo "$DIR is not on your PATH. Add it, for example: echo 'export PATH=\"$DIR:\$PATH\"' >> ~/.profile" ;;
	esac
	echo "Next: stackstead login --url $STACKSTEAD_URL --token ss_p_..."
}

main
