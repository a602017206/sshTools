# 目标只加入本轮网络，没有宿主机映射端口。测试通过跳板机按内部名称访问它。
network_id="$(docker network create "$QA_MIDDLEWARE-route")"
docker network connect "$network_id" "$linux_id"
target_network="$network_id"
if [[ "$QA_MULTI" == 1 ]]; then
  source scripts/desktop-ssh/middle.sh
  target_network="$inside_id"
fi
target_id="$(docker run -d --network "$target_network" --network-alias qa-target --label "aha.qa=$QA_MIDDLEWARE" --name "$QA_MIDDLEWARE-target" alpine:3.22 sleep 1800)"
test -z "$(docker port "$target_id")"
docker exec "$target_id" apk add --no-cache openssh-server openssh-sftp-server bash procps coreutils iproute2 >"$QA_DIR/packages-target"
QA_KEY_SECRET=" $(openssl rand -hex 17) 测试 "
export QA_KEY_SECRET
ssh-keygen -q -t ed25519 -N "$QA_KEY_SECRET" -f "$QA_DIR/protected"
docker exec "$target_id" sh -ec '
 adduser -D -s /bin/bash tester
 mkdir -p /home/tester/.ssh /home/tester/work /run/sshd
 echo remote > /home/tester/work/start.txt
 chown -R tester:tester /home/tester
 chmod 700 /home/tester/.ssh
 ssh-keygen -A >/dev/null
'
printf 'tester:%s\n' "$(openssl rand -hex 20)" | docker exec -i "$target_id" chpasswd
docker exec -i -u tester "$target_id" sh -c 'umask 077; cat > /home/tester/.ssh/authorized_keys' < "$QA_DIR/protected.pub"
docker exec "$target_id" /usr/sbin/sshd -o AuthenticationMethods=publickey -o PasswordAuthentication=no -o PermitRootLogin=no -o AllowUsers=tester -E /tmp/target.log
mkdir -p "$QA_DIR/home"
dd if=/dev/urandom of="$QA_DIR/home/大文件.bin" bs=1048576 count=256 2>/dev/null
echo '独立跳板机、仅公钥登录的内部目标机和 256 MiB 测试文件已就绪'
