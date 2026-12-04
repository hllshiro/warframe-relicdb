/**
 * 共享类型：遗物数据库的数据契约
 * ------------------------------------------------------------------
 * 这份类型同时被三处使用：
 *   1. internal/pipeline/ —— Go 管线的产物，字段必须与此处等价（黄金测试把关）
 *   2. internal/dataset/  —— 解析后通过 IPC 交给前端（字段名与这里一致）
 *   3. src/               —— 前端读取并筛选渲染
 * 因此任何字段变化都必须三处同步，这里是唯一的定义。
 */

/** 遗物档位（纪元） */
export type Tier = 'Lith' | 'Meso' | 'Neo' | 'Axi' | 'Requiem';

/** 掉落稀有度 */
export type Rarity = 'Common' | 'Uncommon' | 'Rare';

/** 遗物条目里的一条掉落 */
export interface RelicDrop {
  /** 物品英文名（如 "Braton Prime"） */
  item: string;
  /** 物品官方中文名，灰机 DictCY 没有则为 null */
  itemCN: string | null;
  /** 部件英文名（如 "Blueprint"、"Barrel"），可能为空串 */
  part: string;
  /** 部件中文名 */
  partCN: string;
  /** 完整英文名（"Braton Prime Barrel"） */
  full: string;
  /** 完整中文名，无中文时为 null */
  fullCN: string | null;
  rarity: Rarity;
  rarityCN: string;
}

/** 稀有度分组里的精简掉落项（遗物表的三列用） */
export interface RelicDropBrief {
  item: string;
  itemCN: string | null;
  full: string;
  fullCN: string | null;
}

/** 遗物的一个出处（地图 / 节点 / 任务类型 / 轮次 / 概率） */
export interface RelicLocation {
  planet: string;
  planetCN: string | null;
  node: string;
  nodeCN: string | null;
  type: string;
  typeCN: string | null;
  /** 轮次（"A"/"B"/"C"），无轮次概念时为空串 */
  rotation: string;
  /** 掉落概率（百分比数值），未知为 null */
  chance: number | null;
  /** 是否必得光辉版 */
  radiant: boolean;
  minLevel: number | null;
  maxLevel: number | null;
  darkSector: boolean;
  archwing: boolean;
  /** true = 该场景没有固定星图节点，按掉落表名称归并 */
  synthetic: boolean;
}

/** 一个遗物 */
export interface Relic {
  /** 唯一键，如 "Axi A21" */
  name: string;
  /** 中文遗物名，如 "后纪 A21" — 界面与复制一律用它 */
  nameCN: string;
  tier: string;
  tierCN: string;
  /** 去掉档位后的编号，如 "A21" */
  code: string;
  vaulted: boolean;
  /** 入库版本，在库时为空串 */
  vaultedIn: string;
  /** 引入版本 */
  introduced: string;
  /** Baro Ki'Teer 限定 */
  isBaro: boolean;
  status: 'available' | 'vaulted';
  drops: RelicDrop[];
  common: RelicDropBrief[];
  uncommon: RelicDropBrief[];
  rare: RelicDropBrief[];
  locations: RelicLocation[];
}

/** 某个物品的某个部件（部件/物品表的一行） */
export interface ItemPart {
  part: string;
  partCN: string;
  full: string;
  fullCN: string | null;
  itemCN: string | null;
  /** 全部出处遗物名 */
  sources: string[];
  /** 其中当前在库的遗物名 */
  availableFrom: string[];
  rarity: string;
}

/** 一件 Prime 物品 */
export interface PrimeItem {
  item: string;
  itemCN: string | null;
  category: string;
  parts: ItemPart[];
  partCount: number;
  /** 只用当前在库遗物即可凑齐全部部件 */
  obtainable: boolean;
  /** 至少一个部件还能拿到 */
  partially: boolean;
  status: 'available' | 'partial' | 'vaulted';
}

/** 筛选器用的维度值 */
export interface FacetEntry {
  key: string;
  cn: string | null;
  count: number;
}

/** 数据来源说明 */
export interface NameSourceInfo {
  items: string;
  planetsAndMissionTypes: string;
  rule: string;
  dictStats: Record<string, number> | null;
  generatedAt: string | null;
}

export interface RelicMeta {
  source: string;
  sourcePage: string;
  locationSource: string;
  nameSource: NameSourceInfo;
  tierOrder: string[];
  tierCN: Record<string, string>;
  rarityCN: Record<string, string>;
  generatedAt: string;
  cnCoverage: {
    total: number;
    translated: number;
    missing: string[];
  };
}

export interface RelicStats {
  generatedAt: string;
  totalRelics: number;
  availableRelics: number;
  vaultedRelics: number;
  byTier: Record<string, { cn: string; available: number; vaulted: number }>;
  totalItems: number;
  obtainableItems: number;
  relicsWithLocations: number;
  availableWithLocations: number;
}

export interface RelicFacets {
  planets: FacetEntry[];
  missionTypes: FacetEntry[];
}

/** relics.json 的整体结构 */
export interface RelicDataset {
  meta: RelicMeta;
  stats: RelicStats;
  facets: RelicFacets;
  relics: Relic[];
  items: PrimeItem[];
}

/* ---------------- 服务端 API 的响应类型 ---------------- */

export interface HealthResponse {
  ok: true;
  uptimeSec: number;
  node: string;
}

export interface DatasetStatusResponse {
  /** `embedded` = 应用内嵌数据；`user` = 用户目录里的同步产物 */
  source: 'embedded' | 'user';
  /** 用户数据文件路径；用内嵌数据时为空串（此时没有文件可显示） */
  path: string;
  relics: number;
  items: number;
  vaulted: number;
  obtainable: number;
  generatedAt: string;
}

/** API.Sync / API.ImportNames 的返回（与 Go 的 pipeline.Result 同形） */
export interface SyncResult {
  target: string;
  entries: number;
  bytes: number;
  durationMs: number;
}

/** sync:progress 事件的载荷（与 Go 的 app.Progress 同形） */
export interface SyncProgress {
  target: 'relics' | 'versions';
  stage: string;
  done: number;
  total: number;
}

/**
 * 本次启动 owns.json 的恢复来源（Go 侧 owns.Snapshot.recovered）：
 *  - `backup`：主文件缺失/损坏，数据取自 `.bak`，可能缺少最近的录入；
 *  - `corrupt`：主文件损坏且没有可用备份，坏文件已改名留档，当前是空库；
 *  - 空串：主文件正常读取，界面不用提示。
 */
export type OwnsRecovered = '' | 'backup' | 'corrupt';

/** API.Info 的返回（与 Go 的 app.AppInfo 同形） */
export interface AppInfo {
  version: string;
  goVersion: string;
  /** 用户数据目录；空串表示用户目录不可写，只能用内嵌数据 */
  dataPath: string;
  /** owns.json 的路径；空串表示已拥有功能不可用 */
  ownsPath: string;
  relicCount: number;
  itemCount: number;
  generatedAt: string;
  /** 下次同步会用的中文名基线来源 */
  namesSource: 'user' | 'embedded' | 'none';
}

/**
 * API.UiState 的返回（与 Go 的 app.UiState 同形）。
 *
 * 只记跨启动的界面小事，存在用户数据目录的 `ui-state.json`：不能放 localStorage，
 * 因为开发态 devUrl 与构建后的 mygo:// 是不同 origin，会各记各的。
 */
export interface UiState {
  /** 上次启动时弹过更新日志的版本号；空串表示还没记过（等同于首次启动） */
  lastSeenVersion: string;
}

/* ---------------- Prime 物品发布版本 ---------------- */

export interface ItemVersionEntry {
  /** 归一化后的版本号，如 `44`、`42.0.6` */
  version: string;
  /** 物品在 wiki 数据模块里的分类，如 `战甲`、`主武器` */
  kind: string;
}

export interface VersionsFile {
  meta: {
    sources: string[];
    generatedAt: string;
    total: number;
    matched: number;
    unmatched: string[];
    byVersion: Array<{ version: string; count: number }>;
  };
  items: Record<string, ItemVersionEntry>;
}
