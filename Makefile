APP_NAME := musubi-matrix
VERSION  := $(shell cat VERSION)
LDFLAGS  := -s -w -X main.version=$(VERSION)
DIST_DIR := dist
PLATFORMS := linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64

.PHONY: build
build: ## Build the binary for the current platform
	CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o $(APP_NAME) ./cmd/matrix

.PHONY: dist
dist: ## Cross-compile release binaries for all platforms into dist/
	@mkdir -p $(DIST_DIR)
	@for platform in $(PLATFORMS); do \
		os=$${platform%/*}; \
		arch=$${platform#*/}; \
		ext=""; \
		if [ "$$os" = "windows" ]; then ext=".exe"; fi; \
		out="$(DIST_DIR)/$(APP_NAME)-$$os-$$arch$$ext"; \
		echo "Building $$out"; \
		GOOS=$$os GOARCH=$$arch CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o "$$out" ./cmd/matrix || exit 1; \
	done

.PHONY: release
release: dist ## Tag, push, and create a GitHub release with binaries
	@if git rev-parse "v$(VERSION)" >/dev/null 2>&1; then \
		echo "Error: tag v$(VERSION) already exists. Bump VERSION and try again."; \
		exit 1; \
	fi
	@if [ -n "$$(git status --porcelain)" ]; then \
		echo "Error: working tree is dirty. Commit all changes before releasing."; \
		exit 1; \
	fi
	git tag -a "v$(VERSION)" -m "Release v$(VERSION)"
	git push origin main
	git push origin "v$(VERSION)"
	gh release create "v$(VERSION)" $(DIST_DIR)/$(APP_NAME)-* \
		--title "v$(VERSION)" \
		--generate-notes
	@echo "Released v$(VERSION)"

.PHONY: run-adb
run-adb: build ## Run in ADB mode (HOST=<ip>)
	./$(APP_NAME) -adb $(HOST)

.PHONY: run-local
run-local: build ## Run in local mode (DRIVE=<path>)
	./$(APP_NAME) -drive $(DRIVE)

.PHONY: clean
clean: ## Remove build artifacts
	rm -f $(APP_NAME)
	rm -rf $(DIST_DIR)

.PHONY: fmt
fmt: ## Format Go source files
	gofmt -w .

.PHONY: vet
vet: ## Run go vet
	go vet ./...

.PHONY: tidy
tidy: ## Tidy go modules
	go mod tidy

.PHONY: help
help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-14s\033[0m %s\n", $$1, $$2}'
