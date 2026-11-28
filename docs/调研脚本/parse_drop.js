const fs = require('fs');
const p = process.argv[2];
let t = fs.readFileSync(p, 'utf8');
// cut truncation note
const tc = t.indexOf('\n\n(Content truncated');
const omitted = t.indexOf('\n\n(Omitted ');
let body = t.slice(0, tc >= 0 ? tc : (omitted >= 0 ? omitted : t.length));
body = body.replace(/\\"/g, '"');
const re = /\["((?:[^"\\]|\\.)*)","((?:[^"\\]|\\.)*)","((?:[^"\\]|\\.)*)","((?:[^"\\]|\\.)*)","((?:[^"\\]|\\.)*)","((?:[^"\\]|\\.)*)"\]/g;
let m; const rows = [];
while ((m = re.exec(body)) !== null) rows.push([m[1], m[2], m[3], m[4], m[5], m[6]]);
console.log('rows', rows.length);
const pl = [...new Set(rows.map(r => r[0]))];
console.log('planets', pl.join(' | '));
const moon = [...new Set(rows.filter(r => r[0] === 'Lua').map(r => r[1] + ' / ' + r[2]))];
console.log('moon nodes', moon.length ? moon.join('\n') : '(none)');
