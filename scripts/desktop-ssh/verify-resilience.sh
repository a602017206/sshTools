home="$QA_DIR/home"
jump_ip="$(docker inspect -f "{{(index .NetworkSettings.Networks \"$QA_MIDDLEWARE-route\").IPAddress}}" "$linux_id")"
test -n "$jump_ip"
test -z "$(find "$home/out" -name '.aha-*.part' -print -quit)"
docker exec "$target_id" sh -ec '
  cd /home/tester/work
  test "$(cat ordered)" = "$(printf "1\n2\n3\n4")"
  test "$(cat logout-ok)" = done
  test "$(cat events)" = "$(printf "slow\nstall\nrestored\nfinal")"
  test "$(sort -u shells | wc -l)" -eq 3
  test "$(stat -c %s 大文件.bin)" = 268435456
  test -z "$(find . -name ".aha-*.part" -print -quit)"
  test "$(grep -c "Accepted publickey for tester from $1 " /tmp/target.log)" -ge 4
' sh "$jump_ip"
echo '目标机公钥登录来源为跳板机，三次独立 Shell 的远程标记与命令次数一致'
cmp "$home/大文件.bin" "$home/out/大文件.bin"
digest="$(shasum -a 256 "$home/大文件.bin" | cut -d' ' -f1)"
test "$digest" = "$(docker exec "$target_id" sha256sum /home/tester/work/大文件.bin | cut -d' ' -f1)"
echo "256 MiB 文件源端、目标机和下载件一致，SHA-256 $digest"
python3 - "$home" <<'PY'
import json, os, pathlib, sys
home=pathlib.Path(sys.argv[1])
base=home/'.ahasshtools'
assets={a['name']:a for a in json.loads((base/'config.json').read_text())['connections']}
if assets['QA-Protected']['metadata']['jump_connection_id'] != assets['QA-Jump']['id']:
    sys.exit('跳板关系保存失败')
for p in [home/'result',*base.rglob('*')]:
    if p.is_file() and os.environ['QA_KEY_SECRET'].strip().encode() in p.read_bytes():
        sys.exit('检测到密钥口令残留')
print('跳板配置已保存，配置目录和本轮应用输出未找到密钥口令明文')
PY
