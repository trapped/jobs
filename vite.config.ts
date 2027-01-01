import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
export default defineConfig({
  plugins: [react()],
  worker: { format: 'es' },
  build: { target: 'es2023', sourcemap: false },
  server: {
    proxy: {
      '/api': {
        target: 'http://127.0.0.1:8000',
        changeOrigin: true,
        configure(p) {
          p.on('proxyReq', (req, original) => {
            if (original.headers.origin === 'http://127.0.0.1:5173')
              req.setHeader('Origin', 'http://127.0.0.1:8000')
          })
        },
      },
    },
  },
})
