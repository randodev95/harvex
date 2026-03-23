#!/usr/bin/env bash
set -euo pipefail

TARGET_BIN_DIR="${PREFIX:-}"
if [[ -z "${TARGET_BIN_DIR}" ]]; then
  if [[ -w "/usr/local/bin" ]]; then
    TARGET_BIN_DIR="/usr/local/bin"
  else
    TARGET_BIN_DIR="${HOME}/.local/bin"
  fi
fi

TARGET="${TARGET_BIN_DIR}/harvex"
if [[ -f "${TARGET}" ]]; then
  rm -f "${TARGET}"
  echo "Removed ${TARGET}"
else
  echo "No installed binary found at ${TARGET}"
fi
