# Scrinium – development commands. `make help` lists them.

GO        ?= go
GOBIN     := $(shell $(GO) env GOPATH)/bin
VERSION   ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS   := -s -w -X github.com/onlitest/scrinium/internal/app.Version=$(VERSION)
WEB_DIST  := web/dist/scrinium/browser
EMBED_DIR := internal/web/dist

.PHONY: help
help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN{FS=":.*?## "}{printf "  %-16s %s\n",$$1,$$2}'

.PHONY: tools
tools: ## Install sqlc, goose, govulncheck
	$(GO) install github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1
	$(GO) install github.com/pressly/goose/v3/cmd/goose@v3.30.2
	$(GO) install golang.org/x/vuln/cmd/govulncheck@latest

.PHONY: generate
generate: ## Regenerate the sqlc code from db/queries
	$(GOBIN)/sqlc generate

.PHONY: web-install
web-install: ## Install the frontend dependencies
	cd web && npm ci

.PHONY: web
web: ## Build the SPA and copy it into internal/web/dist for embedding
	cd web && npm run build
	find $(EMBED_DIR) -mindepth 1 ! -name .gitkeep -delete
	cp -R $(WEB_DIST)/. $(EMBED_DIR)/

.PHONY: build
build: web ## Build the school server into bin/scrinium-server
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o bin/scrinium-server ./cmd/scrinium-server

# Wails v3 needs no CLI: a cgo `go build` with the production tag, plus the
# .app bundle on macOS (Info.plist, icon from appicon.png, signature).
# MACOS_MIN is the higher of Wails v3's minimum (12.0) and the Go toolchain's.
DESKTOP_BIN := desktop/build/bin
DESKTOP_APP := $(DESKTOP_BIN)/Scrinium.app
MACOS_MIN   := 13.0
GOOS_HOST   := $(shell $(GO) env GOOS)

# macOS signature. Without SIGN_IDENTITY the app is signed ad hoc, for local use
# only; a "Developer ID Application" identity adds what notarisation requires.
# NOTARY_PROFILE is a keychain profile saved by `notarytool store-credentials`.
SIGN_IDENTITY  ?= -
NOTARY_PROFILE ?=
SIGN_FLAGS     := $(if $(filter -,$(SIGN_IDENTITY)),,--options runtime --timestamp)
DMG            := $(DESKTOP_BIN)/Scrinium-$(VERSION)-universal.dmg

# Processors of the macOS app: this computer's, or both in the disk image.
MACOS_ARCHS ?= $(shell $(GO) env GOARCH)

.PHONY: build-desktop
build-desktop: web ## Build the Wails desktop app for the current platform
ifeq ($(GOOS_HOST),darwin)
	rm -rf $(DESKTOP_APP)
	mkdir -p $(DESKTOP_APP)/Contents/MacOS $(DESKTOP_APP)/Contents/Resources
	@set -e; for arch in $(MACOS_ARCHS); do echo "desktop app for $$arch"; \
		CGO_ENABLED=1 GOARCH=$$arch MACOSX_DEPLOYMENT_TARGET=$(MACOS_MIN) \
		CGO_CFLAGS=-mmacosx-version-min=$(MACOS_MIN) CGO_LDFLAGS=-mmacosx-version-min=$(MACOS_MIN) \
		$(GO) build -tags production -trimpath -ldflags "$(LDFLAGS) -extldflags=-mmacosx-version-min=$(MACOS_MIN)" -o $(DESKTOP_BIN)/scrinium-$$arch ./desktop; \
	done
	lipo -create $(MACOS_ARCHS:%=$(DESKTOP_BIN)/scrinium-%) -output $(DESKTOP_APP)/Contents/MacOS/scrinium
	rm -f $(MACOS_ARCHS:%=$(DESKTOP_BIN)/scrinium-%)
	sed 's/@MACOS_MIN@/$(MACOS_MIN)/' desktop/build/darwin/Info.plist > $(DESKTOP_APP)/Contents/Info.plist
	@set -e; iconset="$(DESKTOP_BIN)/iconfile.iconset"; mkdir -p "$$iconset"; \
	for s in 16 32 128 256 512; do \
		sips -z $$s $$s desktop/build/appicon.png --out "$$iconset/icon_$${s}x$${s}.png" >/dev/null; \
		sips -z $$((s*2)) $$((s*2)) desktop/build/appicon.png --out "$$iconset/icon_$${s}x$${s}@2x.png" >/dev/null; \
	done; \
	iconutil -c icns -o $(DESKTOP_APP)/Contents/Resources/iconfile.icns "$$iconset"
	rm -rf $(DESKTOP_BIN)/iconfile.iconset
	codesign --force $(SIGN_FLAGS) --sign "$(SIGN_IDENTITY)" $(DESKTOP_APP)
	codesign --verify --strict $(DESKTOP_APP)
else ifeq ($(GOOS_HOST),windows)
	$(MAKE) windows-app
else
	CGO_ENABLED=1 $(GO) build -tags production -trimpath -ldflags "$(LDFLAGS)" -o $(DESKTOP_BIN)/scrinium ./desktop
endif

.PHONY: dmg
dmg: MACOS_ARCHS := arm64 amd64
dmg: build-desktop ## macOS disk image for Apple and Intel processors (SIGN_IDENTITY signs it, NOTARY_PROFILE notarises it)
ifneq ($(GOOS_HOST),darwin)
	$(error make dmg needs macOS)
endif
	@test -z "$(NOTARY_PROFILE)" || test "$(SIGN_IDENTITY)" != "-" || \
		{ echo "NOTARY_PROFILE needs SIGN_IDENTITY"; exit 1; }
	rm -rf $(DESKTOP_BIN)/dmg && mkdir -p $(DESKTOP_BIN)/dmg
	cp -R $(DESKTOP_APP) $(DESKTOP_BIN)/dmg/
	ln -s /Applications $(DESKTOP_BIN)/dmg/Applications
	hdiutil create -quiet -ov -volname Scrinium -srcfolder $(DESKTOP_BIN)/dmg -format UDZO "$(DMG)"
	rm -rf $(DESKTOP_BIN)/dmg
ifneq ($(SIGN_IDENTITY),-)
	codesign --force --timestamp --sign "$(SIGN_IDENTITY)" "$(DMG)"
endif
ifneq ($(NOTARY_PROFILE),)
	xcrun notarytool submit "$(DMG)" --keychain-profile "$(NOTARY_PROFILE)" --wait
	xcrun stapler staple "$(DMG)"
endif
	@echo "$(DMG)"

# From the changelog to the website (docs/11-repository-ci-e-rilascio.md). The
# certificate, the notarisation profile and the GitLab token come from the
# keychain; SIGN_IDENTITY, NOTARY_PROFILE and GITLAB_TOKEN override them.
.PHONY: release
release: ## Publish a version: make release V=1.2.0 (V=1.2.0-rc.1 for a trial, YES=1 to skip the question)
	@test -n "$(V)" || { echo "which version? make release V=1.2.0"; exit 1; }
	@SIGN_IDENTITY="$(SIGN_IDENTITY)" NOTARY_PROFILE="$(NOTARY_PROFILE)" $(GO) run ./tools/release publish -version "$(V)" $(if $(YES),-yes)

# The Windows app needs no cgo, so it can be built on any system.
WINDOWS_ARCH ?= amd64

.PHONY: windows-app
windows-app: ## Build the Windows app with the already embedded SPA
	$(GO) run ./desktop/build/windows -arch $(WINDOWS_ARCH) -version "$(VERSION)" -ico $(DESKTOP_BIN)/scrinium.ico
	CGO_ENABLED=0 GOOS=windows GOARCH=$(WINDOWS_ARCH) $(GO) build -tags production -trimpath -ldflags "$(LDFLAGS) -H windowsgui" -o $(DESKTOP_BIN)/scrinium.exe ./desktop

# NSIS wants a numeric version: untagged builds get 0.0.0. The WebView2
# bootstrapper is the one in the Wails module, checked by go.sum.
MAKENSIS    ?= makensis
NUM_VERSION := $(or $(shell echo "$(VERSION)" | sed -nE 's/^v?([0-9]+\.[0-9]+\.[0-9]+).*/\1/p'),0.0.0)

.PHONY: package-windows
package-windows: web windows-installer ## Build the SPA and the Windows installer (needs NSIS)

.PHONY: windows-installer
windows-installer: windows-app ## Build the Windows installer with the already embedded SPA (needs NSIS)
	"$(MAKENSIS)" -V2 -WX -INPUTCHARSET UTF8 -NOCD \
		"-DVERSION=$(VERSION)" "-DNUM_VERSION=$(NUM_VERSION)" "-DARCH=$(WINDOWS_ARCH)" "-DBIN_DIR=$(DESKTOP_BIN)" \
		"-DWEBVIEW2=$(shell $(GO) list -m -f '{{.Dir}}' github.com/wailsapp/wails/v3)/internal/commands/webview2/MicrosoftEdgeWebview2Setup.exe" \
		desktop/build/windows/installer.nsi

.PHONY: run
run: ## Run the server with the already embedded SPA
	$(GO) run ./cmd/scrinium-server

.PHONY: dev
# The server's public URL is the ng serve origin, so OIDC redirects and cookies
# stay on 127.0.0.1:4200 (ng serve proxies /api, /auth and /oidc to :8080).
dev: ## Run backend (:8080) and ng serve (127.0.0.1:4200, proxy on /api, /auth, /oidc)
	@trap 'kill 0' INT TERM; SCRINIUM_UPDATES_URL=off SCRINIUM_PUBLIC_URL=http://127.0.0.1:4200 $(GO) run ./cmd/scrinium-server & (cd web && npx ng serve --host 127.0.0.1 --port 4200) & wait

.PHONY: test
test: ## Go tests (non-rejoining included) and Angular tests
	$(GO) test ./...
	cd web && npx ng test --watch=false

.PHONY: e2e
e2e: build ## End-to-end tests (Playwright) against the built server
	cd web && npx playwright test -c e2e/playwright.config.ts

.PHONY: lint
lint: ## go vet, gofmt, check that the sqlc code is up to date
	$(GO) vet ./...
	@out="$$(gofmt -l api cmd desktop internal db test tools)"; test -z "$$out" || (echo "$$out"; exit 1)
	$(GOBIN)/sqlc diff

.PHONY: vuln
vuln: ## Vulnerability scan of the Go dependencies
	$(GOBIN)/govulncheck ./...

.PHONY: docker
docker: ## Build the school server image
	docker build -f deploy/docker/Dockerfile --build-arg VERSION=$(VERSION) -t scrinium:$(VERSION) .

.PHONY: clean
clean: ## Remove the build artifacts
	rm -rf bin web/dist desktop/build/bin desktop/rsrc_windows_*.syso
	find $(EMBED_DIR) -mindepth 1 ! -name .gitkeep -delete
