import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import { readFileSync } from 'node:fs'

const pkg = JSON.parse(readFileSync(new URL('./package.json', import.meta.url), 'utf8'))
const ccu = process.env.CCU ?? 'http://127.0.0.1'

export default defineConfig({
  base: './',
  plugins: [react()],
  define: { __APP_VERSION__: JSON.stringify(pkg.version) },
  build: { outDir: 'dist', target: 'es2020', chunkSizeWarningLimit: 2000 },
  server: { host: true, proxy: { '/api': ccu, '/addons': ccu } },
})
