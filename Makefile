# Two programs: say, the terminal utility (cmd/say), and Say, the window
# (cmd/sayapp; Say.app on macOS). Their builds stay apart (bin/ and
# bin/app/): on macOS and Windows say and Say are one name.
TERM_NAME := say
TERM_PKG := ./cmd/say
APP_NAME := Say
APP_PKG := ./cmd/sayapp
TEST_PKG := ./...
BIN_DIR := bin
GO := go

VERSION ?= $(shell git describe --tags --dirty --always 2>/dev/null)
# GOTAGS=debug makes a debug build (see README, "Debug build"). nobignum is
# always there: the relay's cryptography (keyvault) builds only with it.
GOTAGS ?=
BUILD_FLAGS := -tags "nobignum $(GOTAGS)"
# Say's part of the push keys and the address of the relay that wakes
# phones, sealed into the build when these files are there (cmd/sealpart; in
# CI the secrets SAY_KV and SAY_RELAY): without them Say has no relay, asks
# none and shows none.
SAY_KV_FILE ?= ../keys/parts/say.kv
SAY_RELAY_FILE ?= ../keys/parts/relay.addr
# A release build has no debugging information (a third of the size; a
# crash still names its functions); a debug build keeps it for a debugger.
LDFLAGS := -X github.com/svanichkin/say/app.version=$(VERSION)
ifeq ($(filter debug,$(GOTAGS)),)
	BUILD_FLAGS += -trimpath
	LDFLAGS += -s -w
endif
BUILD_FLAGS += -ldflags "$(LDFLAGS)"

HOST_OS := $(shell $(GO) env GOOS)
HOST_ARCH := $(shell $(GO) env GOARCH)
EXE = $(if $(filter windows,$(1)),.exe,)
HOST_BIN := $(BIN_DIR)/$(TERM_NAME)$(call EXE,$(HOST_OS))
HOST_APP := $(BIN_DIR)/app/$(APP_NAME)$(call EXE,$(HOST_OS))
# The window has a window of its own and no console (Windows: the GUI
# subsystem); the systems where there is one.
APP_OS := darwin windows plan9 linux freebsd netbsd
APP_LDFLAGS = $(if $(filter windows,$(1)),-ldflags "$(LDFLAGS) -H windowsgui",)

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
	@if [ -f "$(SAY_KV_FILE)" ]; then SAY_KV="$$(cat "$(SAY_KV_FILE)")" SAY_RELAY="$$(cat "$(SAY_RELAY_FILE)")" $(GO) run ./cmd/sealpart; fi
	CGO_ENABLED=1 $(GO) build $(BUILD_FLAGS) -o $(HOST_BIN) $(TERM_PKG)
	@mkdir -p $(BIN_DIR)/app
	CGO_ENABLED=1 $(GO) build $(BUILD_FLAGS) $(call APP_LDFLAGS,$(HOST_OS)) -o $(HOST_APP) $(APP_PKG)

# debug: a debug build for this machine (see README, "Debug build").
debug:
	$(MAKE) build GOTAGS=debug

# icons: draws Say's icon (cmd/sayicon) into assets/icon and gui/icon, and
# puts it into the Windows executables (rsrc_windows_amd64.syso beside each
# program; needs mingw).
icons:
	$(GO) run ./cmd/sayicon -out assets/icon -gui gui/icon
	sh scripts/windows-icon.sh

# install-desktop: Say in the desktop's menu (Linux, BSD): its launcher and
# icon for this user: the window's (Linux; Say on the PATH), else the one that
# opens say in a terminal (say on the PATH).
DATA_HOME ?= $(HOME)/.local/share
install-desktop:
	mkdir -p $(DATA_HOME)/applications $(DATA_HOME)/icons/hicolor/256x256/apps $(DATA_HOME)/icons/hicolor/48x48/apps
	install -m 644 packaging/linux/$(if $(filter linux freebsd netbsd,$(HOST_OS)),io.github.svanichkin.say.desktop,say.desktop) $(DATA_HOME)/applications/
	install -m 644 gui/icon/icon-256.png $(DATA_HOME)/icons/hicolor/256x256/apps/say.png
	install -m 644 gui/icon/icon-48.png $(DATA_HOME)/icons/hicolor/48x48/apps/say.png

# app: Say.app for macOS in bin/, the window (bin/app/Say) in it. GOTAGS=debug
# for a debug build.
app: build
	sh scripts/macos-app.sh $(HOST_APP) "$(VERSION)" $(BIN_DIR)

# shots: the documentation's screenshots into docs/images, the terminal's
# and the window's (shots_test.go): again after the interface changed.
# SELF and PEER are the two cameras' pictures (not in the repository); FACE
# an open face for ghost mode's Appearance (SELF when not given).
shots:
	$(GO) test -count=1 -run TestShots $(APP_PKG) -args -shots docs/images -self "$(SELF)" -peer "$(PEER)" -face "$(FACE)"
	$(GO) test -count=1 -run TestShots $(APP_PKG) -args -shots docs/images -self "$(SELF)" -peer "$(PEER)" -face "$(FACE)" -gui

# shots-ghost: ghost mode's screenshots alone (its voice, its Appearance with
# FACE covered), the others left as they are.
shots-ghost:
	$(GO) test -count=1 -run TestShots $(APP_PKG) -args -shots docs/images -only ghost -face "$(FACE)"
	$(GO) test -count=1 -run TestShots $(APP_PKG) -args -shots docs/images -only ghost -face "$(FACE)" -gui

# notarize: Say.app signed with the Developer ID, notarized by Apple, the
# ticket stapled, packed into bin/Say-macos.zip (scripts/notarize.sh).
notarize: app
	bash scripts/notarize.sh $(BIN_DIR)/Say.app

run:
	$(GO) run $(BUILD_FLAGS) $(TERM_PKG)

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
	$(eval TARGET_CGO := $(if $(filter plan9,$(TARGET_OS)),0,1))
	@mkdir -p $(TARGET_DIR)
	GOOS=$(TARGET_OS) GOARCH=$(TARGET_ARCH) CGO_ENABLED=$(TARGET_CGO) $(GO) build $(BUILD_FLAGS) -o $(TARGET_DIR)/$(TERM_NAME)$(call EXE,$(TARGET_OS)) $(TERM_PKG)
	$(if $(filter $(TARGET_OS),$(APP_OS)),@mkdir -p $(TARGET_DIR)/app)
	$(if $(filter $(TARGET_OS),$(APP_OS)),GOOS=$(TARGET_OS) GOARCH=$(TARGET_ARCH) CGO_ENABLED=$(TARGET_CGO) $(GO) build $(BUILD_FLAGS) $(call APP_LDFLAGS,$(TARGET_OS)) -o $(TARGET_DIR)/app/$(APP_NAME)$(call EXE,$(TARGET_OS)) $(APP_PKG))
