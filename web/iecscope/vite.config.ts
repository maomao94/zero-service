import { defineConfig, loadEnv } from 'vite'
import react from '@vitejs/plugin-react'

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), '')
  return {
    plugins: [react()],
    // 本地独立端口部署用 '/'；1.213 等子路径部署设置 IECSCOPE_BASE=/iecscope/
    base: env.IECSCOPE_BASE || '/',
    server: {
      host: '127.0.0.1',
      port: 5183,
      strictPort: true,
      proxy: {
        // 本地开发直连测试环境 opengtw；生产由 nginx 同源反代 /v1/。
        '/v1': {
          target: 'http://10.10.1.213:11005',
          changeOrigin: true,
        },
      },
    },
  }
})
