#!/usr/bin/env node
// Development-only OSC receiver. It is not part of the web console.
import dgram from 'node:dgram';
import process from 'node:process';

function usage() {
  console.log(`OSC mock receiver (development only)

Usage:
  node scripts/osc-mock.mjs [options]

Options:
  --listen <address>  listen address, default 127.0.0.1:9000
  --once              exit after one message
  -v, --verbose       print raw bytes
  -h, --help          show this help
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
      console.error(`Unknown argument: ${arg}`);
      usage();
      process.exit(2);
    }
  }
  return options;
}

function splitListen(value) {
  const lastColon = value.lastIndexOf(':');
  if (lastColon <= 0) throw new Error('listen address must be address:port');
  const host = value.slice(0, lastColon);
  const port = Number(value.slice(lastColon + 1));
  if (!Number.isInteger(port) || port < 1 || port > 65535) throw new Error('invalid listen port');
  return { host, port };
}

function readPaddedString(buffer, offset) {
  let end = offset;
  while (end < buffer.length && buffer[end] !== 0) end++;
  if (end >= buffer.length) throw new Error('unterminated string');
  const value = buffer.toString('utf8', offset, end);
  const next = Math.ceil((end + 1) / 4) * 4;
  if (next > buffer.length) throw new Error('incomplete string padding');
  return { value, next };
}

function decodeOsc(buffer) {
  const addressResult = readPaddedString(buffer, 0);
  const address = addressResult.value;
  if (address === '#bundle') return { address, tags: '#bundle', args: [] };
  const tagResult = readPaddedString(buffer, addressResult.next);
  const tags = tagResult.value;
  if (!tags.startsWith(',')) throw new Error('missing OSC type tags');
  let offset = tagResult.next;
  const args = [];
  for (const tag of tags.slice(1)) {
    if (tag === 'i') {
      if (offset + 4 > buffer.length) throw new Error('incomplete integer argument');
      args.push(buffer.readInt32BE(offset));
      offset += 4;
    } else if (tag === 'f') {
      if (offset + 4 > buffer.length) throw new Error('incomplete float argument');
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
      if (offset + 4 > buffer.length) throw new Error('incomplete blob argument');
      const size = buffer.readInt32BE(offset);
      offset += 4;
      args.push(`<blob ${size} bytes>`);
      offset += Math.ceil(Math.max(0, size) / 4) * 4;
    } else {
      throw new Error(`unsupported OSC type: ${tag}`);
    }
  }
  return { address, tags: tags.slice(1), args };
}

const options = parseArgs(process.argv.slice(2));
const { host, port } = splitListen(options.listen);
const socket = dgram.createSocket('udp4');

socket.on('error', (error) => {
  console.error(`OSC receiver error: ${error.message}`);
  socket.close();
  process.exit(1);
});

socket.on('message', (raw, remote) => {
  try {
    const message = decodeOsc(raw);
    const values = message.args.length === 0 ? '(no arguments)' : message.args.join(' ');
    const typeText = message.tags && message.tags !== '#bundle' ? `  type=${message.tags}` : '';
    console.log(`[${new Date().toLocaleTimeString('zh-CN', { hour12: false })}] ${message.address}  ${values}${typeText}  source=${remote.address}:${remote.port}`);
    if (options.verbose) console.log(`        raw=${raw.toString('hex').match(/.{1,2}/g)?.join(' ') ?? ''}`);
    if (options.once) {
      socket.close();
      process.exit(0);
    }
  } catch (error) {
    console.error(`[${new Date().toLocaleTimeString('zh-CN', { hour12: false })}] failed to parse packet: ${error.message}`);
  }
});

socket.bind(port, host, () => {
  console.log(`OSC mock receiver listening on ${host}:${port}`);
  console.log('Keep this window open and point the VRChat interaction target at the same address and port.');
  console.log('Press Ctrl+C to exit.');
});
