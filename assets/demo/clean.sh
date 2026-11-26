#!/bin/sh
# Removes every stored run (.flare/runs/) at the repository root. TUI
# preferences in .flare/config.json are kept.
set -eu

root=$(cd "$(dirname "$0")/../.." && pwd)
rm -rf "$root/.flare/runs"
echo "Removed $root/.flare/runs"
