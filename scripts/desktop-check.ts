/**
 * 桌面版自检入口：找到 desktop/dist 里带发版号的那个 exe，跑 --selftest。
 *
 * 为什么需要它：exe 名字里带版本号（WarframeRelicDesktop-v1.0.0.exe），
 * package.json 里没法写死路径。这个脚本自动挑最新构建的 exe 再去调。
 *
 * 用法：
 *   node scripts/desktop-check.ts             # 跑 --selftest（静态服务 + /api）
 *   node scripts/desktop-check.ts --webview   # 跑 --webview-selftest（真起窗口）
 */
import { spawnSync } from 'node:child_process';
import { existsSync, readdirSync, statSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const ROOT = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const DIST = join(ROOT, 'desktop', 'dist');

function pickExe(): string {
  if (!existsSync(DIST)) {
    fail(`找不到 ${DIST}，先构建：powershell -ExecutionPolicy Bypass -File desktop\\build-desktop.ps1`);
  }
  const candidates = readdirSync(DIST)
    .filter((name) => /^WarframeRelicDesktop(-v[\d.]+)?\.exe$/i.test(name))
    .map((name) => join(DIST, name))
    .sort((a, b) => statSync(b).mtimeMs - statSync(a).mtimeMs);

  if (!candidates.length) {
    fail(`在 ${DIST} 里没找到 WarframeRelicDesktop*.exe，先构建桌面版`);
  }
  return candidates[0];
}

function fail(message: string): never {
  console.error(`✗ ${message}`);
  process.exit(1);
}

const exe = pickExe();
const flag = process.argv.includes('--webview') ? '--webview-selftest' : '--selftest';
const name = exe.slice(DIST.length + 1);

console.log(`▸ ${name}  ${flag}`);
const result = spawnSync(exe, [flag], { stdio: 'inherit', cwd: DIST });

if (result.error) fail(`无法启动 ${name}：${result.error.message}`);
process.exit(result.status ?? 1);
