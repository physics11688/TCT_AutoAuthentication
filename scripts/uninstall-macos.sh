#!/bin/sh
set -eu
[ "$(id -u)" -ne 0 ] || { echo 'Do not run with sudo.' >&2; exit 1; }
APP="$HOME/Library/Application Support/TCTAutoAuth"
LABEL=jp.ac.tokuyama.tct-autoauth
DOMAIN="gui/$(id -u)"
if launchctl print "$DOMAIN/$LABEL" >/dev/null 2>&1; then launchctl bootout "$DOMAIN/$LABEL"; fi
rm -f "$HOME/Library/LaunchAgents/$LABEL.plist"
if [ -x "$APP/tct-autoauth" ]; then "$APP/tct-autoauth" forget; fi
rm -f "$APP/tct-autoauth"
if [ -d "$APP" ]; then rmdir "$APP" || echo 'Additional files remain in app directory.'; fi
