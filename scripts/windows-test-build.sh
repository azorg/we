#!/usr/bin/env bash
# File: "windows-test-build.sh"

# Cross-compile tests without invoking Windows binaries on the build host.
set -euo pipefail
export GOOS=windows GOARCH=amd64 CGO_ENABLED=0
compiler=${1:-go}
artifacts=dist/windows-tests
mkdir -p "$artifacts"
# Publish the checksum manifest only after the whole batch succeeds.
rm -f "$artifacts/SHA256SUMS"
"$compiler" version > "$artifacts/go-version.txt"
git rev-parse HEAD > "$artifacts/revision.txt"
packages=(cmd/we windows/cmd/we cmd/redact internal/{cmd,config,log,tools,tui})
"$compiler" list -f '{{.ImportPath}} {{join .TestGoFiles " "}} {{join .XTestGoFiles " "}}' \
    "${packages[@]/#/.\/}" > "$artifacts/test-sources.txt"
outputs=()
for pkg in "${packages[@]}"; do
    dir="bin/windows-tests/$pkg"
    mkdir -p "$dir"
    exe="$dir/${pkg##*/}.test.exe"
    rm -f "$exe"
    "$compiler" test -c -trimpath -o "$exe" "./$pkg"
    if [[ ! -s $exe ]]; then
        echo "windows-test-build: missing test binary for $pkg" >&2
        exit 1
    fi
    # Inventory linked top-level test symbols, not runtime subtests.
    "$compiler" tool nm "$exe" | awk -v pkg="github.com/azorg/we/$pkg" '
        $2 == "T" && $3 ~ /\.Test([^a-z.]([^.]*)?)?$/ && $3 !~ /\.TestMain$/ {
            name = $3
            sub(/\.Test[^.]*$/, "", name)
            if (name == pkg || name == pkg "_test") print $3
        }' | LC_ALL=C sort -u > "$artifacts/${pkg//\//-}.tests"
    if [[ ! -s $artifacts/${pkg//\//-}.tests ]]; then
        echo "windows-test-build: no test symbols found for $pkg" >&2
        exit 1
    fi
    outputs+=("$exe")
done
sha256sum bin/we.exe bin/redact.exe "${outputs[@]}" > "$artifacts/SHA256SUMS.tmp"
mv "$artifacts/SHA256SUMS.tmp" "$artifacts/SHA256SUMS"
echo "windows-test-build: compiled ${#outputs[@]} test binaries (not executed)"

# EOF: "windows-test-build.sh"
