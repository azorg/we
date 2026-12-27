#!/usr/bin/env bash
# File: "test-wine-smoke.sh"

# Exercise cleanup without running Wine or using an existing prefix.
set -eu
root=$(mktemp -d)
trap 'rm -rf -- "$root"' EXIT
mkdir -p "$root/bin" "$root/caller"
touch "$root/bin/we.exe" "$root/caller/keep"
cat > "$root/bin/wine" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$WINEPREFIX" > "$TEST_ROOT/used"
if [[ $2 == --version ]]; then echo 'we test'; else echo 'Usage:'; fi
EOF
chmod +x "$root/bin/wine"
TEST_ROOT="$root" PATH="$root/bin:$PATH" WINEPREFIX="$root/caller" bash scripts/wine-smoke.sh "$root"
if [[ ! -f $root/caller/keep ]]; then
    echo 'wine-smoke: caller prefix was removed' >&2
    exit 1
fi
read -r used < "$root/used"
[[ -n $used && $used != "$root/caller" && ! -e $used ]]

# EOF: "test-wine-smoke.sh"
