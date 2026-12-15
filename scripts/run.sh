#!/usr/bin/env bash
#
# Build and run Lyro.
#
# Usage: ./scripts/run.sh [args...]
#

set -euo pipefail

# Resolve repository root.
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
cd "$REPO_ROOT"

# Load local credentials for this development run. The file is git-ignored and
# is read only by this script; the binary itself reads the process environment.
# Values already exported in the shell win, so `GENIUS_TOKEN=... ./scripts/run.sh`
# still overrides the file.
if [[ -f .env ]]; then
    while IFS= read -r line || [[ -n "$line" ]]; do
        line="${line%$'\r'}"
        [[ "$line" =~ ^[[:space:]]*(#|$) ]] && continue
        line="${line#export }"
        key="${line%%=*}"
        key="${key//[[:space:]]/}"
        [[ "$key" =~ ^[A-Za-z_][A-Za-z0-9_]*$ ]] || continue
        [[ -n "${!key+x}" ]] && continue

        value="${line#*=}"
        value="${value%\"}"
        value="${value#\"}"
        value="${value%\'}"
        value="${value#\'}"

        export "$key=$value"
    done < .env
fi

BINARY_NAME="lyro"
BUILD_DIR=".build"
BINARY_PATH="${BUILD_DIR}/${BINARY_NAME}"

# Clear previous build artifacts, then recreate the build directory.
echo "==> Cleaning previous build..."
rm -rf "$BUILD_DIR"
mkdir -p "$BUILD_DIR"

echo "==> Building Lyro..."
go build -o "$BINARY_PATH" ./cmd/lyro

echo "==> Running Lyro..."
exec "$BINARY_PATH" "$@"
