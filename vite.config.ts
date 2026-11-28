import { fileURLToPath, URL } from 'node:url';
import { defineConfig } from 'vite';
import vue from '@vitejs/plugin-vue';

/** API 服务默认端口（server/index.ts，与 Vite 的默认端口一致），可用环境变量 API_PORT 覆盖 */
const API_PORT = Number(process.env.API_PORT ?? 4173);

export default defineConfig({
  plugins: [vue()],
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('./src', import.meta.url)),
      '@shared': fileURLToPath(new URL('./shared', import.meta.url)),
    },
  },
  server: {
    host: '0.0.0.0',
    // 严格用 Vite 的默认端口 4173（不自动顺延）。
    // 注意：生产服务 server/index.ts 默认也监听 4173，两个不能同时开；
    // 需要并行跑时给其中一个换端口（如 PORT=4174 node server/index.ts）。
    port: 4173,
    strictPort: true,
    proxy: {
      '/api': {
        target: `http://127.0.0.1:${API_PORT}`,
        changeOrigin: true,
      },
    },
  },
  build: {
    outDir: 'dist',
    emptyOutDir: true,
    target: 'es2022',
    sourcemap: false,
  },
});
