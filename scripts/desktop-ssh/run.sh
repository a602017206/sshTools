#!/usr/bin/env bash
set -euo pipefail
home="$2"
mkdir -p "$home/folder/nested" "$home/out"
printf '中文 data\n' > "$home/上传 file.txt"
printf 'inside\n' > "$home/folder/nested/实际内容.txt"
dd if=/dev/urandom of="$home/blob.bin" bs=65536 count=9 2>/dev/null
HOME="$home" CFFIXED_USER_HOME="$home" "$1/AHaDatabaseQA" 2>&1 | tee "$home/result"
grep -qx 'QA PASS' "$home/result"
if grep -q 'Failed to setup CWD tracking' "$home/result"; then
  echo '快速关闭 SSH 后目录跟踪仍在写入' >&2
  exit 1
fi
