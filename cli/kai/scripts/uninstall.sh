#!/usr/bin/env bash
# kai — internal uninstaller.
#
# Quick uninstall (interactive):
#   curl -fsSL https://test-cdn-frontend.ksher.cn/tools/kai/uninstall.sh | bash
#
# Unattended (skip the y/N prompt):
#   curl -fsSL https://test-cdn-frontend.ksher.cn/tools/kai/uninstall.sh | KAI_UNINSTALL_YES=1 bash

set -euo pipefail

CONFIG_DIR="$HOME/.config/kai"

BIN=""
if command -v kai >/dev/null 2>&1; then
  BIN=$(command -v kai)
fi

echo "kai uninstaller — will remove:"
if [[ -n "$BIN" ]]; then
  echo "  - $BIN"
else
  echo "  - (no kai binary on PATH)"
fi
if [[ -d "$CONFIG_DIR" ]]; then
  echo "  - $CONFIG_DIR/"
else
  echo "  - (no $CONFIG_DIR/)"
fi
echo
echo "Will NOT touch:"
echo "  - MCP/Skill packages already merged into IDE configs"
echo "    Run these BEFORE uninstalling if you want clean IDE configs:"
echo "      kai subscriptions"
echo "      kai uninstall <name>     # for each one"
echo

if [[ -z "$BIN" && ! -d "$CONFIG_DIR" ]]; then
  echo "kai: nothing to do."
  exit 0
fi

if [[ -z "${KAI_UNINSTALL_YES:-}" ]]; then
  if [[ -e /dev/tty ]]; then
    printf "Proceed? [y/N] "
    read -r ans < /dev/tty
  elif [[ -t 0 ]]; then
    printf "Proceed? [y/N] "
    read -r ans
  else
    echo "kai: no tty available; set KAI_UNINSTALL_YES=1 to confirm" >&2
    exit 1
  fi
  case "$ans" in
    y|Y|yes|YES) ;;
    *) echo "aborted."; exit 1 ;;
  esac
fi

if [[ -n "$BIN" ]]; then
  if [[ -w "$BIN" || -w "$(dirname "$BIN")" ]]; then
    rm -f "$BIN" && echo "removed $BIN"
  else
    echo "kai: cannot write to $BIN; run this yourself:"
    echo "  sudo rm -f \"$BIN\""
  fi
fi

if [[ -d "$CONFIG_DIR" ]]; then
  rm -rf "$CONFIG_DIR" && echo "removed $CONFIG_DIR"
fi

echo
echo "kai uninstall complete."
