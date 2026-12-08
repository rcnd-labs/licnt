import vue from '@vitejs/plugin-vue'
import { defineConfig } from 'vite'
import vuetify from 'vite-plugin-vuetify'

// 관리자 화면. count.js 는 vite.count.config.js 로 따로 만든다.
export default defineConfig({
  plugins: [vue(), vuetify({ autoImport: true })],
  publicDir: false,
  build: { outDir: 'dist', emptyOutDir: false }, // .gitkeep 을 남긴다
  server: { proxy: { '/v1': 'http://localhost:8080' } }, // 개발 서버. Host 를 바꾸지 않아야 출처 확인을 통과한다
  test: { server: { deps: { inline: ['vuetify'] } } },
})
