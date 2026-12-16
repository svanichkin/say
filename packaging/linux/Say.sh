#!/bin/sh
# Say, the window on Linux: the archive has a build for each processor
# beside this script; it starts the one for this.
here=$(dirname "$(readlink -f "$0")")
case $(uname -m) in
x86_64 | amd64) exec "$here/Say-amd64" "$@" ;;
aarch64 | arm64) exec "$here/Say-arm64" "$@" ;;
esac
echo "Say: no build for $(uname -m) here" >&2
exit 1
