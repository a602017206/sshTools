// Wails 调用可能并发到达 Go。每个会话单独串行发送，前一笔失败时不再提交已排队的回车。
export function createSSHInputQueue() {
  const tails = new Map();
  return (id, write) => {
    const previous = tails.get(id) ?? Promise.resolve();
    const pending = previous.then(write).finally(() => {
      if (tails.get(id) === pending) tails.delete(id);
    });
    tails.set(id, pending);
    return pending;
  };
}
