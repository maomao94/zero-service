import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

export default defineConfig({
  plugins: [react()],
  base: '/iecscope/',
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
})
