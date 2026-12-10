#!/bin/sh
# windows-icon.sh: puts assets/icon/say.ico into the Windows executables (and
# Say.exe's manifest, assets/windows/Say.manifest), as
# a resource file Go links in by its name (rsrc_windows_amd64.syso, beside
# each program's main.go: cmd/say, cmd/sayapp). Needs mingw's windres. The .syso is kept in the repository, so
# builds without mingw (CI) have the icon too.
set -eu
cd "$(dirname "$0")/.."
windres=${WINDRES:-x86_64-w64-mingw32-windres}
rc=$(mktemp -t say-icon.XXXXXX)
trap 'rm -f "$rc"' EXIT
printf '1 ICON "%s"\n' "assets/icon/say.ico" > "$rc"
for dir in cmd/say cmd/sayapp; do
	# The window's program: Common Controls 6 (Windows' own look of its
	# controls, the system look's window: desk/win) and its screens' DPI.
	[ $dir = cmd/sayapp ] && printf '1 24 "%s"\n' "assets/windows/Say.manifest" >> "$rc"
	"$windres" --input-format=rc --output-format=coff --target=pe-x86-64 -i "$rc" -o $dir/rsrc_windows_amd64.syso
	echo $dir/rsrc_windows_amd64.syso
done
