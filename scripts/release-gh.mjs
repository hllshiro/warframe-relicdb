/**
 * 用 GitHub CLI 发一个 release：把 release/WarframeRelicDB.exe 传上去，正文取
 * CHANGELOG.user.md（用户视角那份）。开发视角的 CHANGELOG.md 只用来校验版本节。
 *
 * 用法：
 *   node scripts/release-gh.mjs              # 用 version.json 的版本号发版
 *   node scripts/release-gh.mjs --draft      # 发成草稿（自己复核后再点发布）
 *   node scripts/release-gh.mjs --dry        # 只打印将执行的命令
 *
 * 为什么用 gh 而不是 git push：沙箱里 git 走管道调 ssh 会失败（signal pipe），
 * 而 gh 直接用 GitHub API 建 tag 与上传资产，一次 HTTP 搞定。
 *
 * 发版前必须已经：
 *   1. version.json 与 CHANGELOG 顶部版本一致
 *   2. node scripts/build-app.mjs 生成了 release/WarframeRelicDB.exe
 *   3. 本地打过 annotated tag（gh 会用它，没有就让 GitHub 自己建）
 */
import { execFileSync } from 'node:child_process';
import { existsSync, readFileSync, writeFileSync, rmSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const ROOT = join(dirname(fileURLToPath(import.meta.url)), '..');
const EXE = join(ROOT, 'release', 'WarframeRelicDB.exe');
const NOTES = join(ROOT, 'release', '.notes.md');

const args = new Set(process.argv.slice(2));

function readVersion() {
  const { version } = JSON.parse(readFileSync(join(ROOT, 'version.json'), 'utf8'));
  if (!/^\d+\.\d+\.\d+$/.test(version ?? '')) {
    throw new Error(`version.json 里的版本号不合法：${JSON.stringify(version)}`);
  }
  return version;
}

/** 从 CHANGELOG 里切出某个版本那一节（到下一个 `## ` 之前）。 */
function sectionOf(changelog, version) {
  const lines = changelog.split(/\r?\n/);
  const head = `## [${version}]`;
  const start = lines.findIndex((line) => line.startsWith(head));
  if (start < 0) throw new Error(`CHANGELOG.user.md 里找不到 ${head}`);
  let end = lines.length;
  for (let i = start + 1; i < lines.length; i += 1) {
    if (lines[i].startsWith('## ')) {
      end = i;
      break;
    }
  }
  return lines.slice(start + 1, end).join('\n').trim();
}

function main() {
  const version = readVersion();
  const tag = `v${version}`;

  if (!existsSync(EXE)) {
    throw new Error(`找不到 ${EXE}。先跑：node scripts/build-app.mjs`);
  }
  const notes = sectionOf(readFileSync(join(ROOT, 'CHANGELOG.user.md'), 'utf8'), version);
  if (notes.length < 20) {
    throw new Error(`CHANGELOG.user.md 里 v${version} 的小节太短（${notes.length} 字），先补内容`);
  }
  writeFileSync(NOTES, `${notes}\n`, 'utf8');

  const cmd = [
    'release', 'create', tag, EXE,
    '--title', `${tag} Warframe 资料库`,
    '--notes-file', NOTES,
  ];
  if (args.has('--draft')) cmd.push('--draft');

  console.log(`▸ gh ${cmd.join(' ')}`);
  if (args.has('--dry')) {
    console.log('（--dry：没有真的执行）');
    return;
  }
  try {
    execFileSync('gh', cmd, { cwd: ROOT, stdio: 'inherit' });
  } finally {
    rmSync(NOTES, { force: true });
  }
  console.log(`✓ 发布完成：https://github.com/hllshiro/warframe-relicdb/releases/tag/${tag}`);
}

try {
  main();
} catch (err) {
  console.error(`✗ ${err instanceof Error ? err.message : String(err)}`);
  process.exitCode = 1;
}
