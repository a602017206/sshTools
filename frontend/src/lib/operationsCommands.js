/** 内置命令目录。仅生成可检查的单行输入，不访问 Shell 或保存用户参数。 */
const port = { label: '端口', example: '8080', min: 1, max: 65535 };
const pid = { label: '进程 PID', example: '1', min: 1, max: 2147483647 };
const linux = [
  ['port', '网络', '查看端口占用', "ss -lntup 'sport = :{n}'", '列出监听这个端口的 TCP 和 UDP 进程。部分进程名需要额外权限。', port],
  ['listen', '网络', '所有监听端口', 'ss -lntup', '查看服务监听地址、端口、进程名和 PID。'],
  ['sockets', '网络', '连接状态统计', 'ss -s', '查看 TCP、UDP、TIME_WAIT 和已建立连接数。'],
  ['routes', '网络', '网卡地址与路由', 'ip -br addr && ip route', '显示网络接口状态、IP 地址和默认路由。'],
  ['signals', '进程', '系统信号列表', 'kill -l', '仅列出当前系统信号名称，不向进程发送信号。'],
  ['pending', '进程', '进程信号掩码', "grep -E '^(Name|Pid|Sig|ShdPnd)' /proc/{n}/status", '查看排队、阻塞、忽略和捕获的信号位图。', pid],
  ['proc', '进程', '进程资源与运行时间', 'ps -p {n} -o pid,ppid,user,stat,etime,%cpu,%mem,comm', '定位进程的父进程、用户、状态和资源占用。', pid],
  ['cpu', '进程', 'CPU 占用最高的进程', 'ps -eo pid,user,%cpu,%mem,comm --sort=-%cpu | head -n 16', '列出 CPU 占用前 15 名。'],
  ['model', '硬件', '服务器硬件型号', 'cat /sys/class/dmi/id/{sys_vendor,product_name,product_version}', '读取厂商、设备型号和版本。适用于支持 DMI 的 Linux 主机和 Bash。'],
  ['cpu-model', '硬件', 'CPU 型号与架构', 'lscpu', '查看处理器、核心、线程和虚拟化信息。'],
  ['memory', '硬件', '内存与交换空间', 'free -h', '关注 available、缓存和 Swap 使用量。'],
  ['gpu', '显卡', 'NVIDIA 显卡信息', 'nvidia-smi', '查看 GPU 型号、驱动、温度、显存和计算进程。需要 NVIDIA 驱动。'],
  ['gpu-load', '显卡', 'GPU 利用率与显存', 'nvidia-smi --query-gpu=index,name,utilization.gpu,memory.used,memory.total,temperature.gpu --format=csv', '按显卡汇总核心负载、显存和温度。'],
  ['display', '显卡', 'PCI 显卡与驱动', "lspci -nnk | grep -EA3 'VGA|3D|Display'", '识别 NVIDIA、AMD 与 Intel 显卡及内核模块。需要 pciutils。'],
  ['system', '系统', '系统版本与负载', 'cat /etc/os-release && uname -r && uptime', '检查发行版、内核、运行时间和平均负载。'],
  ['disk', '系统', '磁盘与 inode 用量', 'df -hT && df -ih', '同时排查磁盘空间和 inode 耗尽。'],
  ['blocks', '系统', '块设备与挂载点', 'lsblk -o NAME,SIZE,TYPE,FSTYPE,MOUNTPOINT,MODEL', '按层级显示设备、分区、文件系统和磁盘型号。'],
  ['services', '系统', '异常服务', 'systemctl --failed --no-pager', '列出 systemd 中的失败单元。'],
  ['journal', '系统', '近期系统错误', 'journalctl -p err -b -n 80 --no-pager', '读取本次启动后最近 80 条错误日志。'],
  ['docker', '容器', '容器资源快照', 'docker stats --no-stream', '查看 Docker 容器的 CPU、内存、网络与磁盘统计。'],
  ['podman', '容器', 'Podman 容器列表', 'podman ps -a', '查看当前用户的所有容器与端口。'],
  ['pods', '容器', 'Kubernetes 工作负载', 'kubectl get pods -A -o wide', '列出当前上下文各命名空间的 Pod 状态、节点与重启次数。']
];
const mac = [
  ['port', '网络', '查看端口占用', 'lsof -nP -i :{n}', '查看使用指定 TCP 或 UDP 端口的进程。', port],
  ['listen', '网络', '所有 TCP 监听端口', 'lsof -nP -iTCP -sTCP:LISTEN', '查询监听地址与进程。'],
  ['signals', '进程', '系统信号列表', 'kill -l', '仅列出当前系统信号名称。'],
  ['proc', '进程', '进程资源与运行时间', 'ps -p {n} -o pid,ppid,user,state,etime,%cpu,%mem,comm', '查看指定 PID 的状态。', pid],
  ['model', '硬件', '硬件型号与配置', 'sysctl hw.model machdep.cpu.brand_string hw.memsize hw.ncpu', '查看机型、芯片、内存和逻辑核心数。'],
  ['display', '显卡', '显卡与显示器信息', 'system_profiler SPDisplaysDataType', '查看 GPU 型号、显示器和分辨率。'],
  ['system', '系统', '系统版本与负载', 'sw_vers && uptime', '查看 macOS 版本和系统负载。'],
  ['disk', '系统', '磁盘空间', 'df -h', '查看分区可用空间。']
];
const windows = [
  ['port', '网络', '查看端口占用', 'Get-NetTCPConnection -LocalPort {n} | Select-Object LocalAddress,State,OwningProcess', '查看本地端口及进程 PID。', port],
  ['listen', '网络', '所有 TCP 监听端口', 'Get-NetTCPConnection -State Listen | Sort-Object LocalPort', '按端口排序查看。'],
  ['proc', '进程', '进程资源信息', 'Get-Process -Id {n}', '查看指定 PID 的进程。', pid],
  ['model', '硬件', '硬件型号与内存', 'Get-CimInstance Win32_ComputerSystem | Select-Object Manufacturer,Model,TotalPhysicalMemory', '查看主机厂商、硬件型号与内存。'],
  ['display', '显卡', '显卡信息与驱动', 'Get-CimInstance Win32_VideoController | Select-Object Name,DriverVersion,VideoProcessor', '查看显卡型号和驱动版本。'],
  ['disk', '系统', '磁盘空间', 'Get-PSDrive -PSProvider FileSystem', '列出文件系统卷和可用空间。']
];

export const commandSystems = { Linux: linux, macOS: mac, PowerShell: windows };

/** 返回匹配当前平台、类别及关键词的内置条目，收藏只按稳定 ID 过滤。 */
export function operationsCommands(system, category = '', query = '', favorites = []) {
  const words = query.toLowerCase().trim().split(/\s+/);
  return (commandSystems[system] || []).map(([key, group, title, command, help, parameter]) =>
    ({ id: system + '/' + key, group, title, command, help, parameter })
  ).filter(item => (category === '收藏' ? favorites.includes(item.id) : !category || category === item.group)
    && words.every(word => [item.title, item.command, item.help, item.group].join(' ').toLowerCase().includes(word)));
}

/** 禁止自由拼接 Shell 参数，不接受换行、控制符、符号和超出范围的数字。 */
export function commandPreview(item, value) {
  if (!item || /[\x00-\x1f\x7f]/.test(item.command)) return '';
  const param = item.parameter;
  if (!param) return item.command;
  if (!/^[0-9]+$/.test(value) || Number(value) < param.min || Number(value) > param.max) return '';
  return item.command.replace('{n}', String(Number(value)));
}

/** 远端系统不能从本机平台推断。仅为本地 Shell 提供平台默认值。 */
export function initialCommandSystem(local, platform) {
  if (local && /Mac/i.test(platform)) return 'macOS';
  if (local && /^Win/i.test(platform)) return 'PowerShell';
  return 'Linux';
}
