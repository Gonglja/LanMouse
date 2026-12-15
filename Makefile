GO ?= go
BINDIR ?= bin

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

PLATFORMS := windows/amd64 windows/arm64 linux/amd64 linux/arm64 darwin/amd64 darwin/arm64

.PHONY: all build build-all test vet clean list-platforms android mobile-aar FORCE

all: build

build: $(TARGETS)

# Always rebuild: Go's own build cache handles incremental compilation.
FORCE:

# Cross-compilation environment for every binary.
$(TARGETS): export CGO_ENABLED := $(CGO_ENABLED)
$(TARGETS): export GOOS := $(GOOS)
$(TARGETS): export GOARCH := $(GOARCH)

# GUI subsystem on Windows: no console window when the desktop app starts.
ifeq ($(GOOS),windows)
$(OUTDIR)/lan-mouse-gui$(EXE): GOFLAGS += -ldflags=-H=windowsgui
endif

$(OUTDIR)/%$(EXE): FORCE
	@mkdir -p $(OUTDIR)
	$(GO) build $(GOFLAGS) -o $@ ./cmd/$*

build-all:
	@set -e; for p in $(PLATFORMS); do \
		os=$${p%/*}; arch=$${p#*/}; \
		echo "==> $$os/$$arch"; \
		$(MAKE) --no-print-directory build GOOS=$$os GOARCH=$$arch; \
	done

mobile-aar:
	@mkdir -p android/app/libs
	ANDROID_HOME="$(ANDROID_HOME)" JAVA_HOME="$(ANDROID_JAVA_HOME)" PATH="$(ANDROID_JAVA_HOME)/bin:$$PATH" $(GOMOBILE) bind -target=android -androidapi 26 -javapkg=$(JAVAPKG) -o android/app/libs/mobile.aar ./mobile

android: mobile-aar
	cd android && JAVA_HOME="$(ANDROID_JAVA_HOME)" ANDROID_HOME="$(ANDROID_HOME)" ./gradlew assembleDebug

list-platforms:
	@echo $(PLATFORMS)

test:
	$(GO) test ./...

vet:
	$(GO) vet ./...

clean:
	rm -rf $(BINDIR)
