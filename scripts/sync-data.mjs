/**
 * 发版前同步数据：从 wiki 抓最新快照 → 重生成 data/*.json → 打印改动摘要。
 *
 * 用法（仓库根）：
 *   node scripts/sync-data.mjs              # 抓遗物 + 版本模块，重生成三份 json
 *   node scripts/sync-data.mjs --offline    # 只用 data/ 下已有快照重生成（不联网）
 *   node scripts/sync-data.mjs --only relics
 *   node scripts/sync-data.mjs --only versions
 *
 * 为什么同步在项目里而不是应用里（v2.4.0）：
 * 数据本来是随版本一起发的。原先应用里有个「同步数据」按钮，用户越多，抓 wiki
 * 的次数就越多（一次约 3 MB、十几次请求），对 wiki 是纯负担，而且每个人手里的
 * 数据版本都不一样，出了问题很难复现。现在改成：发版前在这里跑一次，把新数据
 * 提交进仓库，再打包 —— exe 里的数据永远是提交过的那份。
 *
 * 中文名不联网：灰机 wiki 拦自动抓取，只能人工更新 data/fixtures 与 archive/ 的快照
 * （见 references/03-灰机wiki抓取方法.md）。
 *
 * 环境：与 scripts/build-app.mjs 一样自己设 Go 环境（工具链在 .tools/ 里，不在
 * PATH），子进程一律 stdio: 'inherit' —— 沙箱里带管道会 EPERM。
 */
import { spawnSync } from 'node:child_process';
import { existsSync } from 'node:fs';
import { delimiter, dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const ROOT = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const TOOLS = join(ROOT, '.tools');
const GOROOT = join(TOOLS, 'go');
const GOPATH = join(TOOLS, 'gopath');
const GO_EXE = join(GOROOT, 'bin', process.platform === 'win32' ? 'go.exe' : 'go');

const ENV = {
  ...process.env,
  GOROOT,
  GOPATH,
  GOMODCACHE: join(GOPATH, 'pkg', 'mod'),
  GOCACHE: join(TOOLS, 'gocache'),
  // %TEMP% 在受限环境里对子进程不可写（go 建 work dir 会 Access is denied）；
  // 和 build-app.mjs / go-env.ps1 一样把临时目录收进仓库。
  GOTMPDIR: join(TOOLS, 'gotmp'),
  CGO_ENABLED: '0',
  GOFLAGS: '-modcacherw',
  GOPROXY: process.env.GOPROXY || 'https://goproxy.cn,https://proxy.golang.org,direct',
  PATH: [join(GOROOT, 'bin'), process.env.PATH ?? ''].filter(Boolean).join(delimiter),
};

function fail(message) {
  console.error(`✗ ${message}`);
  process.exit(1);
}

if (!existsSync(GO_EXE)) {
  fail(`找不到 Go 工具链：${GO_EXE}\n先运行：node scripts/setup-go.mjs`);
}

const argv = process.argv.slice(2);
const offline = argv.includes('--offline');
const onlyIndex = argv.indexOf('--only');
const only = onlyIndex >= 0 ? argv[onlyIndex + 1] : '';
if (onlyIndex >= 0 && !only) fail('--only 后面要跟 names / relics / versions');

const args = ['run', './cmd/regen'];
if (only) args.push('-only', only);
if (!offline) args.push('-fetch');

console.log(`· ${offline ? '只用本地快照重生成' : '从 wiki 抓最新快照并重生成'}${only ? `（只做 ${only}）` : ''}`);
const run = spawnSync(GO_EXE, args, { cwd: ROOT, env: ENV, stdio: 'inherit' });
if (run.error) fail(`启动 go 失败：${run.error.message}`);
if (run.status !== 0) fail(`go run ./cmd/regen 失败（退出码 ${run.status}）`);

// 打印 data/ 的改动摘要：同步完要人看一眼再提交，别把「抓到一半」的数据提交上去。
const diff = spawnSync('git', ['-c', 'core.quotepath=false', 'diff', '--stat', '--', 'data/'], {
  cwd: ROOT,
  env: process.env,
  stdio: 'inherit',
});
if (diff.status === 0) {
  console.log('\n· 下一步：核对 data/ 的改动 → git add data/ → 写 CHANGELOG → 发版');
}
