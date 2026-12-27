import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'

export default defineConfig({
  plugins: [react(), tailwindcss()],
  server: {
    port: 18888,
    proxy: {
      '/api': {
        target: 'http://127.0.0.1:19999',
        changeOrigin: true,
      },
      '/ws': {
        target: 'ws://127.0.0.1:19999',
        ws: true,
      },
      '/entrance': {
        target: 'http://127.0.0.1:19999',
        changeOrigin: true,
      },
    },
  },
  build: {
    outDir: '../internal/embedfs/dist',
    emptyOutDir: true,
    sourcemap: false,
    rolldownOptions: {
      output: {
        codeSplitting: {
          groups: [
            { name: 'vendor-react', test: /[\\/]node_modules[\\/](react|react-dom|scheduler)[\\/]/ },
            { name: 'vendor-heroui', test: /[\\/]node_modules[\\/]@heroui[\\/]/ },
            { name: 'vendor-icons', test: /[\\/]node_modules[\\/]lucide-react[\\/]/ },
            { name: 'vendor-xterm', test: /[\\/]node_modules[\\/]@xterm[\\/]/ },
            { name: 'vendor-yaml', test: /[\\/]node_modules[\\/]yaml[\\/]/ },
            { name: 'vendor-echarts', test: /[\\/]node_modules[\\/](echarts|zrender)[\\/]/ },
          ],
        },
      },
    },
  },
})
