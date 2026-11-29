# make check is the check of the whole repository. CI runs it on every pull
# request and on each push to main, on Linux and on macOS.
.PHONY: check check-magos check-mac check-themes app

check: check-magos check-mac check-themes

# gofmt -l names each file that is not formatted; a name fails the check.
check-magos:
	! gofmt -l apps/magos | grep .
	go -C apps/magos vet ./...
	go -C apps/magos test ./...

check-mac:
ifeq ($(shell uname -s),Darwin)
	swift format lint --strict --recursive apps/mac/Package.swift apps/mac/Sources
	plutil -lint apps/mac/Info.plist
	swift build --package-path apps/mac
else
	@echo "Skipped apps/mac: the Swift check runs only on macOS."
endif

# A theme holds no script and no shader (I-8): no script or code element in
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

# Magos.app to run on this Mac. The helper and the signature come with #12.
app:
	swift build -c release --package-path apps/mac
	rm -rf apps/mac/.build/Magos.app
	mkdir -p apps/mac/.build/Magos.app/Contents/MacOS
	cp apps/mac/Info.plist apps/mac/.build/Magos.app/Contents/
	cp apps/mac/.build/release/Magos apps/mac/.build/Magos.app/Contents/MacOS/
	@echo "Built apps/mac/.build/Magos.app."
	@echo "Open it with: open apps/mac/.build/Magos.app"
