#!/usr/bin/env node
// Development-only OSC receiver. It is not part of the web console.
import dgram from 'node:dgram';
import process from 'node:process';

function usage() {
  console.log(`OSC 模拟接收器（开发用）

用法：
  node scripts/osc-mock.mjs [选项]

选项：
  --listen <地址>   监听地址，默认 127.0.0.1:9000
  --once            收到一条消息后退出
  -v, --verbose     打印原始字节
  -h, --help        显示帮助
`);
}

function parseArgs(argv) {
  const options = { listen: '127.0.0.1:9000', once: false, verbose: false };
  for (let index = 0; index < argv.length; index++) {
    const arg = argv[index];
    if (arg === '--listen') {
      options.listen = argv[++index] ?? '';
    } else if (arg === '--once') {
      options.once = true;
    } else if (arg === '-v' || arg === '--verbose') {
      options.verbose = true;
    } else if (arg === '-h' || arg === '--help') {
      usage();
      process.exit(0);
    } else {
      console.error(`未知参数：${arg}`);
      usage();
      process.exit(2);
    }
  }
  return options;
}

function splitListen(value) {
  const lastColon = value.lastIndexOf(':');
  if (lastColon <= 0) throw new Error('监听地址需为 地址:端口');
  const host = value.slice(0, lastColon);
  const port = Number(value.slice(lastColon + 1));
  if (!Number.isInteger(port) || port < 1 || port > 65535) throw new Error('监听端口无效');
  return { host, port };
}

function readPaddedString(buffer, offset) {
  let end = offset;
  while (end < buffer.length && buffer[end] !== 0) end++;
  if (end >= buffer.length) throw new Error('字符串未结束');
  const value = buffer.toString('utf8', offset, end);
  const next = Math.ceil((end + 1) / 4) * 4;
  if (next > buffer.length) throw new Error('字符串补位不完整');
  return { value, next };
}

function decodeOsc(buffer) {
  const addressResult = readPaddedString(buffer, 0);
  const address = addressResult.value;
  if (address === '#bundle') return { address, tags: '#bundle', args: [] };
  const tagResult = readPaddedString(buffer, addressResult.next);
  const tags = tagResult.value;
  if (!tags.startsWith(',')) throw new Error('缺少 OSC 类型标签');
  let offset = tagResult.next;
  const args = [];
  for (const tag of tags.slice(1)) {
    if (tag === 'i') {
      if (offset + 4 > buffer.length) throw new Error('整数参数不完整');
      args.push(buffer.readInt32BE(offset));
      offset += 4;
    } else if (tag === 'f') {
      if (offset + 4 > buffer.length) throw new Error('浮点参数不完整');
      args.push(buffer.readFloatBE(offset));
      offset += 4;
    } else if (tag === 's') {
      const result = readPaddedString(buffer, offset);
      args.push(result.value);
      offset = result.next;
    } else if (tag === 'T') {
      args.push(true);
    } else if (tag === 'F') {
      args.push(false);
    } else if (tag === 'N') {
      args.push(null);
    } else if (tag === 'b') {
      if (offset + 4 > buffer.length) throw new Error('二进制参数不完整');
      const size = buffer.readInt32BE(offset);
      offset += 4;
      args.push(`<blob ${size} bytes>`);
      offset += Math.ceil(Math.max(0, size) / 4) * 4;
    } else {
      throw new Error(`不支持的 OSC 类型：${tag}`);
    }
  }
  return { address, tags: tags.slice(1), args };
}

const options = parseArgs(process.argv.slice(2));
const { host, port } = splitListen(options.listen);
const socket = dgram.createSocket('udp4');

socket.on('error', (error) => {
  console.error(`OSC 接收器出错：${error.message}`);
  socket.close();
  process.exit(1);
});

socket.on('message', (raw, remote) => {
  try {
    const message = decodeOsc(raw);
    const values = message.args.length === 0 ? '(无参数)' : message.args.join(' ');
    const typeText = message.tags && message.tags !== '#bundle' ? `  类型=${message.tags}` : '';
    console.log(`[${new Date().toLocaleTimeString('zh-CN', { hour12: false })}] ${message.address}  ${values}${typeText}  来源=${remote.address}:${remote.port}`);
    if (options.verbose) console.log(`        raw=${raw.toString('hex').match(/.{1,2}/g)?.join(' ') ?? ''}`);
    if (options.once) {
      socket.close();
      process.exit(0);
    }
  } catch (error) {
    console.error(`[${new Date().toLocaleTimeString('zh-CN', { hour12: false })}] 无法解析的数据：${error.message}`);
  }
});

socket.bind(port, host, () => {
  console.log(`OSC 模拟接收器已启动：${host}:${port}`);
  console.log('保持此窗口开启；把 VRChat 互动目标设为同一地址和端口。');
  console.log('按 Ctrl+C 退出。');
});
