/**
 * 跑 release/ 里最新的 exe 的 --selftest，并把退出码透传。
 *
 * 用法：
 *   node scripts/app-check.ts
 *
 * 为什么要有它：窗口类应用的正确性无法在沙箱里截图验证，--selftest 是唯一的
 * 自动验收通道。它不开窗口、不监听端口，只跑纯逻辑检查并打印逐项结果与末行
 * RESULT OK / RESULT FAIL，所以能安全地在构建脚本之后跑。
 *
 * 子进程一律 stdio: 'inherit'：沙箱里带管道 stdio 会 EPERM。
 */
import { spawnSync } from 'node:child_process';
import { existsSync, readdirSync, statSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const ROOT = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const RELEASE_DIR = join(ROOT, 'release');
/** 发布产物名：WarframeRelicDB.exe 或 WarframeRelicDB-v<版本>.exe */
const EXE_RE = /^WarframeRelicDB(-v[\d.]+)?\.exe$/i;

/** 在 release/ 里按 mtime 取最新的 exe；找不到返回 undefined */
function latestExe() {
  if (!existsSync(RELEASE_DIR)) return undefined;
  let best;
  for (const name of readdirSync(RELEASE_DIR)) {
    if (!EXE_RE.test(name)) continue;
    const path = join(RELEASE_DIR, name);
    const stat = statSync(path);
    if (!stat.isFile()) continue;
    if (!best || stat.mtimeMs > best.mtimeMs) best = { path, mtimeMs: stat.mtimeMs };
  }
  return best?.path;
}

function main() {
  const exe = latestExe();
  if (!exe) {
    console.error(`✗ ${RELEASE_DIR} 里没有 WarframeRelicDB*.exe。先跑：node scripts/build-app.mjs`);
    process.exit(1);
  }

  console.log(`▸ 自检：${exe}`);
  const result = spawnSync(exe, ['--selftest'], { cwd: RELEASE_DIR, stdio: 'inherit' });
  if (result.error) {
    console.error(`✗ 无法启动 ${exe}：${result.error.message}`);
    process.exit(1);
  }
  const code = result.status ?? 1;
  if (code !== 0) console.error(`✗ 自检失败（退出码 ${code}）`);
  process.exit(code);
}

main();
