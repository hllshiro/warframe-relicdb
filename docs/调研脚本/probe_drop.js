const fs = require('fs');
const p = process.argv[2];
let t = fs.readFileSync(p, 'utf8').replace(/\\"/g, '"');
const i = t.indexOf('"data":');
let s = t.slice(i + 7);
const re = /\["((?:[^"\\]|\\.)*)","((?:[^"\\]|\\.)*)","((?:[^"\\]|\\.)*)","((?:[^"\\]|\\.)*)","((?:[^"\\]|\\.)*)","((?:[^"\\]|\\.)*)"\]/g;
let m; let last = 0; let n = 0;
while ((m = re.exec(s)) !== null) { last = m.index; n++; }
const rest = s.slice(last, last + 900);
console.log('rows', n);
console.log('after last row:', JSON.stringify(rest));
