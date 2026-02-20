.PHONY: all build clean test lint fmt vet help

BINARY_DIR := bin
GO := go
GOFLAGS := -v

all: build

build: build-apiserver build-nodeagent build-vmctl

build-apiserver:
	$(GO) build $(GOFLAGS) -o $(BINARY_DIR)/apiserver ./cmd/apiserver

build-nodeagent:
	$(GO) build $(GOFLAGS) -o $(BINARY_DIR)/nodeagent ./cmd/nodeagent

build-vmctl:
	$(GO) build $(GOFLAGS) -o $(BINARY_DIR)/vmctl ./cmd/vmctl

clean:
	rm -rf $(BINARY_DIR)

test:
	$(GO) test ./... -v -race -count=1

lint: vet
	$(GO) vet ./...

fmt:
	$(GO) fmt ./...

vet:
	$(GO) vet ./...

help:
	@echo "Available targets:"
	@echo "  build          - Build all binaries"
	@echo "  build-apiserver - Build API server"
	@echo "  build-nodeagent - Build node agent"
	@echo "  build-vmctl    - Build CLI tool"
	@echo "  clean          - Remove build artifacts"
	@echo "  test           - Run tests"
	@echo "  lint           - Run linters"
	@echo "  fmt            - Format code"
	@echo "  vet            - Run go vet"
