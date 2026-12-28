inside_id="$(docker network create "$QA_MIDDLEWARE-inner")"
middle_id="$(docker run -d --network "$network_id" --network-alias qa-middle --label "aha.qa=$QA_MIDDLEWARE" --name "$QA_MIDDLEWARE-middle" alpine:3.22 sleep 1800)"
docker network connect "$inside_id" "$middle_id"
test -z "$(docker port "$middle_id")"
docker exec "$middle_id" apk add --no-cache openssh-server >"$QA_DIR/packages-middle"
docker exec "$middle_id" sh -ec 'adduser -D tester; mkdir -p /run/sshd; ssh-keygen -A >/dev/null'
printf 'tester:%s\n' "$QA_SSH_PASSWORD" | docker exec -i "$middle_id" chpasswd
docker exec "$middle_id" /usr/sbin/sshd -o PermitRootLogin=no -o AllowUsers=tester -o AllowTcpForwarding=yes -E /tmp/middle.log
# 第二个守护进程持有不同的主机密钥，仅模拟入口换钥，禁止登录。
docker exec "$linux_id" ssh-keygen -q -t ed25519 -N '' -f /tmp/alternate
docker exec "$linux_id" /usr/sbin/sshd -p 2222 -h /tmp/alternate -o PidFile=/tmp/alternate.pid -o DenyUsers='*' -E /tmp/alternate.log
QA_ALT_PORT="$(docker port "$linux_id" 2222/tcp | sed -n 's/^127\.0\.0\.1://p')"
test -n "$QA_ALT_PORT"
export QA_ALT_PORT
