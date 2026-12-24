#!/bin/sh
# Writes the completion scripts of bp into completions/, for the archives
# and the packages (run by GoReleaser before the builds). bp runs in
# English with a config folder that doesn't exist (its defaults), so that
# nothing of the machine that builds ends up in the scripts.
set -e

mkdir -p completions
for shell in bash zsh fish pwsh; do
	BP_CONFIG_DIR="$PWD/completions/no-config" LC_ALL=C LANG=C \
		go run ./cmd/bp completion "$shell" > "completions/bp.$shell"
done
