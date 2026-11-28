#!/usr/bin/env node
/**
 * Warframe 遗物数据库 —— 内置静态服务器（零依赖）
 * ------------------------------------------------------------------
 * Docker 不可用时的回退方案；有 Docker 也能直接先用它看效果。
 *
 * 用法：
 *   node serve.mjs            # 监听 0.0.0.0:8080
 *   node serve.mjs 8090       # 指定端口
 *   node serve.mjs --count    # 只跑一次同步再退出（不常驻）
 *
 * 特性：
 *   - 静态托管本目录（index.html / relics.json / void-data.lua）
 *   - 启动后每 6 小时自动重新同步一次遗物数据（可 --no-refresh 关闭）
 *   - /api/sync 手动触发同步（页面上的「重新同步数据」按钮会打这个）
 *   - /api/status 返回当前数据状态
 */

import http from 'node:http';
import fs from 'node:fs/promises';
import { createReadStream } from 'node:fs';
import path from 'node:path';
import os from 'node:os';
import { fileURLToPath } from 'node:url';
import { execSync } from 'node:child_process';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const args = process.argv.slice(2);
const PORT = Number(args.find((a) => /^\d+$/.test(a)) ?? process.env.PORT ?? 8080);
const AUTO_REFRESH = !args.includes('--no-refresh');
const REFRESH_MS = 6 * 60 * 60 * 1000;

const MIME = {
  '.html': 'text/html; charset=utf-8',
  '.js': 'text/javascript; charset=utf-8',
  '.mjs': 'text/javascript; charset=utf-8',
  '.json': 'application/json; charset=utf-8',
  '.css': 'text/css; charset=utf-8',
  '.lua': 'text/plain; charset=utf-8',
  '.svg': 'image/svg+xml',
  '.png': 'image/png',
  '.ico': 'image/x-icon',
};

let syncState = { running: false, lastRun: null, lastOk: null, message: '未运行' };

/** 调 sync.mjs 做一次同步：优先在进程内 import（最快），失败再退回独立子进程 */
async function runSync() {
  if (syncState.running) return syncState;
  syncState.running = true;
  syncState.message = '同步中…';
  let ok = false;
  let logs = [];
  try {
    // 每次带上时间戳绕过 ESM 模块缓存，保证真的重新拉数据
    const mod = await import(`./sync.mjs?t=${Date.now()}`);
    if (typeof mod.syncOnce !== 'function') throw new Error('sync.mjs 未导出 syncOnce()');
    const r = await mod.syncOnce({ silent: false });
    ok = r.ok;
    logs = r.logs;
  } catch (err) {
    ok = false;
    logs = [String(err?.message || err)];
    // 兜底：起独立进程（某些受限环境下可能 EPERM，那就只能命令行手动跑）
    try {
      const out = execSync(`"${process.execPath}" sync.mjs`, {
        cwd: __dirname, encoding: 'utf8', timeout: 120000, windowsHide: true,
      });
      ok = true;
      logs = out.split('\n');
    } catch (e2) {
      logs.push('子进程兜底也失败：' + String(e2?.message || e2));
    }
  }
  syncState.running = false;
  syncState.lastRun = new Date().toISOString();
  syncState.lastOk = ok;
  syncState.message = ok ? '同步成功' : '同步失败（见 output）';
  syncState.output = logs.join('\n').slice(-2000);
  console.log(`[sync] ${syncState.message}`);
  return syncState;
}

function send(res, code, body, type = 'text/plain; charset=utf-8') {
  res.writeHead(code, { 'Content-Type': type, 'Cache-Control': 'no-store' });
  res.end(body);
}

const server = http.createServer(async (req, res) => {
  const url = new URL(req.url, `http://${req.headers.host}`);

  if (url.pathname === '/api/status') {
    return send(res, 200, JSON.stringify({ ...syncState, dir: __dirname }), MIME['.json']);
  }

  if (url.pathname === '/api/sync') {
    try {
      const st = await runSync();
      return send(res, st.lastOk ? 200 : 500, JSON.stringify(st), MIME['.json']);
    } catch (err) {
      syncState.running = false;
      syncState.message = '同步异常：' + String(err?.message || err);
      return send(res, 500, JSON.stringify(syncState), MIME['.json']);
    }
  }

  // 静态文件
  let p = decodeURIComponent(url.pathname);
  if (p === '/' || p === '') p = '/index.html';
  const full = path.join(__dirname, path.normalize(p).replace(/^(\.\.[/\\])+/, ''));
  if (!full.startsWith(__dirname)) return send(res, 403, 'forbidden');

  try {
    const st = await fs.stat(full);
    if (st.isDirectory()) return send(res, 404, 'not found');
    const ext = path.extname(full).toLowerCase();
    res.writeHead(200, {
      'Content-Type': MIME[ext] ?? 'application/octet-stream',
      'Content-Length': st.size,
      'Cache-Control': ext === '.json' ? 'no-store' : 'no-cache',
    });
    createReadStream(full).pipe(res);
  } catch {
    send(res, 404, 'not found');
  }
});

function localIPs() {
  const out = [];
  for (const [name, addrs] of Object.entries(os.networkInterfaces())) {
    for (const a of addrs ?? []) {
      if (a.family === 'IPv4' && !a.internal) out.push({ name, ip: a.address });
    }
  }
  return out;
}

server.listen(PORT, '0.0.0.0', () => {
  console.log('');
  console.log('  Warframe 遗物数据库 已启动');
  console.log('  ────────────────────────────────────────────');
  console.log(`  本机        http://127.0.0.1:${PORT}/`);
  for (const { name, ip } of localIPs()) {
    console.log(`  局域网 ${name.padEnd(12)} http://${ip}:${PORT}/`);
  }
  console.log('  ────────────────────────────────────────────');
  console.log(`  目录 ${__dirname}`);
  console.log(`  自动同步 ${AUTO_REFRESH ? `每 ${REFRESH_MS / 3600000} 小时` : '已关闭'}`);
  console.log('');
});

if (AUTO_REFRESH) {
  setTimeout(function tick() {
    runSync().finally(() => setTimeout(tick, REFRESH_MS));
  }, 15000).unref?.();
}
