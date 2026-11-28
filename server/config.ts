/** 服务端运行时配置（路径 / 端口） */
import path from 'node:path';
import { fileURLToPath } from 'node:url';

/** 项目根目录（server/ 的上一级） */
export const ROOT = path.resolve(fileURLToPath(import.meta.url), '..', '..');

export const PATHS = {
  root: ROOT,
  dataDir: path.join(ROOT, 'data'),
  relics: path.join(ROOT, 'data', 'relics.json'),
  names: path.join(ROOT, 'data', 'names.json'),
  versions: path.join(ROOT, 'data', 'versions.json'),
  dist: path.join(ROOT, 'dist'),
  indexHtml: path.join(ROOT, 'dist', 'index.html'),
  syncScript: path.join(ROOT, 'scripts', 'sync-relics.ts'),
} as const;

/** HTTP 端口：默认 4173（与 Vite 一致；Vite 开发服务器会把 /api 代理到这里） */
export const DEFAULT_PORT = 4173;
export const PORT = Number(process.env.PORT ?? DEFAULT_PORT);

/** 监听地址：0.0.0.0 让局域网也能访问 */
export const HOST = process.env.HOST ?? '0.0.0.0';
