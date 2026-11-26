#!/bin/sh
# Imports the demo benchmark history (assets/demo/gobench/*.txt) into .flare/
# at the repository root, one run per file in name order.
#
# flare records the commit with `git rev-parse HEAD`, so each import runs with
# GIT_DIR pointing at a throwaway repository that gains one empty commit per
# file: every run gets its own commit, as in a real project history.
set -eu

root=$(cd "$(dirname "$0")/../.." && pwd)
cd "$root"

go build -o bin/flare ./cmd/flare

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
git init -q "$tmp"

for f in assets/demo/gobench/*.txt; do
	name=$(basename "$f" .txt)
	label=${name#*-}
	git -C "$tmp" -c user.name=flare-demo -c user.email=demo@flare.invalid \
		-c commit.gpgsign=false -c core.hooksPath=/dev/null \
		commit -q --allow-empty -m "$label"
	printf '%-16s ' "$label"
	GIT_DIR="$tmp/.git" bin/flare import --label "$label" < "$f"
	# Run IDs have one-second resolution and the TUI lists runs by ID, so
	# wait for the next second to keep the runs in import order.
	sleep 1
done

echo "Done. Explore it with: bin/flare tui"
