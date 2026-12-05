#!/usr/bin/env bash
set -euo pipefail

repo_root=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)

grep -Fx 'SERVER_ADDR=127.0.0.1:17365' "$repo_root/release/native/panel.env.example"
grep -Fx 'RestrictAddressFamilies=AF_UNIX AF_INET' "$repo_root/release/native/dx-3fv-panel.service"
grep -Fx 'RestrictAddressFamilies=AF_UNIX AF_INET' "$repo_root/release/native/dx-3fv-agent.service"
if grep -F 'AF_INET6' "$repo_root/release/native/dx-3fv-panel.service"; then
  exit 1
fi
if grep -F 'AF_INET6' "$repo_root/release/native/dx-3fv-agent.service"; then
  exit 1
fi

echo 'IPv4 default contract: PASS'
