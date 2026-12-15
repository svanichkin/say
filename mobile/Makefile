# Say for iOS and Android: the Go core (github.com/svanichkin/saycore/api), Say's
# menus and words (say/menus, say/lang), the choice of the look (menuview), the call's screen for the native look
# (say/desk/callview) and Say's own look (window: Say's window, as on a Mac, the menu and the calls in
# Ebitengine's view) bound with ebitenmobile (gomobile with Ebitengine's
# view controller), the apps around it native.
#
#   make ios       build/Api.xcframework, then ios/Say.xcodeproj (XcodeGen)
#   make android   build/saycore.aar (needs the Android SDK and NDK)
#   make android-release  say-android-<arch>.apk: the core, then the app signed with
#                  the release key (~/Vault/secrets), its version the tag
# After the PATH given: the Go a CI sets up comes first.
PATH := $(PATH):$(HOME)/go/bin:/opt/homebrew/bin
# ebitenmobile at the version go.mod has (tools.go).
EBITENMOBILE := go run github.com/hajimehoshi/ebiten/v2/cmd/ebitenmobile
CORE := github.com/svanichkin/saycore/api github.com/svanichkin/say/menus github.com/svanichkin/say/lang github.com/svanichkin/say/mobile/menuview github.com/svanichkin/say/desk/callview github.com/svanichkin/say/mobile/window

# The address of the relay that wakes phones, sealed into the build (say's
# cmd/sealpart); without the file the phone has no relay.
SAY_RELAY_FILE ?= ../../keys/parts/relay.addr

.PHONY: ios android android-release core-ios core-android seal clean

# The core's build (say's commit) in it: shown on the app's screen and in its log.
CORE_VERSION := $(shell git -C .. describe --tags --dirty --always 2>/dev/null)
LDFLAGS := -X github.com/svanichkin/saycore/api.Version=$(CORE_VERSION)

ios: core-ios
	python3 scripts/infoplist.py
	cd ios && xcodegen generate

seal:
	@if [ -f "$(SAY_RELAY_FILE)" ]; then SAY_RELAY="$$(cat "$(SAY_RELAY_FILE)")" go run github.com/svanichkin/say/cmd/sealpart -relay -package menuview -out menuview/part_gen.go; fi

# -target ios: the devices and the simulator (ebitenmobile takes one OS);
# Api.xcframework: the module ebitenmobile names after the first package.
core-ios: seal
	@mkdir -p build
	$(EBITENMOBILE) bind -tags nobignum -ldflags "$(LDFLAGS)" -target ios -iosversion 16.0 -o build/Api.xcframework $(CORE)

# The Android SDK: android/local.properties' (Gradle's), unless given.
ANDROID_HOME ?= $(shell sed -n 's/^sdk.dir=//p' android/local.properties 2>/dev/null)
export ANDROID_HOME

android: core-android

# The release key and its password (outside the repository; CI gives its own).
ANDROID_KEY_DIR ?= $(HOME)/Vault/secrets/Keys/Android Say
SAY_VERSION ?= $(shell git -C .. describe --tags --abbrev=0 2>/dev/null)

android-release: core-android
	cd android && SAY_VERSION="$(SAY_VERSION)" SAY_ANDROID_KEYSTORE="$${SAY_ANDROID_KEYSTORE:-$(ANDROID_KEY_DIR)/say-release.jks}" \
		SAY_ANDROID_PASSWORD="$${SAY_ANDROID_PASSWORD:-$$(sed -n 's/^password (store and key): //p' "$(ANDROID_KEY_DIR)/say-release.txt")}" \
		gradle -q assembleRelease
	cp android/app/build/outputs/apk/release/app-arm64-v8a-release.apk say-android-arm64.apk
	cp android/app/build/outputs/apk/release/app-armeabi-v7a-release.apk say-android-armv7.apk
	cp android/app/build/outputs/apk/release/app-x86_64-release.apk say-android-x86_64.apk

# -checklinkname=0: wlynxg/anet (Android's interfaces) reaches into net.
core-android: seal
	@mkdir -p build android/app/libs
	$(EBITENMOBILE) bind -tags nobignum -ldflags "$(LDFLAGS) -checklinkname=0" -target android -androidapi 26 -javapkg ru.at.say.core -o android/app/libs/saycore.aar $(CORE)

clean:
	rm -rf build ios/Say.xcodeproj android/app/libs/saycore.aar
