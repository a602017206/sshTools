# 外部复核 UI 的实际副作用，任何一项不一致都判失败。
home="$QA_DIR/home"
docker exec "$linux_id" sh -ec '
  cd /home/tester
  test "$(cat terminal-ok)" = session-one
  test "$(cat key-ok)" = session-two
  test "$(sort -u batch.log | wc -l)" -eq 2
  test "$(wc -l < batch.log)" -eq 2
  test "$(cat from-wall)" = existing
  cd work/round-*
  test "$(stat -c %a 数据.json)" = 640
  grep -q 编辑成功 数据.json
  test "$(cat folder/nested/实际内容.txt)" = inside
  test ! -e "folder/数据 copy.json"
  test ! -e "数据 copy.json"
  test ! -e "new.json"
  test -f "blob copy.bin" || test -f "上传 file copy.txt"
'
grep -q 'batch-ready' "$home/session.log"
echo '两条独立会话、批量执行、状态墙返回、日志导出和远程文件操作一致'
for name in '上传 file.txt' blob.bin; do
  cmp "$home/$name" "$home/out/$name"
  docker exec "$linux_id" sh -ec 'cat /home/tester/work/round-*/"$1"' sh "$name" | cmp "$home/$name" -
done
echo '中英文文件名及二进制文件经 SFTP 往返与服务器端字节完全一致'
python3 - "$home/.ahasshtools/config.json" <<'PY'
import json, sys
with open(sys.argv[1]) as f:
    config = json.load(f)
entries = {c["name"]:c for c in config["connections"]}
for name in ("QA-Pass","QA-Standby"):
    meta = entries[name]["metadata"]
    if meta.get("wall_on_board") != "true" or meta.get("status_wall_excluded") == "true":
        sys.exit("看板偏好保存异常")
if entries["QA-Offline"].get("metadata",{}).get("wall_on_board") == "true":
    sys.exit("离线卡片仍在看板")
if set(entries["QA-Pass"]["metadata"]["wall_metrics"].split(",")) != set("cpu,memory,disk,network,load,uptime,processes".split(",")):
    sys.exit("指标不一致")
PY
echo '看板成员与七种指标已持久化'
test "$(compose ps -q probe)" = "$QA_PROBE_ID"
test "$(docker exec "$QA_PROBE_ID" cat /tmp/aha-marker)" = exec-ok
remaining="$(compose ps -aq tty)"
test -z "$remaining"
docker exec "$engine_id" grep -q 'target /var/run/docker.sock' /tmp/engine.log
echo '独立 SSH 守护进程已转发 Docker 套接字，Exec、探针身份和 TTY 删除复核通过'
