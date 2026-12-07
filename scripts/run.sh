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

BINARY_NAME="lyro"
BUILD_DIR=".build"
BINARY_PATH="${BUILD_DIR}/${BINARY_NAME}"

# Ensure build directory exists.
mkdir -p "$BUILD_DIR"

echo "==> Building Lyro..."
go build -o "$BINARY_PATH" ./cmd/lyro

echo "==> Running Lyro..."
exec "$BINARY_PATH" "$@"
