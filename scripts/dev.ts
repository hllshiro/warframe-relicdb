/**
 * 开发模式：同时启动 Vite 开发服务器（4173）与 API 服务器（4173）。
 * Vite 会把 /api 代理到 API 服务器（见 vite.config.ts），所以只开 4173 就能全功能调试。
 *
 *   node scripts/dev.ts
 */
import { spawn } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import path from 'node:path';

const ROOT = path.resolve(fileURLToPath(import.meta.url), '..', '..');
const API_PORT = Number(process.env.API_PORT ?? 4173);

const children: Array<{ name: string; child: ReturnType<typeof spawn> }> = [];

function start(name: string, command: string, args: string[], env: NodeJS.ProcessEnv = {}): void {
  const child = spawn(command, args, {
    cwd: ROOT,
    stdio: 'inherit',
    shell: process.platform === 'win32',
    env: { ...process.env, ...env },
  });
  children.push({ name, child });
  child.on('exit', (code) => {
    if (code !== 0 && code !== null) console.error(`[dev] ${name} 退出，code=${code}`);
  });
}

console.log('▸ 启动 API 服务器…');
start('api', process.execPath, ['server/index.ts'], { PORT: String(API_PORT) });

console.log('▸ 启动 Vite…');
start('vite', process.platform === 'win32' ? 'pnpm.cmd' : 'pnpm', ['exec', 'vite'], {
  API_PORT: String(API_PORT),
});

function shutdown(): void {
  for (const { name, child } of children) {
    if (!child.killed) {
      console.log(`[dev] 停止 ${name}`);
      child.kill();
    }
  }
  process.exit(0);
}

process.on('SIGINT', shutdown);
process.on('SIGTERM', shutdown);
