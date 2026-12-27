#!/usr/bin/env bash
# File: "windows-linux-acceptance.sh"

# The optional developer smoke targets are not a substitute for this gate.
set -euo pipefail
out=dist/windows-linux-acceptance
mkdir -p "$out"
rm -f "$out/PASS"
exec > >(tee "$out/run.log") 2>&1
[[ $(uname -s) == Linux ]] || { echo 'Linux required'; exit 1; }
for tool in go git make python3 wine wineserver tmux sha256sum xvfb-run Xvfb xauth xclip; do
    command -v "$tool" >/dev/null || { echo "BLOCKED: missing $tool"; exit 1; }
done
git rev-parse HEAD > "$out/revision.txt"
git status --porcelain > "$out/worktree.txt"
cat "$out/revision.txt"
go version
wine --version
tmux -V
make check > "$out/check.log" 2>&1 || { tail -30 "$out/check.log"; exit 1; }
make -j1 windows-check | tee "$out/windows.log"
for marker in 'wine-smoke: ok' 'wine-tui: ok' 'windows-test-build: compiled'; do
    grep -Fq "$marker" "$out/windows.log" || { echo "Missing: $marker"; exit 1; }
done
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go vet ./windows/...
go test -v -count=1 -run '^TestCommandDependencies$' ./windows/cmd/we | tee "$out/graph.log"
grep -q '^--- PASS[:] TestCommandDependencies ' "$out/graph.log"
WE_WINE_SMOKE=1 go test -v -count=1 -run '^TestWindowsWineSmoke$' ./windows/cmd/we | tee "$out/wine.log"
grep -q '^--- PASS[:] TestWindowsWineSmoke ' "$out/wine.log"
python3 scripts/wine-cli-acceptance.py
python3 scripts/wine-tui-smoke.py --clipboard
for name in TestWindowsNativeACL TestWindowsNativeJunction TestWindowsNativePowerShell51 TestWindowsNativePowerShell7; do
    grep -Fx "github.com/azorg/we/windows/cmd/we.$name" dist/windows-tests/windows-cmd-we.tests
    echo "Compiled only (S6): $name"
done
sha256sum -c dist/windows-tests/SHA256SUMS
cp dist/windows-tests/SHA256SUMS "$out/"
for screen in clipboard paste-text paste-image image-redaction image-scope image-reply start model selected current cancelled typed deleted unicode resized exit reopened exit-reopened; do
    test -s "dist/wine-tui/$screen.txt"
    cp "dist/wine-tui/$screen.txt" "$out/"
done
cmp "$out/revision.txt" dist/windows-tests/revision.txt
git rev-parse HEAD | cmp - "$out/revision.txt"
git status --porcelain > "$out/final-worktree.txt"
if [[ -s "$out/worktree.txt" || -s "$out/final-worktree.txt" ]]; then
    echo 'Working tree is not clean: development run only, no PASS marker.'
    exit 1
fi
echo 'Linux and Wine checks passed; native Windows not evaluated.' | tee "$out/PASS"

# EOF: "windows-linux-acceptance.sh"
