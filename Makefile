APP_NAME := say
BUILD_PKG := .
TEST_PKG := ./...
BIN_DIR := bin
GO := go

VERSION ?= $(shell git describe --tags --dirty --always 2>/dev/null)
# GOTAGS=debug makes a debug build (see README, "Debug build"). nobignum is
# always there: the relay's cryptography (keyvault) builds only with it.
GOTAGS ?=
BUILD_FLAGS := -tags "nobignum $(GOTAGS)"
# Say's part of the push keys, sealed into the build when this file is
# there (cmd/sealpart; in CI the SAY_KV secret): without it Say wakes
# phones but signs no provider token.
SAY_KV_FILE ?= ../keys/parts/say.kv
# A release build has no debugging information (a third of the size; a
# crash still names its functions); a debug build keeps it for a debugger.
LDFLAGS := -X main.version=$(VERSION)
ifeq ($(filter debug,$(GOTAGS)),)
	BUILD_FLAGS += -trimpath
	LDFLAGS += -s -w
endif
BUILD_FLAGS += -ldflags "$(LDFLAGS)"

HOST_OS := $(shell $(GO) env GOOS)
HOST_ARCH := $(shell $(GO) env GOARCH)
HOST_BIN := $(BIN_DIR)/$(APP_NAME)$(if $(filter windows,$(HOST_OS)),.exe,)

TARGETS := \
	linux/amd64 \
	linux/arm64 \
	darwin/amd64 \
	darwin/arm64 \
	freebsd/amd64 \
	freebsd/arm64 \
	openbsd/amd64 \
	openbsd/arm64 \
	windows/amd64 \
	windows/arm64 \
	plan9/amd64 \
	plan9/386 \
	plan9/arm

.PHONY: build debug app notarize shots shots-ghost icons install-desktop run test tidy fmt clean build-all $(TARGETS:%=build-%)

build:
	@mkdir -p $(BIN_DIR)
	@if [ -f "$(SAY_KV_FILE)" ]; then SAY_KV="$$(cat "$(SAY_KV_FILE)")" $(GO) run ./cmd/sealpart; fi
	CGO_ENABLED=1 $(GO) build $(BUILD_FLAGS) -o $(HOST_BIN) $(BUILD_PKG)

# debug: a debug build for this machine (see README, "Debug build").
debug:
	$(MAKE) build GOTAGS=debug

# icons: draws Say's icon (cmd/sayicon) into assets/icon and gui/icon, and
# puts it into the Windows executable (rsrc_windows_amd64.syso; needs mingw).
icons:
	$(GO) run ./cmd/sayicon -out assets/icon -gui gui/icon
	sh scripts/windows-icon.sh

# install-desktop: Say in the desktop's menu (Linux, BSD): its launcher and
# icon for this user. The launcher opens Say in a terminal; say must be on
# the PATH.
DATA_HOME ?= $(HOME)/.local/share
install-desktop:
	mkdir -p $(DATA_HOME)/applications $(DATA_HOME)/icons/hicolor/256x256/apps $(DATA_HOME)/icons/hicolor/48x48/apps
	install -m 644 packaging/linux/say.desktop $(DATA_HOME)/applications/say.desktop
	install -m 644 gui/icon/icon-256.png $(DATA_HOME)/icons/hicolor/256x256/apps/say.png
	install -m 644 gui/icon/icon-48.png $(DATA_HOME)/icons/hicolor/48x48/apps/say.png

# app: Say.app for macOS in bin/: started from it (a double click) Say opens
# its window. GOTAGS=debug for a debug build.
app: build
	sh scripts/macos-app.sh $(HOST_BIN) "$(VERSION)" $(BIN_DIR)

# shots: the documentation's screenshots into docs/images, the terminal's
# and the window's (shots_test.go): again after the interface changed.
# SELF and PEER are the two cameras' pictures (not in the repository); FACE
# an open face for ghost mode's Appearance (SELF when not given).
shots:
	$(GO) test -count=1 -run TestShots . -args -shots docs/images -self "$(SELF)" -peer "$(PEER)" -face "$(FACE)"
	$(GO) test -count=1 -run TestShots . -args -shots docs/images -self "$(SELF)" -peer "$(PEER)" -face "$(FACE)" -gui

# shots-ghost: ghost mode's screenshots alone (its voice, its Appearance with
# FACE covered), the others left as they are.
shots-ghost:
	$(GO) test -count=1 -run TestShots . -args -shots docs/images -only ghost -face "$(FACE)"
	$(GO) test -count=1 -run TestShots . -args -shots docs/images -only ghost -face "$(FACE)" -gui

# notarize: Say.app signed with the Developer ID, notarized by Apple, the
# ticket stapled, packed into bin/Say-macos.zip (scripts/notarize.sh).
notarize: app
	bash scripts/notarize.sh $(BIN_DIR)/Say.app

run:
	$(GO) run .

test:
	$(GO) test $(TEST_PKG)

tidy:
	$(GO) mod tidy

fmt:
	$(GO) fmt ./...

clean:
	rm -rf $(BIN_DIR)

build-all: $(TARGETS:%=build-%)

$(TARGETS:%=build-%): build-%:
	$(eval TARGET_OS := $(word 1,$(subst /, ,$*)))
	$(eval TARGET_ARCH := $(word 2,$(subst /, ,$*)))
	$(eval TARGET_DIR := $(BIN_DIR)/$(TARGET_OS)-$(TARGET_ARCH))
	$(eval TARGET_BIN := $(TARGET_DIR)/$(APP_NAME)$(if $(filter windows,$(TARGET_OS)),.exe,))
	@mkdir -p $(TARGET_DIR)
	GOOS=$(TARGET_OS) GOARCH=$(TARGET_ARCH) CGO_ENABLED=$(if $(filter plan9,$(TARGET_OS)),0,1) $(GO) build $(BUILD_FLAGS) -o $(TARGET_BIN) $(BUILD_PKG)
