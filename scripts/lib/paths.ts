/**
 * 项目路径约定（只给 scripts/ 下的校验脚本用）
 * ------------------------------------------------------------------
 * 全部基于「项目根目录」推导，不依赖当前工作目录，因此从任意目录运行
 * `node scripts/smoke-test.ts` 都能找到数据文件。
 *
 * v2 重构后，产出 `data/*.json` 的是应用内的 Go 管线（设置页的同步按钮），
 * 这里的路径只用于**校验**（smoke-test 读一份已知形状的数据）。
 */

import path from 'node:path';
import { fileURLToPath } from 'node:url';

/** scripts/lib/paths.ts → 项目根 */
const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..', '..');

export const PATHS = {
  /** 数据集（Go 管线的产物，也是 exe 内嵌的兜底快照） */
  relics: path.join(ROOT, 'data', 'relics.json'),
  /** 中文名产物（中文名已烘进 relics.json 的 itemCN/partCN，这里校验统计口径） */
  names: path.join(ROOT, 'data', 'names.json'),
  /** Prime 物品发布版本索引 */
  versions: path.join(ROOT, 'data', 'versions.json'),
} as const;
