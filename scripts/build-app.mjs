/**
 * 构建单个 MyGo 桌面应用：release/WarframeRelicDB.exe。
 *
 * 产物名不带版本号：应用内「一键更新」按固定文件名原地替换自己。版本号写在
 * PE 版本资源（go-winres 生成）与 --version 输出里，发布标签用 git tag。
 *
 * 用法：
 *   node scripts/build-app.mjs                 # 先构建前端，再编译 exe
 *   node scripts/build-app.mjs --skip-web      # 跳过前端（dist/ 已是最新时）
 *   node scripts/build-app.mjs --out release   # 换输出目录（默认 release）
 *
 * 为什么自己设环境：本地沙箱下 Go 工具链装在仓库内的 .tools/go（不在 PATH 里），缓存也
 * 一律放进 .tools/，避免写到 %USERPROFILE% 被沙箱拒绝；CI 里则直接用 setup-go 放进
 * PATH 的那份 go。所以本脚本不假设调用者先 `. scripts/go-env.ps1`，两种环境的变量都自己算。
 * 判据是「工具链实际在哪」（.tools/go 是否存在 / PATH 上有没有 go），不看 GOROOT ——
 * setup-go 并不保证导出它。
 *
 * 版本号唯一来源：仓库根 version.json 的 version 字段，
 * 用 -ldflags "-X main.appVersion=..." 注入 main.appVersion。
 *
 * 子进程一律 stdio: 'inherit'：沙箱里带管道 stdio 会 EPERM。
 */
import { spawnSync } from 'node:child_process';
import { existsSync, mkdirSync, readFileSync, statSync } from 'node:fs';
import { delimiter, dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const ROOT = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const VERSION_FILE = join(ROOT, 'version.json');
const TOOLS = join(ROOT, '.tools');

function goExeName() {
  return process.platform === 'win32' ? 'go.exe' : 'go';
}

/** `.tools/go/bin/go` 存在就用它（本地沙箱下的默认形态） */
const LOCAL_GOROOT = join(TOOLS, 'go');
const LOCAL_GO = join(LOCAL_GOROOT, 'bin', goExeName());

/** PATH 上有没有可用的 go —— CI 里由 actions/setup-go 装好 */
function probePathGo() {
  const result = spawnSync(goExeName(), ['version'], { stdio: 'ignore' });
  return !result.error && result.status === 0;
}

// 两种环境都要能构建，判据只看「工具链实际在哪」：
//  - 本地：`node scripts/setup-go.mjs` 把 Go 装在 .tools/go，PATH 里没有；
//  - CI：setup-go 把 go 放进 PATH（GOROOT 未必被导出，不能拿它当判据）。
const USE_LOCAL_GO = existsSync(LOCAL_GO);
const GO_EXE = USE_LOCAL_GO ? LOCAL_GO : goExeName();
const GOPATH = process.env.GOPATH || join(TOOLS, 'gopath');

/** Go 工具链环境：本地不依赖调用者的 shell 配置，也不会写到用户目录 */
const ENV = USE_LOCAL_GO
  ? {
      ...process.env,
      GOROOT: LOCAL_GOROOT,
      GOPATH,
      GOMODCACHE: join(GOPATH, 'pkg', 'mod'),
      GOCACHE: join(TOOLS, 'gocache'),
      // %TEMP% 在某些受限环境里对子进程不可写（go build 会在里面建 work dir）；
      // 统一挪进仓库，和 GOCACHE 一样。
      GOTMPDIR: join(TOOLS, 'gotmp'),
      CGO_ENABLED: '0',
      GOFLAGS: '-modcacherw',
      // 模块缓存在 .tools/ 下，冷环境里第一次拉 mygo 走默认源会超时；与
      // scripts/go-env.ps1 保持同一个代理，允许调用者用 GOPROXY 覆盖。
      GOPROXY: process.env.GOPROXY || 'https://goproxy.cn,https://proxy.golang.org,direct',
      // 把工具链的 bin 前置，`go` 与它拉起的工具都能找到
      PATH: [join(LOCAL_GOROOT, 'bin'), process.env.PATH ?? ''].filter(Boolean).join(delimiter),
    }
  : // CI：setup-go 的环境原样继承，只把 GOPATH/bin（go-winres 装在这）前置。
    {
      ...process.env,
      GOPATH,
      CGO_ENABLED: '0',
      PATH: [join(GOPATH, 'bin'), process.env.PATH ?? ''].filter(Boolean).join(delimiter),
    };

/** 读仓库根 version.json 的 version 字段 */
function readVersion() {
  if (!existsSync(VERSION_FILE)) {
    throw new Error(`缺少 ${VERSION_FILE}。发版号唯一来源就是这个文件，请先创建。`);
  }
  let raw;
  try {
    raw = JSON.parse(readFileSync(VERSION_FILE, 'utf8'));
  } catch (error) {
    throw new Error(`version.json 解析失败：${error.message}`);
  }
  const version = String(raw?.version ?? '').trim().replace(/^[vV]/, '');
  if (!/^\d+(\.\d+){1,3}$/.test(version)) {
    throw new Error(`version.json 的 version 不合法：${JSON.stringify(raw?.version)}（应形如 1.0.0）`);
  }
  return version;
}

/** 跑一个子进程；stdio 一律 inherit，失败直接抛错 */
function run(command, args) {
  const result = spawnSync(command, args, { cwd: ROOT, env: ENV, stdio: 'inherit' });
  if (result.error) {
    throw new Error(`无法启动 ${command}：${result.error.message}`);
  }
  if (result.status !== 0) {
    throw new Error(`${command} ${args.join(' ')} 失败（退出码 ${result.status}）`);
  }
}

function main() {
  // ── 1. 解析参数 ───────────────────────────────────────────────────────────
  let skipWeb = false;
  let outDir = 'release';
  const argv = process.argv.slice(2);
  for (let i = 0; i < argv.length; i += 1) {
    const arg = argv[i];
    if (arg === '--skip-web') skipWeb = true;
    else if (arg === '--out') {
      outDir = String(argv[i + 1] ?? '').trim();
      i += 1;
    } else throw new Error(`无法识别的参数：${arg}`);
  }
  if (!outDir) throw new Error('--out 需要一个目录名');

  // ── 2. 读版本号 + 检查工具链 ──────────────────────────────────────────────
  const version = readVersion();
  // 本地：.tools/go 必须存在；CI：PATH 上必须有 go。
  if (!USE_LOCAL_GO && !probePathGo()) {
    throw new Error(
      `找不到 Go 工具链：${LOCAL_GO} 不存在，PATH 上也没有 go。先运行：node scripts/setup-go.mjs`,
    );
  }
  if (USE_LOCAL_GO) {
    console.log(`  · Go 工具链：${LOCAL_GO}`);
  } else {
    console.log('  · Go 工具链：PATH 上的 go（CI）');
  }
  const outDirAbs = resolve(ROOT, outDir);
  // 产物名不带版本号：应用内「一键更新」要按固定文件名原地替换自己，
  // 版本号只出现在文件名以外的地方（PE 版本资源、--version、发布标签）。
  const exeName = 'WarframeRelicDB.exe';
  const outFile = join(outDirAbs, exeName);

  console.log(`▸ 构建 WarframeRelicDB v${version}`);

  // ── 3. 前端（先构建前端，再有 go 命令：Go 侧 //go:embed all:dist） ────
  if (skipWeb) {
    console.log('  · 跳过前端构建（--skip-web）');
  } else {
    console.log('  · 构建前端：node scripts/build-local.ts');
    run(process.execPath, [join(ROOT, 'scripts', 'build-local.ts')]);
  }
  // 构建守卫：//go:embed all:dist 在 dist/ 不存在时直接编译失败，这里先给出可读的提示。
  const distIndex = join(ROOT, 'dist', 'index.html');
  if (!existsSync(distIndex)) {
    throw new Error(
      `缺少 dist/index.html（//go:embed all:dist 需要 dist/ 存在）。先跑 node scripts/build-local.ts，或去掉 --skip-web。`,
    );
  }

  // ── 4. Windows 资源（图标 / 版本信息 / manifest） ────────────────────────
  // go build 不会给 exe 塞图标：Windows 资源只能靠主包旁边的 .syso 由链接器带进去。
  // 这里用 go-winres 生成 rsrc_windows_amd64.syso（图标 + VS_VERSIONINFO + manifest），
  // 图标本身由 scripts/gen-icon.ps1 画出来（System.Drawing，无外部素材）。
  if (process.platform === 'win32') {
    const ico = join(ROOT, 'resources', 'icon.ico');
    if (!existsSync(ico)) {
      console.log('  · 生成图标：pwsh -NoProfile -File scripts/gen-icon.ps1');
      run('pwsh', ['-NoProfile', '-File', join(ROOT, 'scripts', 'gen-icon.ps1')]);
    }
    const winres = join(GOPATH, 'bin', 'go-winres.exe');
    if (!existsSync(winres)) {
      console.log('  · 安装 go-winres（首次构建需要联网）：go install github.com/tc-hib/go-winres@v0.3.3');
      run(GO_EXE, ['install', 'github.com/tc-hib/go-winres@v0.3.3']);
    }
    // 四段版本号：go-winres / PE 要求 x.y.z.w，缺的段补 0。
    const quad = `${version}.0`.split('.').slice(0, 4).join('.');
    console.log(`  · 生成 Windows 资源：rsrc_windows_amd64.syso（图标 + 版本 ${quad}）`);
    run(winres, [
      'simply',
      '--arch', 'amd64',
      '--out', 'rsrc',
      '--manifest', 'gui',
      '--icon', ico,
      '--product-version', quad,
      '--file-version', quad,
      '--file-description', 'Warframe 资料站（桌面版）',
      '--product-name', 'Warframe 资料库',
      '--copyright', '数据来源 warframe.wiki / 灰机 wiki，非官方站点',
      '--original-filename', exeName,
    ]);
  }

  // ── 5. 编译 exe ───────────────────────────────────────────────────────────
  mkdirSync(outDirAbs, { recursive: true });
  console.log(`  · go build → ${outFile}`);
  run(GO_EXE, [
    'build',
    '-trimpath',
    '-tags',
    'mygo_noinspector',
    '-ldflags',
    // -H=windowsgui：Windows GUI 子系统，成品启动时不带控制台黑窗；
    // 从已有控制台（pwsh / cmd / app-check.ts）启动时 stdout 仍被继承，--version / --selftest 照常打印。
    // -X github.com/egoist/mygo.production=1：MyGo 官方的生产标记（`mygo build` 也这么打），
    // 关掉 v0.11.1 里的开发态行为（默认开 inspector、读 MYGO_DEV / MYGO_DEV_RELAUNCH 之类），
    // 与 `-tags mygo_noinspector` 一起让成品是真正的 release 包。
    `-s -w -H=windowsgui -X main.appVersion=${version} -X github.com/egoist/mygo.production=1`,
    '-o',
    outFile,
    '.',
  ]);

  // ── 6. 报告产物 ───────────────────────────────────────────────────────────
  const bytes = statSync(outFile).size;
  console.log(`✓ 产物：${outFile}`);
  console.log(`  ${bytes} 字节（${(bytes / 1024 / 1024).toFixed(2)} MB）`);
}

try {
  main();
} catch (error) {
  console.error(`✗ ${error.message}`);
  process.exit(1);
}
