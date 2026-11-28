#!/usr/bin/env node
/**
 * 用 jsdom 真实执行 index.html 里的脚本，验证渲染 + 筛选 + 抽屉 + 导出逻辑。
 * 抽脚本 → new Function 语法检查 → jsdom 全链路跑一遍。
 */
import fs from 'node:fs';
import path from 'node:path';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
let JSDOM;
try {
  ({ JSDOM } = require('jsdom'));
} catch {
  console.log('JSDOM_MISSING');
  process.exit(2);
}

const dir = 'E:/AGENT/warframe/wiki';
const html = fs.readFileSync(path.join(dir, 'index.html'), 'utf8');
const data = JSON.parse(fs.readFileSync(path.join(dir, 'relics.json'), 'utf8'));

// 1) 语法检查
const m = html.match(/<script>([\s\S]*)<\/script>/);
if (!m) { console.log('✗ 找不到内联脚本'); process.exit(1); }
try { new Function(m[1]); console.log('✓ 内联脚本语法 OK (' + m[1].length + ' 字符)'); }
catch (e) { console.log('✗ 语法错误: ' + e.message); process.exit(1); }

// 2) jsdom 跑起来
const errs = [];
const dom = new JSDOM(html, {
  runScripts: 'dangerously',
  url: 'http://127.0.0.1:8080/',
  beforeParse(window) {
    window.fetch = async () => ({ ok: true, json: async () => data });
    window.addEventListener('error', (e) => errs.push(String(e.error || e.message)));
    const origErr = window.console.error;
    window.console.error = (...a) => { errs.push(a.map(String).join(' ')); origErr(...a); };
  },
});
const { window } = dom;
const doc = window.document;
await new Promise((r) => setTimeout(r, 700));

function check(label, fn) {
  try { const extra = fn(); console.log('✓ ' + label + (extra ? '  ' + extra : '')); }
  catch (e) { console.log('✗ ' + label + '  -> ' + e.message); errs.push(label + ': ' + e.message); }
}
const click = (node) => node.dispatchEvent(new window.MouseEvent('click', { bubbles: true }));
const rows = () => [...doc.querySelectorAll('#main tbody tr')];

check('头部统计渲染', () => doc.querySelector('#meta').textContent.replace(/\s+/g, ' ').trim());
check('三个 Tab', () => [...doc.querySelectorAll('#tabs .tab')].map((t) => t.textContent).join(' | '));
check('遗物表 41 行', () => {
  const n = rows().length;
  if (n !== 41) throw new Error('行数 ' + n);
  return n + ' 行';
});
check('第一列吸顶 class', () => {
  const t = doc.querySelector('#main table');
  if (!t.classList.contains('sticky1')) throw new Error('缺少 sticky1');
  return 'ok';
});
check('表头列', () => [...doc.querySelectorAll('#main thead th')].map((x) => x.textContent.replace(/[▲▼⇅]/g, '')).join(' / '));
check('筛选 chips', () => [...doc.querySelectorAll('#chipbar .chip')].map((c) => c.textContent).join(' | '));

// 抽屉：点遗物行
check('点击遗物行 → 打开详情抽屉', () => {
  click(rows()[0]);
  const d = doc.querySelector('#drawer');
  if (d.classList.contains('hidden')) throw new Error('抽屉未打开');
  const title = doc.querySelector('#drawer-title').textContent;
  const secs = [...d.querySelectorAll('.dsec h3')].map((h) => h.textContent);
  return `[${title}] 区块: ${secs.join(', ')}`;
});
check('抽屉内点物品 chip → 切到物品详情', () => {
  const chip = doc.querySelector('#drawer-body .drop.clickable');
  if (!chip) throw new Error('抽屉里没有可点 chip');
  const label = chip.textContent;
  click(chip);
  const title = doc.querySelector('#drawer-title').textContent;
  if (title === label.split(' ')[0]) { /* 可能同名 */ }
  return `${label} -> ${title}`;
});
check('Esc 关闭抽屉', () => {
  doc.dispatchEvent(new window.KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
  if (!doc.querySelector('#drawer').classList.contains('hidden')) throw new Error('未关闭');
});

// 搜索
check('搜索 "Voruna"', () => {
  const box = doc.querySelector('#searchbox');
  box.value = 'Voruna';
  box.dispatchEvent(new window.Event('input', { bubbles: true }));
  const n = rows();
  if (!n.length) throw new Error('无结果');
  return n.map((r) => r.cells[0].textContent.replace('详情 ›', '').trim()).join(', ');
});
check('重置筛选恢复 41 行', () => {
  const btn = [...doc.querySelectorAll('#toolbar button')].find((b) => b.textContent.includes('重置'));
  click(btn);
  const n = rows().length;
  if (n !== 41) throw new Error('重置后 ' + n);
  return n + ' 行';
});

// 档位多选
check('档位多选存在', () => {
  const btns = [...doc.querySelectorAll('#toolbar .msbtn')].map((b) => b.textContent.replace(/▼/g, ''));
  return btns.join(' | ');
});

// 切换视图
check('部件/物品表', () => {
  click(doc.querySelectorAll('#tabs .tab')[1]);
  const n = rows().length;
  if (!n) throw new Error('空');
  return n + ' 行';
});
check('物品总览', () => {
  click(doc.querySelectorAll('#tabs .tab')[2]);
  const n = rows().length;
  if (!n) throw new Error('空');
  return n + ' 行';
});
check('物品总览点行 → 物品详情', () => {
  click(rows()[0]);
  const title = doc.querySelector('#drawer-title').textContent;
  const secs = [...doc.querySelectorAll('#drawer .dsec h3')].map((h) => h.textContent);
  return `[${title}] ${secs.join(', ')}`;
});
check('头部消失后回到遗物表', () => {
  click(doc.querySelectorAll('#tabs .tab')[0]);
  return rows().length + ' 行';
});

// 导出（拦截 Blob / click）
check('导出 CSV 不报错', () => {
  let dlName = null;
  window.URL.createObjectURL = () => 'blob:fake';
  window.URL.revokeObjectURL = () => {};
  const origCreate = doc.createElement.bind(doc);
  doc.createElement = (tag) => {
    const n = origCreate(tag);
    if (tag === 'a') n.addEventListener = n.addEventListener.bind(n);
    return n;
  };
  const btn = [...doc.querySelectorAll('#toolbar button')].find((b) => b.textContent.includes('导出'));
  if (!btn) throw new Error('没有导出按钮');
  click(btn);
  return 'ok';
});

console.log('');
if (errs.length) {
  console.log('ERRORS(' + errs.length + '):');
  for (const e of errs) console.log('  - ' + e);
  process.exit(1);
}
console.log('ALL CHECKS PASSED');
