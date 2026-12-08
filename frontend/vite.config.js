import { defineConfig } from 'vite'

// count.js 는 프레임워크 없이 작성하고 압축만 해 dist/count.js 로 만든다.
export default defineConfig({
  publicDir: false,
  build: {
    outDir: 'dist',
    emptyOutDir: false, // .gitkeep 을 남긴다
    lib: { entry: 'script/count.js', formats: ['iife'], name: 'licntScript', fileName: () => 'count.js' },
  },
})
