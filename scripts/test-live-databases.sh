#!/usr/bin/env bash
# 在本机 ARM64 Docker 中建立一次性数据库，不读取应用保存的连接。
set -euo pipefail
cd "$(dirname "$0")/.."
if [[ $# -gt 1 || ($# -eq 1 && $1 != --desktop) ]]; then
  echo "用法: $0 [--desktop]" >&2
  exit 2
fi
if [[ ${1:-} == --desktop ]]; then
  [[ "$(uname -s)" == Darwin ]] || { echo "桌面测试需要 macOS" >&2; exit 1; }
  export JAVA_HOME="${JAVA_HOME:-$(/usr/libexec/java_home -v 21)}"
  export PATH="$JAVA_HOME/bin:$PATH"
fi
endpoint="$(docker context inspect --format '{{.Endpoints.docker.Host}}')"
case "$endpoint" in
  unix:///*) ;;
  *) echo "需要本机 Docker Unix 套接字" >&2; exit 1 ;;
esac
unset DOCKER_CONTEXT
export DOCKER_HOST="$endpoint"
[[ "$(docker info --format '{{.Architecture}}')" =~ ^(aarch64|arm64)$ ]] || { echo "测试镜像要求 ARM64" >&2; exit 1; }
export QA_JDBC_ROOT="${QA_JDBC_ROOT:-$HOME/.sshtools/drivers}"
for profile in postgresql/42.7.7 kingbase/8.6.1 opengauss/6.0.0; do
  test -d "$QA_JDBC_ROOT/$profile/jars" || { echo "缺少 JDBC 驱动 $profile" >&2; exit 1; }
done
(cd jdbc-agent && ./gradlew shadowJar)
export JDBC_AGENT_JAR="$PWD/jdbc-agent/build/libs/sshtools-jdbc-agent-all.jar"
name="ahadb$(openssl rand -hex 6)"
tmp="$(mktemp -d)"
cleanup() {
  local ids
  ids="$(docker ps -aq --filter "label=aha.test=$name")"
  if [[ -n "$ids" ]]; then
    while read -r id; do docker rm -fv "$id" >/dev/null; done <<< "$ids"
  fi
  docker network rm "$name" "$name-local" >/dev/null 2>&1 || true
  rm -rf -- "$tmp/desktop"
  rm -f "$tmp/lite.tar.gz"
  rmdir "$tmp"
}
trap cleanup EXIT
if [[ ${1:-} == --desktop ]]; then
  bash scripts/desktop-db/build.sh "$tmp/desktop"
fi

# 轻量版内核不依赖 Docker Desktop 虚拟机缺少的 NUMA 拓扑。检查固定版本包的摘要。
if [[ -n "${QA_OPENGAUSS_LITE:-}" ]]; then
  cp "$QA_OPENGAUSS_LITE" "$tmp/lite.tar.gz"
else
  curl -fsSL 'https://opengauss.obs.cn-south-1.myhuaweicloud.com/6.0.0/openEuler22.03/arm/openGauss-Lite-6.0.0-openEuler22.03-aarch64.tar.gz' -o "$tmp/lite.tar.gz"
fi
echo "b6eaf0d0962f0e9d38269c608413672b97d2859e8b2fc92496217e53eb64a931  $tmp/lite.tar.gz" | shasum -a 256 -c -
QA_DB_SECRET="Aa9_$(openssl rand -hex 10)"
QA_KB_SECRET="Aa8_$(openssl rand -hex 8)"
QA_OG_SECRET="Aa7@$(openssl rand -hex 7)"
export QA_DB_SECRET QA_KB_SECRET QA_OG_SECRET

docker network create --internal "$name" >/dev/null
docker network create "$name-local" >/dev/null
start() {
  local service="$1"; shift
  docker run -d --label "aha.test=$name" --name "$name-$service" "$@" >/dev/null
}
# 金仓与 openGauss 留在内部网络，仅通过转发容器向宿主机回环地址开放数据库端口。
forward() {
  local service="$1" port="$2" relay="$name-$1-relay"
  docker create --label "aha.test=$name" --name "$relay" --network "$name-local" \
    --cap-drop=ALL -p "127.0.0.1::$port" alpine/socat@sha256:c20bdf9720e300a0bf4995b28f795e45ff76ad1ad154a659e8e5f4e8e91e9ef6 \
    "TCP-LISTEN:$port,fork,reuseaddr" "TCP:$name-$service:$port" >/dev/null
  docker network connect "$name" "$relay"
  docker start "$relay" >/dev/null
}
start pg --network "$name-local" -p 127.0.0.1::5432 -e POSTGRES_PASSWORD="$QA_DB_SECRET" postgres:16-alpine
start mongo --network "$name-local" -p 127.0.0.1::27017 -e MONGO_INITDB_ROOT_USERNAME=qa \
  -e MONGO_INITDB_ROOT_PASSWORD="$QA_DB_SECRET" mongo:7.0 --wiredTigerCacheSizeGB 0.25
start kb --network "$name" --security-opt=no-new-privileges --cap-drop=ALL \
  -e DB_USER=system -e DB_MODE=pg -e ENABLE_CI=no -e DB_PASSWORD="$QA_KB_SECRET" \
  huas/kingbase@sha256:eee34479cfd55a7292fc84a7464a8302bf55091b2b0dbe48cad0bae1cff82079
start og --network "$name" --shm-size=512m --security-opt=no-new-privileges --cap-drop=ALL \
  -u omm -e GS_PASSWORD="$QA_OG_SECRET" --entrypoint /bin/bash \
  enmotech/opengauss@sha256:9bd81380273944e5a02a2139c90954d4f46813b71810f7b23fe8f738014d03b5 -c 'exec sleep 1200'
tar -xOzf "$tmp/lite.tar.gz" ./openGauss-Lite-6.0.0-openEuler22.03-aarch64.bin | \
  docker exec -i "$name-og" bash -c 'mkdir /tmp/lite && tar -xzf - -C /tmp/lite'
docker exec -i "$name-og" bash -s <<'INOG'
set -e
export GAUSSHOME=/tmp/lite PGDATA=/tmp/qa_data
export LD_LIBRARY_PATH="$GAUSSHOME/lib:$LD_LIBRARY_PATH" PATH="$GAUSSHOME/bin:$PATH"
cd /tmp
gs_initdb -D "$PGDATA" --nodename=qatest -w "$GS_PASSWORD" -E UTF8 >/tmp/init.log
cat >>"$PGDATA/postgresql.conf" <<'CONF'
listen_addresses='*'
port=5432
max_process_memory=3GB
shared_buffers=128MB
enable_ustore=off
use_workload_manager=off
CONF
echo "host all qatester 0.0.0.0/0 sha256" >>"$PGDATA/pg_hba.conf"
gs_ctl start -D "$PGDATA" -Z single_node -l /tmp/lite.log -w -t 40
printf "CREATE USER qatester SYSADMIN PASSWORD '%s';\n" "$GS_PASSWORD" | gsql -d postgres -p 5432 -v ON_ERROR_STOP=1
INOG
forward kb 54321
forward og 5432
local_port() {
  docker port "$name-$1" "$2/tcp" | sed -n 's/^127\.0\.0\.1://p'
}
QA_POSTGRESQL_PORT="$(local_port pg 5432)"
QA_KINGBASE_PORT="$(local_port kb-relay 54321)"
QA_OPENGAUSS_PORT="$(local_port og-relay 5432)"
QA_MONGODB_PORT="$(local_port mongo 27017)"
export QA_POSTGRESQL_PORT QA_KINGBASE_PORT QA_OPENGAUSS_PORT QA_MONGODB_PORT
: "${QA_POSTGRESQL_PORT:?}" "${QA_KINGBASE_PORT:?}" "${QA_OPENGAUSS_PORT:?}" "${QA_MONGODB_PORT:?}"
go test -tags=integration -count=1 -timeout 160s -v -run '^TestDatabaseInstances' ./internal/service

if [[ ${1:-} == --desktop ]]; then
  docker exec -i "$name-mongo" bash -c 'mongosh -u qa -p "$MONGO_INITDB_ROOT_PASSWORD" --authenticationDatabase admin --quiet --file /dev/stdin' <<'MONGO'
const qa = db.getSiblingDB("workqa");
qa.samples.insertMany(Array.from({length:61}, (_,i) => ({_id:i+1, name:"Row"+i, n:i})));
qa.extra.insertOne({name:"other"});
MONGO
  bash scripts/desktop-db/run.sh "$tmp/desktop"
fi
