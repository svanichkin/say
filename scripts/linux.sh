#!/usr/bin/env bash
# linux.sh: Say for Linux in a container (Docker, packaging/linux/Dockerfile),
# from any system. Only view runs Say itself; no camera and no sound there.
#
#   check        vet of the window's packages, the tests on a display and a
#                session's bus of their own (the panel's icon, Say started again)
#   host         Classic input and navigation on two private X11 displays
#   build        bin/linux-<arch>/say and bin/linux-<arch>/app/Say (GOTAGS=debug:
#                a debug build, its log)
#   shots [dark] the system look's pages into bin/linux-shots/
#   first [dark] the first start's pages into bin/linux-first/
#   view         Say itself on a desktop in the browser, until Ctrl+C (its
#                settings kept in the volume say-linux-home)
set -euo pipefail
cd "$(dirname "$0")/.."
# an image of its own for each Dockerfile, so that a change of it is built
image=say-linux:$(git hash-object packaging/linux/Dockerfile | cut -c1-8)
docker image inspect $image >/dev/null 2>&1 || docker build -t $image packaging/linux
# the replaced modules and the module cache are the host's
mods=$(PATH=/opt/homebrew/bin:$PATH go env GOMODCACHE)
run() {
	docker run --rm -i --init -v "$PWD:/w" -v "$mods:/root/go/pkg/mod" -v say-linux-cache:/root/.cache -w /w \
		-e GOFLAGS="-tags=nobignum -mod=mod" -e GSK_RENDERER=cairo -e GTK_A11Y=none "$@"
}
tests() { echo 'export XDG_RUNTIME_DIR=$(mktemp -d); go test -tags nobignum,sayintegration -c -o /tmp/t ./desk/gtk && cd desk/gtk && timeout 120 dbus-run-session -- xvfb-run -a -s "-screen 0 900x640x24" /tmp/t -test.timeout 100s -test.run'; }
case "${1:-}" in
host)
	for scale in 1 2; do
		run -e SAY_REQUIRE_GL=1 -e SAY_TEST_HOST=1 -e SAY_PRIVATE_DISPLAY=1 -e GDK_SCALE="$scale" -e GDK_BACKEND=x11 "$image" bash -c "$(tests | sed 's/900x640/2200x1600/') '^TestGTKViewHost$' -test.v"
	done
	;;
check)
	run $image bash -c 'go vet ./gui ./desk/... ./cmd/sayapp'
	run -e SAY_BUS=1 $image bash -c "$(tests) 'TestBus'" | grep -E '^(---|ok|PASS|FAIL|    )'
	;;
build)
	run -e VERSION="$(git describe --tags --always --dirty)" -e GOTAGS="${GOTAGS:-}" $image bash -c 'make build-linux/$(go env GOARCH) VERSION="$VERSION" GOTAGS="$GOTAGS" && ls -l bin/linux-$(go env GOARCH) bin/linux-$(go env GOARCH)/app'
	;;
shots)
	rm -rf bin/linux-shots && mkdir -p bin/linux-shots
	run -e SAY_SHOTS=/w/bin/linux-shots ${2:+-e ADW_DEBUG_COLOR_SCHEME=prefer-$2} $image bash -c "$(tests) 'TestShots' -test.v" | grep -E '^(---|PASS|FAIL|    )'
	ls "$PWD"/bin/linux-shots/*
	;;
first)
	rm -rf bin/linux-first && mkdir -p bin/linux-first
	run -e SAY_FIRST=/w/bin/linux-first ${2:+-e ADW_DEBUG_COLOR_SCHEME=prefer-$2} $image bash -c "$(tests | sed 's/900x640/900x1200/') 'TestFirstStart' -test.v" | grep -E '^(---|PASS|FAIL|    )'
	ls "$PWD"/bin/linux-first/*
	;;
view)
	app=bin/linux-$(docker image inspect -f '{{.Architecture}}' $image)/app
	[ -x "$app/Say" ] || "$0" build
	page="http://localhost:6080/vnc.html?autoconnect=1&resize=scale"
	echo "Say for Linux: $page (Ctrl+C ends it)"
	(until curl -fs -o /dev/null http://localhost:6080/vnc.html; do sleep 1; done; open "$page" 2>/dev/null || xdg-open "$page") &
	trap "kill $! 2>/dev/null || true" EXIT
	# seen from this computer only
	docker run --rm -it --init -p 127.0.0.1:6080:6080 -v "$PWD/$app:/say" -v say-linux-home:/root \
		-e GSK_RENDERER=cairo -e LIBGL_ALWAYS_SOFTWARE=1 $image bash -c '
		export XDG_RUNTIME_DIR=$(mktemp -d) DISPLAY=:1
		Xvfb :1 -screen 0 1280x800x24 >/dev/null 2>&1 &
		until [ -S /tmp/.X11-unix/X1 ]; do sleep 0.1; done
		x11vnc -display :1 -localhost -forever -shared -nopw -quiet >/dev/null 2>&1 &
		websockify --web /usr/share/novnc 6080 localhost:5900 >/dev/null 2>&1 &
		# the window manager of GNOME: the shadows, the title bars are as there
		exec dbus-run-session -- bash -c "mutter --x11 >/dev/null 2>&1 & sleep 3; exec \"\$@\"" view "$@"' view ${SAY_VIEW:-/say/Say}
	;;
*)
	sed -n '2,12p' "$0"
	exit 2
	;;
esac
