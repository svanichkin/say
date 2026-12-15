#!/bin/bash
# Builds Say for the App Store: the core, the Xcode project, a Release
# archive signed for distribution, then the app exported to build/appstore
# (Say.ipa). UPLOAD=1 sends it to App Store Connect instead (TestFlight, then
# a version to review).
#
#   bash scripts/appstore.sh            # archive and export, nothing sent
#   UPLOAD=1 bash scripts/appstore.sh   # archive and upload
#
# The version is say's last tag (v3.0.0: 3.0.0), the build the time (UTC,
# a new number every upload). Signed and sent by the account signed in to
# Xcode (Settings → Accounts): the API key may not use the cloud's
# distribution certificate.
set -euo pipefail
cd "$(dirname "$0")/.."
export PATH="$PATH:$HOME/go/bin:/opt/homebrew/bin"

team=9T562547W8
version=$(git -C .. describe --tags --abbrev=0 | sed 's/^v//')
build=$(date -u +%Y%m%d%H%M)
out=build/appstore
auth=(-allowProvisioningUpdates)

destination=export
if [ "${UPLOAD:-}" = 1 ]; then
	destination=upload
fi

echo "Say $version ($build), $destination"
make core-ios
python3 -I scripts/licenses.py # Settings → Say → Licenses, as the modules are now
(cd ios && xcodegen generate)
rm -rf "$out"
mkdir -p "$out"

xcodebuild archive -quiet \
	-project ios/Say.xcodeproj -scheme Say -configuration Release \
	-destination generic/platform=iOS -archivePath "$out/Say.xcarchive" \
	MARKETING_VERSION="$version" CURRENT_PROJECT_VERSION="$build" \
	"${auth[@]}"

cat >"$out/ExportOptions.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>method</key><string>app-store-connect</string>
	<key>destination</key><string>$destination</string>
	<key>teamID</key><string>$team</string>
	<key>signingStyle</key><string>automatic</string>
	<key>uploadSymbols</key><true/>
	<key>manageAppVersionAndBuildNumber</key><false/>
</dict>
</plist>
PLIST

xcodebuild -exportArchive -quiet \
	-archivePath "$out/Say.xcarchive" -exportPath "$out" \
	-exportOptionsPlist "$out/ExportOptions.plist" \
	"${auth[@]}"

if [ "$destination" = upload ]; then
	echo "uploaded: Say $version ($build), in App Store Connect's TestFlight once processed"
else
	echo "exported: $PWD/$out/Say.ipa"
fi
