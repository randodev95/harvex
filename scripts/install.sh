#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"

TARGET_BIN_DIR="${PREFIX:-}"
if [[ -z "${TARGET_BIN_DIR}" ]]; then
  if [[ -w "/usr/local/bin" ]]; then
    TARGET_BIN_DIR="/usr/local/bin"
  else
    TARGET_BIN_DIR="${HOME}/.local/bin"
  fi
fi

echo "Installing harvex into ${TARGET_BIN_DIR}"
mkdir -p "${TARGET_BIN_DIR}"

GO111MODULE=on go build -o "${TARGET_BIN_DIR}/harvex" "${REPO_ROOT}/cmd/rpc-indexer"
chmod 0755 "${TARGET_BIN_DIR}/harvex"

if [[ ":$PATH:" != *":${TARGET_BIN_DIR}:"* ]]; then
  echo
  echo "Installation complete, but ${TARGET_BIN_DIR} is not in PATH."
  echo "Add this to your shell profile:"
  echo "  export PATH=\"${TARGET_BIN_DIR}:\$PATH\""
  echo
else
  echo "Installation complete."
fi

echo
echo "Version check:"
"${TARGET_BIN_DIR}/harvex" --help || true
