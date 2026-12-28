home="$QA_DIR/home"
entry_ip="$(docker inspect -f "{{(index .NetworkSettings.Networks \"$QA_MIDDLEWARE-route\").IPAddress}}" "$linux_id")"
middle_ip="$(docker inspect -f "{{(index .NetworkSettings.Networks \"$QA_MIDDLEWARE-inner\").IPAddress}}" "$middle_id")"
test -n "$entry_ip" && test -n "$middle_ip"
docker exec "$middle_id" grep -Fq "Accepted password for tester from $entry_ip " /tmp/middle.log
docker exec "$linux_id" sh -c '! grep -q "Accepted " /tmp/alternate.log'
docker exec "$target_id" sh -ec '
 cd /home/tester/work
 test "$(cat once)" = once
 test "$(cat retry)" = restored
 test "$(cat logout-ok)" = done
 test "$(sort -u shells | wc -l)" -eq 2
 test "$(wc -l <shells)" -eq 2
 grep -Fq "Accepted publickey for tester from $1 " /tmp/target.log
' sh "$middle_ip"
test "$(find "$home/.ahasshtools/host-keys" -type f|wc -l |tr -d ' ')" = 3
for id in "$linux_id" "$middle_id" "$target_id";do
  docker exec "$id" sh -ec 'for key in /etc/ssh/ssh_host_*_key.pub; do ssh-keygen -lf "$key"; done' | awk '{print $2}' | grep -Fx -f - "$home"/.ahasshtools/host-keys/* >/dev/null
done
echo '三台主机指纹与服务端一致，跳板来源、命令次数和正常退出复核通过'
cmp "$home/大文件.bin" "$home/out/大文件.bin"
digest="$(shasum -a 256 "$home/大文件.bin" | cut -d' ' -f1)"
test "$digest" = "$(docker exec "$target_id" sha256sum /home/tester/work/大文件.bin | cut -d' ' -f1)"
test -z "$(find "$home/out" "$home/.ahasshtools/sftp-resume" -type f \( -name '*.part' -o -name '*.json' \) -print -quit)"
test -z "$(docker exec "$target_id" find /home/tester/work -name '.aha-*.part' -print -quit)"
echo "双向续传 256 MiB 文件逐字节及远端校验通过，SHA-256 $digest"
