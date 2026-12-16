GO ?= go
BINDIR ?= bin
DISTDIR ?= dist

GOOS ?= $(shell $(GO) env GOOS)
GOARCH ?= $(shell $(GO) env GOARCH)
CGO_ENABLED ?= 0

GOMOBILE ?= gomobile
ANDROID_HOME ?= $(LOCALAPPDATA)/Android/Sdk
ANDROID_JAVA_HOME ?= $(LOCALAPPDATA)/Programs/Android Studio/jbr
# gomobile drops the inherited environment when it shells out to `go`/`javac`,
# so the active Go toolchain and the JDK must be reachable through PATH.
# Under Git Bash/MSYS (Windows) PATH entries must be POSIX-style to be visible to
# the child processes, hence the cygpath conversion when it is available.
HAS_CYGPATH := $(if $(filter Windows_NT,$(OS)),$(shell command -v cygpath 2>/dev/null))
ifneq ($(HAS_CYGPATH),)
TO_POSIX = $(shell cygpath -u "$(1)")
else
TO_POSIX = $(1)
endif
GO_TOOLCHAIN_BIN := $(call TO_POSIX,$(subst \,/,$(shell $(GO) env GOROOT))/bin)
ANDROID_JAVA_BIN := $(call TO_POSIX,$(subst \,/,$(ANDROID_JAVA_HOME)))/bin
JAVAPKG ?= com.lanmouse
# Only ship 64-bit ARM and 32-bit ARM: x86/x86_64 emulator ABIs bloat the APK.
ANDROID_TARGET ?= android/arm64,android/arm

BINARIES := lan-mouse-core lan-mouse-daemon lan-mouse-gui lan-mouse
EXE := $(if $(filter windows,$(GOOS)),.exe,)
OUTDIR := $(BINDIR)/$(GOOS)-$(GOARCH)
TARGETS := $(addprefix $(OUTDIR)/,$(addsuffix $(EXE),$(BINARIES)))

VERSION ?= $(shell git describe --tags --always 2>/dev/null | sed 's/^v//')
VERSION_LDFLAGS := -X github.com/lan-mouse/lan-mouse/internal/version.Version=$(VERSION)
VERSIONCODE ?= 1
APK_NAME := lan-mouse-$(VERSION)-android.apk
ANDROID_RELEASE_APK := android/app/build/outputs/apk/release/app-release.apk
LDFLAGS ?=
# Strip symbol tables/DWARF to keep release binaries small.
STRIP_FLAGS ?= -s -w
GUI_SUBSYSTEM := $(if $(filter windows,$(GOOS)),-H=windowsgui)

PLATFORMS := windows/amd64 windows/arm64 linux/amd64 linux/arm64 darwin/amd64 darwin/arm64

.PHONY: all build build-all dist test vet clean list-platforms android android-release android-dist mobile-aar icons FORCE

all: build

build: $(TARGETS)

# Always rebuild: Go's own build cache handles incremental compilation.
FORCE:

# Cross-compilation environment for every binary.
$(TARGETS): export CGO_ENABLED := $(CGO_ENABLED)
$(TARGETS): export GOOS := $(GOOS)
$(TARGETS): export GOARCH := $(GOARCH)

$(OUTDIR)/%$(EXE): FORCE
	@mkdir -p $(OUTDIR)
	$(GO) build -trimpath -ldflags "$(strip $(STRIP_FLAGS) $(VERSION_LDFLAGS) $(LDFLAGS))" -o $@ ./cmd/$*

# GUI subsystem on Windows: no console window when the desktop app starts.
$(OUTDIR)/lan-mouse-gui$(EXE): FORCE
	@mkdir -p $(OUTDIR)
	$(GO) build -trimpath -ldflags "$(strip $(GUI_SUBSYSTEM) $(STRIP_FLAGS) $(VERSION_LDFLAGS) $(LDFLAGS))" -o $@ ./cmd/lan-mouse-gui

# Desktop matrix plus the Android release APK (dist/lan-mouse-<version>-android.apk).
# Android requires gomobile, the Android SDK and a JDK; see ANDROID_HOME /
# ANDROID_JAVA_HOME above.
build-all:
	@set -e; for p in $(PLATFORMS); do \
		os=$${p%/*}; arch=$${p#*/}; \
		echo "==> $$os/$$arch"; \
		$(MAKE) --no-print-directory build GOOS=$$os GOARCH=$$arch; \
	done
	@echo "==> android"
	$(MAKE) --no-print-directory android-dist

# Package one platform's binaries into dist/lan-mouse-<version>-<os>-<arch>.zip
# and record its SHA-256 in dist/checksums.txt.
dist: build
	GOOS= GOARCH= $(GO) run ./tools/dist -version "$(VERSION)" -goos "$(GOOS)" -goarch "$(GOARCH)" -bin "$(OUTDIR)" -out "$(DISTDIR)"

mobile-aar:
	@ls "$(ANDROID_JAVA_BIN)"/javac* >/dev/null 2>&1 || { \
		echo "javac not found in '$(ANDROID_JAVA_BIN)'; set ANDROID_JAVA_HOME to a JDK 17 installation"; \
		exit 1; \
	}
	@mkdir -p android/app/libs
	@rm -f android/app/libs/mobile.aar
	ANDROID_HOME="$(ANDROID_HOME)" JAVA_HOME="$(ANDROID_JAVA_HOME)" PATH="$(GO_TOOLCHAIN_BIN):$(ANDROID_JAVA_BIN):$$PATH" $(GOMOBILE) bind -target=$(ANDROID_TARGET) -androidapi 26 -javapkg=$(JAVAPKG) -trimpath -ldflags "$(STRIP_FLAGS)" -o android/app/libs/mobile.aar ./mobile

android: mobile-aar
	cd android && JAVA_HOME="$(ANDROID_JAVA_HOME)" ANDROID_HOME="$(ANDROID_HOME)" ./gradlew assembleDebug

# Release APK signed with the configured keystore (or the debug key when none
# is provided), with the product version injected from VERSION/VERSIONCODE.
android-release: mobile-aar
	cd android && JAVA_HOME="$(ANDROID_JAVA_HOME)" ANDROID_HOME="$(ANDROID_HOME)" ./gradlew assembleRelease \
		-PlanmouseVersionName="$(VERSION)" -PlanmouseVersionCode="$(VERSIONCODE)"

android-dist: android-release
	@mkdir -p "$(DISTDIR)"
	cp "$(ANDROID_RELEASE_APK)" "$(DISTDIR)/$(APK_NAME)"
	GOOS= GOARCH= $(GO) run ./tools/dist -version "$(VERSION)" -apk "$(DISTDIR)/$(APK_NAME)" -out "$(DISTDIR)"

list-platforms:
	@echo $(PLATFORMS)

# Regenerate all icon assets (desktop PNGs, Windows .syso resources and Android
# launcher icons) from the geometry in tools/icon.
icons:
	$(GO) run ./tools/icon

test:
	$(GO) test ./...

vet:
	$(GO) vet ./...

clean:
	rm -rf $(BINDIR) $(DISTDIR)
