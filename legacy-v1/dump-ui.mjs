#!/usr/bin/env node
/** 用 jsdom 渲染 index.html 并输出纯文本结构快照，方便无浏览器环境下核对界面内容。 */
import fs from 'node:fs';
import path from 'node:path';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const { JSDOM } = require('jsdom');

const dir = 'E:/AGENT/warframe/wiki';
const html = fs.readFileSync(path.join(dir, 'index.html'), 'utf8');
const data = JSON.parse(fs.readFileSync(path.join(dir, 'relics.json'), 'utf8'));

const dom = new JSDOM(html, {
  runScripts: 'dangerously',
  url: 'http://127.0.0.1:8080/',
  beforeParse(window) {
    window.fetch = async () => ({ ok: true, json: async () => data });
  },
});
const { window } = dom;
const doc = window.document;
await new Promise((r) => setTimeout(r, 700));

const q = (s) => doc.querySelector(s)?.textContent?.replace(/\s+/g, ' ').trim() ?? '';
const out = [];
const line = (s = '') => out.push(s);

line('════════ 顶栏 ════════');
line(q('h1'));
line(q('#meta'));
line('');
line('════════ Tabs ════════');
line([...doc.querySelectorAll('#tabs .tab')].map((t) => t.textContent.replace(/\s+/g, ' ').trim()).join('   '));
line('');
line('════════ 工具条 ════════');
line([...doc.querySelectorAll('#toolbar > *')].map((n) => n.textContent.replace(/\s+/g, ' ').trim() || n.placeholder).filter(Boolean).join('  |  '));
line('');
line('════════ 快捷筛选 ════════');
line([...doc.querySelectorAll('#chipbar > *')].map((n) => (n.className.includes('chip') ? (n.className.includes('active') ? '[' + n.textContent + ']' : n.textContent) : '·' + n.textContent)).join(' '));
line('');
line('════════ 遗物表 ════════');
const table = doc.querySelector('#main table');
const ths = [...table.querySelectorAll('thead th')].map((x) => x.textContent.replace(/[▲▼⇅]/g, '').trim());
line(ths.join(' ┃ '));
for (const tr of table.querySelectorAll('tbody tr')) {
  const cells = [...tr.cells].map((c) => c.textContent.replace(/\s+/g, ' ').trim());
  line(cells.join(' ┃ '));
}
line('');
line('════════ 页脚 ════════');
line(q('#footer'));
line('');
line('════════ 抽屉（点第一行）════════');
table.querySelector('tbody tr').dispatchEvent(new window.MouseEvent('click', { bubbles: true }));
line('标题: ' + q('#drawer-title'));
for (const sec of doc.querySelectorAll('#drawer-body .dsec')) {
  line('  【' + sec.querySelector('h3').textContent + '】');
  for (const row of sec.querySelectorAll('.drow')) {
    const k = row.querySelector('.k')?.textContent ?? '';
    const v = row.querySelector('.v')?.textContent ?? '';
    line('    ' + k + ': ' + v);
  }
}

const txt = out.join('\n');
console.log(txt);
fs.writeFileSync(path.join(dir, '_snapshot.txt'), txt, 'utf8');
