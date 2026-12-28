# 独立的 OpenSSH 只接受本轮公钥。通过反向 Unix 套接字连接测试引擎，不挂载宿主目录。
QA_ENGINE_USER=engine
engine_id="$(docker run -d --label "aha.qa=$QA_MIDDLEWARE" --name "$QA_MIDDLEWARE-engine" -p 127.0.0.1::22 alpine:3.22 sleep 1800)"
QA_ENGINE_PORT="$(docker port "$engine_id" 22/tcp | sed -n 's/^127\.0\.0\.1://p')"
export QA_ENGINE_USER QA_ENGINE_PORT
test -n "$QA_ENGINE_PORT"
docker exec "$engine_id" apk add --no-cache openssh-server >"$QA_DIR/packages-engine"
docker exec "$engine_id" sh -ec '
  adduser -D engine
  mkdir -p /home/engine/.ssh /run/sshd
  chown -R engine:engine /home/engine
  chmod 700 /home/engine/.ssh
  ln -s /home/engine/engine.sock /var/run/docker.sock
  ssh-keygen -A >/dev/null
'
printf 'engine:%s\n' "$(openssl rand -hex 24)" | docker exec -i "$engine_id" chpasswd
docker exec -i -u engine "$engine_id" sh -c 'umask 077; cat > /home/engine/.ssh/authorized_keys' < "$QA_DIR/engine.pub"
docker exec "$engine_id" /usr/sbin/sshd -o AllowUsers=engine -o AuthenticationMethods=publickey -o PasswordAuthentication=no -o KbdInteractiveAuthentication=no -o MaxSessions=0 -o AllowTcpForwarding=yes -o GatewayPorts=no -o StreamLocalBindUnlink=yes -o AllowStreamLocalForwarding=yes -o AllowAgentForwarding=no -o LogLevel=DEBUG1 -E /tmp/engine.log
printf '[127.0.0.1]:%s %s\n' "$QA_ENGINE_PORT" "$(docker exec "$engine_id" cat /etc/ssh/ssh_host_ed25519_key.pub)" > "$QA_DIR/known_hosts"
ssh -F /dev/null -o ExitOnForwardFailure=yes -o IdentitiesOnly=yes -o BatchMode=yes -o StrictHostKeyChecking=yes -o UserKnownHostsFile="$QA_DIR/known_hosts" -i "$QA_DIR/engine" -p "$QA_ENGINE_PORT" -N -R "/home/engine/engine.sock:$QA_DOCKER_SOCKET" engine@127.0.0.1 &
engine_pid=$!
for ((i=0;i<30;i++));do
  if docker exec "$engine_id" test -S /var/run/docker.sock;then break;fi
  kill -0 "$engine_pid"
  sleep 0.2
done
docker exec "$engine_id" test -S /var/run/docker.sock
