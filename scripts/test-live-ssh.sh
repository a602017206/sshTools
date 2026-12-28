#!/usr/bin/env bash
# 仅用于本机隔离的 Docker 引擎。应用连接独立 Linux OpenSSH，测试时它能访问本机引擎。
set -euo pipefail
cd "$(dirname "$0")/.."
[[ "$(uname -s)" == Darwin ]] || { echo "该原生回归需要 macOS 图形会话" >&2; exit 1; }
endpoint="$(docker context inspect --format '{{.Endpoints.docker.Host}}')"
case "$endpoint" in
  unix:///*) QA_DOCKER_SOCKET="${endpoint#unix://}" ;;
  *) echo "请选择本机 Unix 套接字的 Docker 上下文" >&2; exit 1 ;;
esac
test -S "$QA_DOCKER_SOCKET"
unset DOCKER_CONTEXT
export DOCKER_HOST="$endpoint"
export JAVA_HOME="${JAVA_HOME:-$(/usr/libexec/java_home -v 21)}"
export PATH="$JAVA_HOME/bin:$PATH"
(cd jdbc-agent && ./gradlew shadowJar)
export JDBC_AGENT_JAR="$PWD/jdbc-agent/build/libs/sshtools-jdbc-agent-all.jar"
QA_DIR="$(mktemp -d)"
QA_MIDDLEWARE="ahassh$(openssl rand -hex 6)"
export QA_DIR QA_MIDDLEWARE
export QA_RESILIENCE=0 QA_MULTI=0
if [[ "${1:-}" == --multi ]]; then export QA_MULTI=1 QA_RESILIENCE=1; fi
middle_id=""
inside_id=""
if [[ "${1:-}" == --resilience ]]; then export QA_RESILIENCE=1; fi
target_id=""
network_id=""
engine_pid=""
engine_id=""
linux_id=""
cleanup() {
  set +e
  if [[ -n "$engine_pid" ]]; then
    kill "$engine_pid" 2>/dev/null
    wait "$engine_pid" 2>/dev/null
  fi
  local result=0
  for id in "$middle_id" "$target_id" "$engine_id" "$linux_id"; do
    if [[ -n "$id" ]]; then docker rm -f "$id" >/dev/null || result=1; fi
  done
  if [[ -n "$inside_id" ]]; then docker network rm "$inside_id" >/dev/null || result=1; fi
  if [[ -n "$network_id" ]]; then docker network rm "$network_id" >/dev/null || result=1; fi
  if [[ "$QA_RESILIENCE" == 0 ]]; then
    docker compose -p "$QA_MIDDLEWARE" -f scripts/desktop-ssh/compose.yml down --timeout 4 --volumes || result=1
  fi
  rm -rf -- "$QA_DIR"
  if ((result));then echo "清理 $QA_MIDDLEWARE 失败" >&2; exit 1;fi
}
trap cleanup EXIT
trap 'exit 130' INT TERM
cat scripts/desktop-qa/{controls,docker}.js scripts/desktop-ssh/{scenarios,resilience,multi}.js | node --input-type=module --check
bash scripts/desktop-qa/build.sh "$QA_DIR/app" ssh
for key in linux engine;do ssh-keygen -q -t ed25519 -N '' -f "$QA_DIR/$key";done
linux_id="$(docker run -d --label "aha.qa=$QA_MIDDLEWARE" --name "$QA_MIDDLEWARE" -p 127.0.0.1::22 -p 127.0.0.1::2222 alpine:3.22 sleep 1800)"
docker exec "$linux_id" apk add --no-cache openssh-server openssh-sftp-server bash procps coreutils iproute2 busybox-extras >"$QA_DIR/packages"
source scripts/desktop-ssh/linux.sh
if [[ "$QA_RESILIENCE" == 1 ]]; then
  source scripts/desktop-ssh/target.sh
  if ! bash scripts/desktop-ssh/run.sh "$QA_DIR/app" "$QA_DIR/home"; then
    docker exec "$target_id" sh -c 'cd /home/tester/work && ls -lhA; tail -10 /tmp/target.log | cut -c1-70'
    exit 1
  fi
  if [[ "$QA_MULTI" == 1 ]]; then source scripts/desktop-ssh/verify-multi.sh; else source scripts/desktop-ssh/verify-resilience.sh; fi
  exit 0
fi
source scripts/desktop-ssh/probes.sh
source scripts/desktop-ssh/engine.sh
bash scripts/desktop-ssh/run.sh "$QA_DIR/app" "$QA_DIR/home"
source scripts/desktop-ssh/verify.sh
