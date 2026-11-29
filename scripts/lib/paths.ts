/**
 * 项目路径约定（脚本与服务端共用）
 * ------------------------------------------------------------------
 * 全部基于「项目根目录」推导，不依赖当前工作目录，因此
 * `node scripts/sync-relics.ts` 与 `node server/index.ts` 都能从任意目录运行。
 */

import path from 'node:path';
import { fileURLToPath } from 'node:url';

/** scripts/lib/paths.ts → 项目根 */
export const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..', '..');

export const PATHS = {
  root: ROOT,

  /** 数据目录 */
  data: path.join(ROOT, 'data'),
  /** 前端读取的数据集（sync 脚本产出） */
  relics: path.join(ROOT, 'data', 'relics.json'),
  /** 中文名字典（build-names 脚本产出） */
  names: path.join(ROOT, 'data', 'names.json'),
  /** Prime 物品发布版本索引（build-versions 脚本产出） */
  versions: path.join(ROOT, 'data', 'versions.json'),

  /** wiki 原始 Lua 缓存 */
  raw: path.join(ROOT, 'data', 'raw'),
  rawVoid: path.join(ROOT, 'data', 'raw', 'void-data.lua'),
  rawDrops: path.join(ROOT, 'data', 'raw', 'drops-data.lua'),
  rawMissions: path.join(ROOT, 'data', 'raw', 'missions-data.lua'),

  /** 灰机 wiki 抓取的原始 fixture（重新抓取后覆盖） */
  fixtures: path.join(ROOT, 'data', 'fixtures'),
  /**
   * 灰机 `Data:DictCY.tabx` 的解析快照（官方对照表，次选来源）。
   *
   * 放在 `archive/` 下是刻意的：它是**归档资料**，只在构建期被 `build-names.ts` 读取，
   * 构建产物（dist/ 与 exe 里的 bundle）都不含它。保留它是为了将来补中文名缺口时
   * 有一个权威入口，详见 references/01-数据来源与管线.md。
   */
  fixtureDictCY: path.join(ROOT, 'archive', 'dictcy.json'),
  /** 灰机 wiki 社区词库（模块:Translate → Data:UserDict.json）的查询结果 */
  fixtureUserDict: path.join(ROOT, 'data', 'fixtures', 'userdict.json'),
  fixtureRedirects: path.join(ROOT, 'data', 'fixtures', 'redirects.json'),

  /** 构建产物 */
  dist: path.join(ROOT, 'dist'),

  /** 本文件的路径（用于判断「是否被直接运行」） */
  selfBuildNames: fileURLToPath(import.meta.url).replace(/lib[\\/]paths\.ts$/, 'build-names.ts'),
  selfSync: fileURLToPath(import.meta.url).replace(/lib[\\/]paths\.ts$/, 'sync-relics.ts'),
} as const;
