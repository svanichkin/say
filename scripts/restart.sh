#!/bin/bash
# Restarts Say.app from bin/ (the user's running Say quit first, as the Dock
# would): after a step is built, for the user to check it.
set -u
cd "$(dirname "$0")/.."
app=bin/Say.app
osascript -e 'quit app "Say"' 2>/dev/null
for _ in $(seq 20); do
	pgrep -f "$app/Contents/MacOS/say" >/dev/null || break
	sleep 0.5
done
if pgrep -f "$app/Contents/MacOS/say" >/dev/null; then
	echo "Say did not quit"
	exit 1
fi
open "$app"
for _ in $(seq 20); do
	pid=$(pgrep -f "$app/Contents/MacOS/say") && break
	sleep 0.5
done
echo "Say restarted (pid ${pid:-?}), built $(stat -f '%Sm' "$app/Contents/MacOS/say")"
