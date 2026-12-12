import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import { copyFileSync, mkdirSync } from 'node:fs'
const assets = [
  'tesseract.js/dist/worker.min.js',
  'tesseract.js-core/tesseract-core-lstm.wasm.js',
  '@tesseract.js-data/eng/4.0.0_best_int/eng.traineddata.gz'
]
mkdirSync('public/ocr', { recursive: true })
for (const path of assets) copyFileSync('node_modules/' + path, 'public/ocr/' + path.split('/').at(-1))
export default defineConfig({
  plugins: [vue()],
  server: { host: '127.0.0.1', proxy: { '/api': 'http://127.0.0.1:17939' } },
  build: { chunkSizeWarningLimit: 850 }
})
