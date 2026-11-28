/**
 * HTTP 小工具：JSON 响应、请求体读取、静态文件 + 简易 gzip。
 * 只用 node 内置模块，无第三方依赖。
 */
import fs from 'node:fs/promises';
import type { IncomingMessage, ServerResponse } from 'node:http';
import path from 'node:path';
import zlib from 'node:zlib';

const MIME: Record<string, string> = {
  '.html': 'text/html; charset=utf-8',
  '.js': 'text/javascript; charset=utf-8',
  '.mjs': 'text/javascript; charset=utf-8',
  '.css': 'text/css; charset=utf-8',
  '.json': 'application/json; charset=utf-8',
  '.map': 'application/json; charset=utf-8',
  '.svg': 'image/svg+xml',
  '.png': 'image/png',
  '.jpg': 'image/jpeg',
  '.jpeg': 'image/jpeg',
  '.gif': 'image/gif',
  '.webp': 'image/webp',
  '.ico': 'image/x-icon',
  '.woff': 'font/woff',
  '.woff2': 'font/woff2',
  '.txt': 'text/plain; charset=utf-8',
  '.webmanifest': 'application/manifest+json',
};

/** 可安全 gzip 的类型 */
function isCompressible(type: string): boolean {
  return /^(text\/|application\/(json|javascript|manifest\+json)|image\/svg)/.test(type);
}

export function acceptsGzip(req: IncomingMessage): boolean {
  return /\bgzip\b/.test(String(req.headers['accept-encoding'] ?? ''));
}

/** 发送 JSON（大对象自动 gzip），并禁止缓存 */
export function sendJSON(
  req: IncomingMessage,
  res: ServerResponse,
  status: number,
  body: unknown,
): void {
  const text = typeof body === 'string' ? body : JSON.stringify(body);
  const headers: Record<string, string | number> = {
    'content-type': 'application/json; charset=utf-8',
    'cache-control': 'no-store',
    'x-content-type-options': 'nosniff',
  };
  const buf = Buffer.from(text, 'utf8');
  if (buf.length > 1024 && acceptsGzip(req)) {
    const gz = zlib.gzipSync(buf, { level: 6 });
    headers['content-encoding'] = 'gzip';
    headers['vary'] = 'accept-encoding';
    res.writeHead(status, { ...headers, 'content-length': gz.length });
    res.end(gz);
    return;
  }
  res.writeHead(status, { ...headers, 'content-length': buf.length });
  res.end(buf);
}

export function sendText(
  res: ServerResponse,
  status: number,
  text: string,
  type = 'text/plain; charset=utf-8',
): void {
  const buf = Buffer.from(text, 'utf8');
  res.writeHead(status, { 'content-type': type, 'content-length': buf.length });
  res.end(buf);
}

/** 读取请求体（限制大小，防滥用） */
export async function readBody(req: IncomingMessage, limit = 1024 * 1024): Promise<string> {
  const chunks: Buffer[] = [];
  let size = 0;
  for await (const chunk of req) {
    const buf = chunk as Buffer;
    size += buf.length;
    if (size > limit) throw new Error('请求体过大');
    chunks.push(buf);
  }
  return Buffer.concat(chunks).toString('utf8');
}

/**
 * 静态文件服务（SPA 模式）：
 * - 命中文件就返回
 * - 未命中且不是资源请求 → 返回 index.html（交给前端路由）
 */
export async function serveStatic(
  req: IncomingMessage,
  res: ServerResponse,
  rootDir: string,
  indexPath: string,
): Promise<void> {
  const url = new URL(req.url ?? '/', 'http://localhost');
  let pathname = decodeURIComponent(url.pathname);
  if (pathname.endsWith('/')) pathname += 'index.html';

  const target = path.resolve(rootDir, `.${pathname}`);
  // 防目录穿越
  if (target !== rootDir && !target.startsWith(rootDir + path.sep)) {
    sendText(res, 403, 'Forbidden');
    return;
  }

  try {
    const data = await fs.readFile(target);
    const type = MIME[path.extname(target).toLowerCase()] ?? 'application/octet-stream';
    const headers: Record<string, string | number> = {
      'content-type': type,
      // 带 hash 的构建产物可以长缓存，其余走协商
      'cache-control': /\/assets\//.test(pathname) ? 'public, max-age=31536000, immutable' : 'no-cache',
    };
    if (data.length > 2048 && isCompressible(type) && acceptsGzip(req)) {
      const gz = zlib.gzipSync(data, { level: 6 });
      headers['content-encoding'] = 'gzip';
      headers['vary'] = 'accept-encoding';
      res.writeHead(200, { ...headers, 'content-length': gz.length });
      res.end(gz);
      return;
    }
    res.writeHead(200, { ...headers, 'content-length': data.length });
    res.end(data);
  } catch {
    // 静态资源 404 就别退回 index.html
    if (path.extname(pathname) && pathname !== '/index.html') {
      sendText(res, 404, 'Not Found');
      return;
    }
    try {
      const html = await fs.readFile(indexPath);
      res.writeHead(200, {
        'content-type': 'text/html; charset=utf-8',
        'cache-control': 'no-cache',
        'content-length': html.length,
      });
      res.end(html);
    } catch {
      sendText(
        res,
        404,
        '还没有构建前端。先运行 `pnpm build`，或用 `pnpm dev`（Vite 开发服务器 4173 端口）。',
        'text/plain; charset=utf-8',
      );
    }
  }
}
