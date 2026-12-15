#!/bin/bash
# Builds Say for iPhone and iPad as an .ipa not signed (say-ios.ipa), for
# AltStore or Sideloadly: they sign it with the user's own Apple ID. The
# App Store's build is scripts/appstore.sh's.
#
#   bash scripts/ipa.sh            # say-ios.ipa here
#
# The version is say's last tag (v3.0.3: 3.0.3), the build the time (UTC).
set -euo pipefail
cd "$(dirname "$0")/.."
export PATH="$PATH:$HOME/go/bin:/opt/homebrew/bin" # the Go a CI sets up first

version=$(git -C .. describe --tags --abbrev=0 | sed 's/^v//')
build=$(date -u +%Y%m%d%H%M)
out=build/ipa

echo "Say $version ($build), not signed"
make ios
rm -rf "$out"
mkdir -p "$out/Payload"

xcodebuild archive -quiet \
	-project ios/Say.xcodeproj -scheme Say -configuration Release \
	-destination generic/platform=iOS -archivePath "$out/Say.xcarchive" \
	MARKETING_VERSION="$version" CURRENT_PROJECT_VERSION="$build" \
	CODE_SIGNING_ALLOWED=NO CODE_SIGNING_REQUIRED=NO CODE_SIGN_IDENTITY=""

cp -R "$out/Say.xcarchive/Products/Applications/Say.app" "$out/Payload/"
rm -f say-ios.ipa
(cd "$out" && zip -qry ../../say-ios.ipa Payload)
echo "$PWD/say-ios.ipa"
