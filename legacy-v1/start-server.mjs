#!/usr/bin/env node
/** 后台启动 serve.mjs，并把日志写到 serve.log，进程脱离当前 shell 存活。 */
import { spawn } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';

const dir = 'E:/AGENT/warframe/wiki';
const log = path.join(dir, 'serve.log');
const out = fs.openSync(log, 'a');
const child = spawn(process.execPath, ['serve.mjs', '8080'], {
  cwd: dir,
  detached: true,
  stdio: ['ignore', out, out],
  windowsHide: true,
});
child.unref();
console.log('spawned pid=' + child.pid + ' log=' + log);
