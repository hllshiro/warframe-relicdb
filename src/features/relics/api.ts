/** 遗物数据库 —— 与 Go 后端（同一进程内）的交互 */
import type { DatasetStatusResponse, RelicDataset, VersionsFile } from '@shared/types.ts';
import { call } from '@/core/bridge.ts';

/** 拉取完整数据集（relics.json，约 3 MB） */
export function fetchDataset(): Promise<RelicDataset> {
  return call<RelicDataset>('API.Dataset');
}

/** 数据集状态（来源与计数） */
export function fetchStatus(): Promise<DatasetStatusResponse> {
  return call<DatasetStatusResponse>('API.Status');
}

/** Prime 物品发布版本索引（data/versions.json，由 internal/pipeline/versions.go 的 BuildVersions 生成） */
export function fetchVersions(): Promise<VersionsFile> {
  return call<VersionsFile>('API.Versions');
}
