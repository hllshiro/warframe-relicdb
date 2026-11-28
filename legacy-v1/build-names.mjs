#!/usr/bin/env node
/**
 * cn-names.json 生成脚本
 * ------------------------------------------------------------------
 * 中文名全部来自灰机 wiki，绝不手写、不猜、不补：
 *
 *   1) 物品名  ← Data:DictCY.tabx 的「国际服名称」列（ns3500 增强表格，1186 行）
 *                · 只用国际服列，国服列一律不要
 *                · 国际服名称 == 英文原名 时（战甲/登录艇等都是这样）视为「没有中文」，不收录
 *   2) 星球/任务类型 ← 灰机 api 的 redirects：英文页名会重定向到中文页，
 *                query.redirects[].from/to 就是权威映射
 *   3) 节点名   ← 灰机节点页基本都是英文标题，没有可靠中文源，一律不收录（保持英文）
 *
 * 抓取原因：本机 node 直连 warframe.huijiwiki.com 会被 Cloudflare 挡（HTTP 403
 * 「请稍候…」挑战页），所以 names-src/ 下的两个 fixture 是用带浏览器指纹的抓取
 * 通道取回的原始结果。要更新中文名时：重新抓这两个 fixture，再跑本脚本。
 *
 * 用法：node build-names.mjs
 */

import fs from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const SRC = path.join(__dirname, 'names-src');
const OUT = path.join(__dirname, 'cn-names.json');

/** 归一化：大小写、& 两侧空格、连续空格。DicCY 里写的是 "Silva& Aegis Prime" */
export const normKey = (s) =>
  String(s ?? '')
    .toLowerCase()
    .replace(/\s*&\s*/g, '&')
    .replace(/\s+/g, ' ')
    .trim();

async function main() {
  const dict = JSON.parse(await fs.readFile(path.join(SRC, 'dictcy.json'), 'utf8'));
  const rd = JSON.parse(await fs.readFile(path.join(SRC, 'redirects.json'), 'utf8'));

  /** en -> cn */
  const items = {};
  let sameAsEnglish = 0;
  let cnCount = 0;
  const skipped = [];
  for (const row of dict.rows ?? []) {
    const en = String(row.en ?? '').trim();
    const intl = String(row.intl ?? '').trim();
    if (!en) continue;
    if (!intl || intl === '暂无' || intl === '保留') {
      skipped.push(en);
      continue;
    }
    if (normKey(intl) === normKey(en)) {
      sameAsEnglish++; // 国际服不翻译（战甲、登录艇…）→ 不收录
      continue;
    }
    if (items[en] && items[en] !== intl) continue; // 重复条目，保留先出现的
    items[en] = intl;
    cnCount++;
  }

  const planets = {};
  for (const [en, cn] of Object.entries(rd.planets ?? {})) {
    if (!cn || normKey(cn) === normKey(en)) continue;
    planets[en] = cn;
  }
  const missionTypes = {};
  for (const [en, cn] of Object.entries(rd.missionTypes ?? {})) {
    if (!cn || normKey(cn) === normKey(en)) continue;
    missionTypes[en] = cn;
  }

  const payload = {
    meta: {
      generatedAt: new Date().toISOString().slice(0, 10),
      policy: [
        '物品中文名只取「国际服名称」列，国服名称一律不用',
        '国际服名称与英文原名相同 → 视为无中文，界面只显示英文',
        '查不到中文 → 留空，界面只显示英文；不做任何后缀推导或补全',
        '节点名无可靠中文源，全部保持英文',
      ],
      sources: {
        items: {
          page: 'Data:DictCY.tabx',
          url: dict.source,
          fetchedAt: dict.fetchedAt,
          rows: (dict.rows ?? []).length,
        },
        planetsAndMissionTypes: {
          api: rd.source,
          fetchedAt: rd.fetchedAt,
        },
      },
      counts: {
        dictRows: (dict.rows ?? []).length,
        itemsWithCN: cnCount,
        itemsSameAsEnglish: sameAsEnglish,
        itemsSkipped: skipped.length,
        planets: Object.keys(planets).length,
        missionTypes: Object.keys(missionTypes).length,
        nodes: 0,
      },
    },
    items,
    planets,
    missionTypes,
    nodes: {},
  };

  await fs.writeFile(OUT, JSON.stringify(payload, null, 1), 'utf8');
  const kb = ((await fs.stat(OUT)).size / 1024).toFixed(1);
  console.log(`✓ 已写出 ${OUT}（${kb} KB）`);
  console.log(`  DictCY ${payload.meta.counts.dictRows} 行：`);
  console.log(`    有中文物品 ${cnCount} 个`);
  console.log(`    国际服名==英文（不算中文） ${sameAsEnglish} 个`);
  console.log(`    空值/暂无 ${skipped.length} 个`);
  console.log(`  星球 ${payload.meta.counts.planets} 个 / 任务类型 ${payload.meta.counts.missionTypes} 种`);
  if (skipped.length) console.log(`  跳过样例：${skipped.slice(0, 8).join(', ')}`);
}

main().catch((err) => {
  console.error('生成失败：', err);
  process.exit(1);
});
