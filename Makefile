GO ?= go
BINDIR ?= bin
DISTDIR ?= dist

GOOS ?= $(shell $(GO) env GOOS)
GOARCH ?= $(shell $(GO) env GOARCH)
CGO_ENABLED ?= 0

GOMOBILE ?= gomobile
ANDROID_HOME ?= $(LOCALAPPDATA)/Android/Sdk
ANDROID_JAVA_HOME ?= $(LOCALAPPDATA)/Programs/Android Studio/jbr
JAVAPKG ?= com.lanmouse

BINARIES := lan-mouse-core lan-mouse-daemon lan-mouse-gui lan-mouse
EXE := $(if $(filter windows,$(GOOS)),.exe,)
OUTDIR := $(BINDIR)/$(GOOS)-$(GOARCH)
TARGETS := $(addprefix $(OUTDIR)/,$(addsuffix $(EXE),$(BINARIES)))

VERSION ?= $(shell git describe --tags --always 2>/dev/null | sed 's/^v//')
VERSIONCODE ?= 1
APK_NAME := lan-mouse-$(VERSION)-android.apk
ANDROID_RELEASE_APK := android/app/build/outputs/apk/release/app-release.apk
LDFLAGS ?=
GUI_SUBSYSTEM := $(if $(filter windows,$(GOOS)),-H=windowsgui)

PLATFORMS := windows/amd64 windows/arm64 linux/amd64 linux/arm64 darwin/amd64 darwin/arm64

.PHONY: all build build-all dist test vet clean list-platforms android android-release android-dist mobile-aar FORCE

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
	$(GO) build -ldflags "$(LDFLAGS)" -o $@ ./cmd/$*

# GUI subsystem on Windows: no console window when the desktop app starts.
$(OUTDIR)/lan-mouse-gui$(EXE): FORCE
	@mkdir -p $(OUTDIR)
	$(GO) build -ldflags "$(strip $(GUI_SUBSYSTEM) $(LDFLAGS))" -o $@ ./cmd/lan-mouse-gui

build-all:
	@set -e; for p in $(PLATFORMS); do \
		os=$${p%/*}; arch=$${p#*/}; \
		echo "==> $$os/$$arch"; \
		$(MAKE) --no-print-directory build GOOS=$$os GOARCH=$$arch; \
	done

# Package one platform's binaries into dist/lan-mouse-<version>-<os>-<arch>.zip
# and record its SHA-256 in dist/checksums.txt.
dist: build
	GOOS= GOARCH= $(GO) run ./tools/dist -version "$(VERSION)" -goos "$(GOOS)" -goarch "$(GOARCH)" -bin "$(OUTDIR)" -out "$(DISTDIR)"

mobile-aar:
	@mkdir -p android/app/libs
	ANDROID_HOME="$(ANDROID_HOME)" JAVA_HOME="$(ANDROID_JAVA_HOME)" PATH="$(ANDROID_JAVA_HOME)/bin:$$PATH" $(GOMOBILE) bind -target=android -androidapi 26 -javapkg=$(JAVAPKG) -o android/app/libs/mobile.aar ./mobile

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

test:
	$(GO) test ./...

vet:
	$(GO) vet ./...

clean:
	rm -rf $(BINDIR) $(DISTDIR)
