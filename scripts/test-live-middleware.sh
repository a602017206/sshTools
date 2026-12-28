#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."
unset QA_MONITORS QA_KAFKA_ONLY
case "${1:-}:${2:-}" in
  :|--desktop:) ;;
  --monitors:) export QA_MONITORS=1 ;;
  --monitors:elasticsearch|--monitors:redis) export QA_MONITORS="$2" ;;
  *) echo "用法: $0 [--desktop | --monitors [elasticsearch | redis]]" >&2; exit 2 ;;
esac
[[ $# -le 2 ]] || exit 2
if [[ $# -gt 0 ]]; then
  [[ "$(uname -s)" == Darwin ]] || { echo "桌面测试需要 macOS" >&2; exit 1; }
  export JAVA_HOME="${JAVA_HOME:-$(/usr/libexec/java_home -v 21)}"
  export PATH="$JAVA_HOME/bin:$PATH"
  (cd jdbc-agent && ./gradlew shadowJar)
  export JDBC_AGENT_JAR="$PWD/jdbc-agent/build/libs/sshtools-jdbc-agent-all.jar"
fi
# 始终使用同一个本机 Unix 套接字，避免 CLI 和 Go 客户端分别连接到不同的引擎。
endpoint="$(docker context inspect --format '{{.Endpoints.docker.Host}}')"
case "$endpoint" in
  unix:///*) export QA_DOCKER_SOCKET="${endpoint#unix://}" ;;
  *) echo "回归只支持本机 Unix 套接字，请选用本机 Docker 上下文" >&2; exit 1 ;;
esac
unset DOCKER_CONTEXT
export DOCKER_HOST="$endpoint"
QA_MIDDLEWARE="ahaqa$(openssl rand -hex 6)"
QA_RABBIT_PASSWORD="$(openssl rand -hex 18)"
QA_KAFKA_PASSWORD="$(openssl rand -hex 18)"
export QA_MIDDLEWARE QA_RABBIT_PASSWORD QA_KAFKA_PASSWORD
compose() {
  docker compose -p "$QA_MIDDLEWARE" -f scripts/live-middleware.compose.yml "$@"
}
stage=""
cleanup() {
  if [[ -n "$stage" ]]; then rm -rf -- "$stage"; fi
  compose down --timeout 5 --volumes
}
trap cleanup EXIT
if [[ $# -gt 0 ]]; then
  stage="$(mktemp -d)"
  bash scripts/desktop-qa/build.sh "$stage/app" middleware
fi
if [[ ${1:-} == --monitors ]]; then
  targets=(elasticsearch redis)
  pattern='^TestLive(Elasticsearch|Redis)'
  if [[ "$QA_MONITORS" != 1 ]]; then
    targets=("$QA_MONITORS")
    pattern="(?i)^TestLive$QA_MONITORS"
  fi
  compose up -d --wait --wait-timeout 180 "${targets[@]}"
  go test -count=1 -tags=integration -timeout 120s -v -run "$pattern" ./internal/service
  source scripts/desktop-middleware/fixtures.sh
  bash scripts/desktop-middleware/run.sh "$stage/app"
  source scripts/desktop-middleware/verify.sh
  exit 0
fi
compose up -d --wait --wait-timeout 150
compose exec -T kafka /opt/kafka/bin/kafka-topics.sh --bootstrap-server 127.0.0.1:19092 \
  --create --topic "$QA_MIDDLEWARE" --partitions 2 --replication-factor 1
printf '%s\n' "$QA_KAFKA_PASSWORD" | compose exec -T kafka sh -ec '
  read -r secret
  /opt/kafka/bin/kafka-configs.sh --bootstrap-server 127.0.0.1:19092 --alter --entity-type users \
    --entity-name workbench --add-config "SCRAM-SHA-256=[iterations=8192,password=$secret]" >/dev/null 2>&1
' || { echo '创建 Kafka 临时用户失败' >&2; exit 1; }
QA_PROBE_ID="$(compose ps -q probe)"
export QA_PROBE_ID
go test -count=1 -tags=integration -timeout 120s -v -run '^TestLive' ./internal/docker ./internal/service
if [[ ${1:-} == --desktop ]]; then
  source scripts/desktop-middleware/fixtures.sh
  bash scripts/desktop-middleware/run.sh "$stage/app"
  source scripts/desktop-middleware/verify.sh
fi
