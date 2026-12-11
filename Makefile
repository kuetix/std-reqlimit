APP_NAME := reqlimit
BUILD_DIR := runtime/bin

.DEFAULT_GOAL := help

.PHONY: help build build-pkg test bench race clean

help: ## Display this help message
	@echo "Available targets:"
	@grep -E '^[0-9a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-15s\033[0m %s\n", $$1, $$2}'

build: build-pkg ## Build the package runner

build-pkg: ## Build the reqlimit package runner (runs workflows/reqlimit/*.wsl)
	go build -o $(BUILD_DIR)/$(APP_NAME)-pkg ./cmd/pkg

clean: ## Remove build artifacts
	rm -rf $(BUILD_DIR)

test: ## Run package tests
	go test ./...

race: ## Run tests with the race detector
	go test -race ./...

bench: ## Run benchmarks
	go test -run '^$$' -bench . -benchmem ./...
