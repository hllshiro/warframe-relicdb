/**
 * 渲染层核对：直接跑前端真正的视图构建函数（src/features/relics/versions.ts），
 * 打印每个版本 tab 里的物品顺序，确认 战甲 → 主手 → 副手 → 近战 → 其他。
 * 用法：node scripts/render-check.ts [tab数量]
 */
import { readFile } from 'node:fs/promises';
import path from 'node:path';

const ROOT = path.resolve(import.meta.dirname, '..');

/** 前端版本分组的形状（本地声明，避免把 src/ 拖进 node 类型检查） */
interface VersionItemShape {
  item: string;
  category: string;
}

interface VersionGroupShape {
  version: string;
  items: VersionItemShape[];
  availableItems: number;
}

interface VersionsModuleShape {
  buildVersionGroups: (data: unknown, vers: unknown) => VersionGroupShape[];
  categoryLabel: (category: string) => string;
  CATEGORY_ORDER: readonly string[];
}

async function main(): Promise<void> {
  const limit = Number(process.argv[2] ?? 6);

  // ⚠ 必须是**动态路径 + new Function**（同 smoke-test.ts 的写法）：
  //   写成静态 import 或 `import('../src/…')`，tsc（tsconfig.node.json）与 vite build
  //   都会顺着依赖把 src/ 拖进来 —— 前者解析不到 `@shared` 别名，后者会污染前端依赖图。
  const srcModule = ['..', 'src', 'features', 'relics', 'versions.ts'].join('/');
  const loadModule = new Function('p', 'return import(p)') as (
    p: string,
  ) => Promise<unknown>;
  const mod = (await loadModule(srcModule)) as VersionsModuleShape;

  const data = JSON.parse(
    await readFile(path.join(ROOT, 'data', 'relics.json'), 'utf8'),
  ) as unknown;
  const vers = JSON.parse(
    await readFile(path.join(ROOT, 'data', 'versions.json'), 'utf8'),
  ) as unknown;

  const groups = mod.buildVersionGroups(data, vers);
  const rank = (c: string): number => {
    const i = mod.CATEGORY_ORDER.indexOf(c);
    return i < 0 ? mod.CATEGORY_ORDER.length : i;
  };

  console.log(
    `版本数 ${groups.length}，分类顺序 ${mod.CATEGORY_ORDER.join(' → ')} → 其他：\n`,
  );
  for (const g of groups.slice(0, limit)) {
    const seq = g.items.map((it) => `${it.item}（${mod.categoryLabel(it.category)}）`);
    const ok = g.items.every((it, i) => i === 0 || rank(g.items[i - 1]!.category) <= rank(it.category));
    console.log(
      `▸ ${g.version}  ${g.items.length} 件  ${g.availableItems} 可凑齐  ${ok ? '✓ 顺序正确' : '✗ 顺序错误'}`,
    );
    console.log('  ' + seq.join(' → '));
    console.log();
  }

  const bad = groups.filter((g) =>
    g.items.some((it, i) => i > 0 && rank(g.items[i - 1]!.category) > rank(it.category)),
  );
  console.log(
    `全量核对：${groups.length - bad.length}/${groups.length} 个 tab 顺序正确` +
      (bad.length ? `，异常 tab：${bad.map((g) => g.version).join(', ')}` : ''),
  );
  // 顺序错了要让 `pnpm check:render` 真的失败，否则它永远只是打印一段日志。
  if (bad.length > 0) process.exitCode = 1;
}

void main();
