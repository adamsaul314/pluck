#!/bin/sh
# Builds a throwaway marketplace from the checklist fixture and a scratch
# repo that declares all three harnesses, then installs the fixture package
# with the pluck on your PATH (or $PLUCK). Prints the scratch repo's path.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
pluck=${PLUCK:-pluck}
case $pluck in
*/*) pluck=$(cd "$(dirname "$pluck")" && pwd)/$(basename "$pluck") ;; # absolute, before we cd
esac
work=$(mktemp -d "${TMPDIR:-/tmp}/pluck-checklist.XXXXXX")
trap 'status=$?; [ "$status" -eq 0 ] || echo "setup failed; partial work left in $work" >&2' EXIT

cp -R "$here/marketplace" "$work/marketplace"
git -C "$work/marketplace" init -q
git -C "$work/marketplace" symbolic-ref HEAD refs/heads/main
git -C "$work/marketplace" add -A
git -C "$work/marketplace" -c user.name=pluck -c user.email=pluck@example.com commit -q -m "checklist fixture"
git -C "$work/marketplace" tag pluck-check-v1.0.0

mkdir "$work/repo"
git -C "$work/repo" init -q
cd "$work/repo"
"$pluck" init --harness claude,copilot,opencode --marketplace ../marketplace
"$pluck" install pluck-check
echo "$work/repo"
