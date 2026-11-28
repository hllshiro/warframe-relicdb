/**
 * 发版助手：校验 → 提交 → 打 tag。
 *
 * 发版规则（也写在 CHANGELOG.md 顶部）：
 *   1) 改 desktop/version.json 的 version
 *   2) 在 CHANGELOG.md 顶部写一节 ## [x.y.z] - YYYY-MM-DD
 *   3) 重新构建 exe
 *   4) node scripts/release.ts -m "一句话说明"
 *
 * 用法：
 *   node scripts/release.ts --check          # 只校验，不改任何东西
 *   node scripts/release.ts -m "发版说明"     # 校验 → 提交 CHANGELOG → 打 v<版本> tag
 *   node scripts/release.ts -m "..." --dry   # 走完校验，打印将要执行的命令但不执行
 */
import { spawnSync } from 'node:child_process';
import { existsSync, readFileSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const ROOT = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const VERSION_FILE = join(ROOT, 'desktop', 'version.json');
const CHANGELOG_FILE = join(ROOT, 'CHANGELOG.md');

const problems: string[] = [];
const notes: string[] = [];

function fail(message: string): void {
  problems.push(message);
}

function parseArgs(argv: string[]): { check: boolean; dry: boolean; message: string } {
  let check = false;
  let dry = false;
  let message = '';
  for (let i = 0; i < argv.length; i += 1) {
    const arg = argv[i];
    if (arg === '--check') check = true;
    else if (arg === '--dry') dry = true;
    else if (arg === '-m' || arg === '--message') {
      message = String(argv[i + 1] ?? '').trim();
      i += 1;
    } else if (arg.startsWith('-m=')) message = arg.slice(3).trim();
    else if (!arg.startsWith('-') && !message) message = arg.trim();
    else problems.push(`无法识别的参数：${arg}`);
  }
  return { check, dry, message };
}

function git(args: string[], dry = false): string {
  const command = `git ${args.map((a) => (a.includes(' ') ? JSON.stringify(a) : a)).join(' ')}`;
  if (dry) {
    notes.push(`（dry）${command}`);
    return '';
  }
  const result = spawnSync('git', args, { cwd: ROOT, encoding: 'utf8' });
  // 沙箱里可能禁止 spawn（EPERM）：这时给用户一条可直接粘贴的 PowerShell 命令
  if (result.error) {
    throw new Error(
      `${result.error.message}\n    请手动执行：${command}\n    （或在终端里运行 git 命令本身，本脚本只做校验与提示）`,
    );
  }
  if (result.status !== 0) {
    throw new Error(`${command} 失败（exit ${result.status}）：${(result.stderr || '').trim()}`);
  }
  return (result.stdout || '').trim();
}

function readVersion(): string {
  if (!existsSync(VERSION_FILE)) {
    fail(`缺少 ${VERSION_FILE}。发版号唯一来源就是这个文件，请先创建。`);
    return '';
  }
  try {
    const raw = JSON.parse(readFileSync(VERSION_FILE, 'utf8')) as { version?: string };
    const version = String(raw.version ?? '').trim().replace(/^[vV]/, '');
    if (!/^\d+(\.\d+){1,3}$/.test(version)) {
      fail(`desktop/version.json 的 version 不合法：${JSON.stringify(raw.version)}（应形如 1.0.0 或 1.0.0.0）`);
      return '';
    }
    return version;
  } catch (error) {
    fail(`desktop/version.json 解析失败：${(error as Error).message}`);
    return '';
  }
}

/** 取 CHANGELOG 里 `## [x.y.z]` 这一节，返回标题行与其下的正文 */
function findSection(version: string): { heading: string; body: string } | null {
  if (!existsSync(CHANGELOG_FILE)) {
    fail('缺少 CHANGELOG.md。');
    return null;
  }
  const lines = readFileSync(CHANGELOG_FILE, 'utf8').replace(/\r\n/g, '\n').split('\n');
  const headingPattern = new RegExp(`^##\\s*\\[${version.replace(/\./g, '\\.')}\\]`);
  const start = lines.findIndex((line) => headingPattern.test(line));
  if (start < 0) return null;

  let end = lines.length;
  for (let i = start + 1; i < lines.length; i += 1) {
    if (/^##\s/.test(lines[i])) {
      end = i;
      break;
    }
  }
  return { heading: lines[start].trim(), body: lines.slice(start + 1, end).join('\n').trim() };
}

function main(): void {
  const { check, dry, message } = parseArgs(process.argv.slice(2));
  const version = readVersion();
  const tag = version ? `v${version}` : '';

  if (version) {
    const section = findSection(version);
    if (!section) {
      fail(`CHANGELOG.md 里没有 \`## [${version}]\` 这一节。发版必须写 CHANGELOG 条目。`);
    } else if (!/^###\s+(\S|\s*\S)/m.test(section.body)) {
      fail(`CHANGELOG.md 的 \`${section.heading}\` 下面没有 \`### 新增 / 变更 / 修复\` 之类的小节，等于没写内容。`);
    } else if (section.body.length < 40) {
      fail(`CHANGELOG.md 的 \`${section.heading}\` 内容太少（${section.body.length} 字符），请写清楚改了什么。`);
    }
  }

  // git 状态
  let branch = '';
  let status = '';
  let gitUsable = true;
  try {
    branch = git(['rev-parse', '--abbrev-ref', 'HEAD']);
    status = git(['status', '--porcelain']);
  } catch (error) {
    gitUsable = false;
    fail(`git 检查未能完成：${(error as Error).message}`);
  }

  if (tag && gitUsable) {
    let existing = '';
    try {
      existing = git(['tag', '--list', tag]);
    } catch {
      existing = '';
    }
    if (existing) fail(`tag ${tag} 已存在，拒绝覆盖（先在 desktop/version.json 里升版本号）。`);
  }

  if (status) {
    const dirty = status.split('\n').filter((line) => line && !line.startsWith('?? '));
    if (dirty.length) {
      fail(`工作区有未提交的改动，请先提交或还原（共 ${dirty.length} 项）：\n    ${dirty.slice(0, 8).join('\n    ')}`);
    }
  }

  if (!check && !message) {
    fail('打 tag 需要一个说明：node scripts/release.ts -m "发版说明"');
  }

  // 报告
  console.log(`▸ 发版校验  版本 ${version ? tag : '(读不到)'}  分支 ${branch || '(未知)'}`);
  for (const note of notes) console.log(`  ${note}`);

  if (!gitUsable) {
    console.log('\n· 当前环境无法从 Node 里执行 git（沙箱禁止 spawn），只做了文件级校验。');
    console.log('  打 tag 请手动执行：');
    console.log(`    git tag -a ${tag || 'v<版本>'} -m "${message || '发版说明'}"`);
    process.exit(1);
  }

  if (problems.length) {
    console.error('\n✗ 校验未通过：');
    for (const problem of problems) console.error(`  · ${problem}`);
    process.exit(1);
  }

  console.log('  ✓ version.json 合法');
  console.log('  ✓ CHANGELOG 有对应章节');
  console.log(`  ✓ tag ${tag} 不存在`);
  console.log('  ✓ 工作区干净');

  if (check || dry) {
    console.log(`\nRESULT OK（${check ? '--check' : '--dry'} 模式，未做任何改动）`);
    return;
  }

  // 提交 CHANGELOG（版本号变更若已在之前提交里就跳过）
  const changelogDirty = git(['status', '--porcelain', '--', 'CHANGELOG.md', 'desktop/version.json']);
  if (changelogDirty) {
    git(['add', 'CHANGELOG.md', 'desktop/version.json']);
    git(['commit', '-m', `chore(release): ${tag}`, '-m', message]);
    console.log(`  ✓ 已提交 CHANGELOG 与版本号（chore(release): ${tag}）`);
  } else {
    console.log('  · CHANGELOG 与版本号无改动，跳过提交');
  }

  git(['tag', '-a', tag, '-m', `${tag} ${message}`]);
  console.log(`  ✓ 已创建 tag ${tag}`);

  console.log('\n下一步（需要时）：git remote add origin <url> && git push --follow-tags');
  console.log('RESULT OK');
}

main();
