/**
 * esbuild 的纯 JS 垫片（仅本地构建兜底用）。
 *
 * 为什么需要：esbuild 是原生二进制，Node 侧只是它的 RPC 客户端，第一次调用就要
 * spawn 一个常驻子进程。DSH 的 workspace-write 沙箱禁止 spawn，于是 `vite build`
 * 会在 esbuild 处报 `spawn EPERM`。本文件提供最小可用的纯 JS 实现：
 *   - transform / transformSync：用 TypeScript 的 transpileModule 做语法降级；
 *   - formatMessages / stop / build(仅报错)：凑齐 vite 用到的接口。
 * 由 scripts/build-local.ts 通过 module.registerHooks 把 `import 'esbuild'` 指到这里。
 */
import ts from 'typescript';

export const version = '0.25.0-local';

/** @param {string} code @param {Record<string, any>} options */
export async function transform(code, options = {}) {
  return transformSync(code, options);
}

/** @param {string} code @param {Record<string, any>} options */
export function transformSync(code, options = {}) {
  const loader = options.loader ?? 'js';
  const file = options.sourcefile ?? `virtual.${loader}`;
  if (loader === 'ts' || loader === 'tsx') {
    const out = ts.transpileModule(code, {
      fileName: file,
      compilerOptions: {
        sourceMap: true,
        module: ts.ModuleKind.ESNext,
        useDefineForClassFields: false,
        target: ts.ScriptTarget.ES2022,
        jsx: ts.JsxEmit.Preserve,
      },
    });
    return { code: out.outputText, map: out.sourceMapText ?? '{"mappings":""}', warnings: [] };
  }
  return { code, map: '{"mappings":""}', warnings: [] };
}

export async function formatMessages() {
  return [];
}

export function stop() {}

export function build() {
  throw new Error('local esbuild shim: build() 未实现（本脚本用 rollup 完成打包）');
}

export const buildSync = build;

export default { build, buildSync, formatMessages, stop, transform, transformSync, version };
