/** 遗物数据库 —— 与 Go 后端（同一进程内）的交互 */
import type { DatasetStatusResponse, RelicDataset, SyncResponse, VersionsFile } from '@shared/types.ts';
import { call } from '@/core/bridge.ts';

/** 拉取完整数据集（relics.json，约 3 MB） */
export function fetchDataset(): Promise<RelicDataset> {
  return call<RelicDataset>('API.Dataset');
}

/** 数据集状态（来源与计数） */
export function fetchStatus(): Promise<DatasetStatusResponse> {
  return call<DatasetStatusResponse>('API.Status');
}

/**
 * 触发一次数据同步。
 *
 * API.Sync 到后续任务才实现，在那之前这里是「方法不存在」的 reject，
 * 由 store.ts 的错误处理显示出来。这是已知的中间态，不要删。
 */
export function triggerSync(): Promise<SyncResponse> {
  return call<SyncResponse>('API.Sync');
}

/** Prime 物品发布版本索引（data/versions.json，由 `node scripts/build-versions.ts` 生成） */
export function fetchVersions(): Promise<VersionsFile> {
  return call<VersionsFile>('API.Versions');
}
