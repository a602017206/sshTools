#!/usr/bin/env bash
set -euo pipefail
app="$1/AHaDatabaseQA"
home="$(mktemp -d)"
trap 'rm -rf -- "$home"' EXIT
mkdir -p "$home/.ahasshtools" "$home/.sshtools/drivers"
for profile in postgresql/42.7.7 kingbase/8.6.1 opengauss/6.0.0; do
  mkdir "$home/.sshtools/drivers/${profile%/*}"
  cp -R "$QA_JDBC_ROOT/$profile" "$home/.sshtools/drivers/$profile"
done
printf '{"settings":{"jdbc_runtime_mode":"system","jdbc_system_java_path":"%s/bin/java"}}' "$JAVA_HOME" > "$home/.ahasshtools/config.json"
cat > "$home/create.sql" <<'SQL'
CREATE TABLE synced (id INTEGER PRIMARY KEY, title VARCHAR(64), score INTEGER, flag VARCHAR(12));
COMMENT ON COLUMN synced.title IS '同步名称';
SQL
printf 'id,title,score,flag\n77,imported,5,yes\n' > "$home/input.csv"
node --input-type=module --check < scripts/desktop-db/scenarios.js
HOME="$home" CFFIXED_USER_HOME="$home" "$app" 2>&1 | tee "$home/log"
grep -qx 'QA PASS' "$home/log"
python3 scripts/desktop-db/verify_exports.py "$home"
