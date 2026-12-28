# 由 test-live-middleware.sh 加载，只使用该脚本创建的本机 Compose 项目。
if [[ -z ${QA_MONITORS:-} ]]; then
QA_TTY_ID="$(compose ps -q tty)"
export QA_TTY_ID
printf 'user = "workbench:%s"\n' "$QA_RABBIT_PASSWORD" | curl --config - -fsS --noproxy '*' -H 'content-type: application/json' -X PUT "http://127.0.0.1:15672/api/queues/%2F/$QA_MIDDLEWARE" -d '{"durable":true,"auto_delete":false,"arguments":{}}'
fi
if [[ ${QA_MONITORS:-} != elasticsearch ]]; then
compose exec -T redis sh -s <<'REDIS'
set -eu
redis-cli -n 1 SET desktop:other second-db >/dev/null
for i in $(seq 1 25); do
  echo "HSET desktop:hash field$i entry-$i"
  echo "RPUSH desktop:list entry-$i"
  echo "SADD desktop:set entry-$i"
  echo "ZADD desktop:zset $i entry-$i"
  echo "XADD desktop:stream * payload entry-$i"
done | redis-cli >/dev/null
redis-cli XGROUP CREATE desktop:stream workers 0
redis-cli XREADGROUP GROUP workers old COUNT 1 STREAMS desktop:stream '>' >/dev/null
REDIS
fi
