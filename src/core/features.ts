/**
 * 功能注册表：每个 feature 自己声明导航项、路由和视图组件。
 * 新增功能时只要在 registry 里加一项即可，App 外壳无需改动。
 */
import type { Component } from 'vue';

/** 一个可在顶部切换的功能分区 */
export interface FeatureRoute {
  /** URL 片段，如 `relics` */
  name: string;
  /** 导航显示名，如 `遗物数据库` */
  title: string;
  /** 一句话说明 */
  description: string;
  /** 路径，如 `/relics` */
  path: string;
  /** 视图组件（懒加载，返回 default 导出） */
  load: () => Promise<{ default: Component }>;
}

/** 一个 feature 模块 = 若干子路由 + 若干视图标签页 */
export interface FeatureDefinition {
  /** 模块 id，如 `relics` */
  id: string;
  /** 模块名，如 `遗物数据库` */
  title: string;
  /** 一句话说明 */
  description: string;
  /** 该模块的路由，第一个为默认入口 */
  routes: FeatureRoute[];
  /** 模块内的视图标签页（可选）。有则顶部二级标签由模块自己渲染 */
  views?: Array<{ key: string; title: string }>;
}

/** 全部已启用功能。新增功能在这里追加。 */
export const FEATURES: FeatureDefinition[] = [
  {
    id: 'relics',
    title: '遗物数据库',
    description: 'Warframe 遗物、掉落物与出处，多维筛选',
    routes: [
      {
        name: 'relics',
        title: '遗物数据库',
        description: '遗物 / 部件 / 物品总览',
        path: '/relics/:view?',
        load: () => import('../features/relics/RelicsFeature.vue'),
      },
    ],
  },
  {
    id: 'settings',
    title: '设置',
    description: '数据状态、同步、中文名快照与已拥有管理',
    routes: [
      {
        name: 'settings',
        title: '设置',
        description: '数据状态、同步、中文名快照与已拥有管理',
        path: '/settings',
        load: () => import('../features/settings/SettingsFeature.vue'),
      },
    ],
  },
];

/** 默认打开的功能 */
export const DEFAULT_FEATURE = FEATURES[0]!;
