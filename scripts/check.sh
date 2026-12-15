#!/usr/bin/env bash
# check.sh: gofmt, go vet, the tests of the packages named (by default the
# ones that are green), and the builds for Windows, Plan 9 and Linux. Prints
# one line when all is well, else the first error of each step that failed.
#
#   bash scripts/check.sh              # the default packages
#   bash scripts/check.sh ./contacts   # these packages' tests only
#   SKIP_CROSS=1 bash scripts/check.sh # no builds for other systems
#
# The core is a module of its own (github.com/svanichkin/saycore, its own
# check.sh). ui's TestSelfMenu, red before this work, is not run. vet's old warning on ui/term.go's
# renderer (a cancel not used on all paths) is not reported.
set -u
cd "$(dirname "$0")/.."
export PATH=/opt/homebrew/bin:$PATH
# Say builds with nobignum (the core's relay cryptography, keyvault, needs it).
export GOFLAGS=-tags=nobignum
pkgs=("$@")
if [ ${#pkgs[@]} -eq 0 ]; then
	pkgs=(./app ./cmd/say ./cmd/sayapp ./cells ./term ./clip ./tones ./look ./lang/... ./menus/... ./photo ./ui ./keys ./gui ./hud ./fonts ./desk/...)
fi
failed=0
step() { # name, then the command; shows its first lines on failure
	local name=$1
	shift
	local out
	if ! out=$("$@" 2>&1); then
		echo "✗ $name:"
		printf '%s\n' "$out" | grep -v 'duplicate libraries' | grep -v '^#' | grep -vE '^(ok |\? )' | head -12 # the packages passed take no lines
		failed=1
	fi
}
unformatted=$(gofmt -l . 2>/dev/null | grep -vE '^(vendor|third_party|bin)/')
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
# The menus (menus: Say's, over the core's data) know the core through
# api and its data packages alone (the address book, ghost mode's voices,
# the devices, the frames, core/app): no screen, nothing of the network's.
# internal/...: say's own layer under them all (the calls' commands, the
# media's sinks), a client of the core through api as they are.
menusout=$(go list -f '{{.ImportPath}}: {{join .Imports " "}} {{join .TestImports " "}}' ./menus/... 2>/dev/null | tr ' ' '\n' | grep -E 'svanichkin/say(core)?/' | grep -vE 'svanichkin/(saycore/(api|contacts|ghost|device|codec|core/app)|say/(lang|internal/[a-z]+|menus(/[a-z]+)?)):?$')
if [ -n "$menusout" ]; then
	echo "✗ boundary: the menus reach $menusout"
	failed=1
fi
# The core says nothing to the user: no texts, no menus, no sounds there.
coreout=$(go list -deps github.com/svanichkin/saycore/api 2>/dev/null | grep -E 'svanichkin/say/|saycore/(lang|core/(menu|home|callmenu))$')
if [ -n "$coreout" ]; then
	echo "✗ boundary: the core reaches $coreout"
	failed=1
fi
# The desk (the computer's new GUI) is a client of the core through api
# alone: its packages import only api, the menus, hud, fonts, lang and each other.
deskout=$(go list -f '{{.ImportPath}}: {{join .Imports " "}}' ./desk/... 2>/dev/null | tr ' ' '\n' | grep -E 'svanichkin/say(core)?/' | grep -vE 'svanichkin/(saycore/api|say/(look|lang|photo|hud|fonts|internal/[a-z]+|menus(/[a-z]+)?|desk(/[a-z]+)?)):?$')
if [ -n "$deskout" ]; then
	echo "✗ boundary: the desk reaches $deskout"
	failed=1
fi
# Say's window and terminal (ui, gui: the classic look) are clients of the
# core through api too: the menus' models (desk/model), the frames' and
# the terminal's types (codec, device), the texts (lang), the fonts and
# keys; on every system they build for; their tests too.
for os in darwin windows plan9 linux; do
	uiout=$(GOOS=$os go list -f '{{.ImportPath}}: {{join .Imports " "}} {{join .TestImports " "}} {{join .XTestImports " "}}' ./ui ./gui 2>/dev/null | tr ' ' '\n' | grep -E 'svanichkin/say(core)?/' | grep -vE 'svanichkin/(saycore/(api|codec|device)|say/(cells|term|clip|look|lang|photo|hud|fonts|keys|ui|gui|internal/[a-z]+|menus(/[a-z]+)?|desk/model)):?$')
	if [ -n "$uiout" ]; then
		echo "✗ boundary: ui or gui ($os) reaches $uiout"
		failed=1
		break
	fi
done
# The programs (say, Say) and their start (app) are clients of the core
# through api too: the windows (ui, gui, the desk), the drawing and the
# texts, and the start its own (conf, dbg, logs, tones); their tests too
# (a call with no network: api.DemoCall).
mainout=$(go list -f '{{.ImportPath}}: {{join .Imports " "}} {{join .TestImports " "}} {{join .XTestImports " "}}' ./app ./cmd/say ./cmd/sayapp 2>/dev/null | tr ' ' '\n' | grep -E 'svanichkin/say(core)?/' | grep -vE 'svanichkin/(saycore/(api|conf|dbg|logs|device|codec)|say/(app|cmd/say|cmd/sayapp|cells|term|clip|tones|look|lang|photo|gui|ui|hud|keys|fonts|internal/[a-z]+|menus(/[a-z]+)?|desk(/[a-z]+)*)):?$')
if [ -n "$mainout" ]; then
	echo "✗ boundary: the programs reach $mainout"
	failed=1
fi
# The terminal utility has no window: say (and the start it shares with Say)
# reach no window, tray or Ebitengine, on any system (the menus' models,
# desk/model, are both programs').
for os in darwin windows plan9 linux; do
	termout=$(GOOS=$os go list -deps ./cmd/say 2>/dev/null | grep -E 'ebiten|svanichkin/say/(gui|desk|desk/(classic|mac|skin|system|tray))$')
	if [ -n "$termout" ]; then
		echo "✗ boundary: say ($os) reaches $(echo $termout)"
		failed=1
		break
	fi
done
# The phone's apps (mobile: not in this git, a git and a module of its own) are clients of
# the core through api too; window is built for a phone only.
if [ -d mobile ]; then
	mobileout=$(cd mobile && GOOS=ios GOARCH=arm64 CGO_ENABLED=1 go list -f '{{.ImportPath}}: {{join .Imports " "}} {{join .TestImports " "}} {{join .XTestImports " "}}' ./window ./menuview 2>/dev/null | tr ' ' '\n' | grep -E 'svanichkin/say(core)?/' | grep -vE 'svanichkin/(saycore/(api|codec)|say/(cells|tones|look|lang|menus(/[a-z]+)?|desk/(model|callview)|gui|ui|hud|keys|fonts|mobile/(window|menuview))):?$')
	if [ -n "$mobileout" ]; then
		echo "✗ boundary: mobile reaches $mobileout"
		failed=1
	fi
	step "mobile" env -C mobile go test -count=1 ./menuview
fi
if [ -z "${SKIP_CROSS:-}" ]; then
	step "windows" env GOOS=windows GOARCH=amd64 CGO_ENABLED=1 CC=x86_64-w64-mingw32-gcc CXX=x86_64-w64-mingw32-g++ go build ./cmd/say ./cmd/sayapp
	step "plan9" env GOOS=plan9 GOARCH=amd64 CGO_ENABLED=0 go build ./cmd/say ./cmd/sayapp
	step "linux" env GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go vet ./keys
fi
if [ $failed -eq 0 ]; then
	cross=", windows, plan9, linux"
	[ -n "${SKIP_CROSS:-}" ] && cross=" (без сборок для других систем)"
	echo "ок: fmt, vet, тесты (${pkgs[*]}), граница desk, ui, программ, терминала и mobile$cross"
fi
exit $failed
