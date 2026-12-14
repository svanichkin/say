#!/bin/sh
# Run from the repository root after a macOS build. Use SAY_IDLE_ALL=1
# for three minutes each in System and Classic as well as closed.
# SAY_IDLE_LIVE=1 uses an isolated temporary node, no calls are placed.
set -eu
base=bin/Say.app/Contents
framework=${SAY_IDLE_FRAMEWORK:-$base/Frameworks/libSaySystem.dylib}
test -f "$framework"
if [ -f "$(dirname "$framework")/../Info.plist" ]; then
    base="$(dirname "$framework")/.."
fi
tags=nobignum,uiprobe
out=$(mktemp -d bin/.ui-idle.XXXXXX)
app=$out/SayIdle.app
# Only the logs and captures need to outlive the temporary demo.
trap 'rm -rf "$app"' EXIT
mkdir -p "$app/Contents/MacOS" "$app/Contents/Frameworks"
cp "$framework" "$app/Contents/Frameworks/"
cp "$base/Info.plist" "$app/Contents/"
plutil -replace CFBundleExecutable -string SayIdle "$app/Contents/Info.plist"
plutil -replace CFBundleIdentifier -string io.github.svanichkin.say.idle "$app/Contents/Info.plist"
if [ "${1:-}" = shots ]; then
    plutil -replace CFBundleIdentifier -string io.github.svanichkin.say.snapshots "$app/Contents/Info.plist"
    export SAY_SYSTEM_SHOTS="$PWD/$out/system"
    mkdir -p "$SAY_SYSTEM_SHOTS"
    # Substitute the preview source in the demo only. Fail closed on API changes.
    source=desk/apple/apple_darwin.go
    grep -Fq 'w := api.WatchOwn(frames(id))' "$source"
    sed 's/w := api.WatchOwn(frames(id))/w := \&api.Watching{}; go frames(id).Frame(352,288,demoSelf)/' "$source" >"$out/apple_darwin.go"
    if grep -Fq 'api.WatchOwn(' "$out/apple_darwin.go"; then exit 1; fi
    cat >>"$out/apple_darwin.go" <<'EOF'

var demoSelf []byte
func SetDemoSelf(p []byte){demoSelf=p}
func DemoVideo(self,peer []byte) {
    video{}.Self(352,288,self)
    video{}.Frame(352,288,peer)
}
EOF
    cp scripts/ui-idle/system.go.in "$out/main.go"
    printf '{"Replace":{"cmd/sayapp/main.go":"%s/main.go","%s":"%s/apple_darwin.go"}}\n' "$out" "$source" "$out" >"$out/overlay.json"
else
    if [ "${1:-}" = surface ]; then
        cp scripts/ui-idle/surface.go.in "$out/main.go"
    elif [ "${1:-}" = navigation ] || [ "${1:-}" = embedded ]; then
        cp scripts/ui-idle/navigation.go.in "$out/main.go"
    else
        cp scripts/ui-idle/main.go.in "$out/main.go"
    fi
    printf '{"Replace":{"cmd/sayapp/main.go":"%s/main.go"}}\n' "$out" >"$out/overlay.json"
fi
go build -tags "$tags" -overlay="$out/overlay.json" -o "$app/Contents/MacOS/SayIdle" ./cmd/sayapp
codesign --force --deep -s - "$app"
echo "Logging to $out/idle.log"
"$app/Contents/MacOS/SayIdle" 2>"$out/idle.log" || { cat "$out/idle.log"; exit 1; }
cat "$out/idle.log"
