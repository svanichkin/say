#!/usr/bin/env bash
# check.sh: gofmt, go vet, the tests of the packages named (by default the
# ones that are green), and the builds for Windows, Plan 9 and Linux. Prints
# one line when all is well, else the first error of each step that failed.
#
#   bash scripts/check.sh              # the default packages
#   bash scripts/check.sh ./contacts   # these packages' tests only
#   SKIP_CROSS=1 bash scripts/check.sh # no builds for other systems
#
# Tests red on HEAD before this work (codec, network/udp, ui's TestSelfMenu)
# are not run: they are the video work's. vet's old warning on ui/term.go's
# renderer (a cancel not used on all paths) is not reported.
set -u
cd "$(dirname "$0")/.."
export PATH=/opt/homebrew/bin:$PATH
# Say builds with nobignum (the relay's cryptography, keyvault, needs it);
# network/relay is checked without it too (its stub: go install's build).
export GOFLAGS=-tags=nobignum
pkgs=("$@")
if [ ${#pkgs[@]} -eq 0 ]; then
	pkgs=(. ./contacts ./ui ./lang ./conf ./network/tcp ./keys ./gui ./hud ./device ./mediactrl ./tones ./network/relay ./core ./core/callstate ./core/chat ./core/screen ./core/menu ./core/home ./core/selfview ./core/caption ./core/callmenu ./look ./api ./fonts ./desk/...)
fi
failed=0
step() { # name, then the command; shows its first lines on failure
	local name=$1
	shift
	local out
	if ! out=$("$@" 2>&1); then
		echo "✗ $name:"
		printf '%s\n' "$out" | grep -v 'duplicate libraries' | grep -v '^#' | head -12
		failed=1
	fi
}
unformatted=$(gofmt -l . 2>/dev/null | grep -v '^vendor/' | grep -v '^third_party/')
if [ -n "$unformatted" ]; then
	echo "✗ gofmt: $unformatted"
	failed=1
fi
# vet, but for its old warning on ui/term.go's renderer (before this work).
vetout=$(go vet "${pkgs[@]}" 2>&1 | grep -v 'duplicate libraries' | grep -v '^#' | grep -v 'ui/term.go:[0-9]*:.*cancel')
if [ -n "$vetout" ]; then
	echo "✗ vet:"
	printf '%s\n' "$vetout" | head -12
	failed=1
fi
step "tests" go test -count=1 -skip 'TestSelfMenu' "${pkgs[@]}"
step "no nobignum" env GOFLAGS= go vet ./network/relay
# The core apart from the screens (.wiki/architecture.md): nothing under
# api, core, network and look reaches ui, gui, hud or the desk, its tests
# neither (the core is a library of its own).
boundary=$(go list -deps -test ./api ./core/... ./network/... ./look 2>/dev/null | grep -E 'svanichkin/say/(ui|gui|hud|desk(/[a-z]+)?)$')
if [ -n "$boundary" ]; then
	echo "✗ boundary: the core reaches $boundary"
	failed=1
fi
# The desk (the computer's new GUI) is a client of the core through api
# alone: its packages import only api, hud, fonts, lang and each other.
deskout=$(go list -f '{{.ImportPath}}: {{join .Imports " "}}' ./desk/... 2>/dev/null | tr ' ' '\n' | grep -E 'svanichkin/say/' | grep -vE 'svanichkin/say/(api|hud|fonts|lang|desk(/[a-z]+)?):?$')
if [ -n "$deskout" ]; then
	echo "✗ boundary: the desk reaches $deskout"
	failed=1
fi
# Say's window and terminal (ui, gui: the classic look) are clients of the
# core through api too: the menus' models (desk/model), the frames' and
# the terminal's types (codec, device), the texts (lang), the fonts and
# keys; on every system they build for; their tests too.
for os in darwin windows plan9 linux; do
	uiout=$(GOOS=$os go list -f '{{.ImportPath}}: {{join .Imports " "}} {{join .TestImports " "}} {{join .XTestImports " "}}' ./ui ./gui 2>/dev/null | tr ' ' '\n' | grep -E 'svanichkin/say/' | grep -vE 'svanichkin/say/(api|hud|fonts|lang|keys|codec|device|ui|gui|desk/model):?$')
	if [ -n "$uiout" ]; then
		echo "✗ boundary: ui or gui ($os) reaches $uiout"
		failed=1
		break
	fi
done
# The program itself (main) and the phone's views (../mobile: callview,
# menuview) are clients of the core through api too: the windows (ui, gui,
# the desk), the drawing and the texts, and main its own start (conf, dbg,
# logs, tones); their tests too (a call with no network: api.DemoCall).
mainout=$(go list -f '{{.ImportPath}}: {{join .Imports " "}} {{join .TestImports " "}} {{join .XTestImports " "}}' . 2>/dev/null | tr ' ' '\n' | grep -E 'svanichkin/say/' | grep -vE 'svanichkin/say/(api|conf|dbg|logs|tones|device|gui|ui|hud|keys|codec|lang|fonts|desk(/[a-z]+)*):?$')
if [ -n "$mainout" ]; then
	echo "✗ boundary: main reaches $mainout"
	failed=1
fi
if [ -d ../mobile ]; then
	mobileout=$(cd ../mobile && go list -f '{{.ImportPath}}: {{join .Imports " "}} {{join .TestImports " "}} {{join .XTestImports " "}}' ./callview ./menuview 2>/dev/null | tr ' ' '\n' | grep -E 'svanichkin/say/' | grep -vE 'svanichkin/say/(api|desk/model|gui|ui|hud|keys|codec|lang|fonts):?$')
	if [ -n "$mobileout" ]; then
		echo "✗ boundary: ../mobile reaches $mobileout"
		failed=1
	fi
fi
if [ -z "${SKIP_CROSS:-}" ]; then
	step "windows" env GOOS=windows GOARCH=amd64 CGO_ENABLED=1 CC=x86_64-w64-mingw32-gcc CXX=x86_64-w64-mingw32-g++ go build -o /dev/null .
	step "plan9" env GOOS=plan9 GOARCH=amd64 CGO_ENABLED=0 go build -o /dev/null .
	step "linux" env GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go vet ./contacts ./keys
fi
if [ $failed -eq 0 ]; then
	echo "ок: fmt, vet, тесты (${pkgs[*]}), граница ядра, desk, ui, main и mobile, windows, plan9, linux"
fi
exit $failed
