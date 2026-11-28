/**
 * 数据集仓库：把 data/relics.json 读进内存并缓存，
 * 用 mtime + size 判断是否需要重新读取（sync 之后自动刷新）。
 */
import fs from 'node:fs/promises';
import type { DatasetStatusResponse, RelicDataset } from '../shared/types.ts';
import { PATHS } from './config.ts';

interface Cache {
  mtimeMs: number;
  size: number;
  raw: string;
  parsed: RelicDataset | null;
}

let cache: Cache | null = null;

async function statFile(): Promise<{ mtimeMs: number; size: number } | null> {
  try {
    const st = await fs.stat(PATHS.relics);
    return { mtimeMs: st.mtimeMs, size: st.size };
  } catch {
    return null;
  }
}

/** 读取 json 原文（用于直接吐给浏览器，避免重复序列化） */
export async function getRawDataset(): Promise<{ raw: string; mtimeMs: number; size: number } | null> {
  const st = await statFile();
  if (!st) return null;
  if (cache && cache.mtimeMs === st.mtimeMs && cache.size === st.size) {
    return { raw: cache.raw, mtimeMs: cache.mtimeMs, size: cache.size };
  }
  const raw = await fs.readFile(PATHS.relics, 'utf8');
  cache = { ...st, raw, parsed: null };
  return { raw, mtimeMs: st.mtimeMs, size: st.size };
}

/** 读取并解析数据（服务端做统计/校验时用） */
export async function getDataset(): Promise<RelicDataset | null> {
  const got = await getRawDataset();
  if (!got) return null;
  if (cache && cache.parsed) return cache.parsed;
  const parsed = JSON.parse(got.raw) as RelicDataset;
  if (cache) cache.parsed = parsed;
  return parsed;
}

/** 数据集状态（前端 footer / 调试用） */
export async function getStatus(): Promise<DatasetStatusResponse> {
  const st = await statFile();
  if (!st) {
    return { ok: true, exists: false, path: PATHS.relics, bytes: 0, mtime: null, ageSec: null, stats: null };
  }
  let stats = null;
  try {
    const dataset = await getDataset();
    stats = dataset?.stats ?? null;
  } catch {
    stats = null;
  }
  return {
    ok: true,
    exists: true,
    path: PATHS.relics,
    bytes: st.size,
    mtime: new Date(st.mtimeMs).toISOString(),
    ageSec: Math.round((Date.now() - st.mtimeMs) / 1000),
    stats,
  };
}

/** 同步后清空缓存，强制下次读取新文件 */
export function invalidate(): void {
  cache = null;
}
