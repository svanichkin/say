#!/bin/sh
# apple.sh ARCH OUT: the system look's screens (desk/apple: SwiftUI, an
# iPhone's and an iPad's too) as a library for a Mac's Say.app,
# OUT/libSaySystem.dylib, for ARCH (arm64, x86_64). Needs Xcode.
set -eu
cd "$(dirname "$0")/.."
mkdir -p "$2"
xcrun swiftc -emit-library -O -swift-version 5 -suppress-warnings \
	-target "$1-apple-macos13.0" -module-name SaySystem \
	-Xlinker -install_name -Xlinker @rpath/libSaySystem.dylib \
	desk/apple/*.swift desk/apple/mac/*.swift -o "$2/libSaySystem.dylib"
