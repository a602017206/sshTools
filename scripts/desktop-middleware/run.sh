#!/usr/bin/env bash
set -euo pipefail
home="$(mktemp -d)"
trap 'rm -rf -- "$home"' EXIT
node --input-type=module --check < scripts/desktop-middleware/scenarios.js
HOME="$home" CFFIXED_USER_HOME="$home" "$1/AHaDatabaseQA" 2>&1 | tee "$home/log"
grep -qx 'QA PASS' "$home/log"
