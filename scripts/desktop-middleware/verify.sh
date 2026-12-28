# 客户端之外的复核，使用同一轮的 Compose 环境。
if [[ -z ${QA_MONITORS:-} ]]; then
test "$(compose exec -T probe cat /tmp/aha-marker)" = exec-ok
test "$(compose ps -q probe)" = "$QA_PROBE_ID"
remaining_tty="$(compose ps --all -q tty)"
test -z "$remaining_tty"
echo 'Docker Exec 标记与容器 ID 一致，TTY 探针已删除'

fi
if [[ ${QA_MONITORS:-} != elasticsearch ]]; then
compose exec -T redis sh -es <<'REDIS'
test "$(redis-cli GET desktop:cli)" = value
test "$(redis-cli -n 1 GET desktop:other)" = second-db
test "$(redis-cli HLEN desktop:hash)" = 25
test "$(redis-cli LLEN desktop:list)" = 25
test "$(redis-cli SCARD desktop:set)" = 25
test "$(redis-cli ZCARD desktop:zset)" = 25
for kind in hash list set zset; do test "$(redis-cli TTL desktop:$kind)" -gt 0; done
test "$(redis-cli XLEN desktop:stream)" = 25
test "$(redis-cli --raw XPENDING desktop:stream workers | head -1)" = 0
REDIS
echo 'Redis 集合条数、过期时间、逻辑库、只读保护与待确认数一致'
fi

if [[ -z ${QA_MONITORS:-} ]]; then
offsets="$(compose exec -T kafka /opt/kafka/bin/kafka-get-offsets.sh --bootstrap-server 127.0.0.1:19092 --topic "$QA_MIDDLEWARE")"
# 服务测试在分区 0 写两条、分区 1 写三条。桌面通过两个监听端口分别向分区 1 发送一次。
grep -Fxq "$QA_MIDDLEWARE:0:2" <<< "$offsets"
grep -Fxq "$QA_MIDDLEWARE:1:5" <<< "$offsets"
echo 'Kafka 两个分区的末尾位点符合预期'
compose exec -T rabbitmq rabbitmqctl -q list_queues name messages_ready messages_unacknowledged |
  awk -v queue="$QA_MIDDLEWARE" '$1 == queue && $2 == 1 && $3 == 0 { found=1 } END { exit !found }'
echo 'RabbitMQ 只有一条消息，取样后已放回'

fi
if [[ ${QA_MONITORS:-} != redis ]]; then
curl --noproxy '*' -fsS "http://127.0.0.1:19200/_cat/indices/$QA_MIDDLEWARE-*?format=json&expand_wildcards=all" |
  python3 -c 'import sys,json
if json.load(sys.stdin) != []: sys.exit("残留测试索引")'
curl --noproxy '*' -fsS "http://127.0.0.1:19200/_index_template/$QA_MIDDLEWARE-*-template" |
  python3 -c 'import sys,json
if len(json.load(sys.stdin)["index_templates"]) != 1: sys.exit("模板数不符")'
echo 'ES 测试索引已删除，模板已实际写入'
fi
