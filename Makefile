BINDIR ?= $(HOME)/.local/bin

.PHONY: build install test
build:
	go build -o esdev .

install: build
	mkdir -p "$(BINDIR)"
	install -m 755 esdev "$(BINDIR)/esdev"
	@if [ ! -e "$(BINDIR)/esddev" ] && [ ! -L "$(BINDIR)/esddev" ]; then ln -s esdev "$(BINDIR)/esddev"; fi

test:
	go vet -tags=integration ./...
	go test -race -tags=integration ./...
