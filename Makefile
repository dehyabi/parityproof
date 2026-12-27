BINARY  := parityproof
VERSION ?= 0.1.0
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: build test vet demo clean

build:
	go build -trimpath -ldflags "$(LDFLAGS)" -o bin/$(BINARY) ./cmd/parityproof

test:
	go test -race ./...

vet:
	go vet ./...

# Runs the file/config demo, which needs no database.
demo: build
	./bin/$(BINARY) verify --manifest demo/cutover-files.yaml || true

clean:
	rm -rf bin
