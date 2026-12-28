# 运行于本轮临时容器。用户名和主目录与宿主无关。
QA_SSH_PORT="$(docker port "$linux_id" 22/tcp | sed -n 's/^127\.0\.0\.1://p')"
QA_SSH_PASSWORD="$(openssl rand -hex 18)"
export QA_SSH_PORT QA_SSH_PASSWORD
test -n "$QA_SSH_PORT"
docker exec "$linux_id" sh -ec '
  adduser -D -s /bin/bash tester
  mkdir -p /home/tester/.ssh /home/tester/work/subdir /run/sshd /srv/web
  echo remote-ok > /srv/web/index.html
  echo plain > /home/tester/work/sample.txt
  echo remove > "/home/tester/work/delete me"
  chown -R tester:tester /home/tester
  chmod 700 /home/tester/.ssh
  ssh-keygen -A >/dev/null
'
printf 'tester:%s\n' "$QA_SSH_PASSWORD" | docker exec -i "$linux_id" chpasswd
docker exec -i -u tester "$linux_id" sh -c 'umask 077; cat > /home/tester/.ssh/authorized_keys' < "$QA_DIR/linux.pub"
docker exec "$linux_id" httpd -p 127.0.0.1:18321 -h /srv/web
docker exec "$linux_id" /usr/sbin/sshd -o PermitRootLogin=no -o AllowUsers=tester -o PasswordAuthentication=yes -o AllowTcpForwarding=yes -o GatewayPorts=no -E /tmp/sshd.log
docker exec "$linux_id" sh -ec 'wget -qO- http://127.0.0.1:18321/ | grep -q remote-ok; test -f /usr/lib/ssh/sftp-server'
