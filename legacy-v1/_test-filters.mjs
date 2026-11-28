/* 筛选面板（标签行 · 可折叠 · 多选）的行为测试：直接驱动 index.html 的内联脚本 */
import fs from 'node:fs';
import { createRequire } from 'node:module';
const require = createRequire(import.meta.url);
const { JSDOM } = require('jsdom');

const html = fs.readFileSync('index.html', 'utf8');
const json = fs.readFileSync('relics.json', 'utf8');

let fails = 0;
const ok = (name, cond, extra = '') => {
  if (cond) console.log(`✓ ${name}  ${extra}`);
  else { fails++; console.log(`✗ ${name}  ${extra}`); }
};

const jsErrors = [];
const dom = new JSDOM(html, {
  runScripts: 'dangerously',
  pretendToBeVisual: true,
  url: 'http://localhost/',
  beforeParse(win) {
    win.fetch = async (url) => {
      const u = String(url);
      if (u.includes('relics.json')) return { ok: true, json: async () => JSON.parse(json) };
      return { ok: false, status: 404, json: async () => ({}) };
    };
    win.addEventListener('error', (e) => jsErrors.push(String(e.message || e.error)));
  },
});
const { window } = dom;
await new Promise((r) => setTimeout(r, 1000));
const doc = window.document;

const rowCount = () => doc.querySelectorAll('#main tbody tr').length;
const pills = () => [...doc.querySelectorAll('#activefilters .pill')].map((p) => p.textContent.trim());
const frow = (cat) => [...doc.querySelectorAll('#filters .frow')].find((r) => r.dataset.cat === cat);
const tag = (cat, label) => {
  const r = frow(cat);
  return [...r.querySelectorAll('.fbody .ftag')].find(
    (t) => t.firstChild?.textContent === label,
  );
};
/** 点标签 → 重新渲染后返回行数（必要时先把「+N 个」展开） */
async function tap(cat, label) {
  let t = tag(cat, label);
  if (!t) {
    const more = frow(cat)?.querySelector('.ftag.more');
    if (more) {
      more.onclick();
      await new Promise((r) => setTimeout(r, 40));
      t = tag(cat, label);
    }
  }
  if (!t) throw new Error(`找不到标签 ${cat}/${label}`);
  t.onclick({ stopPropagation() {} });
  await new Promise((r) => setTimeout(r, 60));
  return rowCount();
}
/** 首行标签文本 */
const firstTags = (cat, n = 5) =>
  [...frow(cat).querySelectorAll('.fbody .ftag')].slice(0, n).map((t) => t.textContent);

// —— 1. 结构
ok('没有脚本报错', jsErrors.length === 0, jsErrors.join('; '));
ok('筛选面板存在', !!doc.querySelector('#filters'));
const cats = [...doc.querySelectorAll('#filters .frow')].map((r) => r.dataset.cat);
ok('每个类别一行', cats.length >= 7, cats.join(' / '));
ok('地图 / 任务类型分类存在', cats.includes('地图') && cats.includes('任务类型'));
ok('每个类别都有行首类别名', [...doc.querySelectorAll('#filters .frow')].every((r) => r.querySelector('.fhead')));
ok('默认每行只铺前 18 个（未展开）', [...doc.querySelectorAll('#filters .frow')].every((r) => !r.classList.contains('open')));
ok('已没有下拉框', doc.querySelectorAll('.multisel, .msdd').length === 0);
ok('默认行数 41', rowCount() === 41, `${rowCount()} 行`);

// —— 2. 标签多选：档位
const base = rowCount();
const afterMeso = await tap('档位', '中纪 Meso');
ok('点选「中纪 Meso」后行数变化', afterMeso !== base, `${afterMeso} 行`);
ok('标签进入选中态', !!tag('档位', '中纪 Meso')?.classList.contains('on'));
const afterMesoNeo = await tap('档位', '前纪 Neo');
ok('多选第二个档位累加生效', afterMesoNeo > afterMeso, `${afterMesoNeo} 行`);
ok('出现「档位」pill', pills().some((p) => p.startsWith('档位')), pills().join(' / '));

// 取消勾选
await tap('档位', '中纪 Meso');
await tap('档位', '前纪 Neo');
ok('取消全部档位后恢复', rowCount() === base, `${rowCount()} / ${base}`);

// —— 3. 地图 + 任务类型（同一出处的交集语义）
const afterEarth = await tap('地图', '地球');
ok('选「地球」后行数减少', afterEarth < base && afterEarth > 0, `${afterEarth} 行`);
ok('出现「地图」pill', pills().some((p) => p.startsWith('地图')), pills().join(' / '));
const earthRows = afterEarth;
const afterEarthDef = await tap('任务类型', '防御');
ok('地球 + 防御 命中', afterEarthDef > 0 && afterEarthDef <= earthRows, `${afterEarthDef} 行`);
const badge = tag('地图', '地球');
ok('未显示的选中项也能看到（地球仍在面板中）', !!badge && badge.classList.contains('on'));

// 任务类型是多选：{防御, 生存} 里任一命中即可，地球有防御出处 → 行数不变
const afterEarthSurv = await tap('任务类型', '生存');
ok('地球 + {防御|生存} 仍含防御命中（多选取并集）', afterEarthSurv === afterEarthDef,
  `${afterEarthSurv} / ${afterEarthDef}`);
ok('「任务类型」pill 列出两项', pills().some((p) => p.startsWith('任务类型') && p.includes('防御') && p.includes('生存')),
  pills().join(' / '));
await tap('任务类型', '防御');
// 只剩「生存」：地球没有任何生存节点 → 0 行（这才是交集判定生效的证据）
const afterEarthSurvOnly = rowCount();
ok('地球 + 仅生存 = 0 行（同一出处的交集判定生效）', afterEarthSurvOnly === 0, `${afterEarthSurvOnly} 行`);
ok('0 行时出现空状态提示', [...doc.querySelectorAll('#main .empty')].some((e) => e.textContent.includes('没有匹配的记录')),
  doc.querySelector('#main .empty')?.textContent?.trim().slice(0, 30) || '（无 .empty 元素）');
await tap('任务类型', '生存');
ok('取消后恢复全部', rowCount() === earthRows, `${rowCount()} / ${earthRows}`);

// —— 4. 行首类别名与行尾「+N 个」同一逻辑：展开 / 收回全部选项（当前状态：仅地图=地球）
const beforeFoldRows = rowCount();
const nBefore = frow('地图').querySelectorAll('.fbody .ftag:not(.more)').length;
const foldHead = frow('地图').querySelector('.fhead');
foldHead.onclick({ stopPropagation() {} });
await new Promise((r) => setTimeout(r, 40));
const nAfter = frow('地图').querySelectorAll('.fbody .ftag:not(.more)').length;
ok('点行首类别名 = 展开全部选项', nAfter > nBefore, `${nBefore} → ${nAfter}`);
ok('展开后行首变展开态', frow('地图').classList.contains('open'));
ok('展开后给「只看 18 个」', [...frow('地图').querySelectorAll('.ftag.more')].some((t) => t.textContent.startsWith('只看')));
ok('计数徽标显示已选数', frow('地图').querySelector('.fcount').textContent === '1',
  frow('地图').querySelector('.fcount').textContent);
ok('展开不影响筛选结果', rowCount() === beforeFoldRows, `${rowCount()} / ${beforeFoldRows}`);
foldHead.onclick({ stopPropagation() {} });
await new Promise((r) => setTimeout(r, 40));
ok('再点行首收回前 18 个', frow('地图').querySelectorAll('.fbody .ftag:not(.more)').length === nBefore);
ok('收回后行首回到关闭态', !frow('地图').classList.contains('open'));

// 全局折叠按钮
[...doc.querySelectorAll('#toolbar button')].find((b) => b.textContent === '折叠筛选').onclick();
await new Promise((r) => setTimeout(r, 40));
ok('「折叠筛选」把全部行收起来', [...doc.querySelectorAll('#filters .frow')].every((r) => !r.classList.contains('open')));
[...doc.querySelectorAll('#toolbar button')].find((b) => b.textContent === '展开筛选').onclick();
await new Promise((r) => setTimeout(r, 40));
ok('「展开筛选」把全部行打开', [...doc.querySelectorAll('#filters .frow')].every((r) => r.classList.contains('open')));

// —— 5. 展开更多（先确保全部处于未展开态）
[...doc.querySelectorAll('#toolbar button')].find((b) => b.textContent === '折叠筛选').onclick();
await new Promise((r) => setTimeout(r, 40));
const mt = frow('任务类型');
const more = [...mt.querySelectorAll('.ftag.more')][0];
ok('长列表有「+N 个」', !!more, more?.textContent);
const beforeN = mt.querySelectorAll('.fbody .ftag:not(.more)').length;
more.onclick();
await new Promise((r) => setTimeout(r, 40));
const afterN = frow('任务类型').querySelectorAll('.fbody .ftag:not(.more)').length;
ok('点「+N 个」后标签变多', afterN > beforeN, `${beforeN} → ${afterN}`);

// —— 6. 各分类只显示前若干项时不丢选中（地球此刻仍处于选中态）
const earthTag = tag('地图', '地球');
ok('地图 tag 选中态保留', !!earthTag && earthTag.classList.contains('on'), earthTag?.textContent ?? '（标签不在面板中）');

// —— 7. 重置
[...doc.querySelectorAll('#toolbar button')].find((b) => b.textContent === '重置筛选').onclick();
await new Promise((r) => setTimeout(r, 60));
ok('重置后恢复默认行数', rowCount() === 41, `${rowCount()} 行`);
ok('重置后 pill 清空', pills().length === 0, pills().join(' / '));

// —— 8. 清空单个类别
await tap('地图', '地球');
ok('再次勾选地球', rowCount() < 41, `${rowCount()} 行`);
const clr = [...frow('地图').querySelectorAll('.fmore')].find((b) => b.textContent.includes('清空'));
ok('有「清空 地图」按钮', !!clr);
clr.onclick();
await new Promise((r) => setTimeout(r, 60));
ok('清空地图后恢复', rowCount() === 41, `${rowCount()} 行`);

// —— 9. 切视图不报错
const tabs = [...doc.querySelectorAll('#tabs .tab')];
for (const t of tabs) {
  t.onclick();
  await new Promise((r) => setTimeout(r, 120));
  ok(`切到「${t.textContent.replace(/\d+$/, '')}」视图后无报错`, jsErrors.length === 0, jsErrors.join('; '));
}

console.log(fails ? `\n${fails} 项失败` : '\nALL CHECKS PASSED');
process.exit(fails ? 1 : 0);

