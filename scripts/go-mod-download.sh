#!/usr/bin/env bash
# Download every module the main module's packages need, retrying transient
# proxy failures.
#
# The release workflow sets `cache: false` on actions/setup-go (see the
# comments in .github/workflows/release.yml), so a tag build starts with an
# empty module cache and fetches the whole module graph from
# proxy.golang.org. Go does not retry a proxy that resets the HTTP/2 stream
# mid-download ("stream error: stream ID ...; INTERNAL_ERROR"), and one such
# reset failed the v26.12.3 release gate before the build started. The
# Makefile's `deps` target and .goreleaser.yaml's first before hook call this
# script, so the retry covers both build paths without reusing a cache another
# workflow could have written.
#
# GO selects the Go command (the Makefile passes its resolved path);
# GO_MOD_DOWNLOAD_ATTEMPTS and GO_MOD_DOWNLOAD_DELAY exist so the retry path
# can be tested without waiting. CI uses the defaults.
set -euo pipefail

go_cmd="${GO:-go}"
attempts="${GO_MOD_DOWNLOAD_ATTEMPTS:-3}"
delay="${GO_MOD_DOWNLOAD_DELAY:-15}"

for ((attempt = 1; attempt <= attempts; attempt++)); do
    if "$go_cmd" mod download; then
        exit 0
    fi
    if ((attempt < attempts)); then
        echo "go mod download failed (attempt ${attempt}/${attempts}); retrying in ${delay}s" >&2
        sleep "$delay"
    fi
done

echo "go mod download failed after ${attempts} attempts" >&2
exit 1
