#!/usr/bin/env sh
#
# Run the DocketAppTests XCTest suite: generate macos/Docket.xcodeproj
# (generate-project.sh), then `xcodebuild test`. The tests are hosted in the
# app, so they build it too.
#
# Environment:
#   DOCKET_MACOS_CACHE          cache root (default macos/.cache, gitignored)
#   DOCKET_MACOS_RESULTS        optional directory for a unique XCTest result bundle

set -eu

script_dir=$(CDPATH="" cd -- "$(dirname -- "$0")" && pwd)
macos_dir=$(dirname -- "$script_dir")

"$script_dir/generate-project.sh"

# A unique bundle also makes repeated local runs safe; xcodebuild refuses an
# existing result path. Keep failed runs too for CI artifact collection.
if [ -n "${DOCKET_MACOS_RESULTS:-}" ]; then
	mkdir -p "$DOCKET_MACOS_RESULTS"
	result_dir=$(mktemp -d "$DOCKET_MACOS_RESULTS/desktop.XXXXXX")
else
	result_dir=$(mktemp -d)
	trap 'rm -rf "$result_dir"' EXIT
fi
bundle="$result_dir/tests.xcresult"

status=0
xcodebuild test \
	-resultBundlePath "$bundle" \
	-project "$macos_dir/Docket.xcodeproj" \
	-scheme Docket \
	-destination "platform=macOS,arch=$(uname -m)" \
	-derivedDataPath "$macos_dir/DerivedData" \
	-quiet || status=$?

# -quiet drops xcodebuild's own count, so print it from the bundle. xcodebuild
# also exits 0 when no test ran, so a passing run must show a test that did.
count() { printf '%s' "$summary" | plutil -extract "$1" raw -o - -; }
if summary=$(xcrun xcresulttool get test-results summary --path "$bundle" --compact); then
	total=$(count totalTestCount)
	passed=$(count passedTests)
	printf 'Tests: %s run, %s passed, %s failed, %s skipped\n' \
		"$total" "$passed" "$(count failedTests)" "$(count skippedTests)"
else
	passed=0
	echo "Tests: no count in the result bundle" >&2
fi
if [ "$status" -eq 0 ] && [ "$passed" -eq 0 ]; then
	echo "Tests: xcodebuild exited 0 but no test passed" >&2
	status=1
fi
exit "$status"
