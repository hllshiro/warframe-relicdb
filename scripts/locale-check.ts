/**
 * 中文-only 改造的渲染层核对：
 *  1. 全站文本里不再出现"英文 + 中文"并排的档位（古纪 Lith 这种）
 *  2. 详情抽屉的中英对照表能算出正确的行（中文 ↔ 英文原名）
 *  3. 所有游戏文本都带 data-copy
 *  4. 设置页是数据更新的唯一入口
 *  5. 旧架构（HTTP 服务端 / C# 壳 / TS 数据管线）不得回来
 *
 * 用法：node scripts/locale-check.ts [样本数]
 *
 * 注意：这里**不 import src/ 里的 .ts/.vue 组件**（它们依赖 `@/`、`@shared/` 别名与 .vue 编译），
 * 而是直接读源码文件做静态断言 + 用数据复算对照表。动态 import src 模块必须用
 * 动态路径 + new Function 绕开 tsc 的静态分析（同 smoke-test.ts / render-check.ts）。
 */
import { existsSync } from 'node:fs';
import { readFile, readdir } from 'node:fs/promises';
import { registerHooks } from 'node:module';
import path from 'node:path';
import { pathToFileURL } from 'node:url';

const ROOT = path.resolve(import.meta.dirname, '..');

// 只有第 [13] 组要 import 一个带别名的模块（src/core/format.ts 引 `@shared/constants.ts`）。
// 用 module.registerHooks 把两个别名映射到真实文件，别处不受影响。
registerHooks({
  resolve(specifier, context, nextResolve) {
    if (specifier.startsWith('@shared/')) {
      return { url: pathToFileURL(path.join(ROOT, 'shared', specifier.slice('@shared/'.length))).href, shortCircuit: true };
    }
    if (specifier.startsWith('@/')) {
      return { url: pathToFileURL(path.join(ROOT, 'src', specifier.slice('@/'.length))).href, shortCircuit: true };
    }
    return nextResolve(specifier, context);
  },
});

let pass = 0;
let fail = 0;

function check(name: string, ok: boolean, detail = ''): void {
  if (ok) {
    pass += 1;
    console.log(`  ✓ ${name}${detail ? `  ${detail}` : ''}`);
  } else {
    fail += 1;
    console.log(`  ✗ ${name}${detail ? `  ${detail}` : ''}`);
  }
}

/** 递归收集 src 下的源码文件 */
async function collectSources(dir: string): Promise<string[]> {
  const out: string[] = [];
  for (const ent of await readdir(dir, { withFileTypes: true })) {
    const full = path.join(dir, ent.name);
    if (ent.isDirectory()) out.push(...(await collectSources(full)));
    else if (/\.(ts|vue|css)$/.test(ent.name)) out.push(full);
  }
  return out;
}

interface DropBrief {
  item: string;
  itemCN: string | null;
  full: string;
  fullCN: string | null;
  rarity: string;
  rarityCN: string;
}

interface Loc {
  planet: string;
  planetCN: string | null;
  node: string;
  type: string;
  typeCN: string | null;
}

interface RelicShape {
  name: string;
  /** 中文遗物名，如 "后纪 A21" */
  nameCN: string;
  tier: string;
  tierCN: string;
  locations: Loc[];
  drops: DropBrief[];
}

interface PartShape {
  part: string;
  partCN: string;
  rarity: string;
  itemCN: string | null;
}

interface ItemShape {
  item: string;
  itemCN: string | null;
  category: string;
  parts: PartShape[];
}

interface DatasetShape {
  relics: RelicShape[];
  items: ItemShape[];
}

async function main(): Promise<void> {
  const data = JSON.parse(
    await readFile(path.join(ROOT, 'data', 'relics.json'), 'utf8'),
  ) as DatasetShape;

  console.log('[1] 源码里不再有"英文与中文同时显示"的残留');
  const files = await collectSources(path.join(ROOT, 'src'));
  const bodies = new Map<string, string>();
  for (const f of files) bodies.set(f, await readFile(f, 'utf8'));

  const forbidden: Array<[string, RegExp, string]> = [
    ['语言切换组件', /\bLangBar\b/, '已删除'],
    ['三模式常量', /\bLANG_MODES\b/, '已删除'],
    ['语言切换函数', /\bsetLang\b/, '已删除'],
    ['英文小字样式', /\bsuben\b/, '已删除'],
    ['both 模式拼接', /`\$\{cn\}（\$\{en\}）`/, '已删除'],
  ];
  for (const [label, re, note] of forbidden) {
    const hit = [...bodies.entries()].filter(([, t]) => re.test(t)).map(([f]) => path.basename(f));
    check(`${label} 无残留（${note}）`, hit.length === 0, hit.length ? hit.join(', ') : '');
  }

  const storeSrc = bodies.get(path.join(ROOT, 'src', 'features', 'relics', 'store.ts')) ?? '';
  check(
    '档位筛选不再拼英文',
    !/\$\{TIER_CN\[t\]\}\s*\$\{t\}/.test(storeSrc) && !/\$\{TIER_CN\[v\] \?\? v\}\s*\$\{v\}/.test(storeSrc),
  );
  const columnsSrc = bodies.get(path.join(ROOT, 'src', 'features', 'relics', 'columns.ts')) ?? '';
  check('档位列只显示中文', /r\.tierCN \|\| r\.tier/.test(columnsSrc) && !/tierChip/.test(columnsSrc));

  console.log('\n[2] 所有游戏文本都带 data-copy');
  const cellsSrc = bodies.get(path.join(ROOT, 'src', 'components', 'cells.ts')) ?? '';
  check('出处 chip 可复制', /'data-copy':\s*copyText/.test(cellsSrc));
  check('掉落 chip 可复制（中文剥掉蓝图）', /'data-copy':\s*copyText/.test(cellsSrc) && /stripBlueprintCN\(text\)/.test(cellsSrc));
  check('遗物 chip 可复制（复制出去的是中文名 display）', /'data-copy':\s*text/.test(cellsSrc) && /const text = display \?\? name/.test(cellsSrc));
  check('按键交互：单击复制 / Alt+单击原动作', /withAlt\(e\)/.test(cellsSrc) && /e\.altKey/.test(cellsSrc));
  check('物品列可复制（含英文原名）', /'data-copy-en':\s*p\.item/.test(columnsSrc));
  check(
    '部件列可复制，且带上物品前缀（含英文原名）',
    /partCopyCN\(p\.item, p\.itemCN, p\.partCN\)/.test(columnsSrc) &&
      /partCopyEN\(p\.item, p\.part, p\.full\)/.test(columnsSrc),
  );

  const appSrc = bodies.get(path.join(ROOT, 'src', 'App.vue')) ?? '';
  check('全局复制监听已挂载', /useCopyOnClick\(\)/.test(appSrc));

  console.log('\n[3] 详情抽屉不再有中英对照表');
  const drawerSrc =
    bodies.get(path.join(ROOT, 'src', 'features', 'relics', 'components', 'DetailDrawer.vue')) ?? '';
  check('抽屉里没有对照表实现', !/TransRow|transRows|transStats|trtable/.test(drawerSrc));
  const cssSrc = bodies.get(path.join(ROOT, 'src', 'style.css')) ?? '';
  check('样式里没有对照表规则', !/\.trtable|\.trkind|\.trcn|\.tren|\.trnone|\.trnote/.test(cssSrc));
  check('抽屉仍有掉落段（含每项数量控件）', /掉落（/.test(drawerSrc) && /OwnStep/.test(drawerSrc));
  check('Ctrl+单击复制英文原名仍在', /data-copy-en/.test(drawerSrc));

  console.log('\n[4] 档位单词不许出现在界面上（Lith / Meso / Neo / Axi）');
  {
    const TIER_WORDS = /\b(Lith|Meso|Neo|Axi)\b/;
    const noCN = data.relics.filter((r) => !r.nameCN);
    check('每个遗物都有中文名 nameCN', noCN.length === 0, `${data.relics.length - noCN.length}/${data.relics.length}`);

    const bad = data.relics.filter((r) => r.nameCN && TIER_WORDS.test(r.nameCN));
    check('遗物中文名里没有档位英文单词', bad.length === 0, bad.slice(0, 3).map((r) => r.nameCN).join(', '));

    const want: Record<string, string> = { Lith: '古纪', Meso: '前纪', Neo: '中纪', Axi: '后纪', Requiem: '安魂' };
    const wrong = data.relics.filter((r) => want[r.tier] && r.tierCN !== want[r.tier]);
    check(
      '档位中文名对应正确（古纪/前纪/中纪/后纪/安魂）',
      wrong.length === 0,
      wrong.length ? wrong.slice(0, 3).map((r) => `${r.name}:${r.tierCN}`).join(', ') : '',
    );

    const sample = data.relics.find((r) => r.tier === 'Axi');
    check(
      '中文遗物名形如「后纪 A21」',
      Boolean(sample) && /^(古纪|前纪|中纪|后纪|安魂) \S+$/.test(sample!.nameCN),
      sample?.nameCN ?? '',
    );
  }

  console.log('\n[5] 稀有度用词：常见 / 罕见 / 稀有');
  {
    const rarities = new Set<string>();
    for (const r of data.relics) for (const d of r.drops) rarities.add(d.rarityCN);
    for (const it of data.items) for (const p of it.parts) rarities.add(p.rarity);
    check('稀有度中文为 常见/罕见/稀有', [...rarities].every((x) => ['常见', '罕见', '稀有', 'Common', 'Uncommon', 'Rare'].includes(x)), [...rarities].join(', '));
    check('不再出现「少见」', !rarities.has('少见') && !bodies.get(path.join(ROOT, 'shared', 'constants.ts'))?.includes('少见'));
  }

  console.log('\n[6] 已拥有：只记数量、沿用中文、不抢复制');
  {
    const ownsSrc = bodies.get(path.join(ROOT, 'src', 'core', 'owns.ts')) ?? '';
    check('存在 owns 模块', ownsSrc.length > 0, 'src/core/owns.ts');
    check('部件键为「物品|部件」', /return\s+`\$\{item\}\|\$\{part\}`/.test(ownsSrc));
    check('已拥有 = 数量 ≥ 需求', /PART_NEED/.test(ownsSrc) && /partFilled/.test(ownsSrc));
    // owns 的数据已经搬到 Go 后端（用户目录里的 owns.json），前端只留内存镜像。
    // 这条断言盯住两件事：浏览器存储与「只存内存」的降级路径不能悄悄回来，
    // 以及引擎取值只有 file / unavailable 两个。
    check(
      '已拥有走 Go 存储，不再用浏览器存储',
      !/indexeddb|localstorage|idbdatabase|opendb/i.test(ownsSrc) &&
        /from '\.\/bridge\.ts'/.test(ownsSrc) &&
        /API\.(Owns|SetOwn|ClearOwns|ExportOwns|ImportOwns)/.test(ownsSrc) &&
        /'file'/.test(ownsSrc) &&
        /'unavailable'/.test(ownsSrc),
      'src/core/owns.ts 只能经 bridge 调 Go（如 API.Owns），引擎只有 file / unavailable',
    );

    const constPath = path.join(ROOT, 'shared', 'constants.ts');
    if (!bodies.has(constPath)) bodies.set(constPath, await readFile(constPath, 'utf8'));
    const constSrc = bodies.get(constPath) ?? '';
    check('拥有筛选有三个选项', /export type OwnsFilter = 'all' \| 'owned' \| 'hide';/.test(constSrc));

    // 数量控件不能带 data-copy，否则会被全局复制监听抢走点击
    const stepper = cellsSrc.slice(cellsSrc.indexOf('export function ownStepper'), cellsSrc.indexOf('export function ownProgress'));
    check('数量控件不带 data-copy（避免被复制监听抢走）', stepper.length > 0 && !/data-copy/.test(stepper));
    check('数量控件阻止行点击（noRowClick）', /noRowClick/.test(stepper));
    // 尺寸回归：`+` / `−` 必须是 span[role=button]，一旦改回 <button> 就会被全局
    // `button { padding: 6px 10px; font-size: 13px }` 撑成大方块（v1.2.0 踩过）。
    check('数量控件不用 <button>（否则被全局 button 样式撑大）', !/h\(\s*'button'/.test(stepper) && /role: 'button'/.test(stepper));
    check('凑齐徽标用中文', /✓ 已凑齐/.test(cellsSrc));

    // 格子占位：按版本视图的格子会被同列最高内容拉伸，必须靠定高盒子兜住
    const versionsSrc = bodies.get(path.join(ROOT, 'src', 'features', 'relics', 'views', 'VersionsView.vue')) ?? '';
    // 格子对齐：数量控件是 18px 小盒子，格子必须 vertical-align: top。
    const styleSrc = bodies.get(path.join(ROOT, 'src', 'style.css')) ?? '';
    check(
      '按版本视图数量控件格子居中不飘',
      /\.vp-own\s*\{[^}]*vertical-align:\s*top/.test(styleSrc),
      'src/style.css 的 .vp-own 需要 vertical-align: top',
    );
    // `!important` 在简写属性上会连带盖掉同一简写的其它分量。
    // .vp-own 曾写 `padding-left: 8px !important`，把 .vparts td 的上下 padding
    // 一起清零，16px 的 `+` 悬在空白里被当成「加号特别大」（连错三版）。
    check(
      '部件表局部样式不用 !important 改 padding',
      !/\.vp-[a-z-]+[^{]*\{[^}]*padding[^;}]*!important/.test(styleSrc),
      'src/style.css 里 .vp-* 规则不要用 padding !important',
    );
    // 类名碰撞：空列表提示块曾叫 `.empty`，和数量控件的空状态 `.ownstep.empty` 同名，
    // 于是那个 16px 的 `+` 被套上 `padding: 60px 20px`，看着就是个巨大的加号格子。
    check(
      '空列表提示块用专用类名 .empty-block（不与 .ownstep.empty 撞名）',
      /\.empty-block\s*\{/.test(styleSrc) && !/^\s*\.empty\s*\{/m.test(styleSrc),
      'src/style.css 不能有裸 .empty 规则',
    );
    check('按版本视图标记已拥有', /✓ 已拥有/.test(versionsSrc) && /isOwned/.test(versionsSrc));
    check('按版本视图可改部件数量', /<OwnStep/.test(versionsSrc) && /bumpOwnCount/.test(versionsSrc));
    check('按版本视图有已拥有面板入口', /<OwnPanel/.test(versionsSrc) && /ownedEntryCount/.test(versionsSrc));
    check('按版本视图显示部分进度', /progressOf/.test(versionsSrc) && /partial/.test(versionsSrc));

    const drawerSrc = bodies.get(path.join(ROOT, 'src', 'features', 'relics', 'components', 'DetailDrawer.vue')) ?? '';
    check('物品抽屉可改数量', /OwnStep/.test(drawerSrc) && /bumpOwnCount/.test(drawerSrc));
  }

  console.log('\n[7] 设置页：数据更新只有这一个入口');
  {
    const settingsPath = path.join(ROOT, 'src', 'features', 'settings', 'SettingsFeature.vue');
    let settingsSrc = bodies.get(settingsPath) ?? '';
    if (!settingsSrc) {
      settingsSrc = await readFile(settingsPath, 'utf8').catch(() => '');
      if (settingsSrc) bodies.set(settingsPath, settingsSrc);
    }
    check('设置页存在', settingsSrc.length > 0, 'src/features/settings/SettingsFeature.vue');
    // v2.4.0：应用内数据同步整体下线。数据随版本发布，同步改在项目里做
    // （node scripts/sync-data.mjs → cmd/regen -fetch），用户量再大也不会去抓 wiki。
    check('设置页不再有应用内同步入口', !/'API\.Sync'/.test(settingsSrc));
    check('设置页不再有中文名快照导入', !/'API\.ImportNames'/.test(settingsSrc));
    check('设置页说明数据随版本发布', /跟着版本走/.test(settingsSrc));
    const apiSrc = await readFile(path.join(ROOT, 'internal', 'app', 'api.go'), 'utf8');
    check(
      'Go 侧没有 API.Sync / API.ImportNames',
      !/func \(a \*API\) Sync\(/.test(apiSrc) && !/func \(a \*API\) ImportNames\(/.test(apiSrc),
    );
    check(
      '项目里提供同步脚本（cmd/regen -fetch + scripts/sync-data.mjs）',
      existsSync(path.join(ROOT, 'scripts', 'sync-data.mjs')) &&
        /-fetch/.test(await readFile(path.join(ROOT, 'cmd', 'regen', 'main.go'), 'utf8')),
    );

    const featuresSrc = bodies.get(path.join(ROOT, 'src', 'core', 'features.ts')) ?? '';
    check(
      'FEATURES 里注册了 settings 且指向设置页',
      /id:\s*'settings'/.test(featuresSrc) && /features\/settings\/SettingsFeature\.vue/.test(featuresSrc),
    );
  }

  console.log('\n[8] 旧架构不得回来（v1 的 HTTP 服务端 / C# 壳 / TS 管线）');
  {
    check('src/core/http.ts 已删除', !existsSync(path.join(ROOT, 'src', 'core', 'http.ts')));
    const srcAll = [...bodies.values()].join('\n');
    check('前端不再 fetch 数据', !/\bfetch\s*\(/.test(srcAll));
    check('前端不再打 /api/*', !/\/api\//.test(srcAll));
    check('前端不再用 IndexedDB', !/indexeddb|idbdatabase|opendb/i.test(srcAll));
    check('仓库里没有 server/ 目录', !existsSync(path.join(ROOT, 'server')));
    check('仓库里没有 desktop/ 目录', !existsSync(path.join(ROOT, 'desktop')));
    const deadScripts = [
      'sync-relics.ts',
      'build-names.ts',
      'build-versions.ts',
      'dev.ts',
      'desktop-check.ts',
      'lib/lua-parse.ts',
    ];
    const stillThere = deadScripts.filter((n) => existsSync(path.join(ROOT, 'scripts', n)));
    check('TS 数据管线脚本已删除', stillThere.length === 0, stillThere.join(', '));
    const viteSrc = await readFile(path.join(ROOT, 'vite.config.ts'), 'utf8');
    check(
      'vite 不再代理 /api（数据走 MyGo IPC）',
      !/'\/api'\s*:/.test(viteSrc) && !/changeOrigin/.test(viteSrc),
      'vite.config.ts 里不该再有 proxy 条目',
    );
  }

  console.log('\n[9] 页内查找（Ctrl+F）');
  {
    const findPath = path.join(ROOT, 'src', 'core', 'find.ts');
    check('src/core/find.ts 存在', existsSync(findPath));
    const findSrc = existsSync(findPath) ? await readFile(findPath, 'utf8') : '';
    check(
      '高亮用 CSS Custom Highlight API，不改 DOM',
      /CSS/.test(findSrc) && /highlights/.test(findSrc) && /createRange/.test(findSrc),
      '插 <mark> 会和 Vue 的 patch 打架',
    );
    check(
      '没有在查找实现里改写页面 DOM',
      !/innerHTML|insertAdjacentHTML|appendChild|replaceChild/.test(findSrc),
    );
    check('Ctrl+F 与 F3 已监听', /'f'/.test(findSrc) && /F3/.test(findSrc));
    check('Esc 在捕获阶段先关查找条', /addEventListener\('keydown', onKeydown, true\)/.test(findSrc));

    const appSrc = await readFile(path.join(ROOT, 'src', 'App.vue'), 'utf8');
    check('App.vue 装了 useCtrlFFind 并渲染 FindBar', /useCtrlFFind\(\)/.test(appSrc) && /<FindBar \/>/.test(appSrc));

    const findBarSrc = await readFile(path.join(ROOT, 'src', 'components', 'FindBar.vue'), 'utf8');
    check('查找条自身带 data-find-skip', /data-find-skip/.test(findBarSrc));
    check('查找条有上一个/下一个', /next\(-1\)/.test(findBarSrc) && /next\(1\)/.test(findBarSrc));

    const styleSrc = await readFile(path.join(ROOT, 'src', 'style.css'), 'utf8');
    check(
      '高亮样式齐全（全部 + 当前）',
      /::highlight\(relicdb-find-all\)/.test(styleSrc) && /::highlight\(relicdb-find-current\)/.test(styleSrc),
    );

    // 用真模块验匹配逻辑（matchOffsets 是纯函数，不碰 DOM）。
    // 必须走动态路径 + new Function，否则 tsc 会把 src/ 拖进 node 项目。
    const load = new Function('p', 'return import(p)') as (p: string) => Promise<{ matchOffsets: (t: string, n: string) => Array<{ at: number; len: number }> }>;
    const mod = await load(pathToFileURL(findPath).href);
    const cases: Array<[string, string, number[]]> = [
      ['迅发电浆炮 Prime 枪托，迅发电浆炮 Prime 蓝图', '迅发电浆炮', [0, 15]],
      ['Acceltra Prime acceltra PRIME', 'acceltra', [0, 15]],
      ['Lith A1 / 古纪 A1', 'a1', [5, 13]],
      ['没有这个词', 'zzz', []],
      // 空查找词最容易写成死循环（indexOf('') 恒返回 0，步进 0），必须直接返回空
      ['同一处不重复计', '', []],
    ];
    const bad = cases.filter(([text, needle, want]) => {
      const got = mod.matchOffsets(text, needle).map((m) => m.at);
      return JSON.stringify(got) !== JSON.stringify(want);
    });
    check(
      'matchOffsets 匹配正确（大小写、中文、编号、空词）',
      bad.length === 0,
      bad.map(([t, n]) => `${n} in ${t}`).join('；'),
    );
    check('matchOffsets 命中长度等于查找词长度', mod.matchOffsets('aaaa', 'aa').every((m) => m.len === 2));
  }

  console.log('\n[10] 中英之间必须有且只有一个空格（Prime 物品名）');
  {
    const tight = /[\u3400-\u9fff][A-Za-z0-9]|[A-Za-z0-9][\u3400-\u9fff]/;
    const relics = JSON.parse(await readFile(path.join(ROOT, 'data', 'relics.json'), 'utf8')) as {
      items: Array<{
        item: string;
        itemCN: string | null;
        parts: Array<{ partCN: string; fullCN: string | null }>;
      }>;
      relics: Array<{ drops: Array<{ itemCN: string | null; partCN: string; fullCN: string | null }> }>;
    };
    const badItems = relics.items.filter((it) => it.itemCN && tight.test(it.itemCN)).map((it) => `${it.item} → ${it.itemCN}`);
    check('物品中文名中英之间有空格', badItems.length === 0, badItems.slice(0, 5).join('；'));

    const badParts = relics.items
      .flatMap((it) => it.parts.map((p) => ({ it: it.item, partCN: p.partCN, fullCN: p.fullCN })))
      .filter((p) => tight.test(p.partCN) || (p.fullCN !== null && tight.test(p.fullCN)));
    check(
      '部件名与全名中英之间有空格',
      badParts.length === 0,
      badParts
        .slice(0, 5)
        .map((p) => `${p.it} → ${p.fullCN ?? p.partCN}`)
        .join('；'),
    );

    const badDrops = relics.relics
      .flatMap((r) => r.drops)
      .filter((d) => (d.itemCN !== null && tight.test(d.itemCN)) || tight.test(d.partCN) || (d.fullCN !== null && tight.test(d.fullCN)));
    check('掉落里的物品/部件中文名同样带空格', badDrops.length === 0, `${badDrops.length} 处`);

    const names = JSON.parse(await readFile(path.join(ROOT, 'data', 'names.json'), 'utf8')) as {
      items: Record<string, string>;
    };
    const badNames = Object.entries(names.items).filter(([, cn]) => tight.test(cn));
    check('data/names.json 里的中文名同样带空格', badNames.length === 0, badNames.slice(0, 3).map(([en, cn]) => `${en} → ${cn}`).join('；'));

    const pipelines = ['names.go', 'relics.go']
      .map((f) => path.join(ROOT, 'internal', 'pipeline', f))
      .filter((p) => existsSync(p));
    const pipelineSrc = (await Promise.all(pipelines.map((p) => readFile(p, 'utf8')))).join('\n');
    check('空格由管线统一补齐（spacedCN）', /func spacedCN\(/.test(pipelineSrc) && /spacedCN\(/.test(pipelineSrc));
  }


  console.log('\n[11] 更新日志（每个版本首次打开时弹出）');
  {
    const clPath = path.join(ROOT, 'src', 'core', 'changelog.ts');
    const modalPath = path.join(ROOT, 'src', 'components', 'ChangelogModal.vue');
    const readIf = async (p: string): Promise<string> => (existsSync(p) ? readFile(p, 'utf8') : '');
    check('changelog.ts 与 ChangelogModal.vue 存在', existsSync(clPath) && existsSync(modalPath));

    const clSrc = await readIf(clPath);
    const modalSrc = await readIf(modalPath);
    const appSrc = await readIf(path.join(ROOT, 'src', 'App.vue'));
    const mainSrc = await readIf(path.join(ROOT, 'main.go'));
    const apiSrc = await readIf(path.join(ROOT, 'internal', 'app', 'changelog.go'));

    // CHANGELOG.md 必须真的编进程序：装好的 exe 边上没有这个文件
    check(
    'main.go 内嵌用户视角的更新日志并交给 API',
    /go:embed CHANGELOG\.user\.md/.test(mainSrc) && /WithChangelog\(/.test(mainSrc),
  );
    check('Go 提供 API.Changelog / API.UiState / MarkVersionSeen', /func \(a \*API\) Changelog\(\)/.test(apiSrc) && /func \(a \*API\) UiState\(\)/.test(apiSrc) && /func \(a \*API\) MarkVersionSeen\(\)/.test(apiSrc));
    // 「首次打开」的记账必须落在用户目录的文件里：放 localStorage 会因 origin 不同各记各的
    check('已读版本写在用户目录的 ui-state.json（不是 localStorage）', /ui-state\.json/.test(apiSrc) && !/localStorage/.test(clSrc));

    check('App.vue 挂载弹窗并调用 maybeShowChangelog', /<ChangelogModal \/>/.test(appSrc) && /maybeShowChangelog\(\)/.test(appSrc));
    check('同一版本只弹一次，弹完记已读', /state\.lastSeenVersion === info\.version/.test(clSrc) && /MarkVersionSeen/.test(clSrc));
    check('读不到日志时只提示不抛错', /changelogError/.test(clSrc) && /API\.Changelog/.test(clSrc));
    check('弹窗白名单渲染、没有 v-html、Esc 可关', !/v-html/.test(modalSrc) && /'Escape'/.test(modalSrc) && /closeChangelog/.test(modalSrc));
    check('设置页可以重新打开更新日志', /openChangelog/.test(await readIf(path.join(ROOT, 'src', 'features', 'settings', 'SettingsFeature.vue'))));

    // 用真模块验解析（纯函数，不碰 DOM）。动态路径 + new Function 绕开 tsc 静态分析。
    type ChangelogEntry = { version: string; date: string; summary: string; sections: Array<{ title: string; items: Array<{ text: string; children: string[] }> }> };
    const load = new Function('p', 'return import(p)') as (p: string) => Promise<{
      parseChangelog: (md: string) => ChangelogEntry[];
      parseInline: (text: string) => Array<{ kind: string; text: string; href?: string }>;
    }>;
    const mod = await load(pathToFileURL(clPath).href);

    const sample = [
      '# Changelog',
      '',
      '规则说明段落（在第一个版本之前，应被忽略）',
      '',
      '## [Unreleased]',
      '',
      '- 这条不该出现',
      '',
      '## [9.9.9] - 2026-01-01',
      '',
      '这是一句版本摘要。',
      '',
      '### 新增',
      '',
      '- **加粗开头**：正文里有 `代码` 和 [链接](https://example.com/x)，',
      '  折行继续写。',
      '  - 子条目一',
      '  - 子条目二',
      '- 第二条',
      '',
      '### 修复',
      '',
      '- 只此一条',
      '',
      '---',
      '',
      '## [9.9.8] - 2025-12-31',
      '',
      '### 变更',
      '',
      '- 旧版本一条',
    ].join('\n');
    const parsed = mod.parseChangelog(sample);
    check('版本按出现顺序排列、跳过 Unreleased', parsed.map((e) => e.version).join(',') === '9.9.9,9.9.8', parsed.map((e) => e.version).join(','));

    const first = parsed[0];
    check('版本日期与摘要解析正确', first?.date === '2026-01-01' && first.summary === '这是一句版本摘要。', `${first?.date} / ${first?.summary}`);
    check('小节与条目数正确', first?.sections.length === 2 && first.sections[0]?.items.length === 2, JSON.stringify(first?.sections.map((s) => [s.title, s.items.length])));

    const item0 = first?.sections[0]?.items[0];
    check(
      '折行续写拼回同一条目',
      item0?.text === '**加粗开头**：正文里有 `代码` 和 [链接](https://example.com/x)，折行继续写。',
      item0?.text ?? '',
    );
    check('子条目挂到上一条，且不吞后续条目', item0?.children.length === 2 && item0.children[1] === '子条目二' && first.sections[0]?.items[1]?.text === '第二条' && first.sections[0].items[1].children.length === 0);

    const inline = mod.parseInline('**粗** 和 `码` 与 [名](https://a.b/c) 尾');
    check(
      '行内语法解析为 文本/粗体/代码/链接',
      inline.map((s) => s.kind).join(',') === 'bold,text,code,text,link,text' && inline.find((s) => s.kind === 'link')?.href === 'https://a.b/c',
      inline.map((s) => `${s.kind}:${s.text}`).join('|'),
    );
    check('没有语法时原样返回一段文本', JSON.stringify(mod.parseInline('纯文本')) === JSON.stringify([{ kind: 'text', text: '纯文本' }]));
  }

  console.log('\n[12] 应用内更新（GitHub Release）');
  {
    const buildSrc = await (async () =>
      existsSync(path.join(ROOT, 'scripts', 'build-app.mjs'))
        ? readFile(path.join(ROOT, 'scripts', 'build-app.mjs'), 'utf8')
        : '')();
    const updaterSrc = await (async () =>
      existsSync(path.join(ROOT, 'internal', 'updater', 'updater.go'))
        ? readFile(path.join(ROOT, 'internal', 'updater', 'updater.go'), 'utf8')
        : '')();
    const applySrc = await (async () =>
      existsSync(path.join(ROOT, 'internal', 'updater', 'apply.go'))
        ? readFile(path.join(ROOT, 'internal', 'updater', 'apply.go'), 'utf8')
        : '')();
    const appUpdateSrc = await (async () =>
      existsSync(path.join(ROOT, 'internal', 'app', 'update.go'))
        ? readFile(path.join(ROOT, 'internal', 'app', 'update.go'), 'utf8')
        : '')();
    const mainSrc = await (async () =>
      existsSync(path.join(ROOT, 'main.go')) ? readFile(path.join(ROOT, 'main.go'), 'utf8') : '')();
    const coreSrc = await (async () =>
      existsSync(path.join(ROOT, 'src', 'core', 'update.ts'))
        ? readFile(path.join(ROOT, 'src', 'core', 'update.ts'), 'utf8')
        : '')();
    const settingsSrc = await (async () =>
      existsSync(path.join(ROOT, 'src', 'features', 'settings', 'SettingsFeature.vue'))
        ? readFile(path.join(ROOT, 'src', 'features', 'settings', 'SettingsFeature.vue'), 'utf8')
        : '')();
    const appSrc = await (async () =>
      existsSync(path.join(ROOT, 'src', 'App.vue')) ? readFile(path.join(ROOT, 'src', 'App.vue'), 'utf8') : '')();

    check(
      '构建产物名不带版本号（一键更新靠它原地替换）',
      /'WarframeRelicDB\.exe'/.test(buildSrc) && !/WarframeRelicDB-v\$\{version\}/.test(buildSrc),
    );
    check(
      '更新客户端指向自己的仓库与固定资产名',
      /warframe-relicdb/.test(updaterSrc) && /AssetName\s*=\s*"WarframeRelicDB\.exe"/.test(updaterSrc),
    );
    check(
      '替换用的是「改名让位」而不是覆盖正在运行的 exe',
      /os\.Rename\(target,\s*old\)/.test(applySrc) && /oldSuffix\s*=\s*"\.old"/.test(applySrc),
    );
    check(
      '启动时清理上次留下的 .old',
      /CleanupOldExe/.test(mainSrc) && /func CleanupOldExe\(\)/.test(appUpdateSrc),
    );
    check(
      '前端只经两个 IPC 走更新，启动时不联网',
      /API\.CheckUpdate/.test(coreSrc) &&
        /API\.ApplyUpdate/.test(coreSrc) &&
        !/CheckUpdate|ApplyUpdate/.test(appSrc),
    );
    check(
      '设置页有「检查更新」与「下载并重启」',
      /检查更新/.test(settingsSrc) && /下载并重启/.test(settingsSrc),
    );
    check(
      '下载走不设整体超时的客户端（10 秒会掐断十几 MB 的下载）',
      /func \(c \*Client\) Downloader\(\) \*http\.Client \{/.test(updaterSrc) &&
        /Download\(ctx,\s*a\.downloadHTTPClient\(\)/.test(appUpdateSrc),
    );
    check(
      '查询发布信息与下载用两套超时（只有前者带整体 Timeout）',
      /const apiTimeout = 10 \* time\.Second/.test(updaterSrc) &&
        /HTTP:\s*&http\.Client\{Timeout: apiTimeout/.test(updaterSrc) &&
        !/Timeout: 10 \* time\.Second/.test(appUpdateSrc),
    );
    check(
      '下载中断的报错带已写入字节数',
      /func downloadInterrupt\(/.test(applySrc) && /已写入/.test(applySrc),
    );
  }

  console.log('\n[13] 复制部件名要带上物品前缀 / 更新日志写给人看');
  {
    const fmt = (await import(pathToFileURL(path.join(ROOT, 'src', 'core', 'format.ts')).href)) as {
      partCopyCN: (item: string, itemCN: string | null, partCN: string) => string;
      partCopyEN: (item: string, part: string, full: string) => string;
    };
    check('部件复制的中文全名 = 物品名 + 空格 + 部件名', fmt.partCopyCN('Afentis Prime', '圣英 Prime', '刀刃') === '圣英 Prime 刀刃');
    check('未译物品退化成英文名，与界面显示一致', fmt.partCopyCN('Ayatan Amber Star', null, '刀刃') === 'Ayatan Amber Star 刀刃');
    check('部件名为空时只给物品名（不留尾随空格）', fmt.partCopyCN('Ayatan Amber Star', '阿耶檀识琥珀星', '') === '阿耶檀识琥珀星');
    check('英文全名优先用 full', fmt.partCopyEN('Afentis Prime', 'Blade', 'Afentis Prime Blade') === 'Afentis Prime Blade');
    check('英文没有 full 时兜底拼接', fmt.partCopyEN('Afentis Prime', 'Blade', '') === 'Afentis Prime Blade');
  check(
    '部件复制去掉尾部「蓝图」',
    fmt.partCopyCN('Lavos Prime', '拉沃斯 Prime', '系统蓝图') === '拉沃斯 Prime 系统' &&
      fmt.partCopyCN('Lavos Prime', '拉沃斯 Prime', '头部神经光元蓝图') === '拉沃斯 Prime 头部神经光元' &&
      fmt.partCopyCN('Lavos Prime', '拉沃斯 Prime', '枪托蓝图') === '拉沃斯 Prime 枪托',
  );
  check('「蓝图」本身剥完只给物品名', fmt.partCopyCN('Lavos Prime', '拉沃斯 Prime', '蓝图') === '拉沃斯 Prime');
  check(
    '英文复制保留 Blueprint（只中文剥）',
    fmt.partCopyEN('Lavos Prime', 'Systems', 'Lavos Prime Systems Blueprint') === 'Lavos Prime Systems Blueprint',
  );
  {
    const wf = await (async () =>
      existsSync(path.join(ROOT, '.github', 'workflows', 'release.yml'))
        ? readFile(path.join(ROOT, '.github', 'workflows', 'release.yml'), 'utf8')
        : '')();
    check('Release 由 CI 出：workflow 存在且要 contents: write', /contents:\s*write/.test(wf));
    check(
      'workflow 构建并自检同一个 exe',
      /node scripts\/build-app\.mjs/.test(wf) && /WarframeRelicDB\.exe --selftest/.test(wf),
    );
  }

    // 读一个仓库内文件的辅助（这三处只做静态断言，不解析）
    const rd = async (rel: string): Promise<string> => {
      const file = path.join(ROOT, rel);
      return existsSync(file) ? readFile(file, 'utf8') : '';
    };
    const columnsSrc = await rd('src/features/relics/columns.ts');
    const versionsSrc = await rd('src/features/relics/views/VersionsView.vue');
    const drawerSrc = await rd('src/features/relics/components/DetailDrawer.vue');
    check(
      '三处部件名复制都走 partCopyCN（不再只有 p.partCN）',
      /partCopyCN\(p\.item, p\.itemCN, p\.partCN\)/.test(columnsSrc) &&
        /partCopyCN\(it\.item, it\.itemCN, p\.partCN\)/.test(versionsSrc) &&
        /partCopyCN\(item\.item, item\.itemCN, p\.partCN\)/.test(drawerSrc),
    );
    check(
      '没有残留「只复制部件名」的写法',
      !/'data-copy':\s*p\.partCN/.test(columnsSrc) &&
        !/:data-copy="p\.partCN"/.test(versionsSrc) &&
        !/:data-copy="p\.partCN"/.test(drawerSrc),
    );

    const userLog = await rd('CHANGELOG.user.md');
    const mainSrc2 = await rd('main.go');
    check('用户视角更新日志存在且第一个版本是当前版本', /## \[2\.\d+\.\d+\]/.test(userLog));
    check('程序内嵌的是用户视角那份', /go:embed CHANGELOG\.user\.md/.test(mainSrc2));
    check(
      '用户视角更新日志里没有开发术语',
      !/(API\.|internal\/|\.go\b|\.ts\b|go test|locale-check|src\/|--selftest|接口|重构|单元测试|提交)/.test(
        userLog.slice(userLog.indexOf('\n---\n')),
      ),
    );
    check('用户视角更新日志写了写法规矩（三条）', /写法上有三条硬规矩/.test(userLog));
  }

  console.log(`\n结果：${pass} 通过 / ${fail} 失败`);
  if (fail > 0) process.exitCode = 1;
}

void main();
