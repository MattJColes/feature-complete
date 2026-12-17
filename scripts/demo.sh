#!/usr/bin/env bash
# Runs fcx verify on one demo change: a sample app from testdata/apps on
# main, with one change from testdata/apps/<app>-changes applied on a branch
# and committed with its description.md as the commit message, which fcx
# reads as the pull request description.
#
# Usage: scripts/demo.sh <app> <change> <output folder>
#
# fcx and fc-runner must be on PATH, and the model's key in the environment
# (OPENROUTER_API_KEY for the default provider). FC_DEMO_PROVIDER and
# FC_DEMO_MODEL pick another model. The script exits with fcx's own code:
# 0 verified, 1 failed, 2 not_runnable, 3 fcx failed.
set -euo pipefail

app=${1:?usage: scripts/demo.sh <app> <change> <output folder>}
change=${2:?usage: scripts/demo.sh <app> <change> <output folder>}
out=${3:?usage: scripts/demo.sh <app> <change> <output folder>}
provider=${FC_DEMO_PROVIDER:-openrouter}
model=${FC_DEMO_MODEL:-deepseek/deepseek-v4.1-flash}

root=$(cd "$(dirname "$0")/.." && pwd)
src=$root/testdata/apps/$app
changes=$root/testdata/apps/$app-changes/$change
for need in "$src/.feature-complete.yml" "$changes/change.diff" "$changes/description.md"; do
  [ -f "$need" ] || { echo "demo: $need is missing" >&2; exit 3; }
done
case $out in /*) ;; *) out=$PWD/$out ;; esac

repo=$(mktemp -d)
trap 'rm -rf "$repo"' EXIT
cp -a "$src/." "$repo/"
# The manifest is read from the base branch, so the model goes in before
# the first commit.
printf '\nmodel:\n  provider: %s\n  model: %s\n  triage_model: %s\n' \
  "$provider" "$model" "$model" >> "$repo/.feature-complete.yml"

git -C "$repo" init -q -b main
git -C "$repo" -c user.name=fcx-demo -c user.email=demo@fc.invalid add -A
git -C "$repo" -c user.name=fcx-demo -c user.email=demo@fc.invalid commit -q -m "The $app app"
git -C "$repo" checkout -q -b "$change"
git -C "$repo" apply "$changes/change.diff"
git -C "$repo" add -A
git -C "$repo" -c user.name=fcx-demo -c user.email=demo@fc.invalid commit -q -F "$changes/description.md"

mkdir -p "$out"
code=0
(cd "$repo" && fcx verify --base main --format json --output "$out") \
  > "$out/result.stdout.json" 2> >(tee "$out/fcx.stderr.log" >&2) || code=$?
echo "demo: $app/$change exited $code" >&2
exit "$code"
