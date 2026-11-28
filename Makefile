# make check is the check of the whole repository. CI runs it on every pull
# request and on each push to main, on Linux and on macOS.
.PHONY: check check-magos check-mac app

check: check-magos check-mac

# gofmt -l names each file that is not formatted; a name fails the check.
# go test runs with -count=1, with no cache: the tests read the schema, the
# Swift file and the samples outside the Go module, and the cache does not
# see a change of them.
check-magos:
	! gofmt -l apps/magos | grep .
	go -C apps/magos vet ./...
	go -C apps/magos test -count=1 ./...
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go -C apps/magos build -o /dev/null .

# swift test runs on the toolchain of Xcode: the Command Line Tools have no
# XCTest, and Swift Testing on them failed in 5 of 10 clean runs.
check-mac:
ifeq ($(shell uname -s),Darwin)
	swift format lint --strict --recursive apps/mac/Package.swift apps/mac/Sources packages/protocol/Package.swift packages/protocol/Sources packages/protocol/Tests
	plutil -lint apps/mac/Info.plist
	swift build --package-path apps/mac
	@if [ "$$(xcode-select -p)" = /Library/Developer/CommandLineTools ]; then \
	  if [ ! -d /Applications/Xcode.app ]; then \
	    echo "swift test needs Xcode. Install Xcode, and run make check again."; exit 1; fi; \
	  DEVELOPER_DIR=/Applications/Xcode.app/Contents/Developer swift test --package-path packages/protocol; \
	else swift test --package-path packages/protocol; fi
else
	@echo "Skipped apps/mac and packages/protocol: the Swift check runs only on macOS."
endif

# Magos.app to run on this Mac. The helper and the signature come with #12.
app:
	swift build -c release --package-path apps/mac
	rm -rf apps/mac/.build/Magos.app
	mkdir -p apps/mac/.build/Magos.app/Contents/MacOS
	cp apps/mac/Info.plist apps/mac/.build/Magos.app/Contents/
	cp apps/mac/.build/release/Magos apps/mac/.build/Magos.app/Contents/MacOS/
	@echo "Built apps/mac/.build/Magos.app."
	@echo "Open it with: open apps/mac/.build/Magos.app"
