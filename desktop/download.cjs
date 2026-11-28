const fs = require('fs');
(async () => {
  const [url, out] = process.argv.slice(2);
  const res = await fetch(url);
  if (!res.ok) throw new Error('HTTP ' + res.status);
  const buf = Buffer.from(await res.arrayBuffer());
  fs.writeFileSync(out, buf);
  console.error('bytes ' + buf.length);
})().catch((e) => { console.error('FAIL ' + e.message); process.exit(1); });
