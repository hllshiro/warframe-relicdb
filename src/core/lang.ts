/**
 * 显示语言：全站只显示中文。
 *
 * 历史：这里原先有 `cn / raw / both` 三种模式（中文 / 原文 / 中文（英文）），
 * 已按需求移除——界面文本一律只保留中文。中文名的铁律不变：
 * 只有灰机 UserDict / DictCY 里确实存在的中文名才显示，查不到就回落到英文原名，
 * 绝不推导、拼接或用国服译名。
 *
 * 中英对照没有消失，只是从「全局开关」改成「按需查看」：
 * 详情抽屉里有中英对照表（见 features/relics/components/DetailDrawer.vue），
 * 表格里所有游戏文本都可以点击复制（见 core/copy.ts）。
 */
import type { LangMode } from '@shared/constants.ts';

/** 固定为中文；保留这个常量是为了让旧调用点不用大改 */
export const lang = { value: 'cn' as LangMode };
