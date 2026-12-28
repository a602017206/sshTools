import { stringify } from 'lossless-json';
import { parsePreciseJSON } from './nativeDatabaseOperations.js';

// 星号标记需要写入确认的命令。只读权限仍由 Go 服务逐条校验。
const manual = `PING [message]|测试连接
ECHO message|原样返回参数
TIME|服务器时间
DBSIZE|当前库键数量
INFO [section]|实例运行信息
SCAN cursor [MATCH pattern] [COUNT n] [TYPE type]|从游标 0 开始增量扫描
KEYS pattern|匹配键名，大库建议用 SCAN
TYPE key|键类型
TTL key|剩余秒数，-1 表示没有过期时间，-2 表示不存在
PTTL key|剩余毫秒数
EXISTS key [key ...]|存在的键数量
MEMORY USAGE key|键占用的内存字节数
OBJECT ENCODING key|查看底层编码
GET key|读取字符串
GETRANGE key start end|读取指定字节范围
MGET key [key ...]|读取多个字符串
STRLEN key|字符串字节数
*SET key value [EX seconds / PX ms] [NX / XX]|写入字符串，带空格的值请加引号
*MSET key value [key value ...]|写入多个字符串
*SETEX key seconds value|写入带过期时间的字符串
*INCR key|整数加一
*INCRBY key increment|整数增加指定值
*DECR key|整数减一
*APPEND key value|追加内容
*EXPIRE key seconds|设置过期秒数
*PERSIST key|取消过期时间
*RENAME key newkey|重命名，可能覆盖目标键
*DEL key [key ...]|删除一个或多个键
*UNLINK key [key ...]|异步释放删除的键
HGET key field|读取单个字段
HMGET key field [field ...]|读取多个字段
HGETALL key|查看全部字段和值
HKEYS key|列出字段名
HVALS key|列出字段值
HLEN key|字段数量
HEXISTS key field|检查字段是否存在
HSCAN key cursor [MATCH pattern] [COUNT n]|增量扫描字段
*HSET key field value [field value ...]|写入字段
*HDEL key field [field ...]|删除字段
LRANGE key start stop|按下标查看列表，0 -1 表示全部
LLEN key|列表长度
LINDEX key index|按下标读取元素
*LPUSH key value [value ...]|从左侧插入
*RPUSH key value [value ...]|从右侧插入
*LPOP key [count]|弹出左端元素
*RPOP key [count]|弹出右端元素
*LSET key index value|替换列表元素
*LREM key count value|移除匹配元素
SMEMBERS key|查看集合成员
SCARD key|集合大小
SISMEMBER key member|检查成员是否存在
SSCAN key cursor [MATCH pattern] [COUNT n]|增量扫描成员
*SADD key member [member ...]|添加集合成员
*SREM key member [member ...]|删除集合成员
ZRANGE key start stop [WITHSCORES]|查看有序集合，可同时读取分值
ZREVRANGE key start stop [WITHSCORES]|按分值倒序查看
ZRANGEBYSCORE key min max [WITHSCORES]|按分值范围读取
ZCARD key|有序集合大小
ZSCORE key member|读取成员分值
ZRANK key member|读取成员排名
ZSCAN key cursor [MATCH pattern] [COUNT n]|增量扫描成员和分值
*ZADD key score member [score member ...]|写入成员及分值
*ZREM key member [member ...]|移除有序集合成员
XLEN key|消息数量
XRANGE key start end [COUNT n]|正序查看消息，范围可用 - +
XREVRANGE key end start [COUNT n]|倒序查看消息，范围可用 + -
XINFO STREAM key|查看消息流元数据，也可用 GROUPS 或 CONSUMERS
XPENDING key group [start end count]|查看待确认消息
*XADD key * field value [field value ...]|追加消息并自动生成 ID
*XDEL key id [id ...]|删除指定消息
*XACK key group id [id ...]|确认已处理的消息
JSON.GET key [path]|读取 JSON 文档
JSON.TYPE key [path]|查看 JSON 类型
*JSON.SET key path json|写入 JSON，建议用单引号包裹文档`;

export const commands = new Map(manual.split('\n').map(line => {
  const [usage, info] = line.replace(/^\*/, '').split('|');
  const label = usage.split(' ')[0];
  return [label, { label, usage, info, write:line.startsWith('*') }];
}));

export function describeCommand(line) {
  return commands.get(line.trimStart().split(/\s+/,1)[0].toUpperCase());
}

const sensitive = /^(?:['"]|auth\b|hello\b|acl\b|config\b|migrate\b|client\b|sentinel\b)/i;

export function redisEditorContext(source) {
  return source.split(/\r?\n/).filter(line => !sensitive.test(line.trimStart())).join('\n');
}

export function redisLines(source) {
  const lines = source.split(/\r?\n/).map(s => s.trim()).filter(s => s && !s.startsWith('#'));
  if (lines.length > 50) throw new Error('每批最多执行 50 条命令，请分批或选中部分行');
  // 不允许切库或开启事务失败后，剩余写命令仍在原库逐条生效。
  if (lines.length > 1 && lines.some(line => /^["']?(?:SELECT|AUTH|HELLO|MULTI|EXEC|WATCH|UNWATCH|DISCARD)["']?(?:\s|$)/i.test(line))) {
    throw new Error('整批未执行。请用逻辑库选择器切库，批量执行不支持认证、切库或事务命令');
  }
  return lines.map(command => {
    const meta = describeCommand(command);
    const reusable = !sensitive.test(command);
    return {command, title:reusable ? command : '敏感命令（已隐藏）', reusable, write:meta?.write ?? true};
  });
}

export function recordCommand(history, database, item) {
  if (!item.reusable || item.command.length > 8192) return history;
  const {command} = item;
  return [{database,command}, ...history.filter(h => h.database !== database || h.command !== command)].slice(0,100);
}

export function renderRedisReply(content) {
  const {result} = parsePreciseJSON(content);
  if (result === null) return '(nil)';
  if (result === '') return '""';
  return typeof result === 'string' ? result : stringify(result,null,2);
}

export function redisSuggestions(before, keys) {
  const prefix = before.trimStart();
  if (prefix.startsWith('#')) return [];
  if (!/\s/.test(prefix)) {
    return Array.from(commands.values(), ({label,usage,info}) =>
      ({label, type:'keyword', detail:usage.slice(label.length), info, apply:usage === label ? label : label + ' '}));
  }
  const meta = describeCommand(prefix);
  if (!meta) return [];
  const parts = prefix.split(/\s+/);
  const arg = parts.length - 1;
  const slot = meta.usage.split(' ')[arg];
  if (slot === 'key' || ['MGET','DEL','UNLINK','EXISTS'].includes(meta.label)) {
    return keys.filter(k => k.name).map(({name,type}) => ({
      label:name, detail:type, type:'variable',
      apply:/[\s"'\\]/.test(name) ? JSON.stringify(name) : name
    }));
  }
  const options = {
    INFO:['memory','stats','replication','clients','server','keyspace','cpu'],
    XINFO:['STREAM','GROUPS','CONSUMERS'],
    SCAN:['MATCH','COUNT','TYPE'], SET:['EX','PX','NX','XX','KEEPTTL','GET'],
    ZRANGE:['WITHSCORES','REV','BYSCORE','LIMIT'], XRANGE:['COUNT'], XREVRANGE:['COUNT']
  };
  return slot && /^[a-z]/.test(slot) ? [] : (options[meta.label] || []).map(label => ({label,type:'keyword'}));
}
