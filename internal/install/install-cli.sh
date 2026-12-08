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

fail() {
	printf '%s\n' "$*" >&2
	exit 1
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
