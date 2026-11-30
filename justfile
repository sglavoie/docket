install_dir := env("HOME") / ".local/bin"
binary_name := "bin/docket"

# List the recipes
default:
    @just --list

# `docket --version` names the commit and the build time, so Docket.app's
# Settings can tell two builds apart.
build:
    go build -ldflags "-X main.Version=$(git describe --tags --always --dirty 2>/dev/null || echo dev) -X main.Commit=$(git rev-parse --short HEAD) -X main.BuildTime=$(date -u +%Y-%m-%dT%H:%M:%SZ)" -o {{ binary_name }} .

# Install the binary to ~/.local/bin (linked as dkt)
install: build
    mkdir -p {{ install_dir }}
    rm -f {{ install_dir }}/docket
    cp bin/docket {{ install_dir }}/docket
    ln -sfn docket {{ install_dir }}/dkt
    @echo "Installed to {{ install_dir }}/docket (linked as dkt)"

test:
    go test ./...

check:
    test -z "$(gofmt -l main.go internal tools)"
    go vet ./...
    go test ./...

# golangci-lint, as configured in .golangci.yml, and tidy module files
lint:
    golangci-lint run ./...
    go mod tidy -diff

# The hooks path is relative, so each worktree runs the hook its own branch
# carries, and v1's checkout keeps v1's.

# Run scripts/hooks/pre-push (just check, just lint) before every push
install-hooks:
    git config core.hooksPath scripts/hooks
    @echo "Git hooks run from each checkout's scripts/hooks"

# Open ./dev.db, seeding it with a heavy outline the first time
run: build
    test -e dev.db || go run ./tools/seed -db dev.db
    DOCKET_DB=./dev.db ./bin/docket

# Replace ./dev.db with a fresh heavy outline (just seed 20000 80: tasks, projects)
seed tasks="6000" projects="48":
    rm -f dev.db dev.db-wal dev.db-shm
    go run ./tools/seed -db dev.db -tasks {{ tasks }} -projects {{ projects }}

# Print the last 28 days from the log: done, picks, carried, added (read-only;
# $DOCKET_DB, else the real database)
stats:
    go run ./tools/stats

# Build and vendor the pinned GhosttyKit.xcframework for the macOS app
mac-ghosttykit:
    ./macos/scripts/build-ghosttykit.sh

# Build macos/build/Docket.app (Debug, or Release bundling `just build`'s docket)
mac-app configuration="Debug":
    #!/usr/bin/env bash
    set -euo pipefail
    if [ "{{ configuration }}" = Release ]; then
        just build
        export DOCKET_BINARY="$PWD/{{ binary_name }}"
    fi
    ./macos/scripts/build-app.sh {{ configuration }}

# Run the Docket.app XCTest suite with xcodebuild test
mac-test:
    ./macos/scripts/test-app.sh

# Build the Release Docket.app and install it to /Applications
mac-install: (mac-app "Release")
    ./macos/scripts/install-app.sh

# Tag the next release from main and follow it (patch, minor, major, or vX.Y.Z)
release version *flags:
    ./scripts/release.sh {{ version }} {{ flags }}

# Re-record the README animation (docs/images/demo.svg) from TestReadmeDemo; needs uv
readme-media:
    ./scripts/readme_media.sh

# Screenshot the everyday screens into ./shots (or DIR) for a taste pass; needs vhs
shots dir="shots" appearance="dark" size="wide":
    ./scripts/shots.sh {{ dir }} {{ appearance }} {{ size }}

# Fail when docs/images/demo.svg no longer matches what the app draws
readme-media-check:
    ./scripts/readme_media.sh --check
