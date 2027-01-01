#!/bin/sh
# macos-app.sh BINARY VERSION OUT_DIR: puts a macOS build of Say into
# OUT_DIR/Say.app. Started from the bundle (a double click, Launchpad, open)
# Say has no terminal, so it opens its window. The bundle carries what macOS
# asks of an app using the camera and the microphone: the usage strings,
# without which it is stopped at the first access. It is signed ad hoc: macOS
# may ask for the camera and the microphone again after each new build.
set -eu

bin=$1
version=${2:-dev}
out=${3:-bin}

if [ "$(uname -s)" != Darwin ]; then
	echo "Say.app is built on macOS" >&2
	exit 1
fi

app="$out/Say.app"
rm -rf "$app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources/en.lproj" "$app/Contents/Resources/ru.lproj"
cp "$bin" "$app/Contents/MacOS/Say"
cp "$(dirname "$0")/../assets/icon/Say.icns" "$app/Contents/Resources/Say.icns"
# Both views use the same native window: its library for each of the
# binary's architectures, one file (a universal Say has both).
libs=$(mktemp -d)
for arch in $(lipo -archs "$bin"); do
	sh "$(dirname "$0")/apple.sh" "$arch" "$libs/$arch"
done
mkdir -p "$app/Contents/Frameworks"
lipo -create "$libs"/*/libSaySystem.dylib -output "$app/Contents/Frameworks/libSaySystem.dylib"
rm -rf "$libs"

# v1.3.0-dirty -> 1.3.0 (what CFBundleShortVersionString takes)
short=$(printf '%s' "$version" | sed -E 's/^v//; s/[^0-9.].*$//')
[ -n "$short" ] || short=0.0.0

cat > "$app/Contents/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleDevelopmentRegion</key>
	<string>en</string>
	<key>CFBundleDisplayName</key>
	<string>Say</string>
	<key>CFBundleExecutable</key>
	<string>Say</string>
	<key>CFBundleIconFile</key>
	<string>Say</string>
	<key>CFBundleIdentifier</key>
	<string>io.github.svanichkin.say</string>
	<key>CFBundleInfoDictionaryVersion</key>
	<string>6.0</string>
	<key>CFBundleName</key>
	<string>Say</string>
	<key>CFBundlePackageType</key>
	<string>APPL</string>
	<key>CFBundleShortVersionString</key>
	<string>$short</string>
	<key>CFBundleVersion</key>
	<string>$version</string>
	<key>LSApplicationCategoryType</key>
	<string>public.app-category.social-networking</string>
	<key>NSHighResolutionCapable</key>
	<true/>
	<key>NSLocalNetworkUsageDescription</key>
	<string>Say finds nearby devices for direct calls and syncs linked devices even without internet access.</string>
	<key>NSCameraUsageDescription</key>
	<string>Say shows your camera to the person you call.</string>
	<key>NSMicrophoneUsageDescription</key>
	<string>Say sends your voice to the person you call.</string>
	<key>NSContactsUsageDescription</key>
	<string>Say lists the people you call and keeps their Say addresses on their cards.</string>
	<key>CFBundleURLTypes</key>
	<array>
		<dict>
			<key>CFBundleURLName</key>
			<string>Say address</string>
			<key>CFBundleURLSchemes</key>
			<array><string>say</string></array>
		</dict>
	</array>
	<key>CFBundleDocumentTypes</key>
	<array>
		<dict>
			<key>CFBundleTypeName</key>
			<string>Contact card</string>
			<key>CFBundleTypeRole</key>
			<string>Viewer</string>
			<key>LSHandlerRank</key>
			<string>Alternate</string>
			<key>LSItemContentTypes</key>
			<array><string>public.vcard</string></array>
		</dict>
	</array>
</dict>
</plist>
EOF

cat > "$app/Contents/Resources/en.lproj/InfoPlist.strings" <<'EOF'
"NSLocalNetworkUsageDescription" = "Say finds nearby devices for direct calls and syncs linked devices even without internet access.";
"NSCameraUsageDescription" = "Say shows your camera to the person you call.";
"NSMicrophoneUsageDescription" = "Say sends your voice to the person you call.";
"NSContactsUsageDescription" = "Say lists the people you call and keeps their Say addresses on their cards.";
EOF
cat > "$app/Contents/Resources/ru.lproj/InfoPlist.strings" <<'EOF'
"NSLocalNetworkUsageDescription" = "Say находит устройства рядом для прямых звонков и синхронизирует привязанные устройства даже без интернета.";
"NSCameraUsageDescription" = "Say показывает вашу камеру тому, с кем вы говорите.";
"NSMicrophoneUsageDescription" = "Say передаёт ваш голос тому, с кем вы говорите.";
"NSContactsUsageDescription" = "Say показывает, кому можно позвонить, и хранит их адреса Say в их карточках.";
EOF

# Signed with a developer certificate where there is one (SAY_DEV_ID, else
# the keychain's Developer ID, as notarize.sh's, else its first Apple
# Development): macOS knows the app by its
# identifier and certificate, and a build anew keeps what it was allowed
# (the microphone, the camera, the contacts). Ad hoc otherwise: known by
# its code's hash, each build asks again.
# No time from Apple's server: it needs the internet, and only a release
# wants it (notarize.sh signs anew with it).
id=${SAY_DEV_ID:-$(security find-identity -v -p codesigning 2>/dev/null | awk '/Developer ID Application/ { d = $2 } /Apple Development/ && !a { a = $2 } END { print d ? d : a }')}
for lib in "$app"/Contents/Frameworks/*.dylib; do
	[ ! -f "$lib" ] || codesign --force --timestamp=none --sign "${id:--}" "$lib"
done
# Optional profile matching SAY_DEV_ID for iCloud Key-Value storage.
set --
if [ -n "${SAY_KVS_PROFILE:-}" ]; then
    . "$(dirname "$0")/mac-kvs.sh"
    entitlements=$(mktemp)
    trap 'rm -f "$entitlements"' EXIT
    SAY_ENTITLEMENTS_PATH="$(dirname "$0")/say.entitlements" prepare_kvs "$app" "$SAY_KVS_PROFILE" "$entitlements"
    set -- --entitlements "$entitlements"
fi
codesign --force --timestamp=none --sign "${id:--}" --identifier io.github.svanichkin.say "$@" "$app"
echo "$app"
