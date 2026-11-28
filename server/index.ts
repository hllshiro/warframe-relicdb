/**
 * 生产服务器：serve dist/ 静态文件 + SPA 回退 + /api 路由。
 * 直接用 node 运行（node 22.6+ 原生支持 TypeScript 类型擦除）：
 *   node server/index.ts
 *   PORT=4173 node server/index.ts（4173 即默认端口）
 */
import http from 'node:http';
import { handleHealth, handleRelics, handleStatus, handleSync } from './api/relics.ts';
import { handleVersions } from './api/versions.ts';
import { HOST, PATHS, PORT } from './config.ts';
import { sendJSON, sendText, serveStatic } from './http.ts';

async function route(req: http.IncomingMessage, res: http.ServerResponse): Promise<void> {
  const url = new URL(req.url ?? '/', 'http://localhost');
  const pathname = url.pathname;
  const method = req.method ?? 'GET';

  if (pathname.startsWith('/api/')) {
    if (method === 'OPTIONS') {
      res.writeHead(204, {
        'access-control-allow-origin': '*',
        'access-control-allow-methods': 'GET,POST,OPTIONS',
        'access-control-allow-headers': 'content-type',
      });
      res.end();
      return;
    }
    if (pathname === '/api/health' && method === 'GET') return handleHealth(req, res);
    if (pathname === '/api/status' && method === 'GET') return handleStatus(req, res);
    if (pathname === '/api/relics' && method === 'GET') return handleRelics(req, res);
    if (pathname === '/api/versions' && method === 'GET') return handleVersions(req, res);
    if (pathname === '/api/sync' && method === 'POST') return handleSync(req, res);
    sendJSON(req, res, 404, { ok: false, error: `未知接口 ${method} ${pathname}` });
    return;
  }

  if (method !== 'GET' && method !== 'HEAD') {
    sendText(res, 405, 'Method Not Allowed');
    return;
  }

  await serveStatic(req, res, PATHS.dist, PATHS.indexHtml);
}

const server = http.createServer((req, res) => {
  void route(req, res).catch((error: unknown) => {
    const message = error instanceof Error ? error.message : String(error);
    console.error('[server] 未处理异常：', error);
    if (!res.headersSent) sendJSON(req, res, 500, { ok: false, error: message });
    else res.end();
  });
});

server.listen(PORT, HOST, () => {
  console.log(`▸ Warframe 资料站  http://127.0.0.1:${PORT}/  （监听 ${HOST}:${PORT}）`);
  console.log(`  静态目录 ${PATHS.dist}`);
  console.log(`  数据文件 ${PATHS.relics}`);
});

for (const signal of ['SIGINT', 'SIGTERM'] as const) {
  process.on(signal, () => {
    console.log(`\n▸ 收到 ${signal}，正在关闭…`);
    server.close(() => process.exit(0));
    // 兜底：2 秒后强制退出
    setTimeout(() => process.exit(0), 2000).unref();
  });
}

