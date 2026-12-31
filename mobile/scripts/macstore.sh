#!/bin/bash
# Builds Say for the Mac App Store: say's Say.app (make app) as ru.at.say,
# in the App Sandbox, put into an Xcode archive by hand; Xcode exports it
# signed for distribution, as appstore.sh does the iPhone's. UPLOAD=1 sends
# it to App Store Connect.
#
#   bash scripts/macstore.sh            # archive and export (build/macstore/Say.pkg)
#   UPLOAD=1 bash scripts/macstore.sh   # archive and upload
#
# The version is say's last tag (v3.0.0: 3.0.0), the build the time (UTC).
# Signed and sent by the account signed in to Xcode, as the iPhone's.
set -euo pipefail
cd "$(dirname "$0")/.."
export PATH="$PATH:/opt/homebrew/bin"

team=9T562547W8
tag=$(git -C .. describe --tags --abbrev=0)
version=${tag#v}
build=$(date -u +%Y%m%d%H%M)
out=$PWD/build/macstore
arch=$out/Say.xcarchive
app=$arch/Products/Applications/Say.app

destination=export
if [ "${UPLOAD:-}" = 1 ]; then
	destination=upload
fi
echo "Say for the Mac $version ($build), $destination"

make -C .. app VERSION="$tag" >/dev/null
rm -rf "$out"
mkdir -p "$(dirname "$app")"
cp -R ../bin/Say.app "$app"
rm -rf "$app/Contents/_CodeSignature"

plist=$app/Contents/Info.plist
pb() { /usr/libexec/PlistBuddy -c "$1" "$plist"; }
pb "Set :CFBundleIdentifier ru.at.say"
pb "Set :CFBundleShortVersionString $version"
pb "Set :CFBundleVersion $build"
pb "Add :LSMinimumSystemVersion string 13.0"
pb "Add :ITSAppUsesNonExemptEncryption bool false"

# The sandbox: calls out and in (the network, as client and server), the
# camera, the microphone, the address book, files sent in the chat
# (Downloads) and the ones chosen to send.
cat >"$out/Say.entitlements" <<'PLIST'
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>com.apple.security.app-sandbox</key><true/>
	<key>com.apple.developer.ubiquity-kvstore-identifier</key><string>9T562547W8.ru.at.say</string>
	<key>com.apple.security.network.client</key><true/>
	<key>com.apple.security.network.server</key><true/>
	<key>com.apple.security.device.camera</key><true/>
	<key>com.apple.security.device.audio-input</key><true/>
	<key>com.apple.security.personal-information.addressbook</key><true/>
	<key>com.apple.security.files.downloads.read-write</key><true/>
	<key>com.apple.security.files.user-selected.read-write</key><true/>
</dict>
</plist>
PLIST

# Signed here with a development identity (Xcode's export signs it again
# for the store, keeping these entitlements).
id=$(security find-identity -v -p codesigning | awk '/Apple Development/ { print $2; exit }')
for lib in "$app"/Contents/Frameworks/*.dylib; do
	[ ! -f "$lib" ] || codesign --force --sign "$id" "$lib"
done
codesign --force --sign "$id" --entitlements "$out/Say.entitlements" "$app"

cat >"$arch/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>ApplicationProperties</key>
	<dict>
		<key>ApplicationPath</key><string>Applications/Say.app</string>
		<key>CFBundleIdentifier</key><string>ru.at.say</string>
		<key>CFBundleShortVersionString</key><string>$version</string>
		<key>CFBundleVersion</key><string>$build</string>
		<key>SigningIdentity</key><string>Apple Development</string>
		<key>Team</key><string>$team</string>
		<key>Architectures</key><array><string>arm64</string></array>
	</dict>
	<key>ArchiveVersion</key><integer>2</integer>
	<key>CreationDate</key><date>$(date -u +%Y-%m-%dT%H:%M:%SZ)</date>
	<key>Name</key><string>Say</string>
	<key>SchemeName</key><string>Say</string>
</dict>
</plist>
PLIST

cat >"$out/ExportOptions.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>method</key><string>app-store-connect</string>
	<key>destination</key><string>$destination</string>
	<key>teamID</key><string>$team</string>
	<key>signingStyle</key><string>automatic</string>
	<key>manageAppVersionAndBuildNumber</key><false/>
</dict>
</plist>
PLIST

xcodebuild -exportArchive -quiet \
	-archivePath "$arch" -exportPath "$out" \
	-exportOptionsPlist "$out/ExportOptions.plist" \
	-allowProvisioningUpdates

if [ "$destination" = upload ]; then
	echo "uploaded: Say for the Mac $version ($build)"
else
	echo "exported: $out"; ls "$out"
fi
