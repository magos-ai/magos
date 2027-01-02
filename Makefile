# make check is the check of the whole repository. CI runs it on Linux on
# every pull request, and on Linux and macOS on each push to main and by hand.
# A pull request gets the Mac part from make signoff on a Mac (ADR 0014).
.PHONY: check check-magos check-mac check-themes signoff app lint-install

check: check-magos check-mac check-themes
	bash signoff-test.sh

# The status signoff/mac that the main ruleset requires, on HEAD. It stops on
# a tree with changes before the check, and on a HEAD that moved during it:
# make expands $(shell ...) before the first line runs. gh signoff has a line
# of its own, because make -n runs each line that holds $(MAKE).
signoff:
ifeq ($(shell uname -s),Darwin)
	@[ -z "$$(git status --porcelain)" ] || { echo "make signoff checks a commit: commit the changes first."; exit 1; }
	$(MAKE) check
	@[ "$$(git rev-parse HEAD)" = "$(shell git rev-parse HEAD)" ] || { echo "HEAD moved during the check: run make signoff again."; exit 1; }
	gh signoff mac
else
	@echo "make signoff runs only on macOS: off a Mac, make check skips the Mac part."; exit 1
endif

# The release of golangci-lint that check-magos needs, the same in CI;
# lint-install installs it (ADR 0010).
GOLANGCI_LINT_VERSION := v2.16.0
# The folder that lint-install puts golangci-lint in; it must be first on PATH.
GOLANGCI_LINT_DIR ?= $(shell go env GOPATH)/bin
# The name and the checksum of each Go file, to see what go generate changes.
GO_SUMS = find . -name '*.go' -type f -exec cksum {} + | sort

# golangci-lint runs with the config apps/magos/.golangci.yml: its fmt
# checks gofmt -s and goimports, and its run holds go vet.
# go test runs with -count=1, with no cache: the tests read the schema, the
# Swift file and the samples outside the Go module, and the cache does not
# see a change of them.
check-magos:
	@[ "$$(golangci-lint version --short 2>/dev/null)" = "$(GOLANGCI_LINT_VERSION:v%=%)" ] || \
	  { echo "golangci-lint on PATH is not $(GOLANGCI_LINT_VERSION): run make lint-install, with $(GOLANGCI_LINT_DIR) first on PATH"; exit 1; }
	cd apps/magos && golangci-lint fmt --diff
	cd apps/magos && golangci-lint run --max-issues-per-linter=0 --max-same-issues=0
	go -C apps/magos test -race -count=1 ./...
	@cd apps/magos && before=$$($(GO_SUMS)); go generate ./... || exit 1; \
	  [ "$$($(GO_SUMS))" = "$$before" ] || { echo "go generate changed files: commit what it writes"; exit 1; }
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go -C apps/magos build -o /dev/null .

# The install script of the pinned tag, not the one of the site, which can
# change. The script is read whole first, so a failed download fails here.
lint-install:
	script=$$(curl -sSfL https://raw.githubusercontent.com/golangci/golangci-lint/$(GOLANGCI_LINT_VERSION)/install.sh) && \
	  printf '%s\n' "$$script" | sh -s -- -b $(GOLANGCI_LINT_DIR) $(GOLANGCI_LINT_VERSION)

# swift test runs on the toolchain of Xcode: the Command Line Tools have no
# XCTest, and Swift Testing on them failed in 5 of 10 clean runs.
check-mac:
ifeq ($(shell uname -s),Darwin)
	swift format lint --strict --recursive apps/mac/Package.swift apps/mac/Sources apps/mac/Tests packages/protocol/Package.swift packages/protocol/Sources packages/protocol/Tests
	plutil -lint apps/mac/Info.plist apps/mac/LaunchAgents/*.plist
	bash apps/mac/skills-test.sh
	swift build --package-path apps/mac --only-use-versions-from-resolved-file
	@bin=$$(swift build --package-path apps/mac --show-bin-path); \
	  rpaths=$$(otool -l "$$bin/Magos" | grep -A2 LC_RPATH); \
	  for p in '@executable_path ' '@executable_path/../Frameworks '; do \
	    echo "$$rpaths" | grep -qF "path $$p(offset" || \
	      { echo "apps/mac: the executable lacks the rpath $$p(ADR 0013)"; exit 1; }; done
	@if [ "$$(xcode-select -p)" = /Library/Developer/CommandLineTools ]; then \
	  if [ ! -d /Applications/Xcode.app ]; then \
	    echo "swift test needs Xcode. Install Xcode, and run make check again."; exit 1; fi; \
	  export DEVELOPER_DIR=/Applications/Xcode.app/Contents/Developer; fi; \
	swift test --package-path packages/protocol && swift test --package-path apps/mac
else
	@echo "Skipped make check-mac: the Swift check and the test of apps/mac/skills.sh run only on macOS."
endif

# A theme holds no script and no shader (I-9): no script or code element in
# its RML, and no .luau, .as or .wgsl file in any case, which the Rive CLI
# builds with no RML. Both checks run in CI too.
# The built-in theme's test drives the Rive CLI. CI does not install it, so
# there the check skips the test and says so.
check-themes:
	! find themes \( -iname '*.luau' -o -iname '*.as' -o -iname '*.wgsl' \) | grep .
	! grep -rE '<(Script|ShaderAsset|CodeFile|LibraryCodeFile|CodeComponent)' --include='*.rml' themes
ifneq ($(shell command -v rive),)
	bash themes/flame-test.sh
else
	@echo "Skipped themes/: the Rive CLI is not installed."
endif

# Magos.app for development on this Mac, with the helper magos and its two
# LaunchAgents (#12). The signature is the Apple Development certificate, or
# the one that IDENTITY names: with an ad-hoc signature, launchd stops the
# agents after each rebuild, and macOS asks again for each permission (#3).
IDENTITY ?= Apple Development
APP := apps/mac/.build/Magos.app
# Each framework of the build goes into Contents/Frameworks, signed before the
# app, and each resource bundle into Contents/Resources: Bundle.module stops
# the app without the bundle of Magos (ADR 0013).
app:
	swift build -c release --package-path apps/mac --only-use-versions-from-resolved-file
	rm -rf $(APP)
	mkdir -p $(APP)/Contents/MacOS $(APP)/Contents/Helpers $(APP)/Contents/Library/LaunchAgents $(APP)/Contents/Frameworks $(APP)/Contents/Resources
	cp apps/mac/Info.plist $(APP)/Contents/
	cp apps/mac/.build/release/Magos $(APP)/Contents/MacOS/
	cp apps/mac/LaunchAgents/*.plist $(APP)/Contents/Library/LaunchAgents/
	bin=$$(swift build -c release --package-path apps/mac --show-bin-path) && \
	  cp -R "$$bin"/*.framework $(APP)/Contents/Frameworks/ && \
	  cp -R "$$bin"/*.bundle $(APP)/Contents/Resources/
	@[ -d $(APP)/Contents/Resources/Magos_Magos.bundle ] || { echo "make app: the build made no Magos_Magos.bundle"; exit 1; }
	cd apps/mac/.build/checkouts && to=$(CURDIR)/$(APP)/Contents/Resources && \
	  cp rive-ios/LICENSE $$to/LICENSE-rive-ios && \
	  cp MarkdownView/LICENSE $$to/LICENSE-MarkdownView && \
	  cp RichText/LICENSE $$to/LICENSE-RichText && \
	  cat swift-markdown/LICENSE.txt swift-markdown/NOTICE.txt > $$to/LICENSE-swift-markdown && \
	  cp swift-cmark/COPYING $$to/LICENSE-swift-cmark && \
	  cp Highlightr/LICENSE $$to/LICENSE-Highlightr && \
	  cp Highlightr/src/assets/highlighter/LICENSE $$to/LICENSE-highlight.js
	CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go -C apps/magos build -trimpath -ldflags="-s -w" -o $(CURDIR)/$(APP)/Contents/Helpers/magos .
	for f in $(APP)/Contents/Frameworks/*.framework; do \
	  codesign --force --options runtime --timestamp=none -s "$(IDENTITY)" "$$f" || exit 1; done
	codesign --force --options runtime --timestamp=none -s "$(IDENTITY)" -i dev.kalinichenko.magos.helper $(APP)/Contents/Helpers/magos
	codesign --force --options runtime --timestamp=none -s "$(IDENTITY)" $(APP)
	codesign --verify --deep --strict $(APP)
	@echo "Built $(APP)."
	@echo "Open it with: open $(APP)"
