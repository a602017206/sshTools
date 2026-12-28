#!/usr/bin/env bash
# 用隔离的三节点 KRaft 集群跑原生桌面回归。只发布到本机回环地址。
set -euo pipefail
cd "$(dirname "$0")/.."
[[ "$(uname -s)" == Darwin ]] || { echo "需要 macOS 桌面环境" >&2; exit 1; }
endpoint="$(docker context inspect --format '{{.Endpoints.docker.Host}}')"
[[ "$endpoint" == unix:///* ]] || { echo "请使用本机 Docker 上下文" >&2; exit 1; }
unset DOCKER_CONTEXT
export DOCKER_HOST="$endpoint"
export JAVA_HOME="${JAVA_HOME:-$(/usr/libexec/java_home -v 21)}"
if [[ ! -f jdbc-agent/build/libs/sshtools-jdbc-agent-all.jar ]]; then
  (cd jdbc-agent && ./gradlew shadowJar)
fi
QA_MIDDLEWARE="ahaqa$(openssl rand -hex 6)"
export QA_MIDDLEWARE QA_KAFKA_ONLY=1
stage="$(mktemp -d)"
network=""
cleanup() {
  if [[ -n "$network" ]]; then
    for i in 1 2 3; do
      docker rm -fv "$QA_MIDDLEWARE-$i" >/dev/null 2>&1 || true
    done
    docker network rm "$network" >/dev/null
  fi
  rm -rf -- "$stage"
}
trap cleanup EXIT
# 先完成编译，减少启动选举和桌面回归期间的负载。
bash scripts/desktop-qa/build.sh "$stage/app" middleware
network="$(docker network create "$QA_MIDDLEWARE")"
for i in 1 2 3; do
  port=$((19091+i))
  docker run -d --name "$QA_MIDDLEWARE-$i" --network "$QA_MIDDLEWARE" --network-alias "kafka$i" \
    -p "127.0.0.1:$port:$port" \
    -e KAFKA_NODE_ID="$i" -e KAFKA_PROCESS_ROLES=broker,controller \
    -e KAFKA_LISTENERS="INTERNAL://:9092,CONTROLLER://:9093,EXTERNAL://:$port" \
    -e KAFKA_ADVERTISED_LISTENERS="INTERNAL://kafka$i:9092,EXTERNAL://127.0.0.1:$port" \
    -e KAFKA_INTER_BROKER_LISTENER_NAME=INTERNAL -e KAFKA_CONTROLLER_LISTENER_NAMES=CONTROLLER \
    -e KAFKA_LISTENER_SECURITY_PROTOCOL_MAP=CONTROLLER:PLAINTEXT,INTERNAL:PLAINTEXT,EXTERNAL:PLAINTEXT \
    -e KAFKA_CONTROLLER_QUORUM_VOTERS='1@kafka1:9093,2@kafka2:9093,3@kafka3:9093' \
    -e KAFKA_OFFSETS_TOPIC_REPLICATION_FACTOR=3 -e KAFKA_OFFSETS_TOPIC_NUM_PARTITIONS=3 \
    -e KAFKA_HEAP_OPTS='-Xms128m -Xmx256m' -e KAFKA_AUTO_CREATE_TOPICS_ENABLE=false \
    -e CLUSTER_ID=MkU3OEVBNTcwNTJENDM2Qk apache/kafka:3.9.1
done
admin() {
  local tool="$1"
  shift
  docker exec "$QA_MIDDLEWARE-1" "/opt/kafka/bin/kafka-$tool.sh" --bootstrap-server kafka1:9092 "$@"
}
for attempt in 1 2 3 4 5; do
  if admin topics --create --if-not-exists --topic "$QA_MIDDLEWARE" --partitions 2 --replication-factor 3; then
    break
  fi
  [[ "$attempt" -lt 5 ]] || exit 1
  sleep 2
done
admin topics --describe --topic "$QA_MIDDLEWARE"
go test -tags=integration -run '^TestLiveKafka$' -v -count=1 ./internal/service
group="$QA_MIDDLEWARE-check"
admin consumer-groups --timeout 60000 --group "$group" --topic "$QA_MIDDLEWARE:1" --reset-offsets --to-offset 1 --execute
bash scripts/desktop-middleware/run.sh "$stage/app"
# 桌面端新增一条消息、按 Lag 定位并拉取之后，已提交位点仍然是 1。
admin consumer-groups --timeout 60000 --describe --group "$group" | tee "$stage/offsets"
awk -v group="$group" '$1==group && $3==1 && $4==1 && $5==4 && $6==3 {ok=1} END{exit !ok}' "$stage/offsets"
