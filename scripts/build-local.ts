/**
 * 沙箱友好的本地构建（产物等价于 `vite build`）。
 *
 * 为什么需要：`vite build` 本身不 spawn，但链路上有三处会：
 *   1. 加载 vite.config.ts 时用 esbuild 打包配置；
 *   2. Windows 上做 realpath 优化时会 `exec("net use")`；
 *   3. TS 转换走 esbuild 的 transform（esbuild 是原生二进制，需要 spawn 常驻子进程）。
 * DSH 的 workspace-write 沙箱禁止 spawn，标准构建会在
 * `node_modules/esbuild/lib/main.js` 处报 `spawn EPERM`。
 *
 * 本脚本只用运行时兜底，不改 node_modules 里的任何文件：
 *   - module.registerHooks：把 vite.config.ts 标记成 TypeScript 直接原生 import；
 *     把 `import 'esbuild'` 指到 scripts/esbuild-local-shim.mjs（纯 JS 实现）；
 *   - 包一层 ChildProcess.prototype.spawn：EPERM 时返回空壳子进程，
 *     让 `net use` 的回调自己走 error 分支，vite 退回 fs.realpathSync.native；
 *   - define 兜底：esbuild 垫片没有 minify（也就没有 esbuild 的 define / DCE），
 *     production 包里会残留 200+ 处 `process.env.NODE_ENV`，浏览器里直接
 *     `Uncaught ReferenceError: process is not defined` 白屏。所以这里显式注入
 *     process.env.NODE_ENV / process.env，并在 renderChunk 里把残留的
 *     `process.env.X` 文本替换掉（垫片没做 define 时的第二道保险）。
 *   - 其余（.vue 编译、路由、CSS、打包）仍走 vite / @vitejs/plugin-vue / rollup 本体。
 *
 * 用法：
 *   node scripts/build-local.ts              # 产物写入 dist/
 *   node scripts/build-local.ts --outDir x   # 换输出目录
 * 正常环境（允许 spawn）仍推荐直接 `pnpm build`。
 */
import { registerHooks } from 'node:module';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { statSync } from 'node:fs';
import path from 'node:path';
import cp from 'node:child_process';

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const argv = process.argv.slice(2);
const outDirArg = (() => {
  const i = argv.indexOf('--outDir');
  return i >= 0 ? argv[i + 1] : undefined;
})();
const CONFIG_URL = pathToFileURL(path.join(ROOT, 'vite.config.ts')).href;
const SHIM_URL = pathToFileURL(path.join(ROOT, 'scripts', 'esbuild-local-shim.mjs')).href;

// ── 1. 模块解析兜底 ─────────────────────────────────────────────────────────
registerHooks({
  resolve(specifier, context, nextResolve) {
    if (specifier === 'esbuild') return { url: SHIM_URL, shortCircuit: true };
    if (specifier === CONFIG_URL) return { url: CONFIG_URL, format: 'module-typescript', shortCircuit: true };
    if (specifier.startsWith('@shared/') || specifier.startsWith('@/')) {
      const rel = specifier.startsWith('@shared/')
        ? `shared/${specifier.slice('@shared/'.length)}`
        : `src/${specifier.slice('@/'.length)}`;
      for (const candidate of [rel, `${rel}.ts`, `${rel}.vue`, `${rel}/index.ts`]) {
        const abs = path.resolve(ROOT, candidate);
        try {
          if (statSync(abs).isFile()) return { url: pathToFileURL(abs).href, shortCircuit: true };
        }
        catch {
          /* 试下一个 */
        }
      }
      throw new Error(`build-local: 无法解析别名 ${specifier}`);
    }
    return nextResolve(specifier, context);
  },
});

// ── 2. spawn 兜底（只吞 EPERM，其它错误照常抛出） ────────────────────────────
{
  // ChildProcess.prototype.spawn 是内部方法，@types/node 没有声明，这里按需断言
  const proto = cp.ChildProcess.prototype as unknown as {
    spawn: (options: object) => cp.ChildProcess;
  };
  const original = proto.spawn;
  proto.spawn = function patched(this: cp.ChildProcess, options: object) {
    try {
      return original.call(this, options);
    }
    catch (error) {
      if ((error as NodeJS.ErrnoException).code !== 'EPERM') throw error;
      return this; // 空壳子进程：无 stdout/stderr，上层回调自行走 error 分支
    }
  };
}

// ── 3. 构建 ─────────────────────────────────────────────────────────────────
const vite = await import('vite');
const { default: userConfig } = (await import(CONFIG_URL)) as {
  default: import('vite').UserConfig;
};

/**
 * 浏览器里没有 `process`。esbuild 的 define + minify 通常会把这些判断消掉，
 * 但本脚本用的是纯 JS 垫片（没有 minify / DCE），必须自己兜底。
 */
const NODE_ENV = 'production';

/** 把 chunk 里残留的 `process.env.X` / `process.env` 文本替成字面量 */
function stripProcessEnv(code: string): { code: string; replaced: number } {
  let replaced = 0;
  const out = code.replace(/process\.env\.([A-Za-z_$][\w$]*)/g, (_m, key: string) => {
    replaced += 1;
    return JSON.stringify(key === 'NODE_ENV' ? NODE_ENV : undefined);
  }).replace(/process\.env(?!\.)/g, () => {
    replaced += 1;
    return '{}';
  });
  return { code: out, replaced };
}

/**
 * 最后一道保险：所有 chunk（含入口）都扫一遍。
 * 注意不能用 renderChunk —— 入口 chunk 在 renderChunk 阶段还没有 fileName，
 * 任何 `this.getFileName()` / 名字相关的调用都会炸。用 generateBundle 拿最终产物。
 */
const guardPlugin: import('vite').Plugin = {
  name: 'build-local:no-process-in-bundle',
  apply: 'build',
  enforce: 'post',
  generateBundle(_options, bundle) {
    for (const file of Object.values(bundle)) {
      if (file.type !== 'chunk' || !file.code) continue;
      const { code, replaced } = stripProcessEnv(file.code);
      if (replaced) {
        file.code = code;
        console.log(`  · ${file.fileName} 替换 process.env 引用 ${replaced} 处`);
      }
    }
  },
};

const outDir = outDirArg ?? userConfig.build?.outDir ?? 'dist';

console.log(`▸ 本地构建（沙箱兜底）→ ${outDir}/`);
// 第二个参数是 builder 选项（{ root }），@types/node 与 vite 的类型没对齐，这里显式标注
const builderOptions = { root: ROOT } as unknown as Parameters<typeof vite.createBuilder>[1];
const builder = await vite.createBuilder(
  {
    ...userConfig,
    configFile: false,
    // NODE_ENV=production 时 vite 自己也会注入，但显式写上更稳（垫片不认 mode 推断）
    define: {
      ...userConfig.define,
      'process.env.NODE_ENV': JSON.stringify(NODE_ENV),
      'process.env': '{}',
    },
    plugins: [...(userConfig.plugins ?? []), guardPlugin],
    build: { ...userConfig.build, outDir },
  },
  builderOptions,
);
await builder.buildApp();
console.log('✓ 构建完成');
