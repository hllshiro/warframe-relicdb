/**
 * 遗物数据 API。
 *   GET  /api/health   健康检查
 *   GET  /api/status   数据集状态（是否存在 / 体积 / 年龄 / 统计）
 *   GET  /api/relics   完整数据集（前端一次拉全量，gzip 后约 500KB）
 *   POST /api/sync     触发一次同步（在线拉取 → 解析 → 写 data/relics.json）
 */
import type { IncomingMessage, ServerResponse } from 'node:http';
import type { HealthResponse, SyncResponse } from '../../shared/types.ts';
import { sendJSON } from '../http.ts';
import { getRawDataset, getStatus, invalidate } from '../store.ts';

const startedAt = Date.now();

export async function handleHealth(req: IncomingMessage, res: ServerResponse): Promise<void> {
  const body: HealthResponse = {
    ok: true,
    uptimeSec: Math.round((Date.now() - startedAt) / 1000),
    node: process.version,
  };
  sendJSON(req, res, 200, body);
}

export async function handleStatus(req: IncomingMessage, res: ServerResponse): Promise<void> {
  sendJSON(req, res, 200, await getStatus());
}

export async function handleRelics(req: IncomingMessage, res: ServerResponse): Promise<void> {
  const data = await getRawDataset();
  if (!data) {
    sendJSON(req, res, 503, {
      ok: false,
      error: '还没有数据文件 data/relics.json。先运行 `pnpm sync`（或 `pnpm sync:offline`）。',
    });
    return;
  }
  sendJSON(req, res, 200, data.raw);
}

/** 正在同步时拒绝第二次请求，避免并发写文件 */
let syncing = false;

export async function handleSync(req: IncomingMessage, res: ServerResponse): Promise<void> {
  if (syncing) {
    sendJSON(req, res, 409, { ok: false, error: '已有同步任务在进行中' });
    return;
  }
  syncing = true;
  try {
    const { syncOnce } = await import('../../scripts/sync-relics.ts');
    const result = await syncOnce({ silent: true });
    invalidate();
    const body: SyncResponse = {
      ok: result.ok,
      relics: result.relics,
      items: result.items,
      logs: result.logs,
    };
    sendJSON(req, res, result.ok ? 200 : 500, body);
  } catch (error) {
    const body: SyncResponse = {
      ok: false,
      relics: 0,
      items: 0,
      logs: [],
      error: error instanceof Error ? error.message : String(error),
    };
    sendJSON(req, res, 500, body);
  } finally {
    syncing = false;
  }
}
