BINDIR := bin
BINARIES := lan-mouse-core lan-mouse-daemon lan-mouse-gui lan-mouse

.PHONY: all build test vet clean

all: build

build:
	@mkdir -p $(BINDIR)
	@for bin in $(BINARIES); do \
		flags=""; \
		if [ "$$bin" = "lan-mouse-gui" ] && [ "$$(go env GOOS)" = "windows" ]; then flags="-ldflags=-H=windowsgui"; fi; \
		go build $$flags -o $(BINDIR)/$$bin ./cmd/$$bin || exit 1; \
	done

test:
	go test ./...

vet:
	go vet ./...

clean:
	rm -rf $(BINDIR)
