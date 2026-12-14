#!/usr/bin/env bash
# bsdvm.sh: Say for FreeBSD in the UTM machine "FreeBSD" (vm/freebsd.utm,
# arm64, root by the key vm/freebsd.key), a desktop of its own there (Xvfb,
# GNOME's window manager), seen in the browser. No camera and no sound there.
#
#   setup        the packages, the work disk (once)
#   build        bin/freebsd-arm64/say and app/Say, built there
#   check        vet and the tests of the window's packages
#   tty          terminal cleanup on an SSH pseudo-terminal
#   host         GTK commands, geometry and Classic on a private display
#   view         Say itself on that desktop, in the browser, until Ctrl+C
#   shot FILE    a picture of that desktop
#   ssh CMD...   a command there
set -euo pipefail
cd "$(dirname "$0")/.."
host=$(awk -F= '/ip_address/ { ip = $2 } /hw_address=1,52:54:0:9f:0:2$/ { print ip; exit }' /var/db/dhcpd_leases 2>/dev/null)
[ -n "$host" ] || { echo "the machine FreeBSD is not running (UTM)" >&2; exit 1; }
opt=(-i vm/freebsd.key -o IdentitiesOnly=yes -o StrictHostKeyChecking=accept-new -o UserKnownHostsFile=vm/freebsd.hosts -o LogLevel=ERROR)
there() { ssh "${opt[@]}" "root@$host" "$@"; }
env='export GOWORK=off PATH=/usr/local/go127/bin:$PATH:/usr/local/bin HOME=/work/home GOPATH=/work/go GOCACHE=/work/cache GOTMPDIR=/work/tmp GOTOOLCHAIN=auto GOFLAGS="-tags=nobignum -mod=mod" CGO_ENABLED=1; cd /work/say;'
# the sources as they are in the working tree (no part of the push keys: a build to try)
sync() {
	git ls-files --cached --others --exclude-standard -- app assets cells clip cmd desk fonts gui hud internal keys lang look menus photo term third_party tones ui go.mod go.sum | while IFS= read -r f; do [ ! -f "$f" ] || printf '%s\n' "$f"; done |
		COPYFILE_DISABLE=1 tar --no-xattrs --no-recursion -cf - -T - | there 'mkdir -p /work/say && tar -C /work/say -xf -'
}
case "${1:-}" in
setup)
	there sh -s <<'S'
set -e
if [ ! -d /work/home ]; then
	newfs -U /dev/vtbd1 && mkdir -p /work && echo '/dev/vtbd1 /work ufs rw 2 2' >>/etc/fstab && mount /work
	mkdir -p /work/home /work/go /work/cache /work/tmp /work/local
	cp -Rp /usr/local/. /work/local/ 2>/dev/null || true
	mkdir -p /usr/local && echo '/work/local /usr/local nullfs rw,late 0 0' >>/etc/fstab && mount /usr/local
fi
export ASSUME_ALWAYS_YES=yes PKG_CACHEDIR=/work/pkg
pkg update
pkg install -y go127 git pkgconf gtk4 libadwaita xorg-vfbserver xauth dbus mutter xdotool ImageMagick7 \
	libglvnd mesa-dri libXcursor libXi libXinerama libXrandr libXxf86vm libxkbcommon \
	adwaita-icon-theme cantarell-fonts noto-basic x11vnc novnc py312-websockify
pkg clean -y
df -h / /work
S
	;;
build)
	sync
	there "$env"' go version; V='"$(git describe --tags --always --dirty)"'; L="-s -w -X github.com/svanichkin/say/app.version=$V"; mkdir -p /work/out/app; go build -trimpath -ldflags "$L" -o /work/out/say ./cmd/say && go build -trimpath -ldflags "$L" -o /work/out/app/Say ./cmd/sayapp'
	mkdir -p bin/freebsd-arm64
	there 'tar -C /work/out -cf - say app' | tar -C bin/freebsd-arm64 -xf -
	ls -l bin/freebsd-arm64/say bin/freebsd-arm64/app/Say
	;;
check)
	sync
	there "$env"' go vet ./gui ./desk/... ./cmd/sayapp && go test ./desk/model ./desk/paint'
	;;
tty)
	sync
	there "$env"' go test -c -o /work/out/tty.test ./ui'
	ssh -tt "${opt[@]}" "root@$host" 'set -e
		export TERM=xterm-256color SAY_GRAPHICS=0
		stty rows 32 cols 100
		before=$(stty -g)
		for mode in ok error; do
			SAY_TERMINAL_LIFECYCLE=$mode /work/out/tty.test -test.run "^TestTerminalLifecycle$" -test.timeout 15s
			test "$(stty -g)" = "$before"
			echo "$mode SSH attributes restored"
		done'
	;;
host)
	sync
	there "$env"' set -e
	export XDG_RUNTIME_DIR=$(mktemp -d) GSK_RENDERER=cairo GTK_A11Y=none GDK_BACKEND=x11 SAY_TEST_HOST=1 SAY_PRIVATE_DISPLAY=1 SAY_REQUIRE_GL=1
	go test -tags nobignum,sayintegration -c -o "$XDG_RUNTIME_DIR/host" ./desk/gtk
	Xvfb -displayfd 1 -nolisten tcp -screen 0 1280x800x24 >"$XDG_RUNTIME_DIR/number" &
	server=$!
	trap "kill $server" EXIT
	until [ -s "$XDG_RUNTIME_DIR/number" ]; do kill -0 "$server"; sleep .1; done
	export DISPLAY=:$(cat "$XDG_RUNTIME_DIR/number")
	dbus-run-session -- "$XDG_RUNTIME_DIR/host" -test.v -test.run "^TestGTKViewHost$" -test.timeout 45s'
	;;
view)
	page="http://localhost:6081/vnc.html?autoconnect=1&resize=scale"
	echo "Say for FreeBSD: $page (Ctrl+C ends it)"
	(until curl -fs -o /dev/null http://localhost:6081/vnc.html; do sleep 1; done; open "$page") &
	trap "kill $! 2>/dev/null || true; $(declare -f there | tr '\n' ' '); opt=(${opt[*]}); host=$host; there 'pkill -f /work/out/app/Say; pkill Xvfb x11vnc mutter; pkill -f websockify' || true" EXIT
	# the page through ssh: seen from this computer only
	ssh -t "${opt[@]}" -L 127.0.0.1:6081:127.0.0.1:6080 "root@$host" 'sh -c '"'"'
		export HOME=/work/home PATH=$PATH:/usr/local/bin XDG_RUNTIME_DIR=$(mktemp -d) DISPLAY=:1 GSK_RENDERER=cairo LIBGL_ALWAYS_SOFTWARE=1
		Xvfb :1 -screen 0 1280x800x24 >/dev/null 2>&1 &
		until [ -S /tmp/.X11-unix/X1 ]; do sleep 0.1; done
		x11vnc -display :1 -localhost -forever -shared -nopw -quiet >/dev/null 2>&1 &
		websockify --web /usr/local/libexec/novnc 127.0.0.1:6080 localhost:5900 >/dev/null 2>&1 &
		exec dbus-run-session -- sh -c "mutter --x11 >/tmp/mutter.log 2>&1 & sleep 3; exec /work/out/app/Say"'"'"
	;;
shot)
	there 'DISPLAY=:1 import -window root png:-' >"${2:?FILE}"
	;;
ssh)
	shift
	there "$@"
	;;
*)
	sed -n '2,12p' "$0"
	exit 2
	;;
esac
