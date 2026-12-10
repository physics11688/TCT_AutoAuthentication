#!/bin/sh
set -eu
[ "$(id -u)" -ne 0 ] || { echo 'Do not run with sudo.' >&2; exit 1; }
DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
BIN=${1:-"$DIR/tct-autoauth"}
[ -f "$BIN" ] || { echo 'Build or download tct-autoauth first.' >&2; exit 1; }
APP="$HOME/Library/Application Support/TCTAutoAuth"
LABEL=jp.ac.tokuyama.tct-autoauth
PLIST="$HOME/Library/LaunchAgents/$LABEL.plist"
DOMAIN="gui/$(id -u)"
mkdir -p "$APP" "$HOME/Library/LaunchAgents"
chmod 0700 "$APP"
if launchctl print "$DOMAIN/$LABEL" >/dev/null 2>&1; then launchctl bootout "$DOMAIN/$LABEL"; fi
install -m 0755 "$BIN" "$APP/tct-autoauth"
if [ ! -f "$APP/config.json" ]; then "$APP/tct-autoauth" configure; fi
# plutil writes XML safely, including spaces or XML metacharacters in the home path.
rm -f "$PLIST"
plutil -create xml1 "$PLIST"
plutil -insert Label -string "$LABEL" "$PLIST"
plutil -insert ProgramArguments -json '["", "run"]' "$PLIST"
plutil -replace ProgramArguments.0 -string "$APP/tct-autoauth" "$PLIST"
plutil -insert RunAtLoad -bool YES "$PLIST"
plutil -insert StartInterval -integer 120 "$PLIST"
plutil -insert ProcessType -string Background "$PLIST"
plutil -lint "$PLIST"
launchctl bootstrap "$DOMAIN" "$PLIST"
printf '%s\n' 'Installed. Logs: ~/Library/Application Support/TCTAutoAuth/auth.log'
