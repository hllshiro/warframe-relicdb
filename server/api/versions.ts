/**
 * GET /api/versions —— Prime 物品的发布版本索引（data/versions.json）
 * 由 `pnpm versions`（scripts/build-versions.ts）生成；按 mtime 缓存。
 */
import fs from 'node:fs/promises';
import type { IncomingMessage, ServerResponse } from 'node:http';

import { PATHS } from '../config.ts';
import { sendJSON } from '../http.ts';

interface CacheEntry {
  mtimeMs: number;
  size: number;
  raw: string;
}

let cache: CacheEntry | null = null;

export async function handleVersions(req: IncomingMessage, res: ServerResponse): Promise<void> {
  let stat: Awaited<ReturnType<typeof fs.stat>>;
  try {
    stat = await fs.stat(PATHS.versions);
  } catch {
    sendJSON(req, res, 404, {
      ok: false,
      error: '还没有生成 data/versions.json，请先运行 `pnpm versions`',
    });
    return;
  }

  if (!cache || cache.mtimeMs !== stat.mtimeMs || cache.size !== stat.size) {
    const raw = await fs.readFile(PATHS.versions, 'utf8');
    cache = { mtimeMs: stat.mtimeMs, size: stat.size, raw };
  }

  res.writeHead(200, {
    'content-type': 'application/json; charset=utf-8',
    'cache-control': 'no-cache',
  });
  res.end(cache.raw);
}

/** 数据文件被替换后清掉缓存（同步接口用不到，留作备用） */
export function invalidateVersions(): void {
  cache = null;
}
