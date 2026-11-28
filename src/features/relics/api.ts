/** 遗物数据库 —— 与服务端 API 的交互 */
import type { DatasetStatusResponse, RelicDataset, SyncResponse, VersionsFile } from '@shared/types.ts';
import { getJSON, postJSON } from '@/core/http.ts';

/** 拉取完整数据集（relics.json，约 3 MB，gzip 后小很多） */
export function fetchDataset(): Promise<RelicDataset> {
  return getJSON<RelicDataset>('/api/relics');
}

/** 数据集状态（大小、更新时间、统计） */
export function fetchStatus(): Promise<DatasetStatusResponse> {
  return getJSON<DatasetStatusResponse>('/api/status');
}

/** 触发一次数据同步（服务端进程内调用 scripts/sync-relics.ts） */
export function triggerSync(): Promise<SyncResponse> {
  return postJSON<SyncResponse>('/api/sync');
}

/** Prime 物品发布版本索引（data/versions.json，由 `pnpm versions` 生成） */
export function fetchVersions(): Promise<VersionsFile> {
  return getJSON<VersionsFile>('/api/versions');
}
