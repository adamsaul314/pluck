#!/bin/sh
# Builds a throwaway marketplace from the checklist fixture and a scratch
# repo that declares all three harnesses, then installs the fixture package
# with the pluck on your PATH (or $PLUCK). Prints the scratch repo's path.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
pluck=${PLUCK:-pluck}
work=$(mktemp -d "${TMPDIR:-/tmp}/pluck-checklist.XXXXXX")

cp -R "$here/market" "$work/market"
git -C "$work/market" init -q -b main
git -C "$work/market" add -A
git -C "$work/market" -c user.name=pluck -c user.email=pluck@example.com commit -q -m "checklist fixture"
git -C "$work/market" tag pluck-check-v1.0.0

mkdir "$work/repo"
git -C "$work/repo" init -q
cd "$work/repo"
"$pluck" init --harness claude,copilot,opencode --marketplace ../market
"$pluck" install pluck-check
echo "$work/repo"
